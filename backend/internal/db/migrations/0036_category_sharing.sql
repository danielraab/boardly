-- Category sharing (openspec change add-category-sharing). created_by records
-- who created a note: its owner, or someone a category of the owner is shared
-- with at the level edit. It becomes NULL when that account is deleted; the
-- note stays the owner's. Existing notes were all created by their owner.
-- shares and invitations already have note_category_id; this adds the indexes
-- that allow one share per user and group and one open invitation per address.

ALTER TABLE notes ADD COLUMN created_by TEXT REFERENCES users (id) ON DELETE SET NULL;
UPDATE notes SET created_by = user_id;
CREATE INDEX notes_created_by ON notes (created_by) WHERE created_by IS NOT NULL;

CREATE UNIQUE INDEX shares_category_user ON shares (note_category_id, user_id) WHERE note_category_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_category_group ON shares (note_category_id, group_id) WHERE note_category_id IS NOT NULL AND group_id IS NOT NULL;
CREATE INDEX shares_category ON shares (note_category_id) WHERE note_category_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_category_email ON invitations (note_category_id, email) WHERE note_category_id IS NOT NULL;
