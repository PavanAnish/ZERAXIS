package repository_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pavanvanish/zeraxis/engines/correlation/internal/repository"
)

func TestPhase75_ApprovalsLedger(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable"
	}
	repo, err := repository.New(dbURL, "")
	if err != nil {
		t.Skipf("DB not available: %v", err)
	}
	defer repo.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	incID := uuid.New().String()
	recID := uuid.New().String()

	// Setup fixture
	_, _ = repo.DB().ExecContext(ctx, `INSERT INTO incidents (incident_id, fingerprint, status, severity, finding_count) VALUES ($1, $2, 'OPEN', 'HIGH', 1)`, incID, incID)
	_, _ = repo.DB().ExecContext(ctx, `
		INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, priority, reason, evidence, model_version, target_asset_id, target_container_id, target_image_digest)
		VALUES ($1, $2, $3, 'STOP_CONTAINER', 'PROPOSED', 'HIGH', 'Test', '{}', '1.0', NULL, NULL, NULL)
	`, recID, incID, recID)

	// 1. Approve
	execID, err := repo.ApproveRecommendation(ctx, recID, "human-1")
	if err != nil {
		t.Fatalf("ApproveRecommendation failed: %v", err)
	}

	// Verify ledger
	var count int
	err = repo.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM execution_state_transitions WHERE execution_id = $1 AND to_status = 'APPROVED'`, execID).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("expected 1 APPROVED ledger entry, got %d (err: %v)", count, err)
	}

	// 2. Revoke
	err = repo.RevokeRecommendation(ctx, recID)
	if err != nil {
		t.Fatalf("RevokeRecommendation failed: %v", err)
	}

	// Verify ledger
	err = repo.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM execution_state_transitions WHERE execution_id = $1 AND to_status = 'REVOKED'`, execID).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("expected 1 REVOKED ledger entry, got %d (err: %v)", count, err)
	}
}
