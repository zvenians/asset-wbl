-- +goose Up
-- Demo rules. Company approval is required before production use.
CREATE TABLE disposal_realization_rules (
 method text PRIMARY KEY,
 required_categories text[] NOT NULL CHECK (cardinality(required_categories)>0),
 requires_photo boolean NOT NULL
);
INSERT INTO disposal_realization_rules VALUES
 ('dimusnahkan',ARRAY['berita_acara_pemusnahan'],true),
 ('dijual',ARRAY['dokumen_penjualan','dokumen_serah_terima'],false),
 ('hibah',ARRAY['dokumen_serah_terima'],false),
 ('dihapuskan',ARRAY['berita_acara_penghapusan'],false),
 ('lainnya',ARRAY['dokumen_lainnya'],false);
ALTER TABLE disposal_photos ADD COLUMN purpose text CHECK (purpose IN ('damage','inspection','identification','condition','realization'));
-- +goose Down
ALTER TABLE disposal_photos DROP COLUMN purpose;
DROP TABLE disposal_realization_rules;
