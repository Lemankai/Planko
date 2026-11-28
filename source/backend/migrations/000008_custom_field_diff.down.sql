-- Remove any diff-type values + definitions BEFORE constraint revert to prevent CHECK violation
DELETE FROM custom_field_values WHERE field_id IN (SELECT id FROM custom_field_definitions WHERE field_type = 'diff');
DELETE FROM custom_field_definitions WHERE field_type = 'diff';

-- Drop diff_versions table
DROP TABLE IF EXISTS diff_versions;

-- Revert field_type CHECK to exclude 'diff'
ALTER TABLE custom_field_definitions DROP CONSTRAINT custom_field_definitions_field_type_check;
ALTER TABLE custom_field_definitions ADD CONSTRAINT custom_field_definitions_field_type_check
    CHECK (field_type IN ('text','markdown','number','range','select','multi_select','list'));
