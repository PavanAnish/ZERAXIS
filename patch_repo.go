package main

import (
	"fmt"
	"log"
	"os"
	"regexp"
)

func main() {
	content, err := os.ReadFile("engines/correlation/internal/repository/repository.go")
	if err != nil {
		log.Fatal(err)
	}
	
	newFunc := `// CreateIncidentWithFinding atomically creates an incident and links the first finding.
// Implements race-safe upsert to handle concurrent finding correlation.
func (r *Repository) CreateIncidentWithFinding(ctx context.Context, inc *models.Incident, findingID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var actualIncidentID string
	err = tx.QueryRowContext(ctx, ` + "`" + `
		INSERT INTO incidents (
			incident_id, fingerprint, status, asset_id, container_id, image_digest,
			severity, finding_count, first_seen, last_seen, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NOW(),NOW())
		ON CONFLICT (fingerprint) DO UPDATE SET 
			last_seen = GREATEST(incidents.last_seen, EXCLUDED.last_seen),
			updated_at = NOW()
		RETURNING incident_id
	` + "`" + `,
		inc.IncidentID, inc.Fingerprint, string(inc.Status),
		nullStr(inc.AssetID), nullStr(inc.ContainerID), nullStr(inc.ImageDigest),
		inc.Severity, 1,
		inc.FirstSeen, inc.LastSeen,
	).Scan(&actualIncidentID)
	
	if err != nil {
		return fmt.Errorf("insert/upsert incident: %w", err)
	}

	inc.IncidentID = actualIncidentID

	res, err := tx.ExecContext(ctx, ` + "`" + `
		INSERT INTO incident_findings (incident_id, finding_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	` + "`" + `, inc.IncidentID, findingID)
	if err != nil {
		return fmt.Errorf("link finding: %w", err)
	}

	rowsAffected, _ := res.RowsAffected()
	if rowsAffected > 0 {
		_, err = tx.ExecContext(ctx, ` + "`" + `
			UPDATE incidents 
			SET finding_count = (SELECT count(*) FROM incident_findings WHERE incident_id = $1)
			WHERE incident_id = $1
		` + "`" + `, inc.IncidentID)
		if err != nil {
			return fmt.Errorf("update finding count: %w", err)
		}
	}

	return tx.Commit()
}`

	re := regexp.MustCompile(`(?s)// CreateIncidentWithFinding atomically creates an incident and links the first finding\..*?return tx\.Commit\(\)\n}`)
	
	newContent := re.ReplaceAllString(string(content), newFunc)
	
	if newContent == string(content) {
		log.Fatal("No replacement made, regex didn't match")
	}
	
	err = os.WriteFile("engines/correlation/internal/repository/repository.go", []byte(newContent), 0644)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Successfully patched repository.go")
}
