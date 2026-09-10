import re

with open("engines/correlation/internal/repository/execution_identity_test.go", "r") as f:
    content = f.read()

# Fix incidents inserts
content = re.sub(
    r'db\.Exec\("INSERT INTO incidents \(incident_id, fingerprint, status, risk_level\) VALUES \(\$1, \'([^\']+)\', \'OPEN\', \'CRITICAL\'\)", (incID\d+)\)',
    r'db.Exec("INSERT INTO incidents (incident_id, fingerprint, status, risk_level, first_seen, last_seen) VALUES ($1, \'\1\', \'OPEN\', \'CRITICAL\', NOW(), NOW())", \2)',
    content
)

# Fix incident_recommendations inserts
content = re.sub(
    r'db\.Exec\("INSERT INTO incident_recommendations \(recommendation_id, incident_id, fingerprint, action, target_container_id, model_version, status\) VALUES \(\$1, \$2, \'([^\']+)\', \'STOP_CONTAINER\', \'([^\']+)\', \'v1\', \'APPROVED\'\)", (recID\d+), (incID\d+)\)',
    r'db.Exec("INSERT INTO incident_recommendations (recommendation_id, incident_id, fingerprint, action, target_container_id, model_version, status, priority, reason, evidence) VALUES ($1, $2, \'\1\', \'STOP_CONTAINER\', \'\2\', \'v1\', \'APPROVED\', \'HIGH\', \'test reason\', \'{}\')", \3, \4)',
    content
)

with open("engines/correlation/internal/repository/execution_identity_test.go", "w") as f:
    f.write(content)

