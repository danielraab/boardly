package notes

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"boardly/internal/db"
)

// Level is what a viewer may do with a note.
type Level string

// Levels of a note, as the API spells them.
const (
	LevelRead  Level = "read"
	LevelEdit  Level = "edit"
	LevelOwner Level = "owner"
)

// CanEdit reports whether the level allows changing the note's title, icon,
// colour and content.
func (l Level) CanEdit() bool { return l == LevelEdit || l == LevelOwner }

// Person is a user as others see them: never with an email address.
type Person struct {
	ID   string  `json:"id"`
	Slug string  `json:"slug"`
	Name *string `json:"name"`
}

// rank orders levels: none, read, edit, owner.
func (l Level) rank() int {
	switch l {
	case LevelRead:
		return 1
	case LevelEdit:
		return 2
	case LevelOwner:
		return 3
	}
	return 0
}

// maxLevel returns the higher of two levels.
func maxLevel(a, b Level) Level {
	if b.rank() > a.rank() {
		return b
	}
	return a
}

// editLevel is LevelEdit for edit and LevelRead otherwise.
func editLevel(edit bool) Level {
	if edit {
		return LevelEdit
	}
	return LevelRead
}

// Viewed is a note as one viewer sees it: their own, or one shared with them.
// For a shared note in a category they have no access to, CategoryID is nil
// and CategoryTitle is the title of the owner's category. Pinned and Archived
// of a shared note are the viewer's own flags.
type Viewed struct {
	Note
	Owner Person `json:"owner"`
	Level Level  `json:"level"`
	// Shared is true for the owner's note that has at least one share of its
	// own or through a category, and always false for others.
	Shared        bool    `json:"shared"`
	CategoryTitle *string `json:"categoryTitle"`
	// CreatedBy is who created the note, when that is someone other than its
	// owner whose account still exists.
	CreatedBy *Person `json:"createdBy,omitempty"`
}

// viewerShare matches the shares with a viewer, directly or through one of
// their groups. It takes the viewer's ID twice.
const viewerShare = `(s.user_id = ? OR s.group_id IN (SELECT m.group_id FROM user_group_members m WHERE m.user_id = ?))`

// viewerLevel is 1 when a share with the viewer has the level edit, 0 when
// they only have read, and NULL without a share. It takes the viewer's ID
// twice.
const viewerLevel = `(SELECT MAX(s.level = 'edit') FROM shares s WHERE s.note_id = notes.id AND ` + viewerShare + `)`

// sharedCategoriesCTE are the common table expressions of the categories
// around a viewer: shared_cats holds the categories of others shared with
// them, directly, through a group or through a category above, with edit 1
// when their highest level there is edit; owners scheduled for deletion are
// left out. own_shared holds the viewer's own categories that have a share
// or are below one that has. They take the viewer's ID four times.
const sharedCategoriesCTE = `WITH RECURSIVE
	shared_sub (id, edit) AS (
		SELECT s.note_category_id, s.level = 'edit' FROM shares s
		WHERE s.note_category_id IS NOT NULL AND ` + viewerShare + `
		UNION ALL
		SELECT c.id, shared_sub.edit FROM note_categories c JOIN shared_sub ON c.parent_id = shared_sub.id
	),
	shared_cats (id, edit) AS (
		SELECT sub.id, MAX(sub.edit) FROM shared_sub sub
		JOIN note_categories sc ON sc.id = sub.id JOIN users su ON su.id = sc.user_id
		WHERE sc.user_id <> ? AND su.delete_after IS NULL
		GROUP BY sub.id
	),
	own_shared (id) AS (
		SELECT x.note_category_id FROM shares x JOIN note_categories oc ON oc.id = x.note_category_id
		WHERE oc.user_id = ?
		UNION
		SELECT c.id FROM note_categories c JOIN own_shared ON c.parent_id = own_shared.id
	)
`

func sharedCategoriesArgs(viewerID string) []any {
	return []any{viewerID, viewerID, viewerID, viewerID}
}

