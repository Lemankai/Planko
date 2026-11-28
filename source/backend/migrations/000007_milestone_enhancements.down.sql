-- 1. Drop indexes added in up
DROP INDEX IF EXISTS idx_cfd_entity_type;
DROP INDEX IF EXISTS idx_milestone_history_milestone_id;
DROP INDEX IF EXISTS idx_milestone_cf_values_field_id;
DROP INDEX IF EXISTS idx_milestone_cf_values_milestone_id;

-- 2. Drop new tables
DROP TABLE IF EXISTS milestone_history;
DROP TABLE IF EXISTS milestone_custom_field_values;

-- 3. Restore field_type CHECK to original (no multi_select)
ALTER TABLE custom_field_definitions DROP CONSTRAINT custom_field_definitions_field_type_check;
ALTER TABLE custom_field_definitions
    ADD CONSTRAINT custom_field_definitions_field_type_check
    CHECK (field_type IN ('text','markdown','number','range','select','list'));

-- 4. Drop entity_type column
ALTER TABLE custom_field_definitions DROP COLUMN IF EXISTS entity_type;

-- 5. Restore milestone status CHECK (best-effort data reversal: anything not 'closed' → 'open')
ALTER TABLE milestones DROP CONSTRAINT milestones_status_check;
UPDATE milestones SET status = 'open' WHERE status IN ('active', 'planning', 'on_hold', 'cancelled');
ALTER TABLE milestones
    ADD CONSTRAINT milestones_status_check CHECK (status IN ('open', 'closed'));

-- 6. Drop criteria column
ALTER TABLE milestones DROP COLUMN IF EXISTS criteria;
