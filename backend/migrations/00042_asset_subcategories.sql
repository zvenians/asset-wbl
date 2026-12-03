-- +goose Up
CREATE TABLE asset_subcategories(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),category_id uuid NOT NULL REFERENCES categories(id),name text NOT NULL CHECK(length(trim(name)) BETWEEN 2 AND 120),created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(category_id,name),UNIQUE(id,category_id));
ALTER TABLE assets ADD COLUMN subcategory_id uuid,ADD CONSTRAINT asset_subcategory_parent_fk FOREIGN KEY(subcategory_id,category_id) REFERENCES asset_subcategories(id,category_id);
ALTER TABLE transfers ADD COLUMN from_unit_id uuid REFERENCES business_units(id),ADD COLUMN to_unit_id uuid REFERENCES business_units(id);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM asset_subcategories) OR EXISTS(SELECT 1 FROM transfers WHERE from_unit_id IS NOT NULL OR to_unit_id IS NOT NULL) THEN
 RAISE EXCEPTION 'Rollback would discard classification or transfer history; preserve and restore data explicitly';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE transfers DROP COLUMN from_unit_id,DROP COLUMN to_unit_id;
ALTER TABLE assets DROP CONSTRAINT asset_subcategory_parent_fk,DROP COLUMN subcategory_id;
DROP TABLE asset_subcategories;
