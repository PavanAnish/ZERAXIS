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

	mockCli := docker.NewMockClient("D1", "net1")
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
	
	assetID := uuid.New().String()
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', $4, 'C1', 'D1')`, recID, incID, recID, assetID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ($1, 'C1', 'C1', 'D1', 'running')`, assetID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	mockCli := docker.NewMockClient("D1", "net1")
	executor := NewExecutor(db, mockCli, nil)

	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = executor.Execute(ctx, execID)
		}()
	}
	wg.Wait()

	if count := mockCli.GetStopCount("C1"); count != 1 {
		t.Errorf("Expected exactly 1 Docker mutation, got %d", count)
	}
}

func TestSecurity_RiskRevalidation(t *testing.T) {
	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'LOW', 1, 'CRITICAL')`, incID, incID)
	
	assetID := uuid.New().String()
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', $4, 'C1', 'D1')`, recID, incID, recID, assetID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	executor := NewExecutor(db, docker.NewMockClient("D1", "net1"), nil)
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
	
	assetID := uuid.New().String()
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'QUARANTINE_ASSET', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', $4, 'C2', 'D2')`, recID, incID, recID, assetID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ($1, 'C2', 'C2', 'D2', 'running')`, assetID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	// Mock returning a different network than what's authorized
	executor := NewExecutor(db, docker.NewMockClient("D2", "unauthorized-net"), nil)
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
	
	assetID := uuid.New().String()
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', $4, 'C3', 'D3')`, recID, incID, recID, assetID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ($1, 'C3', 'C3', 'D3', 'running')`, assetID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status, approved_at) VALUES ($1, $2, 'user-1', 'APPROVED', NOW() - INTERVAL '2 hours')`, execID, recID)

	executor := NewExecutor(db, docker.NewMockClient("D3", "net1"), nil)
	err := executor.Execute(ctx, execID)
	if err == nil || !strings.Contains(err.Error(), "approval expired") {
		t.Fatalf("Expected DENY due to expired approval, got: %v", err)
	}
}

func TestSecurity_OciDigestMismatch(t *testing.T) {
	db := setupDB(t)
	defer db.Close()
	ctx := context.Background()

	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL')`, incID, incID)
	
	assetID := uuid.New().String()
	recID := uuid.New().String()
	// Target requires digest D_REGISTRY
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'APPROVED', $4, 'C4', 'D_REGISTRY')`, recID, incID, recID, assetID)
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, name, container_id, image, status) VALUES ($1, 'C4', 'C4', 'D_REGISTRY', 'running')`, assetID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	// Mock Docker returns a DIFFERENT digest (or the internal image id)
	mockCli := docker.NewMockClient("D_OTHER", "net1")
	executor := NewExecutor(db, mockCli, nil)
	err := executor.Execute(ctx, execID)
	if err == nil || !strings.Contains(err.Error(), "image digest mismatch") {
		t.Fatalf("Expected DENY due to OCI digest mismatch, got: %v", err)
	}
}