// SharedCategoriesCTE returns the WITH clause that defines shared_cats (id,
// edit), the categories of others shared with the viewer, and own_shared
// (id), the viewer's own categories with a share on them or above them,
// with its arguments, for queries of other packages.
func SharedCategoriesCTE(viewerID string) (string, []any) {
	return sharedCategoriesCTE, sharedCategoriesArgs(viewerID)
}

// qualifiedNoteColumns is noteColumns for queries that join other tables.
var qualifiedNoteColumns = qualify(noteColumns)

func qualify(columns string) string {
	head, rest, _ := strings.Cut(columns, ", "+noteAttachmentsColumn)
	parts := strings.Split(head, ", ")
	for i, p := range parts {
		parts[i] = "notes." + p
	}
	return strings.Join(parts, ", ") + ", " + noteAttachmentsColumn + rest
}

// Access is what a viewer may do with one note, resolved before any store
// operation on a note they may not own: the store is then called with
// OwnerID.
type Access struct {
	// OwnerID is the note's owner.
	OwnerID string
	// Level is the viewer's level on the note: the owner's, or the highest of
	// the note's shares with them and Category.
	Level Level
	// Category is the viewer's level on the note's category: LevelOwner for
	// the owner, "" without a category or without access to it.
	Category Level
}

// CanChangeCategory reports whether the viewer may delete the note or move it
// to another category: they own it or have the level edit on its category.
func (a Access) CanChangeCategory() bool {
	return a.Level == LevelOwner || a.Category == LevelEdit
}

// Access returns the owner of the note id and the viewer's levels on it. It
// returns ErrNotFound when the note doesn't exist or the viewer has no
// access, also while the owner is scheduled for deletion.
func (s *Store) Access(ctx context.Context, viewerID, id string) (Access, error) {
	return access(ctx, s.DB, viewerID, id)
}

func access(ctx context.Context, q db.Querier, viewerID, id string) (Access, error) {
	if viewerID == "" {
		return Access{}, ErrNotFound
	}
	var a Access
	var categoryID sql.NullString
	var deleting bool
	var edit sql.NullBool
	err := q.QueryRowContext(ctx,
		`SELECT notes.user_id, notes.category_id, o.delete_after IS NOT NULL, `+viewerLevel+`
		 FROM notes JOIN users o ON o.id = notes.user_id WHERE notes.id = ?`,
		viewerID, viewerID, id).Scan(&a.OwnerID, &categoryID, &deleting, &edit)
	if errors.Is(err, sql.ErrNoRows) {
		return Access{}, ErrNotFound
	}
	if err != nil {
		return Access{}, err
	}
	if a.OwnerID == viewerID {
		a.Level = LevelOwner
		if categoryID.Valid {
			a.Category = LevelOwner
		}
		return a, nil
	}
	if deleting {
		return Access{}, ErrNotFound
	}
	if edit.Valid {
		a.Level = editLevel(edit.Bool)
	}
	if categoryID.Valid {
		c, err := categoryAccess(ctx, q, viewerID, categoryID.String)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return Access{}, err
		}
		a.Category = c.Level
		a.Level = maxLevel(a.Level, c.Level)
	}
	if a.Level == "" {
		return Access{}, ErrNotFound
	}
	return a, nil
}

// CategoryAccess is what a viewer may do in one category.
type CategoryAccess struct {
	// OwnerID is the category's owner.
	OwnerID string
	// Level is LevelOwner for the owner, else the highest level of the shares
	// with the viewer on the category and on every category above it.
	Level Level
	// Parent is the viewer's level on the category's parent: LevelOwner for
	// the owner, else the highest level of the shares on the categories above
	// it. It is "" for a top-level category.
	Parent Level
	// RootID is the topmost category above or at this one with a share that
	// matches the viewer: the root of what is shared with them. It is empty
	// for the owner.
	RootID string
}

// CategoryAccess resolves the viewer's access to the category id. It returns
// ErrNotFound when the category doesn't exist or the viewer has no access to
// it, also while the owner's account is scheduled for deletion.
func (s *Store) CategoryAccess(ctx context.Context, viewerID, id string) (CategoryAccess, error) {
	return categoryAccess(ctx, s.DB, viewerID, id)
}

