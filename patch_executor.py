import re

with open("engines/executor/internal/engine/executor.go", "r") as f:
    content = f.read()

# 1. Fix Quarantine
old_verify = """	case "QUARANTINE_ASSET":
		// QUARANTINE_ASSET verification is not in scope for Phase 7.3.
		// We yield VERIFIED conservatively; a future phase can extend this.
	}

	return verificationResult{status: "VERIFIED"}
}"""

new_verify = """	case "QUARANTINE_ASSET":
		// Phase 7.8 Technical Debt Fix: perform actual read-only network-state verification
		inspect, err := e.docker.InspectContainer(ctx, targetContainerID)
		if err != nil {
			return verificationResult{
				status: "FAILED",
				reason: fmt.Sprintf("container inspect failed: %v", err),
			}
		}
		if len(inspect.NetworkIDs) > 0 {
			return verificationResult{
				status: "FAILED",
				reason: "container is still connected to one or more networks",
			}
		}
	}

	return verificationResult{status: "VERIFIED"}
}"""
content = content.replace(old_verify, new_verify)

# 2. Fix syntax error (just rename the second declaration block)
old_tx2 = """	var currentAuthStatus string
	err = tx2.QueryRowContext(resCtx, `SELECT status FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&currentAuthStatus)
	if err != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to lock authorization for Tx2: "+err.Error(), tAsset.String, tDigest.String)
		return mutationErr
	}

	// Phase 7.7 lifecycle compatibility: Accept EXECUTING and ABANDONED.
	if currentAuthStatus != "EXECUTING" && currentAuthStatus != "ABANDONED" {
		e.emitAudit("EXECUTION_FAILED", "Tx2 unexpected status: "+currentAuthStatus, tAsset.String, tDigest.String)
		return mutationErr
	}"""

new_tx2 = """	var authStatusTx2 string
	err = tx2.QueryRowContext(resCtx, `SELECT status FROM execution_authorizations WHERE execution_id = $1 FOR UPDATE`, execID).Scan(&authStatusTx2)
	if err != nil {
		e.emitAudit("EXECUTION_FAILED", "Failed to lock authorization for Tx2: "+err.Error(), tAsset.String, tDigest.String)
		return mutationErr
	}

	// Phase 7.7 lifecycle compatibility: Accept EXECUTING and ABANDONED.
	if authStatusTx2 != "EXECUTING" && authStatusTx2 != "ABANDONED" {
		e.emitAudit("EXECUTION_FAILED", "Tx2 unexpected status: "+authStatusTx2, tAsset.String, tDigest.String)
		return mutationErr
	}"""
content = content.replace(old_tx2, new_tx2)

# Fix the reason logic string concatenations
content = content.replace("currentAuthStatus == \"ABANDONED\"", "authStatusTx2 == \"ABANDONED\"")
content = content.replace("currentAuthStatus, finalExecStatus", "authStatusTx2, finalExecStatus")

with open("engines/executor/internal/engine/executor.go", "w") as f:
    f.write(content)
