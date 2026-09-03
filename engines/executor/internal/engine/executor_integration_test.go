package engine

import (
	"context"
	"database/sql"
	"testing"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/google/uuid"

	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
	_ "github.com/lib/pq"
)

// This test requires a running PostgreSQL database (from docker-compose)
// and a running Docker daemon (socket).
func TestIntegration_DockerExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping DB and Docker integration tests in short mode")
	}

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skipf("Docker not available: %v", err)
	}

	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil {
		t.Skipf("DB not available: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Skipf("DB not reachable: %v", err)
	}

	ctx := context.Background()

	// 1. Setup disposable container
	netResp, err := cli.NetworkCreate(ctx, "zeraxis-test-net", types.NetworkCreate{})
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}
	defer cli.NetworkRemove(ctx, netResp.ID)

	contResp, err := cli.ContainerCreate(ctx, &container.Config{
		Image: "alpine:latest",
		Cmd:   []string{"sleep", "300"},
	}, &container.HostConfig{}, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			"zeraxis-test-net": {NetworkID: netResp.ID},
		},
	}, nil, "zeraxis-test-target")
	if err != nil {
		// Try to pull alpine if missing
		t.Fatalf("Failed to create container (alpine image might be missing): %v", err)
	}
	defer cli.ContainerRemove(ctx, contResp.ID, types.ContainerRemoveOptions{Force: true})

	if err := cli.ContainerStart(ctx, contResp.ID, types.ContainerStartOptions{}); err != nil {
		t.Fatalf("Failed to start container: %v", err)
	}

	inspect, err := cli.ContainerInspect(ctx, contResp.ID)
	if err != nil {
		t.Fatalf("Failed to inspect container: %v", err)
	}
	imageDigest := inspect.Image

	// 2. Setup Database State (Mocks Phase 1-6 + Approval)
	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity, first_seen, last_seen, created_at, updated_at) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL', NOW(), NOW(), NOW(), NOW())`, incID, incID)

	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest, created_at, updated_at) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'PROPOSED', 'A-TEST', $4, $5, NOW(), NOW())`, recID, incID, recID, contResp.ID, imageDigest)

	// Inject Discovery identity mapping
	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, asset_type, name, container_id, image, status) VALUES ('A-TEST', 'container', 'zeraxis-test-target', $1, 'alpine:latest', 'running')`, contResp.ID)

	execID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'user-1', 'APPROVED')`, execID, recID)

	// 3. Execute
	dockerWrapper, _ := docker.NewRealClient()
	executor := NewExecutor(db, dockerWrapper)

	err = executor.Execute(ctx, execID, recID)
	if err != nil {
		t.Fatalf("Execution failed: %v", err)
	}

	// 4. Verify Docker State
	postInspect, err := cli.ContainerInspect(ctx, contResp.ID)
	if err != nil {
		t.Fatalf("Failed to inspect after stop: %v", err)
	}
	if postInspect.State.Running {
		t.Fatalf("Container should be stopped, but is still running")
	}

	// 5. Verify DB State
	var finalStatus string
	_ = db.QueryRow(`SELECT status FROM execution_results WHERE execution_id = $1`, execID).Scan(&finalStatus)
	if finalStatus != "EXECUTED" {
		t.Fatalf("Expected EXECUTED status, got %s", finalStatus)
	}
}
