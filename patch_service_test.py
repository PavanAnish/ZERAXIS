import re

with open("engines/correlation/pkg/approvals/service_test.go", "r") as f:
    content = f.read()

old_migrations = """	migrations := []string{
		"../../migrations/001_incidents.sql",
		"../../migrations/002_incident_findings.sql",
		"../../migrations/003_recommendations.sql",
		"../../migrations/004_recommendation_targets.sql",
		"../../migrations/005_execution_authorizations.sql",
		"../../migrations/006_execution_results.sql",
		"../../migrations/007_recommendation_status_update.sql",
		"../../migrations/010_execution_audit_ledger.sql",
		"../../migrations/011_recommendation_executed_status.sql",
		"../../migrations/012_recommendation_investigation_status.sql",
	}"""

new_migrations = """	migrations := []string{
		"../../migrations/001_incidents.sql",
		"../../migrations/002_risk_model.sql",
		"../../migrations/003_recommendations.sql",
		"../../migrations/004_recommendation_targets.sql",
		"../../migrations/005_execution_authorizations.sql",
		"../../migrations/006_execution_results.sql",
		"../../migrations/007_recommendation_status_update.sql",
		"../../migrations/008_execution_verification.sql",
		"../../migrations/009_recovery_lineage.sql",
		"../../migrations/010_execution_audit_ledger.sql",
		"../../migrations/011_recommendation_executed_status.sql",
		"../../migrations/012_recommendation_investigation_status.sql",
		"../../migrations/013_human_attestations.sql",
	}"""

content = content.replace(old_migrations, new_migrations)

with open("engines/correlation/pkg/approvals/service_test.go", "w") as f:
    f.write(content)
