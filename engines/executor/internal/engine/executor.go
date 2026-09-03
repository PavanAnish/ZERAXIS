package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
	"github.com/pavanvanish/zeraxis/pkg/events"
)

type Executor struct {
	db     *sql.DB
	docker docker.Client
	nc     *nats.Conn
}

type AuthEvent struct {
	ExecutionID string `json:"execution_id"`
}

func NewExecutor(db *sql.DB, dockerClient docker.Client, nc *nats.Conn) *Executor {
	return &Executor{
		db:     db,
		docker: dockerClient,
		nc:     nc,
	}
}

func (e *Executor) emitAudit(eventType, details, assetID, imageDigest string) {
	if e.nc == nil {
		log.Printf("NATS not configured, cannot emit event: %s - %s", eventType, details)
		return
	}

	metadata, _ := json.Marshal(map[string]string{"details": details})
	
	ev := events.NewEvent(eventType, "executor", time.Now())
	ev.Subject = "zeraxis.events.execution.audit"
	if assetID != "" {
		ev.AssetID = assetID
	}
	ev.ImageDigest = imageDigest
	ev.Metadata = json.RawMessage(metadata)

	b, _ := json.Marshal(ev)
	if err := e.nc.Publish("zeraxis.events.execution.audit", b); err != nil {
		// BLOCKER 6: Never ignore NATS publish errors
		log.Printf("CRITICAL: Failed to publish audit event %s: %v", eventType, err)
	}
}

func (e *Executor) HandleNatsWakeup(ctx context.Context, payload []byte) {
	var ev AuthEvent
	if err := json.Unmarshal(payload, &ev); err != nil {
		return // malformed payload
	}
	if _, err := uuid.Parse(ev.ExecutionID); err != nil {
		return // invalid uuid
	}

	e.emitAudit("EXECUTION_REQUESTED", fmt.Sprintf("Execution %s requested via NATS", ev.ExecutionID), "", "")
	err := e.Execute(ctx, ev.ExecutionID)
	if err != nil {
		log.Printf("CRITICAL: Execution failed for execution_id %s: %v", ev.ExecutionID, err)
	}
}

