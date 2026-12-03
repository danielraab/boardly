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

// Viewed is a note as one viewer sees it: their own, or one shared with them.
// For a shared note, CategoryID is nil, CategoryTitle is the title of the
// owner's category and Pinned and Archived are the viewer's own flags.
type Viewed struct {
	Note
	Owner Person `json:"owner"`
	Level Level  `json:"level"`
	// Shared is true for the owner's note that has at least one share, and
	// always false for others.
	Shared        bool    `json:"shared"`
	CategoryTitle *string `json:"categoryTitle"`
}

// viewerShare matches the shares with a viewer, directly or through one of
// their groups. It takes the viewer's ID twice.
const viewerShare = `(s.user_id = ? OR s.group_id IN (SELECT m.group_id FROM user_group_members m WHERE m.user_id = ?))`

// viewerLevel is 1 when a share with the viewer has the level edit, 0 when
// they only have read, and NULL without a share. It takes the viewer's ID
// twice.
const viewerLevel = `(SELECT MAX(s.level = 'edit') FROM shares s WHERE s.note_id = notes.id AND ` + viewerShare + `)`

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

// Access returns the owner of the note id and the viewer's level on it: the
// owner's, or the highest of the shares with the viewer and their groups. It
// returns ErrNotFound when the note doesn't exist or the viewer has no
// access, also while the owner is scheduled for deletion.
func (s *Store) Access(ctx context.Context, viewerID, id string) (string, Level, error) {
	return access(ctx, s.DB, viewerID, id)
}

func access(ctx context.Context, q db.Querier, viewerID, id string) (string, Level, error) {
	if viewerID == "" {
		return "", "", ErrNotFound
	}
	var ownerID string
	var deleting bool
	var edit sql.NullBool
	err := q.QueryRowContext(ctx,
		`SELECT notes.user_id, o.delete_after IS NOT NULL, `+viewerLevel+`
		 FROM notes JOIN users o ON o.id = notes.user_id WHERE notes.id = ?`,
		viewerID, viewerID, id).Scan(&ownerID, &deleting, &edit)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	level, ok := levelOf(ownerID == viewerID, deleting, edit)
	if !ok {
		return "", "", ErrNotFound
	}
	return ownerID, level, nil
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

// viewColumns follow qualifiedNoteColumns in the queries of viewed notes:
// the owner, whether they are scheduled for deletion, whether the note has a
// share, the viewer's level, their flags and the category's title. They
// take the viewer's ID twice.
const viewColumns = `o.id, o.slug, o.name, o.delete_after IS NOT NULL,
	EXISTS (SELECT 1 FROM shares x WHERE x.note_id = notes.id), ` + viewerLevel + `,
	f.pinned, f.archived, c.title`

// viewJoins join what viewColumns need. They take the viewer's ID once.
const viewJoins = `JOIN users o ON o.id = notes.user_id
	LEFT JOIN note_flags f ON f.note_id = notes.id AND f.user_id = ?
	LEFT JOIN note_categories c ON c.id = notes.category_id`

func scanViewed(row interface{ Scan(...any) error }, viewerID string) (Viewed, bool, error) {
	var v Viewed
	var deleting, hasShares bool
	var edit, pinned, archived sql.NullBool
	var categoryTitle *string
	n, err := scanNote(row, &v.Owner.ID, &v.Owner.Slug, &v.Owner.Name, &deleting, &hasShares, &edit, &pinned, &archived, &categoryTitle)
	if err != nil {
		return Viewed{}, false, err
	}
	v.Note = n
	level, ok := levelOf(v.Owner.ID == viewerID, deleting, edit)
	if !ok {
		return Viewed{}, false, nil
	}
	v.Level = level
	v.Note.OwnerID, v.Note.Level = v.Owner.ID, level
	if level == LevelOwner {
		v.Shared = hasShares
		return v, true, nil
	}
	v.CategoryID = nil
	v.CategoryTitle = categoryTitle
	v.Pinned = pinned.Bool
	v.Archived = archived.Bool
	return v, true, nil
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
	v, ok, err := scanViewed(q.QueryRowContext(ctx,
		`SELECT `+qualifiedNoteColumns+`, `+viewColumns+` FROM notes `+viewJoins+` WHERE notes.id = ?`,
		viewerID, viewerID, viewerID, id), viewerID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !ok) {
		return Viewed{}, ErrNotFound
	}
	return v, err
}

// ViewedNotes returns the viewer's own notes and, with includeShared, the
// notes shared with them, last changed first, then by ID.
func (s *Store) ViewedNotes(ctx context.Context, viewerID string, includeShared bool) ([]Viewed, error) {
	cond, args := `notes.user_id = ?`, []any{viewerID, viewerID, viewerID, viewerID}
	if includeShared {
		cond = `(notes.user_id = ? OR notes.id IN (SELECT s.note_id FROM shares s WHERE s.note_id IS NOT NULL AND ` + viewerShare + `))`
		args = append(args, viewerID, viewerID)
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+qualifiedNoteColumns+`, `+viewColumns+` FROM notes `+viewJoins+` WHERE `+cond, args...)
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
	if pinned == nil && archived == nil {
		return nil
	}
	p, a := flagArg(pinned), flagArg(archived)
	_, err := s.DB.ExecContext(ctx,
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
