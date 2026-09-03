package engine

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"sync"
	"github.com/google/uuid"
	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
	_ "github.com/lib/pq"
)

func TestSecurity_NullTargets(t *testing.T) {
	// Simple test without real Docker using MockClient
	// In the real system we need DB to set up the scenario. We will use the integration test DB.
	if testing.Short() {
		t.Skip("Skipping DB tests")
	}

	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil || db.Ping() != nil {
		t.Skip("DB not available")
	}
	defer db.Close()
	
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity, first_seen, last_seen, created_at, updated_at) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL', NOW(), NOW(), NOW(), NOW())`, incID, incID)

	// Recommendation with NULL targets
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, created_at, updated_at) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'PROPOSED', NOW(), NOW())`, recID, incID, recID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	mockCli := &docker.MockClient{ExpectedDigest: "D1", NetworkID: "net1"}
	executor := NewExecutor(db, mockCli)

	err = executor.Execute(ctx, execID, recID)
	if err == nil || !strings.Contains(err.Error(), "NULL fields detected") {
		t.Fatalf("Expected DENY for NULL fields, got: %v", err)
	}
}

func TestSecurity_ConcurrentExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping DB tests")
	}

	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil || db.Ping() != nil {
		t.Skip("DB not available")
	}
	defer db.Close()
	
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity, first_seen, last_seen, created_at, updated_at) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL', NOW(), NOW(), NOW(), NOW())`, incID, incID)

	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest, created_at, updated_at) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'PROPOSED', 'A1', 'C1', 'D1', NOW(), NOW())`, recID, incID, recID)

	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ('A1', 'C1', 'C1', 'D1', 'running')`)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	mockCli := &docker.MockClient{ExpectedDigest: "D1", NetworkID: "net1"}
	executor := NewExecutor(db, mockCli)

	var wg sync.WaitGroup
	errorsFound := make([]error, 2)

	// Simulate 2 workers receiving the same execution_id simultaneously
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errorsFound[idx] = executor.Execute(ctx, execID, recID)
		}(i)
	}
	wg.Wait()

	successCount := 0
	failCount := 0
	for _, e := range errorsFound {
		if e == nil {
			successCount++
		} else {
			failCount++
		}
	}

	if successCount != 1 {
		t.Errorf("Expected exactly 1 successful execution, got %d", successCount)
	}
	if failCount != 1 {
		t.Errorf("Expected exactly 1 failure due to lock/status change, got %d", failCount)
	}
}

func TestSecurity_RiskRevalidation(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping DB tests")
	}

	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil || db.Ping() != nil {
		t.Skip("DB not available")
	}
	defer db.Close()
	
	ctx := context.Background()

	incID := uuid.New().String()
	// Set Risk Level to LOW (Insufficient for mutation)
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity, first_seen, last_seen, created_at, updated_at) VALUES ($1, $2, 'OPEN', 'LOW', 1, 'CRITICAL', NOW(), NOW(), NOW(), NOW())`, incID, incID)

	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest, created_at, updated_at) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'PROPOSED', 'A1', 'C1', 'D1', NOW(), NOW())`, recID, incID, recID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	mockCli := &docker.MockClient{ExpectedDigest: "D1", NetworkID: "net1"}
	executor := NewExecutor(db, mockCli)

	err = executor.Execute(ctx, execID, recID)
	if err == nil || !strings.Contains(err.Error(), "risk level is insufficient") {
		t.Fatalf("Expected DENY due to low risk, got: %v", err)
	}
}
