-- Phase 7.2: Execution Authorizations
CREATE TABLE IF NOT EXISTS execution_authorizations (
    execution_id UUID PRIMARY KEY,
    recommendation_id UUID NOT NULL REFERENCES incident_recommendations(recommendation_id) ON DELETE CASCADE,
    approver_id TEXT NOT NULL,
    approved_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status TEXT NOT NULL DEFAULT 'APPROVED',
    error_log TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_exec_status CHECK (status IN ('APPROVED', 'EXECUTING', 'EXECUTED', 'FAILED', 'ABORTED', 'REVOKED'))
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_exec_auth_rec ON execution_authorizations(recommendation_id) WHERE status NOT IN ('FAILED', 'ABORTED', 'REVOKED');
