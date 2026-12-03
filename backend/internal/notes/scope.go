package notes

import (
	"context"
	"database/sql"
	"errors"
)

// ScopeMode is which of a user's notes a connected app sees.
type ScopeMode string

// Scope modes, matching the note scopes of app tokens.
const (
	ScopeAll      ScopeMode = "all"
	ScopeCategory ScopeMode = "category"
	ScopeNone     ScopeMode = "none"
)

// Scope is the part of a user's notes a connected app sees: all of them,
// those in CategoryID and its subcategories at every depth, or none.
type Scope struct {
	UserID     string
	Mode       ScopeMode
	CategoryID string
	// IncludeShared adds the notes shared with the user, with the user's
	// own flags, whatever the mode.
	IncludeShared bool
}

// scopeQuery returns the condition and arguments that limit notes to the
// scope, or ok false when it holds none.
func scopeQuery(sc Scope) (cond string, args []any, ok bool) {
	switch sc.Mode {
	case ScopeAll:
		return `user_id = ?`, []any{sc.UserID}, true
	case ScopeCategory:
		sub, subArgs := subtreeQuery(sc.UserID, sc.CategoryID)
		return `user_id = ? AND ` + sub, append([]any{sc.UserID}, subArgs...), true
	}
	return "", nil, false
}

// subtreeQuery returns the condition and arguments that limit notes to the
// category id of the user and its subcategories at every depth.
func subtreeQuery(userID, id string) (cond string, args []any) {
	return `category_id IN (
			WITH RECURSIVE sub (id) AS (
				SELECT id FROM note_categories WHERE id = ? AND user_id = ?
				UNION ALL SELECT c.id FROM note_categories c JOIN sub ON c.parent_id = sub.id
			) SELECT id FROM sub)`, []any{id, userID}
}

// ScopedNotes returns the notes in the scope, last changed first. Each note
// has OwnerID and Level set.
func (s *Store) ScopedNotes(ctx context.Context, sc Scope) ([]Note, error) {
	own, err := s.ownScopedNotes(ctx, sc)
	if err != nil || !sc.IncludeShared {
		return own, err
	}
	viewed, err := s.ViewedNotes(ctx, sc.UserID, true)
	if err != nil {
		return nil, err
	}
	all := make([]Viewed, 0, len(own)+len(viewed))
	for _, n := range own {
		all = append(all, Viewed{Note: n})
	}
	for _, v := range viewed {
		if v.Level != LevelOwner {
			all = append(all, v)
		}
	}
	sortViewed(all)
	out := make([]Note, len(all))
	for i, v := range all {
		out[i] = v.Note
	}
	return out, nil
}

func (s *Store) ownScopedNotes(ctx context.Context, sc Scope) ([]Note, error) {
	cond, args, ok := scopeQuery(sc)
	if !ok {
		return []Note{}, nil
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+noteColumns+` FROM notes WHERE `+cond+` ORDER BY updated_at DESC, id`, args...)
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
		n.OwnerID, n.Level = sc.UserID, LevelOwner
		out = append(out, n)
	}
	return out, rows.Err()
}

// ScopedNote returns the note id if it is in the scope, with OwnerID and
// Level set, or ErrNotFound.
func (s *Store) ScopedNote(ctx context.Context, sc Scope, id string) (Note, error) {
	cond, args, ok := scopeQuery(sc)
	if ok {
		n, err := scanNote(s.DB.QueryRowContext(ctx,
			`SELECT `+noteColumns+` FROM notes WHERE id = ? AND `+cond, append([]any{id}, args...)...))
		if err == nil {
			n.OwnerID, n.Level = sc.UserID, LevelOwner
			return n, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Note{}, err
		}
	}
	if sc.IncludeShared {
		if v, err := s.View(ctx, sc.UserID, id); err == nil && v.Level != LevelOwner {
			return v.Note, nil
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return Note{}, err
		}
	}
	return Note{}, ErrNotFound
}

// OwnerOf returns the owner of a note read in the scope.
func (sc Scope) OwnerOf(n Note) string {
	if n.OwnerID == "" {
		return sc.UserID
	}
	return n.OwnerID
}

// SaveScoped saves a change that a connected app makes to the note n, read
// in the scope, based on version. On a note shared with the token's owner,
// pinned and archived change the owner's own flags, other fields need the
// level edit, and anything else returns ErrNotFound. It returns the note as
// the scope sees it.
func (s *Store) SaveScoped(ctx context.Context, sc Scope, n Note, version int, p NotePatch) (Note, error) {
	if n.Level == LevelOwner || n.Level == "" {
		updated, err := s.UpdateNote(ctx, sc.UserID, n.ID, version, p)
		if err == nil {
			updated.OwnerID, updated.Level = sc.UserID, LevelOwner
		}
		return updated, err
	}
	pinned, archived := p.Pinned, p.Archived
	p.Pinned, p.Archived = nil, nil
	if !p.empty() {
		if !n.Level.CanEdit() || p.CategoryID != nil {
			return Note{}, ErrNotFound
		}
		if _, err := s.UpdateNote(ctx, n.OwnerID, n.ID, version, p); err != nil {
			return Note{}, err
		}
	}
	if err := s.SetFlags(ctx, sc.UserID, n.ID, pinned, archived); err != nil {
		return Note{}, err
	}
	return s.ScopedNote(ctx, sc, n.ID)
}

// DeleteScoped deletes the note n read in the scope. Notes shared with the
// token's owner can't be deleted: they return ErrNotFound.
func (s *Store) DeleteScoped(ctx context.Context, sc Scope, n Note) error {
	if n.Level != LevelOwner && n.Level != "" {
		return ErrNotFound
	}
	return s.DeleteNote(ctx, sc.UserID, n.ID)
}
