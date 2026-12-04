-- Folder sharing (openspec change add-folder-sharing). created_by records who
-- created a node: the tree's owner, or someone a folder is shared with at the
-- level edit. It becomes NULL when that account is deleted; the node stays in
-- the owner's tree. Existing nodes were all created by their owner.

ALTER TABLE favourite_nodes ADD COLUMN created_by TEXT REFERENCES users (id) ON DELETE SET NULL;
UPDATE favourite_nodes SET created_by = user_id;
CREATE INDEX favourite_nodes_created_by ON favourite_nodes (created_by) WHERE created_by IS NOT NULL;

CREATE UNIQUE INDEX shares_folder_user ON shares (favourite_folder_id, user_id) WHERE favourite_folder_id IS NOT NULL AND user_id IS NOT NULL;
CREATE UNIQUE INDEX shares_folder_group ON shares (favourite_folder_id, group_id) WHERE favourite_folder_id IS NOT NULL AND group_id IS NOT NULL;
CREATE UNIQUE INDEX invitations_folder_email ON invitations (favourite_folder_id, email) WHERE favourite_folder_id IS NOT NULL;
