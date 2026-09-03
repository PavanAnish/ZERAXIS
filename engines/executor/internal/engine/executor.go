package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
)

type Executor struct {
	db     *sql.DB
	docker docker.Client
	nc     *nats.Conn
}

type AuthEvent struct {
	ExecutionID string `json:"execution_id"`
}

type AuditEvent struct {
	ID        string    `json:"id"`
	EventType string    `json:"event_type"`
	Details   string    `json:"details"`
	Timestamp time.Time `json:"timestamp"`
}

func NewExecutor(db *sql.DB, dockerClient docker.Client, nc *nats.Conn) *Executor {
	return &Executor{
		db:     db,
		docker: dockerClient,
		nc:     nc,
	}
}

func (e *Executor) emitAudit(eventType, details string) {
	if e.nc == nil {
		return
	}
	ev := AuditEvent{
		ID:        uuid.New().String(),
		EventType: eventType,
		Details:   details,
		Timestamp: time.Now(),
	}
	b, _ := json.Marshal(ev)
	_ = e.nc.Publish("zeraxis.events.execution.audit", b)
}

func (e *Executor) HandleNatsWakeup(ctx context.Context, payload []byte) {
	var ev AuthEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return // malformed payload
	}
	if _, err := uuid.Parse(ev.ExecutionID); err != nil {
		return // invalid uuid
	}

	e.emitAudit("EXECUTION_REQUESTED", fmt.Sprintf("Execution %s requested", ev.ExecutionID))
	_ = e.Execute(ctx, ev.ExecutionID)
}

