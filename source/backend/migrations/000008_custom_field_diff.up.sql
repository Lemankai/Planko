-- Add 'diff' to field_type CHECK constraint
ALTER TABLE custom_field_definitions DROP CONSTRAINT custom_field_definitions_field_type_check;
ALTER TABLE custom_field_definitions ADD CONSTRAINT custom_field_definitions_field_type_check
    CHECK (field_type IN ('text','markdown','number','range','select','multi_select','list','diff'));

-- Create diff_versions table to store versioned diff content
CREATE TABLE diff_versions (
    id                    UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    custom_field_value_id UUID NOT NULL REFERENCES custom_field_values(id) ON DELETE CASCADE,
    version_number        INTEGER NOT NULL,
    content               TEXT NOT NULL,
    created_by            VARCHAR(100) NOT NULL CHECK (created_by IN ('user','api')),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_diff_version UNIQUE (custom_field_value_id, version_number)
);
CREATE INDEX idx_diff_versions_value_id ON diff_versions(custom_field_value_id);
