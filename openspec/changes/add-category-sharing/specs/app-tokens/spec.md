# Spec Delta

## ADDED Requirements

### Requirement: Notes shared through categories in apps
With "Include notes shared with me", a `karakeep` or `memos` token SHALL also reach the notes in categories shared with its owner, with the owner's level on each note and their own pinned and archived flags, as for notes shared on their own (see "Notes shared with the token's owner"). Through a token, such notes can't be deleted, and new notes are never created in a shared category. The root category of a token SHALL be one of the user's own categories; the ID of a category shared with them responds 400 with `invalid_root_category`.

#### Scenario: Notes of a shared category
- **WHEN** Ann shared "Errands" with Bob, and Bob's Memos token has "Include notes shared with me"
- **THEN** MoeMemos lists the notes of "Errands" with Bob's own pinned state

#### Scenario: Delete through the app
- **WHEN** Bob has the level `edit` on "Errands" and deletes the memo "Groceries" in MoeMemos
- **THEN** the server responds 404 with code `5`, and the note still exists

#### Scenario: Shared category as root
- **WHEN** Bob creates a Karakeep token with `rootCategoryId` of Ann's shared "Errands"
- **THEN** the server responds 400 with `invalid_root_category`
