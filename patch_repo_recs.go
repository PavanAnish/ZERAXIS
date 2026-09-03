package main

import (
	"os"
	"strings"
)

func main() {
	path := "engines/correlation/internal/repository/recommendations.go"
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	s := string(b)

	s = strings.Replace(s,
		`target_type, target_id,`,
		`target_type, target_id, target_asset_id, target_container_id, target_image_digest,`,
		1)

	s = strings.Replace(s,
		`$5, $6, $7, $8, $9, $10, $11, $12, $13, $14`,
		`$5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17`,
		1)

	s = strings.Replace(s,
		`RETURNING recommendation_id, incident_id, action, target_type, target_id, priority, confidence, reason, evidence, model_version, status, created_at, updated_at, (xmax = 0) AS is_insert`,
		`RETURNING recommendation_id, incident_id, action, target_type, target_id, target_asset_id, target_container_id, target_image_digest, priority, confidence, reason, evidence, model_version, status, created_at, updated_at, (xmax = 0) AS is_insert`,
		1)

	s = strings.Replace(s,
		`rec.TargetType, rec.TargetID, rec.Priority, rec.Confidence,`,
		`rec.TargetType, rec.TargetID, rec.TargetAssetID, rec.TargetContainerID, rec.TargetImageDigest, rec.Priority, rec.Confidence,`,
		1)

	s = strings.Replace(s,
		`&out.TargetType, &out.TargetID, &out.Priority, &out.Confidence,`,
		`&out.TargetType, &out.TargetID, &out.TargetAssetID, &out.TargetContainerID, &out.TargetImageDigest, &out.Priority, &out.Confidence,`,
		1)

	s = strings.Replace(s,
		`SELECT recommendation_id, incident_id, action, target_type, target_id, priority, confidence, reason, evidence, model_version, status, created_at, updated_at`,
		`SELECT recommendation_id, incident_id, action, target_type, target_id, target_asset_id, target_container_id, target_image_digest, priority, confidence, reason, evidence, model_version, status, created_at, updated_at`,
		1)

	s = strings.Replace(s,
		`&rec.TargetType, &rec.TargetID, &rec.Priority, &rec.Confidence,`,
		`&rec.TargetType, &rec.TargetID, &rec.TargetAssetID, &rec.TargetContainerID, &rec.TargetImageDigest, &rec.Priority, &rec.Confidence,`,
		1)

	err = os.WriteFile(path, []byte(s), 0644)
	if err != nil {
		panic(err)
	}
}
