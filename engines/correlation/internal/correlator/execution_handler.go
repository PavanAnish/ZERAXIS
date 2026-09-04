package correlator

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/pavanvanish/zeraxis/engines/correlation/internal/models"
	"github.com/pavanvanish/zeraxis/engines/correlation/internal/recommender"
	pkgevents "github.com/pavanvanish/zeraxis/pkg/events"
)

// HandleExecutionAudit processes execution/verification events to potentially generate recovery recommendations.
func (c *Correlator) HandleExecutionAudit(ctx context.Context, data []byte) {
	var ev pkgevents.Event
	if err := json.Unmarshal(data, &ev); err != nil {
		slog.Error("HandleExecutionAudit: decode error", "error", err)
		return
	}

	// We only care about failure events
	if ev.EventType != "EXECUTION_FAILED" && ev.EventType != "EXECUTION_VERIFICATION_FAILED" {
		return
	}

	var meta map[string]interface{}
	if len(ev.Metadata) > 0 {
		_ = json.Unmarshal(ev.Metadata, &meta)
	}

	execID, ok := meta["execution_id"].(string)
	if !ok || execID == "" {
		slog.Error("HandleExecutionAudit: missing execution_id in metadata", "eventID", ev.EventID)
		return
	}

	slog.Info("HandleExecutionAudit: evaluating failed execution", "execution_id", execID, "event_type", ev.EventType)

	// Fetch authoritative state from DB
	execRec, err := c.repo.GetExecutionRecord(ctx, execID)
	if err != nil {
		slog.Error("HandleExecutionAudit: failed to fetch authoritative execution record", "error", err)
		return
	}

	// Incident status check is also performed in recommender, but we double-check here just in case.
	inc := &models.Incident{
		IncidentID: execRec.IncidentID,
		Status:     models.IncidentStatus(execRec.IncidentStatus),
	}

	// Construct evidence wrapper
	evidence := recommender.FailedExecutionEvidence{
		ExecutionID:       execRec.ExecutionID,
		IncidentID:        execRec.IncidentID,
		TargetAssetID:     execRec.TargetAssetID,
		TargetContainerID: execRec.TargetContainerID,
		TargetImageDigest: execRec.TargetImageDigest,
		ErrorLog:          execRec.ErrorLog, // For EXECUTION_FAILED
	}

	// Enforce max depth = 1: if the failed execution was spawned by a recovery rec, abort.
	if execRec.RecoveryForExecutionID != nil {
		slog.Warn("HandleExecutionAudit: aborting recovery, max depth reached (parent was already a recovery attempt)", "execution_id", execID)
		return
	}

	rec := recommender.GenerateRecoveryRecommendation(inc, evidence)
	if rec == nil {
		slog.Info("HandleExecutionAudit: no recovery generated (likely NO_RECOVERY mapped or incident closed)")
		return
	}

	fp := recommender.ComputeRecoveryFingerprint(execID, rec.Action)
	inserted, err := c.repo.InsertRecoveryRecommendation(ctx, rec, fp)
	if err != nil {
		slog.Error("HandleExecutionAudit: database error inserting recovery recommendation", "error", err)
		return
	}

	if !inserted {
		slog.Info("HandleExecutionAudit: duplicate recovery ignored (ON CONFLICT DO NOTHING)", "fingerprint", fp)
		return
	}

	slog.Info("HandleExecutionAudit: recovery recommendation successfully created", "recommendation_id", rec.RecommendationID)

	// Emit Phase 4 Event
	outEvent := pkgevents.NewEvent(
		"RECOVERY_RECOMMENDATION_CREATED",
		"correlation-engine",
		time.Now().UTC(),
	)
	outEvent.Metadata = json.RawMessage(fmt.Sprintf(`{"recommendation_id":"%s", "incident_id":"%s", "recovery_for_execution_id":"%s"}`, rec.RecommendationID, rec.IncidentID, execID))
	outEvent.Subject = "zeraxis.events.correlation.recovery"
	
	if err := c.publisher.Publish(ctx, outEvent); err != nil {
		slog.Error("HandleExecutionAudit: failed to emit RECOVERY_RECOMMENDATION_CREATED", "error", err)
		// Do not roll back DB. Persistence is authoritative.
	}
}
