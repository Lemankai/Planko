CREATE TABLE IF NOT EXISTS api_tokens (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    name         TEXT        NOT NULL,
    token_hash   TEXT        NOT NULL UNIQUE,
    token_prefix TEXT        NOT NULL,
    scope        TEXT        NOT NULL CHECK (scope IN ('global', 'project')),
    project_id   UUID        REFERENCES projects(id) ON DELETE CASCADE,
    is_active    BOOLEAN     NOT NULL DEFAULT TRUE,
    expires_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by   TEXT        NOT NULL DEFAULT 'user',
    CONSTRAINT chk_project_scope CHECK (
        (scope = 'global' AND project_id IS NULL) OR
        (scope = 'project' AND project_id IS NOT NULL)
    )
);

-- Partial index for fast hash lookup of active tokens
CREATE UNIQUE INDEX idx_api_tokens_hash
    ON api_tokens (token_hash)
    WHERE is_active = true;

-- Partial index for listing tokens by project (active only)
CREATE INDEX idx_api_tokens_project
    ON api_tokens (project_id)
    WHERE is_active = true;