func categoryAccess(ctx context.Context, q db.Querier, viewerID, id string) (CategoryAccess, error) {
	if viewerID == "" {
		return CategoryAccess{}, ErrNotFound
	}
	var a CategoryAccess
	var parentID sql.NullString
	var deleting bool
	err := q.QueryRowContext(ctx,
		`SELECT c.user_id, c.parent_id, u.delete_after IS NOT NULL FROM note_categories c JOIN users u ON u.id = c.user_id WHERE c.id = ?`, id,
	).Scan(&a.OwnerID, &parentID, &deleting)
	if errors.Is(err, sql.ErrNoRows) {
		return CategoryAccess{}, ErrNotFound
	}
	if err != nil {
		return CategoryAccess{}, err
	}
	if a.OwnerID == viewerID {
		a.Level = LevelOwner
		if parentID.Valid {
			a.Parent = LevelOwner
		}
		return a, nil
	}
	if deleting {
		return CategoryAccess{}, ErrNotFound
	}
	rows, err := q.QueryContext(ctx,
		`WITH RECURSIVE up (id, parent_id, depth) AS (
			SELECT id, parent_id, 0 FROM note_categories WHERE id = ?
			UNION ALL
			SELECT c.id, c.parent_id, up.depth + 1 FROM note_categories c JOIN up ON c.id = up.parent_id
		 )
		 SELECT up.id, up.depth, MAX(s.level = 'edit') FROM up
		 JOIN shares s ON s.note_category_id = up.id
		 WHERE `+viewerShare+`
		 GROUP BY up.id`, id, viewerID, viewerID)
	if err != nil {
		return CategoryAccess{}, err
	}
	defer rows.Close()
	top := -1
	for rows.Next() {
		var categoryID string
		var depth int
		var edit bool
		if err := rows.Scan(&categoryID, &depth, &edit); err != nil {
			return CategoryAccess{}, err
		}
		a.Level = maxLevel(a.Level, editLevel(edit))
		if depth > 0 {
			a.Parent = maxLevel(a.Parent, editLevel(edit))
		}
		if depth > top {
			top, a.RootID = depth, categoryID
		}
	}
	if err := rows.Err(); err != nil {
		return CategoryAccess{}, err
	}
	if a.Level == "" {
		return CategoryAccess{}, ErrNotFound
	}
	return a, nil
}

// SharedCategory is a category of someone else shared with the viewer.
type SharedCategory struct {
	Category
	Owner Person
	Level Level
}

