CREATE TABLE IF NOT EXISTS task_time_entries (
    id               UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
    task_id          UUID        NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    duration_minutes INT         NOT NULL CHECK (duration_minutes > 0),
    note             TEXT        NOT NULL DEFAULT '',
    source           TEXT        NOT NULL CHECK (source IN ('manual', 'auto_dev', 'auto_cr', 'auto_merge')),
    created_by       TEXT        NOT NULL CHECK (created_by IN ('user', 'api')),
    token_id         UUID        REFERENCES api_tokens(id) ON DELETE SET NULL,
    started_at       TIMESTAMPTZ,
    ended_at         TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT time_entry_window_consistency CHECK (
        (source = 'manual') OR
        (source IN ('auto_dev', 'auto_cr', 'auto_merge')
          AND started_at IS NOT NULL AND ended_at IS NOT NULL AND ended_at > started_at)
    )
);

CREATE INDEX idx_task_time_entries_task_id
    ON task_time_entries (task_id);

CREATE INDEX idx_task_time_entries_task_created
    ON task_time_entries (task_id, created_at DESC);

CREATE UNIQUE INDEX idx_task_time_entries_auto_window
    ON task_time_entries (task_id, started_at, ended_at)
    WHERE source IN ('auto_dev', 'auto_cr', 'auto_merge');
