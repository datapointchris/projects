-- +goose Up
-- An item list reads newest first and stops at its limit, so it walks this index
-- rather than sorting every item to keep the first few.
CREATE INDEX ix_project_items_newest ON project_items (created_at DESC, id);

-- +goose Down
DROP INDEX ix_project_items_newest;
