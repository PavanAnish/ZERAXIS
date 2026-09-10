import re

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

content = re.sub(r'func setupLineage\(t \*testing\.T, db \*sql\.DB, status string\) \(incID, recID, execID string\) \{.*?return\n\}', 
                 r'''func setupLineage(t *testing.T, db *sql.DB, status string) (incID, recID, execID string) {
	incID = uuid.New().String()
	recID = uuid.New().String()
	execID = uuid.New().String()
	
	_, err := db.Exec("INSERT INTO incidents (incident_id, fingerprint, status, first_seen, last_seen) VALUES ($1, $2, 'OPEN', NOW(), NOW())", incID, uuid.New().String())
	if err != nil { t.Fatalf("failed to insert incident: %v", err) }
	_, err = db.Exec("INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, priority, target_asset_id, target_container_id, target_image_digest, reason) VALUES ($1, $2, $3, 'STOP_CONTAINER', $4, 'HIGH', 'asset-1', 'container-1', 'digest-1', 'test reason')", recID, incID, uuid.New().String(), status)
	if err != nil { t.Fatalf("failed to insert recommendation: %v", err) }
	_, err = db.Exec("INSERT INTO execution_authorizations (execution_id, recommendation_id, approver_id, status) VALUES ($1, $2, 'human-1', 'ABANDONED')", execID, recID)
	if err != nil { t.Fatalf("failed to insert auth: %v", err) }
	return
}''', content, flags=re.DOTALL)

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)


with open("engines/correlation/pkg/approvals/service_test.go", "r") as f:
    content = f.read()

content = re.sub(r'func setupRec\(t \*testing\.T, db \*sql\.DB, status string\) \(string, string\) \{.*?return incID, recID\n\}', 
                 r'''func setupRec(t *testing.T, db *sql.DB, status string) (string, string) {
	incID := uuid.New().String()
	recID := uuid.New().String()
	_, err := db.Exec("INSERT INTO incidents (incident_id, fingerprint, status, first_seen, last_seen) VALUES ($1, $2, 'OPEN', NOW(), NOW())", incID, uuid.New().String())
	if err != nil { t.Fatalf("setup inc: %v", err) }
	_, err = db.Exec("INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, priority, target_asset_id, target_container_id, target_image_digest, reason) VALUES ($1, $2, $3, 'STOP_CONTAINER', $4, 'HIGH', 'asset-1', 'container-1', 'digest-1', 'test reason')", recID, incID, uuid.New().String(), status)
	if err != nil { t.Fatalf("setup rec: %v", err) }
	return incID, recID
}''', content, flags=re.DOTALL)

with open("engines/correlation/pkg/approvals/service_test.go", "w") as f:
    f.write(content)
