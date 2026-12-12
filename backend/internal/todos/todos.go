// Package todos stores each user's todo projects, their sections and todos,
// and the users' preferences for projects. Projects nest up to MaxProjectDepth
// levels and todos up to MaxTodoDepth levels. Every todo carries the project
// and section of its top-level ancestor; the store keeps them in step when a
// subtree moves. A done todo never has an open subtask.
package todos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"boardly/internal/db"
)

// Limits of the todo model.
const (
	// MaxProjectDepth is how deeply projects nest: a top-level project is
	// depth 1.
	MaxProjectDepth = 3
	// MaxTodoDepth is how deeply todos nest: a top-level todo is depth 1.
	MaxTodoDepth = 5
	// MaxProjectTitle and MaxSectionTitle bound titles, in characters after
	// trimming.
	MaxProjectTitle = 200
	MaxSectionTitle = 200
	// MaxTodoTitle bounds a todo's title, in characters after trimming.
	MaxTodoTitle = 500
)

// Errors of the store. Invalid descriptions return notes.ErrInvalidDocument.
var (
	ErrNotFound        = errors.New("not found")
	ErrInvalidProject  = errors.New("invalid project")
	ErrInvalidSection  = errors.New("invalid section")
	ErrInvalidTodo     = errors.New("invalid todo")
	ErrInvalidPosition = errors.New("invalid position")
	ErrVersionConflict = errors.New("version conflict")
	ErrInvalidPrefs    = errors.New("invalid preferences")
	// ErrRecurringTodo means a change of the done state of a recurring todo,
	// which only CalDAV clients may change.
	ErrRecurringTodo = errors.New("recurring todo")
)

// Colors are the colours a project can have: the note palette.
var Colors = map[string]bool{
	"red": true, "orange": true, "yellow": true, "green": true, "teal": true,
	"blue": true, "purple": true, "pink": true, "grey": true,
}

// Store keeps todo projects, sections and todos.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// NewStore returns a store that uses the real clock.
func NewStore(database *sql.DB) *Store {
	return &Store{DB: database, Now: time.Now}
}

func (s *Store) now() string {
	return db.FormatTime(s.Now())
}

// normalizeTitle trims a title and returns invalid when it is empty, longer
// than max characters or, with singleLine, contains a line break.
func normalizeTitle(title string, max int, singleLine bool, invalid error) (string, error) {
	t := strings.TrimSpace(title)
	if t == "" || utf8.RuneCountInString(t) > max {
		return "", invalid
	}
	if singleLine && strings.ContainsAny(t, "\r\n") {
		return "", invalid
	}
	return t, nil
}

func checkPosition(position *int) error {
	if position != nil && *position < 0 {
		return ErrInvalidPosition
	}
	return nil
}

// placeAt orders ids, the siblings without the moved item, with id inserted
// at position (nil or past the end means last) and writes the positions that
// changed. table is the siblings' table.
func placeAt(ctx context.Context, q db.Querier, table string, siblings []string, id string, position *int) error {
	at := len(siblings)
	if position != nil && *position < at {
		at = *position
	}
	ordered := make([]string, 0, len(siblings)+1)
	ordered = append(ordered, siblings[:at]...)
	ordered = append(ordered, id)
	ordered = append(ordered, siblings[at:]...)
	return writePositions(ctx, q, table, ordered)
}

// writePositions sets the position of each of ids to its index.
func writePositions(ctx context.Context, q db.Querier, table string, ids []string) error {
	for i, id := range ids {
		if _, err := q.ExecContext(ctx,
			fmt.Sprintf(`UPDATE %s SET position = ? WHERE id = ? AND position != ?`, table), i, id, i,
		); err != nil {
			return err
		}
	}
	return nil
}

// queryIDs returns the first column of a query's rows.
func queryIDs(ctx context.Context, q db.Querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func without(ids []string, id string) []string {
	out := make([]string, 0, len(ids))
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}

func parseTime(s string) (time.Time, error) {
	return db.ParseTime(s)
}

func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
