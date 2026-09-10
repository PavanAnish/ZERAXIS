import re

def fix_lineage(filepath):
    with open(filepath, "r") as f:
        content = f.read()

    # For setupLineage
    content = re.sub(
        r'_, err = db\.Exec\("INSERT INTO incident_recommendations[^"]*"(.*?)\)',
        r'_, err = db.Exec("INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, priority, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, \'STOP_CONTAINER\', $4, \'HIGH\', \'asset-1\', \'container-1\', \'digest-1\')"\1)',
        content
    )

    # For setupRec
    content = re.sub(
        r'db\.Exec\(`INSERT INTO incidents[^`]*`(.*?)\)',
        r'db.Exec(`INSERT INTO incidents (incident_id, fingerprint, status, first_seen, last_seen) VALUES ($1, $2, \'OPEN\', NOW(), NOW())`\1)',
        content
    )
    content = re.sub(
        r'db\.Exec\(`INSERT INTO incident_recommendations[^`]*`(.*?)\)',
        r'db.Exec(`INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, status, priority, target_asset_id, target_container_id, target_image_digest) VALUES ($1, $2, $3, \'STOP_CONTAINER\', $4, \'HIGH\', \'asset-1\', \'container-1\', \'digest-1\')`\1)',
        content
    )

    with open(filepath, "w") as f:
        f.write(content)

fix_lineage("engines/correlation/pkg/approvals/resolve_investigation_test.go")
fix_lineage("engines/correlation/pkg/approvals/service_test.go")
