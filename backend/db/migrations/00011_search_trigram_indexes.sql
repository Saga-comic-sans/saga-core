-- Indexes behind ⌘K search and the analytics queries: trigram indexes for the
-- substring match on patient name, MRN and CNAS, and a department + admission
-- date index for the admissions, stay and diagnosis widgets.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX patients_name_trgm ON patients USING gin (lower(first_name || ' ' || last_name) gin_trgm_ops);
CREATE INDEX patients_mrn_trgm ON patients USING gin (mrn gin_trgm_ops);
CREATE INDEX patients_cnas_trgm ON patients USING gin ((custom->>'cnas') gin_trgm_ops);
CREATE INDEX patients_department_admitted ON patients (department_id, admitted_at);

-- +goose Down
DROP INDEX patients_department_admitted;
DROP INDEX patients_cnas_trgm;
DROP INDEX patients_mrn_trgm;
DROP INDEX patients_name_trgm;
-- pg_trgm stays: other databases objects may use it.
