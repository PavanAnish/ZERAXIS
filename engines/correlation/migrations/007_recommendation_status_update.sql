-- Phase 7.2: Extend recommendation status to include APPROVED
ALTER TABLE incident_recommendations
DROP CONSTRAINT IF EXISTS chk_recommendation_status;

ALTER TABLE incident_recommendations
ADD CONSTRAINT chk_recommendation_status 
CHECK (status IN ('PROPOSED', 'ACKNOWLEDGED', 'DISMISSED', 'APPROVED'));

-- Ensure incidents table has risk_level as required by Executor Phase 7.2
ALTER TABLE incidents
ADD COLUMN IF NOT EXISTS risk_level TEXT NOT NULL DEFAULT 'UNKNOWN';
