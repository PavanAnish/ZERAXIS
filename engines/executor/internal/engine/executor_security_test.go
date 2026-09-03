package engine

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"sync"
	"github.com/google/uuid"
	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
	_ "github.com/lib/pq"
)

func setupDB(t *testing.T) *sql.DB {
	if testing.Short() {
		t.Skip("Skipping DB tests")
	}
	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil || db.Ping() != nil {
		t.Skip("DB not available")
	}
	return db
}

func TestSecurity_NullTargets(t *testing.T) {
	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL')`, incID, incID)
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED')`, recID, incID, recID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	mockCli := &docker.MockClient{ExpectedDigest: "D1", NetworkID: "net1"}
	executor := NewExecutor(db, mockCli, nil)
	err := executor.Execute(ctx, execID)
	if err == nil || !strings.Contains(err.Error(), "NULL fields detected") {
		t.Fatalf("Expected DENY for NULL fields, got: %v", err)
	}
}

func TestSecurity_ConcurrentExecution(t *testing.T) {
	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL')`, incID, incID)
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', 'A1', 'C1', 'D1')`, recID, incID, recID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ('A1', 'C1', 'C1', 'D1', 'running')`)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	mockCli := &docker.MockClient{ExpectedDigest: "D1", NetworkID: "net1"}
	executor := NewExecutor(db, mockCli, nil)

	var wg sync.WaitGroup
	errorsFound := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errorsFound[idx] = executor.Execute(ctx, execID)
		}(i)
	}
	wg.Wait()

	successCount, failCount := 0, 0
	for _, e := range errorsFound {
		if e == nil { successCount++ } else { failCount++ }
	}
	if successCount != 1 { t.Errorf("Expected exactly 1 successful execution, got %d", successCount) }
	if failCount != 1 { t.Errorf("Expected exactly 1 failure due to lock, got %d", failCount) }
}

func TestSecurity_RiskRevalidation(t *testing.T) {
	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'LOW', 1, 'CRITICAL')`, incID, incID)
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', 'A1', 'C1', 'D1')`, recID, incID, recID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	executor := NewExecutor(db, &docker.MockClient{ExpectedDigest: "D1", NetworkID: "net1"}, nil)
	err := executor.Execute(ctx, execID)
	if err == nil || !strings.Contains(err.Error(), "risk level is insufficient") {
		t.Fatalf("Expected DENY due to low risk, got: %v", err)
	}
}

func TestSecurity_InvalidQuarantineNetwork(t *testing.T) {
	os.Setenv("AUTHORIZED_QUARANTINE_NETWORK", "protected-vlan")
	defer os.Unsetenv("AUTHORIZED_QUARANTINE_NETWORK")

	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL')`, incID, incID)
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'QUARANTINE_ASSET', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', 'A2', 'C2', 'D2')`, recID, incID, recID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ('A2', 'C2', 'C2', 'D2', 'running')`)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	// Mock returning a different network than what's authorized
	executor := NewExecutor(db, &docker.MockClient{ExpectedDigest: "D2", NetworkID: "unauthorized-net"}, nil)
	err := executor.Execute(ctx, execID)
	if err == nil || !strings.Contains(err.Error(), "not attached to authorized quarantine network") {
		t.Fatalf("Expected DENY due to wrong network, got: %v", err)
	}
}

func TestSecurity_ExpiredApproval(t *testing.T) {
	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL')`, incID, incID)
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', 'A3', 'C3', 'D3')`, recID, incID, recID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ('A3', 'C3', 'C3', 'D3', 'running')`)

	execID := uuid.New().String()
	// Set approved_at to 2 hours ago
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status, approved_at) VALUES ($1, $2, 'user-1', 'APPROVED', NOW() - INTERVAL '2 hours')`, execID, recID)

	executor := NewExecutor(db, &docker.MockClient{ExpectedDigest: "D3", NetworkID: "net1"}, nil)
	err := executor.Execute(ctx, execID)
	if err == nil || !strings.Contains(err.Error(), "approval expired") {
		t.Fatalf("Expected DENY due to expired approval, got: %v", err)
	}
}
