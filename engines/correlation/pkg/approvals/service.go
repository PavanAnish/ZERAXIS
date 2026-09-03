package approvals

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
)

// ErrDispatchFailed is returned when the DB approval committed but NATS dispatch failed.
// The executionID is still valid and the authorization row exists.
var ErrDispatchFailed = errors.New("authorization committed but NATS dispatch failed")

// ErrDispatchUnavailable is returned when nc == nil, meaning no transport is configured.
var ErrDispatchUnavailable = errors.New("authorization committed but NATS transport unavailable")

type Service struct {
	db *sql.DB
	nc *nats.Conn
}

func NewService(db *sql.DB, nc *nats.Conn) *Service {
	return &Service{db: db, nc: nc}
}

// ApproveAndPublish executes the PROPOSED → APPROVED state transition and dispatches the
// authorization event to NATS.
//
// IMPORTANT — Dual-Write Semantics:
//
//	The database commit (recommendation APPROVED + execution_authorizations row) is performed
//	first and is INDEPENDENT of the NATS publish. Core NATS provides no transactional guarantee.
//	A crash or publish failure after DB commit leaves an APPROVED authorization row with no
//	dispatched transport signal. The caller must distinguish these outcomes:
//
//	  execID, nil              — committed AND dispatched
//	  execID, ErrDispatchFailed   — committed, NATS publish failed
//	  execID, ErrDispatchUnavailable — committed, no NATS transport configured
//	  "",    err              — failed before commit (DB error)
//
// No JetStream or Outbox pattern is introduced. Delivery is NOT guaranteed or exactly-once.
func (s *Service) ApproveAndPublish(ctx context.Context, recommendationID, approverID string) (string, error) {
	// FIX 4: Validate approver identity before any state change.
	if strings.TrimSpace(approverID) == "" {
		return "", errors.New("approver identity is required and must not be empty")
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return "", fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Enforce Phase 7.1 state machine: only PROPOSED may transition to APPROVED.
	var currentStatus string
	err = tx.QueryRowContext(ctx,
		`SELECT status FROM incident_recommendations WHERE recommendation_id = $1 FOR UPDATE`,
		recommendationID).Scan(&currentStatus)
	if err != nil {
		return "", errors.New("recommendation not found")
	}
	if currentStatus != "PROPOSED" {
		return "", fmt.Errorf("only PROPOSED recommendations can be approved, current status: %s", currentStatus)
	}

	if _, err = tx.ExecContext(ctx,
		`UPDATE incident_recommendations SET status = 'APPROVED', updated_at = NOW() WHERE recommendation_id = $1`,
		recommendationID); err != nil {
		return "", fmt.Errorf("update recommendation: %w", err)
	}

	execID := uuid.New().String()
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO execution_authorizations
		  (execution_id, recommendation_id, approver_id, status, approved_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'APPROVED', NOW(), NOW(), NOW())
	`, execID, recommendationID, approverID); err != nil {
		return "", fmt.Errorf("insert execution_authorization: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit: %w", err)
	}

	// DB committed. Now publish to NATS. This is non-atomic with the DB commit.
	// FIX 3: return execID AND a clear dispatch error — caller can distinguish outcomes.
	if s.nc == nil {
		log.Printf("WARNING: NATS transport unavailable for execution_id=%s; authorization committed but not dispatched", execID)
		return execID, ErrDispatchUnavailable
	}

	payload, _ := json.Marshal(map[string]string{"execution_id": execID})
	if pubErr := s.nc.Publish("zeraxis.events.execution.authorized", payload); pubErr != nil {
		log.Printf("CRITICAL: NATS publish failed for execution_id=%s; authorization committed in DB but transport dispatch failed: %v", execID, pubErr)
		return execID, fmt.Errorf("%w: %v", ErrDispatchFailed, pubErr)
	}

	return execID, nil
}
