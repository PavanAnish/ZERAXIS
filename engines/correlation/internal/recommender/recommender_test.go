package recommender

import (
	"testing"
	"time"

	"github.com/pavanvanish/zeraxis/engines/correlation/internal/models"
)

func ptr[T any](v T) *T { return &v }

func TestGenerateRecommendations(t *testing.T) {
	now := time.Now()
	
	tests := []struct {
		name     string
		incident *models.Incident
		wantRecs int
		verify   func(t *testing.T, recs []models.Recommendation)
	}{
		{
			name: "CRITICAL + STRONG evidence",
			incident: &models.Incident{
				IncidentID: "inc-1", Status: models.StatusOpen, RiskLevel: ptr("CRITICAL"), Confidence: ptr(95),
				AssetID: "asset-1", ImageDigest: "sha256:abc",
			},
			wantRecs: 3, // QUARANTINE, REBUILD, ESCALATE
			verify: func(t *testing.T, recs []models.Recommendation) {
				foundQuarantine := false
				for _, r := range recs {
					if r.Action == "QUARANTINE_ASSET" {
						foundQuarantine = true
						if *r.TargetID != "asset-1" {
							t.Errorf("wrong target")
						}
					}
				}
				if !foundQuarantine {
					t.Errorf("missing quarantine")
				}
			},
		},
		{
			name: "CRITICAL + UNKNOWN/LOW evidence",
			incident: &models.Incident{
				IncidentID: "inc-2", Status: models.StatusOpen, RiskLevel: ptr("CRITICAL"), Confidence: ptr(20),
				AssetID: "asset-1", ImageDigest: "sha256:abc",
			},
			wantRecs: 0, // < 40 confidence drops disruptive actions
		},
		{
			name: "Missing asset_id",
			incident: &models.Incident{
				IncidentID: "inc-3", Status: models.StatusOpen, RiskLevel: ptr("CRITICAL"), Confidence: ptr(95),
				ImageDigest: "sha256:abc", // No AssetID
			},
			wantRecs: 2, // REBUILD, ESCALATE (No QUARANTINE)
			verify: func(t *testing.T, recs []models.Recommendation) {
				for _, r := range recs {
					if r.Action == "QUARANTINE_ASSET" {
						t.Errorf("Should not quarantine without asset_id")
					}
				}
			},
		},
		{
			name: "Closed Incident",
			incident: &models.Incident{
				IncidentID: "inc-4", Status: models.StatusClosed, RiskLevel: ptr("CRITICAL"), Confidence: ptr(95),
				AssetID: "asset-1", ImageDigest: "sha256:abc",
			},
			wantRecs: 0,
		},
		{
			name: "Malicious metadata (SQL/shell)",
			incident: &models.Incident{
				IncidentID: "inc-5", Status: models.StatusOpen, RiskLevel: ptr("HIGH"), Confidence: ptr(85),
				ContainerID: "test; drop table users; --", ImageDigest: "sha256:$(curl x.com)",
			},
			wantRecs: 2,
			verify: func(t *testing.T, recs []models.Recommendation) {
				for _, r := range recs {
					if r.Action == "INVESTIGATE_PROCESS" && *r.TargetID != "test; drop table users; --" {
						t.Errorf("TargetID altered")
					}
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.incident.CalculatedAt = &now
			recs := GenerateRecommendations(tt.incident)
			if len(recs) != tt.wantRecs {
				t.Errorf("got %d recs, want %d", len(recs), tt.wantRecs)
			}
			if tt.verify != nil {
				tt.verify(t, recs)
			}
		})
	}
}
