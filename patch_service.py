import re

with open("engines/correlation/pkg/approvals/service.go", "r") as f:
    content = f.read()

new_method = """
// ResolveInvestigation handles human resolution of MANUAL_INVESTIGATION_REQUIRED quarantines.
func (s *Service) ResolveInvestigation(ctx context.Context, recommendationID, operatorID, outcome, reason string) error {
	if strings.TrimSpace(operatorID) == "" {
		return errors.New("operator identity is required")
	}
	if outcome != "OUTCOME_MANUALLY_REMEDIATED" && outcome != "OUTCOME_SAFE_TO_RETRY" {
		return errors.New("invalid outcome")
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// 1. SELECT FOR UPDATE
	var currentStatus, incID, action, priority, rReason, modelVersion string
	var evidence []byte
	var tAsset, tContainer, tDigest sql.NullString

	err = tx.QueryRowContext(ctx, `
		SELECT status, incident_id, action, priority, reason, evidence, model_version, target_asset_id, target_container_id, target_image_digest
		FROM incident_recommendations
		WHERE recommendation_id = $1 FOR UPDATE
	`, recommendationID).Scan(&currentStatus, &incID, &action, &priority, &rReason, &evidence, &modelVersion, &tAsset, &tContainer, &tDigest)
	
	if err != nil {
		return errors.New("recommendation not found")
	}

	// 2. Verify state
	if currentStatus != "MANUAL_INVESTIGATION_REQUIRED" {
		return fmt.Errorf("only MANUAL_INVESTIGATION_REQUIRED can be resolved, current status: %s", currentStatus)
	}

	// Lock the incident as well if remediating
	if outcome == "OUTCOME_MANUALLY_REMEDIATED" {
		var incStatus string
		tx.QueryRowContext(ctx, `SELECT status FROM incidents WHERE incident_id = $1 FOR UPDATE`, incID).Scan(&incStatus)
	}

	// 3/4. Insert human attestation (copy authoritative target identity)
	attestID := uuid.New().String()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO human_remediation_attestations (attestation_id, recommendation_id, incident_id, operator_id, outcome, reason, target_asset_id, target_container_id, target_image_digest)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, attestID, recommendationID, incID, operatorID, outcome, reason, tAsset, tContainer, tDigest)
	if err != nil {
		return fmt.Errorf("insert attestation: %w", err)
	}

	var newRecID string
	if outcome == "OUTCOME_MANUALLY_REMEDIATED" {
		// Transition to MANUALLY_REMEDIATED
		_, err = tx.ExecContext(ctx, `UPDATE incident_recommendations SET status = 'MANUALLY_REMEDIATED', updated_at = NOW() WHERE recommendation_id = $1`, recommendationID)
		if err != nil {
			return err
		}
		
		// Update incident to RESOLVED
		_, err = tx.ExecContext(ctx, `UPDATE incidents SET status = 'RESOLVED', resolved_at = NOW(), updated_at = NOW() WHERE incident_id = $1`, incID)
		if err != nil {
			return err
		}
	} else if outcome == "OUTCOME_SAFE_TO_RETRY" {
		// Transition to SUPERSEDED
		_, err = tx.ExecContext(ctx, `UPDATE incident_recommendations SET status = 'SUPERSEDED', updated_at = NOW() WHERE recommendation_id = $1`, recommendationID)
		if err != nil {
			return err
		}
		
		// Create new fresh PROPOSED recommendation
		newRecID = uuid.New().String()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, priority, reason, evidence, model_version, target_asset_id, target_container_id, target_image_digest)
			VALUES ($1, $2, $3, $4, 'PROPOSED', $5, $6, $7, $8, $9, $10, $11)
		`, newRecID, incID, uuid.New().String(), action, priority, rReason, evidence, modelVersion, tAsset, tContainer, tDigest)
		if err != nil {
			return fmt.Errorf("insert new recommendation: %w", err)
		}
	}

	// Ledger entry for the human action
	// Note: We use the old execution_id from execution_authorizations if it exists, to append to the ledger.
	var execID string
	tx.QueryRowContext(ctx, `SELECT execution_id FROM execution_authorizations WHERE recommendation_id = $1`, recommendationID).Scan(&execID)
	
	if execID != "" {
		toStatus := "MANUALLY_REMEDIATED"
		if outcome == "OUTCOME_SAFE_TO_RETRY" {
			toStatus = "SUPERSEDED"
		}
		transID := uuid.New().String()
		tx.ExecContext(ctx, `
			INSERT INTO execution_state_transitions (transition_id, execution_id, from_status, to_status, actor_type, actor_id, timestamp, reason)
			VALUES ($1, $2, 'MANUAL_INVESTIGATION_REQUIRED', $3, 'human', $4, NOW(), $5)
		`, transID, execID, toStatus, operatorID, outcome+": "+reason)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	// 8. Publish NATS Event
	if outcome == "OUTCOME_MANUALLY_REMEDIATED" {
		evt := pkgevents.NewEvent(pkgevents.EventTypeIncidentResolved, pkgevents.SourceCorrelation, time.Now().UTC())
		evt.Subject = "zeraxis.events.correlation.incident.resolved"
		if tAsset.Valid { evt.AssetID = tAsset.String }
		if tDigest.Valid { evt.ImageDigest = tDigest.String }
		
		meta := map[string]interface{}{
			"incident_id": incID,
			"recommendation_id": recommendationID,
			"resolution_type": "HUMAN_ATTESTATION",
			"operator_id": operatorID,
			"reason": reason,
		}
		b, _ := json.Marshal(meta)
		evt.Metadata = b
		s.publisher.Publish(ctx, evt)
	} else if outcome == "OUTCOME_SAFE_TO_RETRY" {
		evt := pkgevents.NewEvent(pkgevents.EventTypeRecommendationCreated, pkgevents.SourceCorrelation, time.Now().UTC())
		evt.Subject = "zeraxis.events.correlation.recommendation.created"
		if tAsset.Valid { evt.AssetID = tAsset.String }
		if tDigest.Valid { evt.ImageDigest = tDigest.String }
		
		meta := map[string]interface{}{
			"incident_id": incID,
			"recommendation_id": newRecID,
			"superseded_recommendation_id": recommendationID,
			"operator_id": operatorID,
		}
		b, _ := json.Marshal(meta)
		evt.Metadata = b
		s.publisher.Publish(ctx, evt)
	}

	return nil
}
"""

content += new_method

with open("engines/correlation/pkg/approvals/service.go", "w") as f:
    f.write(content)
