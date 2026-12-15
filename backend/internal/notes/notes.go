// Package notes stores each user's notes and note categories. A note's
// content is a JSON document of its own format (see doc.go).
package notes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// MaxNoteTitle bounds a note's title, in characters after trimming.
const MaxNoteTitle = 200

// Errors of the store. ErrInvalidDocument is in doc.go.
var (
	ErrNotFound        = errors.New("not found")
	ErrInvalidTitle    = errors.New("invalid title")
	ErrInvalidIcon     = errors.New("invalid icon")
	ErrInvalidColor    = errors.New("invalid color")
	ErrInvalidCategory = errors.New("invalid category")
	ErrInvalidParent   = errors.New("invalid parent")
	ErrVersionConflict = errors.New("version conflict")
)

// Store keeps notes and note categories.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// NewStore returns a store that uses the real clock.
func NewStore(database *sql.DB) *Store {
	return &Store{DB: database, Now: time.Now}
}

// Note is a note as the API exposes it.
type Note struct {
	ID         string    `json:"id"`
	Title      *string   `json:"title"`
	Icon       *Icon     `json:"icon"`
	Color      *string   `json:"color"`
	CategoryID *string   `json:"categoryId"`
	Content    Doc       `json:"content"`
	Pinned     bool      `json:"pinned"`
	Archived   bool      `json:"archived"`
	Version    int       `json:"version"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	// Attachments are the attachments the content contains, each once, in
	// the order they first appear (see attachments.go).
	Attachments []NoteAttachment `json:"attachments"`
	// OwnerID and Level are set by the scoped reads of connected apps: the
	// note's owner and the token owner's level on it.
	OwnerID string `json:"-"`
	Level   Level  `json:"-"`
}

// NewNote is the input of CreateNote. A nil Content is an empty document. A
// zero CreatedAt, or one in the future, means now; the time of last change is
// always now.
type NewNote struct {
	Title      *string
	Icon       *Icon
	Color      *string
	CategoryID *string
	Content    json.RawMessage
	Pinned     bool
	Archived   bool
	CreatedAt  time.Time
	// CreatedBy is who creates the note; empty is its owner.
	CreatedBy string
}

// NotePatch lists the fields to change; nil fields stay as they are, and a
// nil inner pointer clears the field.
type NotePatch struct {
	Title      **string
	Icon       **Icon
	Color      **string
	CategoryID **string
	Content    json.RawMessage
	Pinned     *bool
	Archived   *bool
}

func (p NotePatch) empty() bool {
	return p.Title == nil && p.Icon == nil && p.Color == nil && p.CategoryID == nil && p.Content == nil &&
		p.Pinned == nil && p.Archived == nil
}

// normalizeNoteTitle trims a title; empty ones become nil and too long ones
// return ErrInvalidTitle.
func normalizeNoteTitle(title *string) (*string, error) {
	if title == nil {
		return nil, nil
	}
	t := strings.TrimSpace(*title)
	if utf8.RuneCountInString(t) > MaxNoteTitle {
		return nil, ErrInvalidTitle
	}
	if t == "" {
		return nil, nil
	}
	return &t, nil
}

const noteColumns = `id, title, icon_symbol, icon_image_id, color, category_id, content, pinned, archived, version, created_at, updated_at, ` + noteAttachmentsColumn

// scanNote reads noteColumns, followed by the extra columns into extra.
func scanNote(row interface{ Scan(...any) error }, extra ...any) (Note, error) {
	var n Note
	var symbol, imageID *string
	var content, created, updated, attachments string
	dst := append([]any{&n.ID, &n.Title, &symbol, &imageID, &n.Color, &n.CategoryID, &content, &n.Pinned, &n.Archived, &n.Version, &created, &updated, &attachments}, extra...)
	if err := row.Scan(dst...); err != nil {
		return Note{}, err
	}
	if err := scanNoteAttachments(attachments, &n); err != nil {
		return Note{}, err
	}
	n.Icon = iconOf(symbol, imageID)
	if err := json.Unmarshal([]byte(content), &n.Content); err != nil {
		return Note{}, err
	}
	var err error
	if n.CreatedAt, err = db.ParseTime(created); err != nil {
		return Note{}, err
	}
	if n.UpdatedAt, err = db.ParseTime(updated); err != nil {
		return Note{}, err
	}
	return n, nil
}

// Notes returns all of the user's notes, last changed first.
func (s *Store) Notes(ctx context.Context, userID string) ([]Note, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE user_id = ? ORDER BY updated_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// Note returns one of the user's notes, or ErrNotFound.
func (s *Store) Note(ctx context.Context, userID, id string) (Note, error) {
	return note(ctx, s.DB, userID, id)
}

// NotesByID returns those of the user's notes whose ID is among ids, in no
// particular order. Unknown IDs and other users' notes are left out.
func (s *Store) NotesByID(ctx context.Context, userID string, ids []string) ([]Note, error) {
	out := []Note{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, userID)
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE user_id = ? AND id IN (?`+strings.Repeat(`, ?`, len(ids)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func note(ctx context.Context, q db.Querier, userID, id string) (Note, error) {
	n, err := scanNote(q.QueryRowContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, ErrNotFound
	}
	return n, err
}

// checkCategory returns ErrInvalidCategory unless id is nil or one of the
// user's categories.
func checkCategory(ctx context.Context, q db.Querier, userID string, id *string) error {
	if id == nil {
		return nil
	}
	if _, err := category(ctx, q, userID, *id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidCategory
		}
		return err
	}
	return nil
}

// parseContent validates a document; nil is an empty one. It returns the
// document and its JSON form.
func parseContent(raw json.RawMessage) (Doc, string, error) {
	d := EmptyDoc()
	if raw != nil {
		var err error
		if d, err = ParseDoc(raw); err != nil {
			return Doc{}, "", err
		}
	}
	b, err := json.Marshal(d)
	return d, string(b), err
}

// CreateNote adds a note with version 1. Errors are ErrInvalidTitle,
// ErrInvalidIcon, ErrInvalidColor, ErrInvalidCategory and
// ErrInvalidDocument.
func (s *Store) CreateNote(ctx context.Context, userID string, n NewNote) (Note, error) {
	title, err := normalizeNoteTitle(n.Title)
	if err != nil {
		return Note{}, err
	}
	if err := checkColor(n.Color); err != nil {
		return Note{}, err
	}
	doc, content, err := parseContent(n.Content)
	if err != nil {
		return Note{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Note{}, err
	}
	defer func() { _ = tx.Rollback() }()
	symbol, imageID, err := checkIcon(ctx, tx, userID, n.Icon)
	if err != nil {
		return Note{}, err
	}
	if err := checkCategory(ctx, tx, userID, n.CategoryID); err != nil {
		return Note{}, err
	}
	id := uuid.NewString()
	nowTime := s.Now()
	createdAt := n.CreatedAt
	if createdAt.IsZero() || createdAt.After(nowTime) {
		createdAt = nowTime
	}
	now := db.FormatTime(nowTime)
	createdBy := n.CreatedBy
	if createdBy == "" {
		createdBy = userID
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO notes (id, user_id, created_by, category_id, title, icon_symbol, icon_image_id, color, content, pinned, archived, version, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		id, userID, createdBy, n.CategoryID, title, symbol, imageID, n.Color, content, n.Pinned, n.Archived, db.FormatTime(createdAt), now,
	); err != nil {
		return Note{}, err
	}
	if err := setAttachments(ctx, tx, userID, id, doc); err != nil {
		return Note{}, err
	}
	created, err := note(ctx, tx, userID, id)
	if err != nil {
		return Note{}, err
	}
	return created, tx.Commit()
}

// UpdateNote saves a change based on the given version, as SaveNote does
// with an English conflict marker.
func (s *Store) UpdateNote(ctx context.Context, userID, id string, version int, p NotePatch) (Note, error) {
	n, _, err := s.SaveNote(ctx, userID, id, Base{Version: version}, p, MergeMarkerEnglish)
	return n, err
}

// KeptVersions is how many earlier versions of a note are kept as bases for
// merging.
const KeptVersions = 50

// Conflict markers, the paragraph between both versions of a conflict.
const (
	MergeMarkerEnglish = "Conflicting edit – both versions kept:"
	MergeMarkerGerman  = "Widersprüchliche Änderung – beide Fassungen behalten:"
)

// Merge says how a save was applied: MergeNone when it was based on the
// current version, MergeClean or MergeConflicts when it was merged.
type Merge string

const (
	MergeNone      Merge = ""
	MergeClean     Merge = "clean"
	MergeConflicts Merge = "conflicts"
)

// Base is the version a change is based on. With Sent, it is the content
// that was sent in the merged save that produced Version, if that is kept.
type Base struct {
	Version int
	Sent    bool
}

// SaveNote changes a note, raises its version by one and sets its time of
// last change. A change based on the current version is applied as sent. A
// change based on an earlier, kept version is merged into the current note:
// sent fields replace the current ones, and the content is merged with
// MergeDoc, using marker for conflicts. Any other base returns
// ErrVersionConflict, and the note stays unchanged. A patch without fields
// changes nothing. Other errors are those of CreateNote and ErrNotFound.
func (s *Store) SaveNote(ctx context.Context, userID, id string, base Base, p NotePatch, marker string) (Note, Merge, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Note{}, MergeNone, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := note(ctx, tx, userID, id)
	if err != nil {
		return Note{}, MergeNone, err
	}
	merge := MergeNone
	var sent json.RawMessage
	if base.Version != current.Version || base.Sent {
		baseContent, err := keptContent(ctx, tx, current, base)
		if err != nil {
			return Note{}, MergeNone, err
		}
		if baseContent != nil {
			merge = MergeClean
			if p.Content != nil {
				mine, err := ParseDoc(p.Content)
				if err != nil {
					return Note{}, MergeNone, err
				}
				merged, conflicts := MergeDoc(*baseContent, current.Content, mine, marker)
				if conflicts {
					merge = MergeConflicts
				}
				if sent, err = json.Marshal(mine); err != nil {
					return Note{}, MergeNone, err
				}
				if p.Content, err = json.Marshal(merged); err != nil {
					return Note{}, MergeNone, err
				}
			}
		}
	}
	if p.empty() {
		return current, MergeNone, nil
	}
	if err := keepVersion(ctx, tx, current, sent); err != nil {
		return Note{}, MergeNone, err
	}
	version := current.Version
	sets := []string{"version = version + 1", "updated_at = ?"}
	args := []any{db.FormatTime(s.Now())}
	if p.Title != nil {
		title, err := normalizeNoteTitle(*p.Title)
		if err != nil {
			return Note{}, MergeNone, err
		}
		sets, args = append(sets, "title = ?"), append(args, title)
	}
	if p.Icon != nil {
		symbol, imageID, err := checkIcon(ctx, tx, userID, *p.Icon)
		if err != nil {
			return Note{}, MergeNone, err
		}
		sets, args = append(sets, "icon_symbol = ?", "icon_image_id = ?"), append(args, symbol, imageID)
	}
	if p.Color != nil {
		if err := checkColor(*p.Color); err != nil {
			return Note{}, MergeNone, err
		}
		sets, args = append(sets, "color = ?"), append(args, *p.Color)
	}
	if p.CategoryID != nil {
		if err := checkCategory(ctx, tx, userID, *p.CategoryID); err != nil {
			return Note{}, MergeNone, err
		}
		// The resource name for CalDAV stays, unless another note of the
		// target category has it.
		var davName string
		if err := tx.QueryRowContext(ctx, `SELECT dav_name FROM notes WHERE id = ?`, id).Scan(&davName); err != nil {
			return Note{}, MergeNone, err
		}
		if davName, err = freeDavName(ctx, tx, userID, *p.CategoryID, id, davName); err != nil {
			return Note{}, MergeNone, err
		}
		sets, args = append(sets, "category_id = ?", "dav_name = ?"), append(args, *p.CategoryID, davName)
	}
	if p.Content != nil {
		doc, content, err := parseContent(p.Content)
		if err != nil {
			return Note{}, MergeNone, err
		}
		if err := setAttachments(ctx, tx, userID, id, doc); err != nil {
			return Note{}, MergeNone, err
		}
		sets, args = append(sets, "content = ?"), append(args, content)
	}
	if p.Pinned != nil {
		sets, args = append(sets, "pinned = ?"), append(args, *p.Pinned)
	}
	if p.Archived != nil {
		sets, args = append(sets, "archived = ?"), append(args, *p.Archived)
	}
	args = append(args, id, userID, version)
	res, err := tx.ExecContext(ctx,
		`UPDATE notes SET `+strings.Join(sets, ", ")+` WHERE id = ? AND user_id = ? AND version = ?`, args...)
	if err != nil {
		return Note{}, MergeNone, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return Note{}, MergeNone, err
	} else if n == 0 {
		return Note{}, MergeNone, ErrVersionConflict
	}
	updated, err := note(ctx, tx, userID, id)
	if err != nil {
		return Note{}, MergeNone, err
	}
	return updated, merge, tx.Commit()
}

// keptContent returns the content of the given base, or nil when the base is
// the current version without sent content. A base that is neither current
// nor kept returns ErrVersionConflict.
func keptContent(ctx context.Context, q db.Querier, current Note, base Base) (*Doc, error) {
	if base.Version > current.Version || base.Version < 1 {
		return nil, ErrVersionConflict
	}
	query := `SELECT content FROM note_revisions WHERE note_id = ? AND version = ? AND sent = 0`
	if base.Sent {
		// The sent content if kept, otherwise the version itself.
		query = `SELECT content FROM note_revisions WHERE note_id = ? AND version = ? ORDER BY sent DESC LIMIT 1`
	}
	var raw string
	err := q.QueryRowContext(ctx, query, current.ID, base.Version).Scan(&raw)
	switch {
	case errors.Is(err, sql.ErrNoRows) && base.Version == current.Version:
		return nil, nil
	case errors.Is(err, sql.ErrNoRows):
		return nil, ErrVersionConflict
	case err != nil:
		return nil, err
	}
	var d Doc
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// keepVersion keeps the note's current version as an earlier one before it
// is replaced, with sent, when not nil, as the content the merged save sent
// for the next version. Versions older than the newest KeptVersions go.
func keepVersion(ctx context.Context, q db.Querier, current Note, sent json.RawMessage) error {
	if _, err := q.ExecContext(ctx,
		`INSERT INTO note_revisions (note_id, version, sent, title, icon_symbol, icon_image_id, color, category_id, content, pinned, archived)
		 SELECT id, version, 0, title, icon_symbol, icon_image_id, color, category_id, content, pinned, archived FROM notes WHERE id = ?`,
		current.ID); err != nil {
		return err
	}
	if sent != nil {
		if _, err := q.ExecContext(ctx,
			`INSERT INTO note_revisions (note_id, version, sent, content) VALUES (?, ?, 1, ?)`,
			current.ID, current.Version+1, string(sent)); err != nil {
			return err
		}
	}
	_, err := q.ExecContext(ctx, `DELETE FROM note_revisions WHERE note_id = ? AND version <= ?`,
		current.ID, current.Version-KeptVersions)
	return err
}

// DeleteNote deletes one of the user's notes, or returns ErrNotFound.
func (s *Store) DeleteNote(ctx context.Context, userID, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM notes WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}
