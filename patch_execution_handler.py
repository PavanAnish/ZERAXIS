import re

with open("engines/correlation/internal/correlator/execution_handler.go", "r") as f:
    content = f.read()

# Find the max depth check and insert our check before it
insert_point = content.find("// Enforce max depth = 1")
new_check = """
	// Phase 7.7: If the original recommendation is quarantined for manual investigation (because of abandonment),
	// DO NOT generate an autonomous recovery recommendation.
	if execRec.RecommendationStatus == "MANUAL_INVESTIGATION_REQUIRED" {
		slog.Warn("HandleExecutionAudit: aborting recovery, parent recommendation is quarantined (MANUAL_INVESTIGATION_REQUIRED)", "execution_id", execID)
		return
	}

"""
content = content[:insert_point] + new_check + content[insert_point:]

with open("engines/correlation/internal/correlator/execution_handler.go", "w") as f:
    f.write(content)

