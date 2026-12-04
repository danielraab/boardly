# Spec Delta

## MODIFIED Requirements

### Requirement: One favourites tree per user
Every user SHALL have exactly one favourites tree. The tree SHALL have a root folder, which can't be renamed, moved or deleted. Every other node SHALL have exactly one parent folder, so the tree can't contain cycles. A node never moves to another user's tree. A user SHALL see and change their own tree. Nodes and tags of other users SHALL behave as if they didn't exist, except inside folders shared with the user, as the `folder-sharing` capability describes.

#### Scenario: New user has an empty tree
- **WHEN** a user who never saved a favourite opens `/favourites`
- **THEN** the page shows an empty tree with a hint on how to add the first folder or link

#### Scenario: Root can't be deleted
- **WHEN** a client sends a request to delete or move the root folder
- **THEN** the server rejects it with a 400 error and the tree is unchanged

#### Scenario: Other users' nodes are invisible
- **WHEN** a user requests, changes or deletes a node that belongs to another user and isn't in a folder shared with them
- **THEN** the server responds with 404, as for a node that doesn't exist

#### Scenario: Shared folders stay out of the own tree
- **WHEN** Ann shared "Recipes" with Bob and Bob opens `/favourites`
- **THEN** Bob's tree doesn't contain "Recipes"
