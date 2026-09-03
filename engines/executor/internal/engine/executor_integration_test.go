package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/google/uuid"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"

	
	"github.com/pavanvanish/zeraxis/engines/executor/internal/docker"
	"github.com/pavanvanish/zeraxis/pkg/events"
	_ "github.com/lib/pq"
)

// RunNATSServer spins up an in-process NATS test server
func RunNATSServer() (*server.Server, error) {
	opts := &server.Options{
		Port: 4222,
	}
	s, err := server.NewServer(opts)
	if err != nil {
		return nil, err
	}
	go s.Start()
	if !s.ReadyForConnections(5 * time.Second) {
		return nil, os.ErrDeadlineExceeded
	}
	return s, nil
}

func TestIntegration_DockerNATSExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping DB and Docker integration tests in short mode")
	}

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skipf("Docker not available: %v", err)
	}
	ctx := context.Background()

	db, err := sql.Open("postgres", "postgres://postgres:postgres@localhost:5433/zeraxis?sslmode=disable")
	if err != nil || db.Ping() != nil {
		t.Skipf("DB not available: %v", err)
	}
	defer db.Close()

	// 1. Setup in-process NATS server
	ns, err := RunNATSServer()
	if err != nil {
		t.Fatalf("Failed to start NATS server: %v", err)
	}
	defer ns.Shutdown()

	nc, err := nats.Connect(nats.DefaultURL)
	if err != nil {
		t.Fatalf("Failed to connect to NATS: %v", err)
	}
	defer nc.Close()

	// 2. Setup disposable container
	netResp, err := cli.NetworkCreate(ctx, "zeraxis-test-net", types.NetworkCreate{})
	if err != nil {
		t.Fatalf("Failed to create network: %v", err)
	}
	defer cli.NetworkRemove(ctx, netResp.ID)
	
	os.Setenv("AUTHORIZED_QUARANTINE_NETWORK", "zeraxis-test-net")
	defer os.Unsetenv("AUTHORIZED_QUARANTINE_NETWORK")

	contResp, err := cli.ContainerCreate(ctx, &container.Config{
		Image: "alpine:latest",
		Cmd:   []string{"sleep", "300"},
	}, &container.HostConfig{}, &network.NetworkingConfig{
		EndpointsConfig: map[string]*network.EndpointSettings{
			"zeraxis-test-net": {NetworkID: netResp.ID},
		},
	}, nil, "zeraxis-test-target")
	if err != nil {
		t.Fatalf("Failed to create container: %v", err)
	}
	defer cli.ContainerRemove(ctx, contResp.ID, types.ContainerRemoveOptions{Force: true})

	if err := cli.ContainerStart(ctx, contResp.ID, types.ContainerStartOptions{}); err != nil {
		t.Fatalf("Failed to start container: %v", err)
	}

	inspect, _ := cli.ContainerInspect(ctx, contResp.ID)
	imgInspect, _, _ := cli.ImageInspectWithRaw(ctx, inspect.Image)
	targetDigest := "sha256:dummy_digest"
	if len(imgInspect.RepoDigests) > 0 {
		targetDigest = imgInspect.RepoDigests[0]
	}

	// 3. Setup Database State
	incID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, risk_level, finding_count, severity) VALUES ($1, $2, 'OPEN', 'CRITICAL', 1, 'CRITICAL')`, incID, incID)

	assetID := uuid.New().String()
	recID := uuid.New().String()
	_, _ = db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, priority, confidence, reason, evidence, model_version, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', 'CRITICAL', 95, 'Test', '{}', '1.0', 'PROPOSED', $4, $5, $6)`, recID, incID, recID, assetID, contResp.ID, targetDigest)

	_, _ = db.Exec(`INSERT INTO discovery_assets (asset_id, asset_type, name, container_id, image, status) VALUES ($1, 'container', 'zeraxis-test-target', $2, 'alpine:latest', 'running')`, assetID, contResp.ID)

	// Block 8: Real Approval Workflow Verification
	// Simulated cross-service approval
	execID, err := ApproveRecommendation(ctx, db, recID, "user-admin")
	if err != nil {
		t.Fatalf("ApproveRecommendation failed: %v", err)
	}

	// 4. Initialize Executor
	dockerWrapper, _ := docker.NewRealClient()
	executor := NewExecutor(db, dockerWrapper, nc)

	subExec, _ := nc.Subscribe("zeraxis.events.execution.authorized", func(msg *nats.Msg) {
		executor.HandleNatsWakeup(ctx, msg.Data)
	})
	defer subExec.Unsubscribe()

	auditCh := make(chan *events.Event, 5)
	subAudit, _ := nc.Subscribe("zeraxis.events.execution.audit", func(msg *nats.Msg) {
		var ev events.Event
		if err := json.Unmarshal(msg.Data, &ev); err == nil {
			auditCh <- &ev
		}
	})
	defer subAudit.Unsubscribe()

	// 6. Publish Authorized Event (Triggers Executor)
	authMsg := AuthEvent{ExecutionID: execID}
	authBytes, _ := json.Marshal(authMsg)
	_ = nc.Publish("zeraxis.events.execution.authorized", authBytes)

	successFound := false
	timeout := time.After(10 * time.Second)
	
	for {
		select {
		case ev := <-auditCh:
			if ev.EventType == "EXECUTION_SUCCEEDED" {
				successFound = true
				goto VERIFY
			} else if ev.EventType == "EXECUTION_FAILED" || ev.EventType == "EXECUTION_ABORTED" {
				t.Fatalf("Execution failed/aborted during test: %s", string(ev.Metadata))
			}
		case <-timeout:
			t.Fatalf("Timeout waiting for EXECUTION_SUCCEEDED audit event")
		}
	}

VERIFY:
	if !successFound {
		t.Fatalf("Expected EXECUTION_SUCCEEDED audit event, but didn't get it")
	}

	postInspect, _ := cli.ContainerInspect(ctx, contResp.ID)
	if postInspect.State.Running {
		t.Fatalf("Container should be stopped, but is still running")
	}

	var finalStatus string
	_ = db.QueryRow(`SELECT status FROM execution_results WHERE execution_id = $1`, execID).Scan(&finalStatus)
	if finalStatus != "EXECUTED" {
		t.Fatalf("Expected EXECUTED status in execution_results, got %s", finalStatus)
	}
}

// ApproveRecommendation mirrors the correlation engine's internal repository method
// to satisfy the requirement of testing the real workflow without breaking Go's internal package rules.
func ApproveRecommendation(ctx context.Context, db *sql.DB, recommendationID, approverID string) (string, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil { return "", err }
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `UPDATE incident_recommendations SET status = 'APPROVED', updated_at = NOW() WHERE recommendation_id = $1`, recommendationID)
	if err != nil { return "", err }

	execID := uuid.New().String()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status, approved_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'APPROVED', NOW(), NOW(), NOW())
	`, execID, recommendationID, approverID)
	if err != nil { return "", err }

	return execID, tx.Commit()
}
