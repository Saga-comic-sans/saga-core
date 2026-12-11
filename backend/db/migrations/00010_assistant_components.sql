-- Assistant answers carry UI components (rendered HTML: forms, analyses, image
-- viewers) next to their text, and the assistant's retrieval tools look
-- patients up by MRN, name prefix and status.
--
-- Numbered 00010 on purpose: feat/6-patients-records adds 00009.

-- +goose Up
ALTER TABLE assistant_messages ADD COLUMN components jsonb NOT NULL DEFAULT '[]';  -- [{id,type,title,html}]

CREATE INDEX patients_mrn ON patients (mrn);
CREATE INDEX patients_last_name_prefix ON patients (lower(last_name) text_pattern_ops);
CREATE INDEX patients_first_name_prefix ON patients (lower(first_name) text_pattern_ops);
CREATE INDEX patients_status ON patients (status, admitted_at DESC);

-- +goose Down
DROP INDEX patients_status;
DROP INDEX patients_first_name_prefix;
DROP INDEX patients_last_name_prefix;
DROP INDEX patients_mrn;
ALTER TABLE assistant_messages DROP COLUMN components;
