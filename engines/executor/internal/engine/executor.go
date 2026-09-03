package engine

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
)

type Executor struct {
	db     *sql.DB
	docker docker.Client
}

func NewExecutor(db *sql.DB, dockerClient docker.Client) *Executor {
	return &Executor{
		db:     db,
		docker: dockerClient,
	}
}

// HandleNatsWakeup acts as the entrypoint for execution processing.
// It retrieves the authorization based on NATS payload (which could just trigger a DB sweep).
func (e *Executor) HandleNatsWakeup(ctx context.Context, payload []byte) {
	// For simplicity, we just trigger a sweep of APPROVED authorizations.
	// In a real scenario, payload would contain execution_id or recommendation_id.
	// Since we enforce "NATS is just a wake-up", we sweep DB for APPROVED.
	
	rows, err := e.db.QueryContext(ctx, `SELECT execution_id, recommendation_id FROM execution_authorizations WHERE status = 'APPROVED'`)
	if err != nil {
		return
	}
	defer rows.Close()

	var execs []struct{ execID, recID string }
	for rows.Next() {
		var execID, recID string
		if err := rows.Scan(&execID, &recID); err == nil {
			execs = append(execs, struct{ execID, recID string }{execID, recID})
		}
	}
	rows.Close()

	for _, req := range execs {
		_ = e.Execute(context.Background(), req.execID, req.recID)
	}
}

// Execute performs the atomic execution claim and Docker mutation.
func (e *Executor) Execute(ctx context.Context, execID, recommendationID string) error {
	// ATOMIC CLAIM (CRITICAL FINDING 15, 16)
	tx, err := e.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err // Fail closed: DB unavailable
	}
	defer tx.Rollback()

	// 1. Lock the authorization row (Concurrent worker prevention)
	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&status)
	if err != nil {
		return errors.New("DENY: authorization missing")
	}

	if status != "APPROVED" {
		return errors.New("DENY: authorization revoked, expired, or already executed")
	}

	// 2. Fetch Recommendation and validate target
	var action, recStatus string
	var tAsset, tContainer, tDigest sql.NullString
	var createdAt time.Time
	var incidentID string

	err = tx.QueryRowContext(ctx, `
		SELECT action, status, target_asset_id, target_container_id, target_image_digest, created_at, incident_id 
		FROM incident_recommendations WHERE recommendation_id = $1
	`, recommendationID).Scan(&action, &recStatus, &tAsset, &tContainer, &tDigest, &createdAt, &incidentID)
	if err != nil {
		return errors.New("DENY: recommendation missing")
	}

	// 3. TTL Validation (CRITICAL FINDING 20)
	if time.Since(createdAt) > 24*time.Hour {
		return errors.New("DENY: recommendation expired")
	}

	// 4. Incident State & Current Risk Validation (CRITICAL FINDING 4)
	var incStatus string
	var currentRiskLevel string
	err = tx.QueryRowContext(ctx, `SELECT status, risk_level FROM incidents WHERE incident_id = $1`, incidentID).Scan(&incStatus, &currentRiskLevel)
	if err != nil || (incStatus != "OPEN" && incStatus != "ACTIVE") {
		return errors.New("DENY: incident resolved or missing")
	}
	
	// Risk threshold: MUST be CRITICAL or HIGH for execution (Phase 6 threshold)
	if currentRiskLevel != "CRITICAL" && currentRiskLevel != "HIGH" {
		return errors.New("DENY: current risk level is insufficient for mutation")
	}

	// 5. Explicit Null-Target Checking (CRITICAL FINDING 7)
	if !tAsset.Valid || tAsset.String == "" || !tContainer.Valid || tContainer.String == "" || !tDigest.Valid || tDigest.String == "" {
		return errors.New("DENY: explicit target identity is incomplete (NULL fields detected)")
	}

	// 6. Inspect Current Container State via Docker (CRITICAL FINDING 6 & 7)
	containerState, err := e.docker.InspectContainer(ctx, tContainer.String)
	if err != nil {
		return errors.New("DENY: container missing in docker")
	}

	// Digest Match Validation
	if containerState.Image != tDigest.String {
		return errors.New("DENY: image digest mismatch (stale target)")
	}

	// 7. Authoritative AssetID Mapping (CRITICAL FINDING 5)
	var authoritativeAssetID string
	err = tx.QueryRowContext(ctx, `SELECT asset_id FROM discovery_assets WHERE container_id = $1 OR container_id LIKE $1 || '%' LIMIT 1`, tContainer.String).Scan(&authoritativeAssetID)
	if err != nil {
		return errors.New("DENY: authoritative asset identity could not be resolved")
	}
	if authoritativeAssetID != tAsset.String {
		return errors.New("DENY: asset identity mismatch")
	}

	// 8. State Transition to EXECUTING (Atomic)
	_, err = tx.ExecContext(ctx, `UPDATE execution_authorizations SET status = 'EXECUTING', updated_at = NOW() WHERE execution_id = $1`, execID)
	if err != nil {
		return errors.New("DENY: failed to claim execution lock")
	}

	if err := tx.Commit(); err != nil {
		return errors.New("DENY: failed to commit execution claim")
	}

	// 9. Typed Allowlisted Mutation (Minimizing TOCTOU gap)
	var mutationErr error
	if action == "STOP_CONTAINER" {
		mutationErr = e.docker.ContainerStop(ctx, tContainer.String)
	} else if action == "QUARANTINE_ASSET" {
		// CRITICAL FINDING 12: Do not hardcode "zeraxis-lab". Determine dynamically.
		// For simplicity, we just pick the first network attached to the container that is NOT host/bridge/none.
		selectedNetwork := ""
		for _, net := range containerState.NetworkIDs {
			if net != "host" && net != "bridge" && net != "none" {
				selectedNetwork = net
				break
			}
		}
		if selectedNetwork == "" {
			mutationErr = errors.New("DENY: no eligible network found for quarantine")
		} else {
			mutationErr = e.docker.NetworkDisconnect(ctx, tContainer.String, selectedNetwork)
		}
	} else {
		mutationErr = errors.New("DENY: unsupported action")
	}

	// 10. Record result (CRITICAL FINDING 9)
	finalStatus := "EXECUTED"
	errMsg := ""
	if mutationErr != nil {
		finalStatus = "FAILED"
		errMsg = mutationErr.Error()
	}

	_, _ = e.db.ExecContext(context.Background(), `
		UPDATE execution_authorizations 
		SET status = $1, error_log = $2, updated_at = NOW() 
		WHERE execution_id = $3`, finalStatus, errMsg, execID)

	// execution_results table (CRITICAL FINDING 9)
	_, _ = e.db.ExecContext(context.Background(), `
		INSERT INTO execution_results (execution_id, recommendation_id, status, error_log) 
		VALUES ($1, $2, $3, $4)`, execID, recommendationID, finalStatus, errMsg)

	return mutationErr
}
