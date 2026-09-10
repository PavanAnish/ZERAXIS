import re

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

old_lineage = """func setupLineage(t *testing.T, db *sql.DB, status string) (incID, recID, execID string) {
	incID = uuid.New().String()
	recID = uuid.New().String()
	execID = uuid.New().String()
	
	db.Exec("INSERT INTO incidents (incident_id, fingerprint, status) VALUES ($1, $2, 'OPEN')", incID, uuid.New().String())
	db.Exec("INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status) VALUES ($1, $2, $3, 'STOP_CONTAINER', $4)", recID, incID, uuid.New().String(), status)
	db.Exec("INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'human-1', 'ABANDONED')", execID, recID)
	return
}"""

new_lineage = """func setupLineage(t *testing.T, db *sql.DB, status string) (incID, recID, execID string) {
	incID = uuid.New().String()
	recID = uuid.New().String()
	execID = uuid.New().String()
	
	_, err := db.Exec("INSERT INTO incidents (incident_id, fingerprint, status) VALUES ($1, $2, 'OPEN')", incID, uuid.New().String())
	if err != nil { t.Fatalf("failed to insert incident: %v", err) }
	_, err = db.Exec("INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, 'STOP_CONTAINER', $4, 'asset-1', 'container-1', 'digest-1')", recID, incID, uuid.New().String(), status)
	if err != nil { t.Fatalf("failed to insert recommendation: %v", err) }
	_, err = db.Exec("INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'human-1', 'ABANDONED')", execID, recID)
	if err != nil { t.Fatalf("failed to insert auth: %v", err) }
	return
}"""

content = content.replace(old_lineage, new_lineage)

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)
