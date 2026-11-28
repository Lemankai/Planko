-- 1. Add criteria JSONB column to milestones (NOT NULL with default empty array)
ALTER TABLE milestones
    ADD COLUMN criteria JSONB NOT NULL DEFAULT '[]'::jsonb;

-- 2. Expand milestone status CHECK constraint (DROP, migrate data, ADD)
ALTER TABLE milestones
    DROP CONSTRAINT milestones_status_check;

-- Data migration: existing 'open' rows become 'active' (D-01); 'closed' rows unchanged
UPDATE milestones SET status = 'active' WHERE status = 'open';

ALTER TABLE milestones
    ADD CONSTRAINT milestones_status_check
    CHECK (status IN ('planning', 'active', 'on_hold', 'closed', 'cancelled'));

-- 3. Add entity_type to custom_field_definitions (default 'task' for existing rows)
ALTER TABLE custom_field_definitions
    ADD COLUMN entity_type TEXT NOT NULL DEFAULT 'task'
    CHECK (entity_type IN ('task', 'milestone'));

-- 4. Expand field_type CHECK to include 'multi_select' (D-30/quick task 260520-k0p never added DB constraint)
--    Keep 'list' in the allowed set so any legacy rows do not break; new code rejects 'list' at service layer.
ALTER TABLE custom_field_definitions
    DROP CONSTRAINT custom_field_definitions_field_type_check;

ALTER TABLE custom_field_definitions
    ADD CONSTRAINT custom_field_definitions_field_type_check
    CHECK (field_type IN ('text','markdown','number','range','select','multi_select','list'));

-- 5. Create milestone_custom_field_values (mirrors custom_field_values)
CREATE TABLE milestone_custom_field_values (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    milestone_id UUID NOT NULL REFERENCES milestones(id) ON DELETE CASCADE,
    field_id     UUID NOT NULL REFERENCES custom_field_definitions(id) ON DELETE CASCADE,
    value        TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_milestone_field UNIQUE (milestone_id, field_id)
);

-- 6. Create milestone_history (mirrors task_history)
CREATE TABLE milestone_history (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    milestone_id UUID NOT NULL REFERENCES milestones(id) ON DELETE CASCADE,
    field_name   TEXT NOT NULL,
    old_value    TEXT,
    new_value    TEXT,
    changed_by   TEXT NOT NULL CHECK (changed_by IN ('user', 'api')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. Indexes
CREATE INDEX idx_milestone_cf_values_milestone_id ON milestone_custom_field_values(milestone_id);
CREATE INDEX idx_milestone_cf_values_field_id ON milestone_custom_field_values(field_id);
CREATE INDEX idx_milestone_history_milestone_id ON milestone_history(milestone_id);
CREATE INDEX idx_cfd_entity_type ON custom_field_definitions(entity_type);
