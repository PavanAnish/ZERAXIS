package correlator

import (
	"context"
	"fmt"
	"time"

	"github.com/pavanvanish/zeraxis/engines/correlation/internal/models"
	"github.com/pavanvanish/zeraxis/engines/correlation/internal/risk"
)

// RecalculateIncidentRisk fetches all required context for an incident, calculates the risk,
// updates the incident object in-memory, and persists it to PostgreSQL.
func (c *Correlator) RecalculateIncidentRisk(ctx context.Context, inc *models.Incident, calcTime time.Time) error {
	// Fetch all linked findings (this ensures we evaluate the attack chain properly)
	findings, err := c.repo.GetIncidentFindingRefs(ctx, inc.IncidentID)
	if err != nil {
		return fmt.Errorf("fetch findings for risk: %w", err)
	}

	// Fetch supply chain risk state (Phase 3)
	supplyState, err := c.repo.GetSupplyChainRiskState(ctx, inc.ImageDigest)
	if err != nil {
		return fmt.Errorf("fetch supply chain state: %w", err)
	}

	// Calculate deterministic risk
	risk.CalculateRisk(inc, supplyState.MaxCVESeverity, supplyState.PolicyResult, calcTime, findings)

	// Persist the updated risk profile
	if err := c.repo.UpdateIncidentRisk(ctx, inc); err != nil {
		return fmt.Errorf("persist incident risk: %w", err)
	}

	return nil
}
