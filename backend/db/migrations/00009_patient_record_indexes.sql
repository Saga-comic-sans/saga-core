-- Indexes behind the patient record queries: active medications and files of
-- a patient are read on every record load.

-- +goose Up
CREATE INDEX medications_patient_active ON medications (patient_id) WHERE stopped_at IS NULL;
CREATE INDEX files_patient ON files (patient_id, uploaded_at DESC);

-- +goose Down
DROP INDEX files_patient;
DROP INDEX medications_patient_active;
