import re

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "r") as f:
    content = f.read()

# Fix setupLineage
content = content.replace(
    "_, err := db.Exec(\"INSERT INTO incidents (incident_id, fingerprint, status) VALUES ($1, $2, 'OPEN')\", incID, uuid.New().String())",
    "_, err := db.Exec(\"INSERT INTO incidents (incident_id, fingerprint, status, first_seen, last_seen) VALUES ($1, $2, 'OPEN', NOW(), NOW())\", incID, uuid.New().String())"
)

with open("engines/correlation/pkg/approvals/resolve_investigation_test.go", "w") as f:
    f.write(content)

with open("engines/correlation/pkg/approvals/service_test.go", "r") as f:
    content = f.read()

# Fix setupRec
content = content.replace(
    "_, err := db.Exec(\"INSERT INTO incidents (incident_id, fingerprint, status) VALUES ($1, $2, 'OPEN')\", incID, uuid.New().String())",
    "_, err := db.Exec(\"INSERT INTO incidents (incident_id, fingerprint, status, first_seen, last_seen) VALUES ($1, $2, 'OPEN', NOW(), NOW())\", incID, uuid.New().String())"
)

with open("engines/correlation/pkg/approvals/service_test.go", "w") as f:
    f.write(content)