func (e *Executor) Execute(ctx context.Context, execID string) error {
	tx, err := e.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		e.emitAudit("EXECUTION_FAILED", "DB unavailable", "", "")
		return err
	}
	defer tx.Rollback()

	var status, recID string
	var approvedAt time.Time
	err = tx.QueryRowContext(ctx, `SELECT status, recommendation_id, approved_at FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&status, &recID, &approvedAt)
	if err != nil {
		e.emitAudit("EXECUTION_ABORTED", "Authorization missing", "", "")
		return errors.New("DENY: authorization missing")
	}

	if status != "APPROVED" {
		e.emitAudit("EXECUTION_ABORTED", "Authorization revoked or already processed", "", "")
		return errors.New("DENY: authorization revoked, expired, or already executed")
	}

	if time.Since(approvedAt) > 1*time.Hour {
		e.emitAudit("EXECUTION_ABORTED", "Approval expired", "", "")
		return errors.New("DENY: approval expired")
	}

	var action, recStatus string
	var tAsset, tContainer, tDigest sql.NullString
	var incidentID string

	err = tx.QueryRowContext(ctx, `
		SELECT action, status, target_asset_id, target_container_id, target_image_digest, incident_id 
		FROM incident_recommendations WHERE recommendation_id = $1
	`, recID).Scan(&action, &recStatus, &tAsset, &tContainer, &tDigest, &incidentID)
	if err != nil {
		e.emitAudit("EXECUTION_ABORTED", "Recommendation missing", "", "")
		return errors.New("DENY: recommendation missing")
	}
	
	if recStatus != "APPROVED" {
		e.emitAudit("EXECUTION_ABORTED", "Recommendation not APPROVED", "", "")
		return errors.New("DENY: recommendation must be APPROVED")
	}

	var incStatus, currentRiskLevel string
	err = tx.QueryRowContext(ctx, `SELECT status, risk_level FROM incidents WHERE incident_id = $1`, incidentID).Scan(&incStatus, &currentRiskLevel)
	if err != nil || (incStatus != "OPEN" && incStatus != "ACTIVE") {
		e.emitAudit("EXECUTION_ABORTED", "Incident resolved", tAsset.String, tDigest.String)
		return errors.New("DENY: incident resolved or missing")
	}
	
	if currentRiskLevel != "CRITICAL" && currentRiskLevel != "HIGH" {
		e.emitAudit("EXECUTION_ABORTED", "Insufficient risk", tAsset.String, tDigest.String)
		return errors.New("DENY: current risk level is insufficient for mutation")
	}

	if !tAsset.Valid || tAsset.String == "" || !tContainer.Valid || tContainer.String == "" || !tDigest.Valid || tDigest.String == "" {
		e.emitAudit("EXECUTION_ABORTED", "NULL target fields", "", "")
		return errors.New("DENY: explicit target identity is incomplete (NULL fields detected)")
	}

	// Validate that target_image_digest is a well-formed OCI digest (sha256:<64hex>).
	// This rejects tags, ImageIDs-stored-as-strings, and garbage before any Docker call.
	if err := ValidateTargetDigest(tDigest.String); err != nil {
		e.emitAudit("EXECUTION_ABORTED", "target_image_digest is not a valid OCI digest: "+err.Error(), tAsset.String, tDigest.String)
		return fmt.Errorf("DENY: %w", err)
	}

	containerState, err := e.docker.InspectContainer(ctx, tContainer.String)
	if err != nil {
		e.emitAudit("EXECUTION_ABORTED", "Container missing in Docker", tAsset.String, tDigest.String)
		return errors.New("DENY: container missing in docker")
	}

	if containerState.ID != tContainer.String {
		e.emitAudit("EXECUTION_ABORTED", "Container ID mismatch", tAsset.String, tDigest.String)
		return errors.New("DENY: ambiguous or mismatched container ID")
	}

	// Strict Phase 3 OCI registry digest match.
	// RepoDigestsContain extracts the canonical digest from each "repo@sha256:hex" entry
	// and compares it against tDigest.String. ImageID, tags, and bare hashes cannot match.
	if len(containerState.RepoDigests) == 0 {
		e.emitAudit("EXECUTION_ABORTED", "Authoritative registry digest unavailable — RepoDigests empty", tAsset.String, tDigest.String)
		return errors.New("DENY: authoritative registry digest unavailable")
	}

	if !RepoDigestsContain(containerState.RepoDigests, tDigest.String) {
		e.emitAudit("EXECUTION_ABORTED", "Image digest mismatch: no RepoDigest canonical digest equals target", tAsset.String, tDigest.String)
		return errors.New("DENY: image digest mismatch (target requires Phase 3 authoritative registry digest)")
	}

	// BLOCKER 4: Use canonical exact container identity, no LIKE
	var authoritativeAssetID string
	err = tx.QueryRowContext(ctx, `SELECT asset_id FROM discovery_assets WHERE container_id = $1`, tContainer.String).Scan(&authoritativeAssetID)
	if err != nil {
		e.emitAudit("EXECUTION_ABORTED", "Authoritative asset identity could not be resolved", tAsset.String, tDigest.String)
		return errors.New("DENY: authoritative asset identity could not be resolved")
	}
	if authoritativeAssetID != tAsset.String {
		e.emitAudit("EXECUTION_ABORTED", "Asset mismatch", tAsset.String, tDigest.String)
		return errors.New("DENY: asset identity mismatch")
	}

	var selectedNetwork string
	if action == "QUARANTINE_ASSET" {
		authNet := os.Getenv("AUTHORIZED_QUARANTINE_NETWORK")
		if authNet == "" {
			return errors.New("DENY: AUTHORIZED_QUARANTINE_NETWORK not configured")
		}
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

	_, err = tx.ExecContext(ctx, `UPDATE execution_authorizations SET status = 'EXECUTING', updated_at = NOW() WHERE execution_id = $1`, execID)
	if err != nil {
		return errors.New("DENY: failed to claim execution lock")
	}

	if err := tx.Commit(); err != nil {
		return errors.New("DENY: failed to commit execution claim")
	}
	
	e.emitAudit("EXECUTION_STARTED", fmt.Sprintf("Execution %s started", execID), tAsset.String, tDigest.String)

	var mutationErr error
	if action == "STOP_CONTAINER" {
		mutationErr = e.docker.ContainerStop(ctx, tContainer.String)
	} else if action == "QUARANTINE_ASSET" {
		mutationErr = e.docker.NetworkDisconnect(ctx, tContainer.String, selectedNetwork)
	} else {
		mutationErr = errors.New("DENY: unsupported action")
	}

	finalStatus := "EXECUTED"
	errMsg := ""
	if mutationErr != nil {
		finalStatus = "FAILED"
		errMsg = mutationErr.Error()
	}

	resCtx, resCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer resCancel()
	
	_, updateErr := e.db.ExecContext(resCtx, `
		UPDATE execution_authorizations 
		SET status = $1, updated_at = NOW() 
		WHERE execution_id = $2`, finalStatus, execID)
	
	if updateErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write authorization status: "+updateErr.Error(), tAsset.String, tDigest.String)
	}

	_, insertErr := e.db.ExecContext(resCtx, `
		INSERT INTO execution_results (execution_id, recommendation_id, status, error_log) 
		VALUES ($1, $2, $3, $4)`, execID, recID, finalStatus, errMsg)
		
	if insertErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write execution result: "+insertErr.Error(), tAsset.String, tDigest.String)
	}

	if mutationErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Mutation error: "+errMsg, tAsset.String, tDigest.String)
	} else {
		e.emitAudit("EXECUTION_SUCCEEDED", fmt.Sprintf("Execution %s completed successfully", execID), tAsset.String, tDigest.String)
	}

	return mutationErr
}
