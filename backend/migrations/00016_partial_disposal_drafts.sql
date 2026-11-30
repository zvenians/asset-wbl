-- +goose Up
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_explanation_check;
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_requests_explanation_check CHECK (
 char_length(explanation) <= 4000 AND (status IN ('draft','cancelled') OR char_length(trim(explanation)) >= 12)
) NOT VALID;
-- Prior versions counted whitespace. Preserve historical rows without rewriting their explanations.
-- +goose Down
ALTER TABLE disposal_requests DROP CONSTRAINT disposal_requests_explanation_check;
ALTER TABLE disposal_requests ADD CONSTRAINT disposal_requests_explanation_check
 CHECK (char_length(explanation) BETWEEN 12 AND 4000) NOT VALID;
