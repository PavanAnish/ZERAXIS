import re

with open("engines/correlation/internal/repository/repository.go", "r") as f:
    content = f.read()

# Replace the query in GetIncidentByFingerprint
old_query = """	row := r.db.QueryRowContext(ctx, `
		SELECT incident_id, fingerprint, status, coalesce(asset_id,''),
		       coalesce(container_id,''), coalesce(image_digest,''),
		       severity, finding_count,
		       first_seen, last_seen, coalesce(resolved_at, '0001-01-01'::timestamptz),
		       created_at, updated_at
		FROM incidents
		WHERE fingerprint = $1
	`, fp)"""

new_query = """	row := r.db.QueryRowContext(ctx, `
		SELECT incident_id, fingerprint, status, coalesce(asset_id,''),
		       coalesce(container_id,''), coalesce(image_digest,''),
		       severity, finding_count,
		       first_seen, last_seen, coalesce(resolved_at, '0001-01-01'::timestamptz),
		       created_at, updated_at
		FROM incidents
		WHERE fingerprint = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, fp)"""

content = content.replace(old_query, new_query)

with open("engines/correlation/internal/repository/repository.go", "w") as f:
    f.write(content)