func (e *Executor) Execute(ctx context.Context, execID string) error {
	tx, err := e.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		e.emitAudit("EXECUTION_FAILED", "DB unavailable")
		return err
	}
	defer tx.Rollback()

	// 1. Lock the authorization row & validate APPROVED
	var status, recID string
	var approvedAt time.Time
	err = tx.QueryRowContext(ctx, `SELECT status, recommendation_id, approved_at FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&status, &recID, &approvedAt)
	if err != nil {
		e.emitAudit("EXECUTION_ABORTED", "Authorization missing")
		return errors.New("DENY: authorization missing")
	}

	if status != "APPROVED" {
		e.emitAudit("EXECUTION_ABORTED", "Authorization revoked or already processed")
		return errors.New("DENY: authorization revoked, expired, or already executed")
	}

	// 2. Freshness Validation (TTL = 1 hour)
	if time.Since(approvedAt) > 1*time.Hour {
		e.emitAudit("EXECUTION_ABORTED", "Approval expired")
		return errors.New("DENY: approval expired")
	}

	// 3. Fetch Recommendation and validate target
	var action, recStatus string
	var tAsset, tContainer, tDigest sql.NullString
	var incidentID string

	err = tx.QueryRowContext(ctx, `
		SELECT action, status, target_asset_id, target_container_id, target_image_digest, incident_id 
		FROM incident_recommendations WHERE recommendation_id = $1
	`, recID).Scan(&action, &recStatus, &tAsset, &tContainer, &tDigest, &incidentID)
	if err != nil {
		return errors.New("DENY: recommendation missing")
	}
	
	if recStatus != "APPROVED" {
		e.emitAudit("EXECUTION_ABORTED", "Recommendation not APPROVED")
		return errors.New("DENY: recommendation must be APPROVED")
	}

	// 4. Incident State & Current Risk Validation
	var incStatus, currentRiskLevel string
	err = tx.QueryRowContext(ctx, `SELECT status, risk_level FROM incidents WHERE incident_id = $1`, incidentID).Scan(&incStatus, &currentRiskLevel)
	if err != nil || (incStatus != "OPEN" && incStatus != "ACTIVE") {
		e.emitAudit("EXECUTION_ABORTED", "Incident resolved")
		return errors.New("DENY: incident resolved or missing")
	}
	
	if currentRiskLevel != "CRITICAL" && currentRiskLevel != "HIGH" {
		e.emitAudit("EXECUTION_ABORTED", "Insufficient risk")
		return errors.New("DENY: current risk level is insufficient for mutation")
	}

	// 5. Explicit Null-Target Checking
	if !tAsset.Valid || tAsset.String == "" || !tContainer.Valid || tContainer.String == "" || !tDigest.Valid || tDigest.String == "" {
		e.emitAudit("EXECUTION_ABORTED", "NULL target fields")
		return errors.New("DENY: explicit target identity is incomplete (NULL fields detected)")
	}

	// 6. Inspect Current Container State via Docker
	containerState, err := e.docker.InspectContainer(ctx, tContainer.String)
	if err != nil {
		e.emitAudit("EXECUTION_ABORTED", "Container missing in Docker")
		return errors.New("DENY: container missing in docker")
	}
	
	// Exact Identity Match
	if containerState.ID != tContainer.String {
		e.emitAudit("EXECUTION_ABORTED", "Container ID mismatch")
		return errors.New("DENY: ambiguous or mismatched container ID")
	}

	// Digest Match Validation
	matchedDigest := false
	if containerState.ImageID == tDigest.String {
		matchedDigest = true
	} else {
		for _, rd := range containerState.RepoDigests {
			if rd == tDigest.String {
				matchedDigest = true
				break
			}
		}
	}
	if !matchedDigest {
		e.emitAudit("EXECUTION_ABORTED", "Image digest mismatch")
		return errors.New("DENY: image digest mismatch (stale target)")
	}

	// 7. Authoritative AssetID Mapping
	var authoritativeAssetID string
	err = tx.QueryRowContext(ctx, `SELECT asset_id FROM discovery_assets WHERE container_id = $1 OR container_id LIKE $1 || '%' LIMIT 1`, tContainer.String).Scan(&authoritativeAssetID)
	if err != nil {
		return errors.New("DENY: authoritative asset identity could not be resolved")
	}
	if authoritativeAssetID != tAsset.String {
		e.emitAudit("EXECUTION_ABORTED", "Asset mismatch")
		return errors.New("DENY: asset identity mismatch")
	}

	// 8. Quarantine Network Validation
	var selectedNetwork string
	if action == "QUARANTINE_ASSET" {
		authNet := os.Getenv("AUTHORIZED_QUARANTINE_NETWORK")
		if authNet == "" {
			return errors.New("DENY: AUTHORIZED_QUARANTINE_NETWORK not configured")
		}
		// Verify container is on the authorized network to be severed
		for _, net := range containerState.NetworkIDs {
			if net == authNet {
				selectedNetwork = net
				break
			}
		}
		if selectedNetwork == "" {
			return errors.New("DENY: container not attached to authorized quarantine network")
		}
	}

	// 9. State Transition to EXECUTING (Atomic)
	_, err = tx.ExecContext(ctx, `UPDATE execution_authorizations SET status = 'EXECUTING', updated_at = NOW() WHERE execution_id = $1`, execID)
	if err != nil {
		return errors.New("DENY: failed to claim execution lock")
	}

	if err := tx.Commit(); err != nil {
		return errors.New("DENY: failed to commit execution claim")
	}
	
	e.emitAudit("EXECUTION_STARTED", fmt.Sprintf("Execution %s started", execID))

	// 10. Typed Allowlisted Mutation
	var mutationErr error
	if action == "STOP_CONTAINER" {
		mutationErr = e.docker.ContainerStop(ctx, tContainer.String)
	} else if action == "QUARANTINE_ASSET" {
		mutationErr = e.docker.NetworkDisconnect(ctx, tContainer.String, selectedNetwork)
	} else {
		mutationErr = errors.New("DENY: unsupported action")
	}

	// 11. Record authoritative result securely
	finalStatus := "EXECUTED"
	errMsg := ""
	if mutationErr != nil {
		finalStatus = "FAILED"
		errMsg = mutationErr.Error()
	}

	// We use a new context for writing results to ensure they save even if parent ctx timed out
	resCtx, resCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer resCancel()
	
	_, updateErr := e.db.ExecContext(resCtx, `
		UPDATE execution_authorizations 
		SET status = $1, updated_at = NOW() 
		WHERE execution_id = $2`, finalStatus, execID)
	
	if updateErr != nil {
		// Critical log, failed to persist status
		e.emitAudit("EXECUTION_FAILED", "Failed to write authorization status: "+updateErr.Error())
	}

	_, insertErr := e.db.ExecContext(resCtx, `
		INSERT INTO execution_results (execution_id, recommendation_id, status, error_log) 
		VALUES ($1, $2, $3, $4)`, execID, recID, finalStatus, errMsg)
		
	if insertErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write execution result: "+insertErr.Error())
	}

	if mutationErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Mutation error: "+errMsg)
	} else {
		e.emitAudit("EXECUTION_SUCCEEDED", fmt.Sprintf("Execution %s completed successfully", execID))
	}

	return mutationErr
}