// SharedCategories returns the categories of others shared with the viewer,
// directly, through a group or through a category above them, oldest first.
// Each has the viewer's level and, as ParentID, its parent only when that is
// shared with the viewer too.
func (s *Store) SharedCategories(ctx context.Context, viewerID string) ([]SharedCategory, error) {
	rows, err := s.DB.QueryContext(ctx, sharedCategoriesCTE+`
		SELECT c.id, c.title, c.icon_symbol, c.icon_image_id, c.color, c.parent_id, shared_cats.edit, u.id, u.slug, u.name
		FROM shared_cats JOIN note_categories c ON c.id = shared_cats.id JOIN users u ON u.id = c.user_id
		ORDER BY c.created_at, c.id`, sharedCategoriesArgs(viewerID)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedCategory{}
	for rows.Next() {
		var c SharedCategory
		var symbol, imageID *string
		var edit bool
		if err := rows.Scan(&c.ID, &c.Title, &symbol, &imageID, &c.Color, &c.ParentID, &edit, &c.Owner.ID, &c.Owner.Slug, &c.Owner.Name); err != nil {
			return nil, err
		}
		c.Icon = iconOf(symbol, imageID)
		c.Level = editLevel(edit)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	in := make(map[string]bool, len(out))
	for _, c := range out {
		in[c.ID] = true
	}
	for i := range out {
		if p := out[i].ParentID; p != nil && !in[*p] {
			out[i].ParentID = nil
		}
	}
	return out, nil
}

// NoteOwner returns the owner of the note id, or "" when it doesn't exist.
func (s *Store) NoteOwner(ctx context.Context, id string) (string, error) {
	return ownerOf(ctx, s.DB, `SELECT user_id FROM notes WHERE id = ?`, id)
}

// CategoryOwner returns the owner of the category id, or "" when it doesn't
// exist.
func (s *Store) CategoryOwner(ctx context.Context, id string) (string, error) {
	return ownerOf(ctx, s.DB, `SELECT user_id FROM note_categories WHERE id = ?`, id)
}

func ownerOf(ctx context.Context, q db.Querier, query, id string) (string, error) {
	var owner string
	err := q.QueryRowContext(ctx, query, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return owner, err
}

// OwnSharedCategories returns the IDs of the user's own categories that have
// at least one share.
func (s *Store) OwnSharedCategories(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT DISTINCT x.note_category_id FROM shares x JOIN note_categories c ON c.id = x.note_category_id
		 WHERE c.user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// viewColumns follow qualifiedNoteColumns in the queries of viewed notes:
// the owner, whether they are scheduled for deletion, whether the note has a
// share of its own or through a category, the viewer's level from the
// note's shares and from its category, their flags, the category's title
// and who created the note. They take the viewer's ID twice and need
// sharedCategoriesCTE.
const viewColumns = `o.id, o.slug, o.name, o.delete_after IS NOT NULL,
	EXISTS (SELECT 1 FROM shares x WHERE x.note_id = notes.id) OR EXISTS (SELECT 1 FROM own_shared WHERE own_shared.id = notes.category_id),
	` + viewerLevel + `,
	(SELECT shared_cats.edit FROM shared_cats WHERE shared_cats.id = notes.category_id),
	f.pinned, f.archived, c.title, cb.id, cb.slug, cb.name`

// viewJoins join what viewColumns need. They take the viewer's ID once.
const viewJoins = `JOIN users o ON o.id = notes.user_id
	LEFT JOIN note_flags f ON f.note_id = notes.id AND f.user_id = ?
	LEFT JOIN note_categories c ON c.id = notes.category_id
	LEFT JOIN users cb ON cb.id = notes.created_by`

// scanViewed reads a viewed note, followed by the extra columns into extra.
func scanViewed(row interface{ Scan(...any) error }, viewerID string, extra ...any) (Viewed, bool, error) {
	var v Viewed
	var deleting, hasShares bool
	var edit, categoryEdit, pinned, archived sql.NullBool
	var categoryTitle, creatorID, creatorSlug, creatorName *string
	n, err := scanNote(row, append([]any{&v.Owner.ID, &v.Owner.Slug, &v.Owner.Name, &deleting, &hasShares, &edit, &categoryEdit,
		&pinned, &archived, &categoryTitle, &creatorID, &creatorSlug, &creatorName}, extra...)...)
	if err != nil {
		return Viewed{}, false, err
	}
	v.Note = n
	if creatorID != nil && *creatorID != v.Owner.ID {
		v.CreatedBy = &Person{ID: *creatorID, Slug: *creatorSlug, Name: creatorName}
	}
	combined := sql.NullBool{Valid: edit.Valid || categoryEdit.Valid, Bool: edit.Bool || categoryEdit.Bool}
	level, ok := levelOf(v.Owner.ID == viewerID, deleting, combined)
	if !ok {
		return Viewed{}, false, nil
	}
	v.Level = level
	v.Note.OwnerID, v.Note.Level = v.Owner.ID, level
	if level == LevelOwner {
		v.Shared = hasShares
		return v, true, nil
	}
	if !categoryEdit.Valid {
		v.CategoryID = nil
		v.CategoryTitle = categoryTitle
	}
	v.Pinned = pinned.Bool
	v.Archived = archived.Bool
	return v, true, nil
}

func levelOf(own, deleting bool, edit sql.NullBool) (Level, bool) {
	switch {
	case own:
		return LevelOwner, true
	case deleting || !edit.Valid:
		return "", false
	case edit.Bool:
		return LevelEdit, true
	}
	return LevelRead, true
}

// viewQuery selects the viewed notes that match cond, whose arguments
// follow those of the view itself.
func viewQuery(viewerID, cond string, args ...any) (string, []any) {
	all := append(sharedCategoriesArgs(viewerID), viewerID, viewerID, viewerID)
	return sharedCategoriesCTE + `SELECT ` + qualifiedNoteColumns + `, ` + viewColumns + ` FROM notes ` + viewJoins + ` WHERE ` + cond,
		append(all, args...)
}

// View returns the note id as the viewer sees it, or ErrNotFound when it
// doesn't exist or the viewer has no access.
func (s *Store) View(ctx context.Context, viewerID, id string) (Viewed, error) {
	return view(ctx, s.DB, viewerID, id)
}

func view(ctx context.Context, q db.Querier, viewerID, id string) (Viewed, error) {
	if viewerID == "" {
		return Viewed{}, ErrNotFound
	}
	query, args := viewQuery(viewerID, `notes.id = ?`, id)
	v, ok, err := scanViewed(q.QueryRowContext(ctx, query, args...), viewerID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !ok) {
		return Viewed{}, ErrNotFound
	}
	return v, err
}

// sharedNoteCond matches the notes shared with the viewer, on their own or
// through a category. It takes the viewer's ID twice and needs
// sharedCategoriesCTE.
const sharedNoteCond = `(notes.id IN (SELECT s.note_id FROM shares s WHERE s.note_id IS NOT NULL AND ` + viewerShare + `)
	OR notes.category_id IN (SELECT id FROM shared_cats))`

// ViewedNotes returns the viewer's own notes and, with includeShared, the
// notes shared with them, on their own or through a category, last changed
// first, then by ID.
func (s *Store) ViewedNotes(ctx context.Context, viewerID string, includeShared bool) ([]Viewed, error) {
	cond, args := `notes.user_id = ?`, []any{viewerID}
	if includeShared {
		cond = `(notes.user_id = ? OR ` + sharedNoteCond + `)`
		args = append(args, viewerID, viewerID)
	}
	return s.viewedWhere(ctx, viewerID, cond, args...)
}

// SharedWith returns only the notes of others shared with the viewer, on
// their own or through a category, as ViewedNotes returns them.
func (s *Store) SharedWith(ctx context.Context, viewerID string) ([]Viewed, error) {
	if viewerID == "" {
		return []Viewed{}, nil
	}
	return s.viewedWhere(ctx, viewerID, `notes.user_id <> ? AND `+sharedNoteCond, viewerID, viewerID, viewerID)
}

func (s *Store) viewedWhere(ctx context.Context, viewerID, cond string, args ...any) ([]Viewed, error) {
	query, all := viewQuery(viewerID, cond, args...)
	rows, err := s.DB.QueryContext(ctx, query, all...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Viewed{}
	for rows.Next() {
		v, ok, err := scanViewed(rows, viewerID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, v)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortViewed(out)
	return out, nil
}

func sortViewed(list []Viewed) {
	sort.SliceStable(list, func(i, j int) bool {
		if !list[i].UpdatedAt.Equal(list[j].UpdatedAt) {
			return list[i].UpdatedAt.After(list[j].UpdatedAt)
		}
		return list[i].ID < list[j].ID
	})
}

// SetFlags sets the viewer's own pinned and archived flags of a note shared
// with them; nil flags stay as they are. It doesn't change the note. The
// caller checks the viewer's access first.
func (s *Store) SetFlags(ctx context.Context, viewerID, id string, pinned, archived *bool) error {
	return setFlags(ctx, s.DB, viewerID, id, pinned, archived)
}

func setFlags(ctx context.Context, q db.Querier, viewerID, id string, pinned, archived *bool) error {
	if pinned == nil && archived == nil {
		return nil
	}
	p, a := flagArg(pinned), flagArg(archived)
	_, err := q.ExecContext(ctx,
		`INSERT INTO note_flags (note_id, user_id, pinned, archived) VALUES (?, ?, COALESCE(?, 0), COALESCE(?, 0))
		 ON CONFLICT (note_id, user_id) DO UPDATE SET pinned = COALESCE(?, pinned), archived = COALESCE(?, archived)`,
		id, viewerID, p, a, p, a)
	return err
}

func flagArg(flag *bool) any {
	if flag == nil {
		return nil
	}
	return *flag
}
