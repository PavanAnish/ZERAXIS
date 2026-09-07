import re

with open("engines/executor/internal/engine/executor.go", "r") as f:
    content = f.read()

orig_tx2 = """
	_, updateErr := e.db.ExecContext(resCtx, `
		UPDATE execution_authorizations 
		SET status = $1, updated_at = NOW() 
		WHERE execution_id = $2`, finalExecStatus, execID)
	if updateErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write authorization status: "+updateErr.Error(), tAsset.String, tDigest.String)
	}

	// Insert execution_results with Phase 7.3 verification columns.
	// NULL verification_status and verified_at are used for FAILED mutations only.
	// EXECUTED rows from this code path always carry VERIFIED or FAILED verification_status.
	if vResult.status != "" {
		// Mutation succeeded — write dual-status row.
		var verifiedAt interface{}
		if vResult.status == "VERIFIED" {
			verifiedAt = time.Now()
		}
		_, insertErr := e.db.ExecContext(resCtx, `
			INSERT INTO execution_results (execution_id, recommendation_id, status, error_log, verification_status, verified_at)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			execID, recID, finalExecStatus, errMsg, vResult.status, verifiedAt)
		if insertErr != nil {
			e.emitAudit("EXECUTION_FAILED", "Failed to write execution result: "+insertErr.Error(), tAsset.String, tDigest.String)
		}
	} else {
		// Mutation failed — verification_status and verified_at remain NULL.
		_, insertErr := e.db.ExecContext(resCtx, `
			INSERT INTO execution_results (execution_id, recommendation_id, status, error_log, verification_status, verified_at)
			VALUES ($1, $2, $3, $4, NULL, NULL)`,
			execID, recID, finalExecStatus, errMsg)
		if insertErr != nil {
			e.emitAudit("EXECUTION_FAILED", "Failed to write execution result: "+insertErr.Error(), tAsset.String, tDigest.String)
		}
	}

	// Ledger entry for Tx2 completion
	transID2 := uuid.New().String()
	_, ledgerErr := e.db.ExecContext(resCtx, `
		INSERT INTO execution_state_transitions (transition_id, execution_id, from_status, to_status, actor_type, actor_id, timestamp, reason)
		VALUES ($1, $2, 'EXECUTING', $3, 'system', 'executor', NOW(), $4)
	`, transID2, execID, finalExecStatus, errMsg)
	if ledgerErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write ledger for completion: "+ledgerErr.Error(), tAsset.String, tDigest.String)
	}
"""

new_tx2 = """
	tx2, tx2Err := e.db.BeginTx(resCtx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if tx2Err != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to start Tx2: "+tx2Err.Error(), tAsset.String, tDigest.String)
		return mutationErr
	}
	defer tx2.Rollback()

	var currentAuthStatus string
	err = tx2.QueryRowContext(resCtx, `SELECT status FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&currentAuthStatus)
	if err != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to lock authorization for Tx2: "+err.Error(), tAsset.String, tDigest.String)
		return mutationErr
	}

	// Phase 7.7 lifecycle compatibility: Accept EXECUTING and ABANDONED.
	if currentAuthStatus != "EXECUTING" && currentAuthStatus != "ABANDONED" {
		e.emitAudit("EXECUTION_FAILED", "Tx2 unexpected status: "+currentAuthStatus, tAsset.String, tDigest.String)
		return mutationErr
	}

	_, updateErr := tx2.ExecContext(resCtx, `
		UPDATE execution_authorizations 
		SET status = $1, updated_at = NOW() 
		WHERE execution_id = $2`, finalExecStatus, execID)
	if updateErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write authorization status: "+updateErr.Error(), tAsset.String, tDigest.String)
	}

	if vResult.status != "" {
		var verifiedAt interface{}
		if vResult.status == "VERIFIED" {
			verifiedAt = time.Now()
		}
		_, insertErr := tx2.ExecContext(resCtx, `
			INSERT INTO execution_results (execution_id, recommendation_id, status, error_log, verification_status, verified_at)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			execID, recID, finalExecStatus, errMsg, vResult.status, verifiedAt)
		if insertErr != nil {
			e.emitAudit("EXECUTION_FAILED", "Failed to write execution result: "+insertErr.Error(), tAsset.String, tDigest.String)
		}
	} else {
		_, insertErr := tx2.ExecContext(resCtx, `
			INSERT INTO execution_results (execution_id, recommendation_id, status, error_log, verification_status, verified_at)
			VALUES ($1, $2, $3, $4, NULL, NULL)`,
			execID, recID, finalExecStatus, errMsg)
		if insertErr != nil {
			e.emitAudit("EXECUTION_FAILED", "Failed to write execution result: "+insertErr.Error(), tAsset.String, tDigest.String)
		}
	}

	transID2 := uuid.New().String()
	reason := errMsg
	if reason == "" {
		reason = "Execution completed"
		if currentAuthStatus == "ABANDONED" {
			reason = "Execution completed despite human abandonment"
		}
	} else if currentAuthStatus == "ABANDONED" {
		reason = "Execution failed after human abandonment: " + reason
	}
	
	_, ledgerErr := tx2.ExecContext(resCtx, `
		INSERT INTO execution_state_transitions (transition_id, execution_id, from_status, to_status, actor_type, actor_id, timestamp, reason)
		VALUES ($1, $2, $3, $4, 'system', 'executor', NOW(), $5)
	`, transID2, execID, currentAuthStatus, finalExecStatus, reason)
	if ledgerErr != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to write ledger for completion: "+ledgerErr.Error(), tAsset.String, tDigest.String)
	}

	if err := tx2.Commit(); err != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to commit Tx2: "+err.Error(), tAsset.String, tDigest.String)
	}
"""
content = content.replace(orig_tx2, new_tx2)

with open("engines/executor/internal/engine/executor.go", "w") as f:
    f.write(content)

