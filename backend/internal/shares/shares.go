// Package shares stores who a resource is shared with and answers what is
// shared with a user. Dashboards, favourite folders, notes, note categories
// and todo projects can be shared. The
// stores of the shared resources stay scoped to their owner.
package shares

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"boardly/internal/db"
	"boardly/internal/notes"
)

// Levels of access.
const (
	LevelRead = "read"
	LevelEdit = "edit"
)

// Kind is the type of a shared resource, as it appears in the API's paths.
type Kind string

// Kinds of shared resources.
const (
	KindDashboard Kind = "dashboard"
	KindFolder    Kind = "folder"
	KindNote      Kind = "note"
	KindCategory  Kind = "category"
	KindProject   Kind = "project"
)

// ParseKind returns the kind with that name, or false for any other.
func ParseKind(name string) (Kind, bool) {
	switch k := Kind(name); k {
	case KindDashboard, KindFolder, KindNote, KindCategory, KindProject:
		return k, true
	}
	return "", false
}

// Column is the column of shares and invitations that refers to the kind's
// resource. The names are constants, never user input.
func (k Kind) Column() string {
	switch k {
	case KindFolder:
		return "favourite_folder_id"
	case KindNote:
		return "note_id"
	case KindCategory:
		return "note_category_id"
	case KindProject:
		return "todo_project_id"
	}
	return "dashboard_id"
}

// ValidLevel reports whether level can be given.
func ValidLevel(level string) bool {
	return level == LevelRead || level == LevelEdit
}

// Errors returned by the store.
var (
	// ErrNotFound means the resource isn't the user's, or the share doesn't exist.
	ErrNotFound = errors.New("share not found")
	// ErrRoot means the folder is the root folder of a tree, which can't be shared.
	ErrRoot = errors.New("cannot share the root folder")
	// ErrInvalidLevel is returned for any level other than read and edit.
	ErrInvalidLevel = errors.New("invalid share level")
	// ErrGroupNotFound means the group doesn't exist or the owner isn't in it.
	ErrGroupNotFound = errors.New("group not found")
	// ErrAlreadyShared means the dashboard is already shared with the group.
	ErrAlreadyShared = errors.New("already shared")
)

// User is a person with access. It never contains an email address.
type User struct {
	ID   string  `json:"id"`
	Slug string  `json:"slug"`
	Name *string `json:"name"`
}

// Group is a group with access.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Share is an entry of a resource's access list: User or Group is set.
type Share struct {
	ID    string `json:"id"`
	Level string `json:"level"`
	User  *User  `json:"user,omitempty"`
	Group *Group `json:"group,omitempty"`
}

// SharedFolder is a favourite folder shared with a user.
type SharedFolder struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OwnerSlug string `json:"ownerSlug"`
	// OwnerName is the owner's name, or their slug when they have none.
	OwnerName string `json:"ownerName"`
	Level     string `json:"level"`
}

// SharedNote is a note shared with a user.
type SharedNote struct {
	ID    string  `json:"id"`
	Title *string `json:"title"`
	// FirstLine is the first line of text of its content, cut off after
	// notes.MaxFirstLine characters, or nil when it has no text.
	FirstLine *string `json:"firstLine"`
	OwnerSlug string  `json:"ownerSlug"`
	// OwnerName is the owner's name, or their slug when they have none.
	OwnerName string `json:"ownerName"`
	Level     string `json:"level"`
}

// SharedCategory is a note category shared with a user.
type SharedCategory struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Icon      *notes.Icon `json:"icon"`
	Color     *string     `json:"color"`
	OwnerSlug string      `json:"ownerSlug"`
	// OwnerName is the owner's name, or their slug when they have none.
	OwnerName string `json:"ownerName"`
	Level     string `json:"level"`
}

// SharedProject is a todo project shared with a user.
type SharedProject struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Color     *string `json:"color"`
	OwnerSlug string  `json:"ownerSlug"`
	// OwnerName is the owner's name, or their slug when they have none.
	OwnerName string `json:"ownerName"`
	Level     string `json:"level"`
}

// SharedDashboard is a dashboard shared with a user.
type SharedDashboard struct {
	OwnerSlug string `json:"ownerSlug"`
	// OwnerName is the owner's name, or their slug when they have none.
	OwnerName string `json:"ownerName"`
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Level     string `json:"level"`
}

// Store reads and writes shares.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// NewStore returns a store that uses the real clock.
func NewStore(database *sql.DB) *Store {
	return &Store{DB: database, Now: time.Now}
}

// RequireOwner returns ErrNotFound unless the resource of the kind belongs to
// the owner. A folder has to be one of the owner's folders other than the
// root, which returns ErrRoot; a link returns ErrNotFound.
func RequireOwner(ctx context.Context, q db.Querier, kind Kind, ownerID, id string) error {
	if kind == KindFolder {
		var root bool
		err := q.QueryRowContext(ctx,
			`SELECT parent_id IS NULL FROM favourite_nodes WHERE id = ? AND user_id = ? AND kind = 'folder'`, id, ownerID).Scan(&root)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err == nil && root {
			return ErrRoot
		}
		return err
	}
	table := "dashboards"
	switch kind {
	case KindNote:
		table = "notes"
	case KindCategory:
		table = "note_categories"
	case KindProject:
		table = "todo_projects"
	}
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id = ? AND user_id = ?`, id, ownerID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// List returns the shares of one of the owner's resources: people before
// groups, each by name, ignoring case.
func (s *Store) List(ctx context.Context, kind Kind, ownerID, id string) ([]Share, error) {
	if err := RequireOwner(ctx, s.DB, kind, ownerID, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx,
		`SELECT s.id, s.level, u.id, u.slug, u.name, g.id, g.name
		 FROM shares s
		 LEFT JOIN users u ON u.id = s.user_id
		 LEFT JOIN user_groups g ON g.id = s.group_id
		 WHERE s.`+kind.Column()+` = ?
		 ORDER BY s.group_id IS NOT NULL, COALESCE(u.name, u.slug, g.name) COLLATE NOCASE, s.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var sh Share
		var userID, userSlug, groupID, groupName sql.NullString
		var userName *string
		if err := rows.Scan(&sh.ID, &sh.Level, &userID, &userSlug, &userName, &groupID, &groupName); err != nil {
			return nil, err
		}
		if userID.Valid {
			sh.User = &User{ID: userID.String, Slug: userSlug.String, Name: userName}
		}
		if groupID.Valid {
			sh.Group = &Group{ID: groupID.String, Name: groupName.String}
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// ShareWithGroup shares one of the owner's resources with a group they
// belong to.
func (s *Store) ShareWithGroup(ctx context.Context, kind Kind, ownerID, id, groupID, level string) (Share, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Share{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := RequireOwner(ctx, tx, kind, ownerID, id); err != nil {
		return Share{}, err
	}
	if !ValidLevel(level) {
		return Share{}, ErrInvalidLevel
	}
	var name string
	err = tx.QueryRowContext(ctx,
		`SELECT g.name FROM user_groups g JOIN user_group_members m ON m.group_id = g.id
		 WHERE g.id = ? AND m.user_id = ?`, groupID, ownerID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return Share{}, ErrGroupNotFound
	}
	if err != nil {
		return Share{}, err
	}
	shareID := uuid.NewString()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO shares (id, owner_id, `+kind.Column()+`, group_id, level, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		shareID, ownerID, id, groupID, level, db.FormatTime(s.Now()))
	if db.IsUniqueViolation(err) {
		return Share{}, ErrAlreadyShared
	}
	if err != nil {
		return Share{}, err
	}
	if err := tx.Commit(); err != nil {
		return Share{}, err
	}
	return Share{ID: shareID, Level: level, Group: &Group{ID: groupID, Name: name}}, nil
}

// SetLevel changes the level of a share of one of the owner's resources.
func (s *Store) SetLevel(ctx context.Context, kind Kind, ownerID, id, shareID, level string) (Share, error) {
	if err := RequireOwner(ctx, s.DB, kind, ownerID, id); err != nil {
		return Share{}, err
	}
	if !ValidLevel(level) {
		return Share{}, ErrInvalidLevel
	}
	res, err := s.DB.ExecContext(ctx,
		`UPDATE shares SET level = ? WHERE id = ? AND `+kind.Column()+` = ? AND owner_id = ?`, level, shareID, id, ownerID)
	if err != nil {
		return Share{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return Share{}, err
	} else if n == 0 {
		return Share{}, ErrNotFound
	}
	list, err := s.List(ctx, kind, ownerID, id)
	if err != nil {
		return Share{}, err
	}
	for _, sh := range list {
		if sh.ID == shareID {
			return sh, nil
		}
	}
	return Share{}, ErrNotFound
}

// Remove deletes a share of one of the owner's resources.
func (s *Store) Remove(ctx context.Context, kind Kind, ownerID, id, shareID string) error {
	res, err := s.DB.ExecContext(ctx,
		`DELETE FROM shares WHERE id = ? AND `+kind.Column()+` = ? AND owner_id = ?`, shareID, id, ownerID)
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

// SharedWithMe returns the dashboards shared with the user, directly or
// through a group, each once, sorted by title, ignoring case, then by owner
// slug. It leaves out the user's own dashboards and those of accounts
// scheduled for deletion.
func (s *Store) SharedWithMe(ctx context.Context, userID string) ([]SharedDashboard, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT o.slug, COALESCE(o.name, o.slug), d.slug, d.title,
		   CASE WHEN MAX(sh.level = 'edit') = 1 THEN 'edit' ELSE 'read' END
		 FROM shares sh
		 JOIN dashboards d ON d.id = sh.dashboard_id
		 JOIN users o ON o.id = d.user_id
		 WHERE d.user_id <> ? AND o.delete_after IS NULL
		   AND (sh.user_id = ? OR sh.group_id IN (SELECT group_id FROM user_group_members WHERE user_id = ?))
		 GROUP BY d.id
		 ORDER BY d.title COLLATE NOCASE, o.slug`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedDashboard{}
	for rows.Next() {
		var d SharedDashboard
		if err := rows.Scan(&d.OwnerSlug, &d.OwnerName, &d.Slug, &d.Title, &d.Level); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SharedFolders returns the favourite folders shared with the user, directly
// or through a group, each once with the user's highest level on it, sorted
// by name, ignoring case, then by owner slug. A folder below another shared
// folder is only listed when the user's level on it is higher than on the
// folders above it. It leaves out the user's own folders and those of
// accounts scheduled for deletion.
func (s *Store) SharedFolders(ctx context.Context, userID string) ([]SharedFolder, error) {
	rows, err := s.DB.QueryContext(ctx,
		`WITH RECURSIVE mine (id, edit) AS (
			SELECT s.favourite_folder_id, MAX(s.level = 'edit') FROM shares s
			WHERE s.favourite_folder_id IS NOT NULL
			  AND (s.user_id = ? OR s.group_id IN (SELECT group_id FROM user_group_members WHERE user_id = ?))
			GROUP BY s.favourite_folder_id
		 ),
		 up (start, id) AS (
			SELECT n.id, n.parent_id FROM favourite_nodes n JOIN mine ON mine.id = n.id WHERE n.parent_id IS NOT NULL
			UNION ALL
			SELECT up.start, n.parent_id FROM favourite_nodes n JOIN up ON n.id = up.id WHERE n.parent_id IS NOT NULL
		 ),
		 above (id, edit) AS (
			SELECT up.start, MAX(mine.edit) FROM up JOIN mine ON mine.id = up.id GROUP BY up.start
		 )
		 SELECT f.id, f.title, o.slug, COALESCE(o.name, o.slug), CASE WHEN mine.edit = 1 THEN 'edit' ELSE 'read' END
		 FROM mine
		 JOIN favourite_nodes f ON f.id = mine.id
		 JOIN users o ON o.id = f.user_id
		 LEFT JOIN above ON above.id = mine.id
		 WHERE f.user_id <> ? AND o.delete_after IS NULL AND (above.id IS NULL OR (mine.edit = 1 AND above.edit = 0))
		 ORDER BY f.title COLLATE NOCASE, o.slug`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedFolder{}
	for rows.Next() {
		var f SharedFolder
		if err := rows.Scan(&f.ID, &f.Name, &f.OwnerSlug, &f.OwnerName, &f.Level); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SharedCategories returns the note categories shared with the user,
// directly or through a group, each once with the user's highest level on
// it, sorted by title, ignoring case, then by owner slug. A category below
// another shared category is only listed when the user's level on it is
// higher than on the categories above it. It leaves out the user's own
// categories and those of accounts scheduled for deletion.
func (s *Store) SharedCategories(ctx context.Context, userID string) ([]SharedCategory, error) {
	rows, err := s.DB.QueryContext(ctx,
		`WITH RECURSIVE mine (id, edit) AS (
			SELECT s.note_category_id, MAX(s.level = 'edit') FROM shares s
			WHERE s.note_category_id IS NOT NULL
			  AND (s.user_id = ? OR s.group_id IN (SELECT group_id FROM user_group_members WHERE user_id = ?))
			GROUP BY s.note_category_id
		 ),
		 up (start, id) AS (
			SELECT c.id, c.parent_id FROM note_categories c JOIN mine ON mine.id = c.id WHERE c.parent_id IS NOT NULL
			UNION ALL
			SELECT up.start, c.parent_id FROM note_categories c JOIN up ON c.id = up.id WHERE c.parent_id IS NOT NULL
		 ),
		 above (id, edit) AS (
			SELECT up.start, MAX(mine.edit) FROM up JOIN mine ON mine.id = up.id GROUP BY up.start
		 )
		 SELECT c.id, c.title, c.icon_symbol, c.icon_image_id, c.color, o.slug, COALESCE(o.name, o.slug),
		   CASE WHEN mine.edit = 1 THEN 'edit' ELSE 'read' END
		 FROM mine
		 JOIN note_categories c ON c.id = mine.id
		 JOIN users o ON o.id = c.user_id
		 LEFT JOIN above ON above.id = mine.id
		 WHERE c.user_id <> ? AND o.delete_after IS NULL AND (above.id IS NULL OR (mine.edit = 1 AND above.edit = 0))
		 ORDER BY c.title COLLATE NOCASE, o.slug`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedCategory{}
	for rows.Next() {
		var c SharedCategory
		var symbol, imageID *string
		if err := rows.Scan(&c.ID, &c.Title, &symbol, &imageID, &c.Color, &c.OwnerSlug, &c.OwnerName, &c.Level); err != nil {
			return nil, err
		}
		c.Icon = notes.IconOf(symbol, imageID)
		out = append(out, c)
	}
	return out, rows.Err()
}

// SharedProjects returns the todo projects shared with the user, directly
// or through a group, each once with the user's highest level on it, sorted
// by title, ignoring case, then by owner slug. A project below another
// shared project is only listed when the user's level on it is higher than
// on the projects above it. It leaves out the user's own projects and those
// of accounts scheduled for deletion.
func (s *Store) SharedProjects(ctx context.Context, userID string) ([]SharedProject, error) {
	rows, err := s.DB.QueryContext(ctx,
		`WITH RECURSIVE mine (id, edit) AS (
			SELECT s.todo_project_id, MAX(s.level = 'edit') FROM shares s
			WHERE s.todo_project_id IS NOT NULL
			  AND (s.user_id = ? OR s.group_id IN (SELECT group_id FROM user_group_members WHERE user_id = ?))
			GROUP BY s.todo_project_id
		 ),
		 up (start, id) AS (
			SELECT p.id, p.parent_id FROM todo_projects p JOIN mine ON mine.id = p.id WHERE p.parent_id IS NOT NULL
			UNION ALL
			SELECT up.start, p.parent_id FROM todo_projects p JOIN up ON p.id = up.id WHERE p.parent_id IS NOT NULL
		 ),
		 above (id, edit) AS (
			SELECT up.start, MAX(mine.edit) FROM up JOIN mine ON mine.id = up.id GROUP BY up.start
		 )
		 SELECT p.id, p.title, p.color, o.slug, COALESCE(o.name, o.slug),
		   CASE WHEN mine.edit = 1 THEN 'edit' ELSE 'read' END
		 FROM mine
		 JOIN todo_projects p ON p.id = mine.id
		 JOIN users o ON o.id = p.user_id
		 LEFT JOIN above ON above.id = mine.id
		 WHERE p.user_id <> ? AND o.delete_after IS NULL AND (above.id IS NULL OR (mine.edit = 1 AND above.edit = 0))
		 ORDER BY p.title COLLATE NOCASE, o.slug`, userID, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedProject{}
	for rows.Next() {
		var p SharedProject
		if err := rows.Scan(&p.ID, &p.Title, &p.Color, &p.OwnerSlug, &p.OwnerName, &p.Level); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SharedNotes returns the notes shared with the user, directly or through a
// group, each once with the user's highest level on it, sorted by title,
// else first line, ignoring case, then by owner slug. Notes with neither
// come last. A note in a category shared with the user is only listed when
// the user's level on the note is higher than on its category. It leaves
// out the user's own notes and those of accounts scheduled for deletion.
func (s *Store) SharedNotes(ctx context.Context, userID string) ([]SharedNote, error) {
	cte, args := notes.SharedCategoriesCTE(userID)
	rows, err := s.DB.QueryContext(ctx, cte+
		`SELECT n.id, n.title, n.content, o.slug, COALESCE(o.name, o.slug),
		   CASE WHEN MAX(sh.level = 'edit') = 1 THEN 'edit' ELSE 'read' END
		 FROM shares sh
		 JOIN notes n ON n.id = sh.note_id
		 JOIN users o ON o.id = n.user_id
		 LEFT JOIN shared_cats ON shared_cats.id = n.category_id
		 WHERE n.user_id <> ? AND o.delete_after IS NULL
		   AND (sh.user_id = ? OR sh.group_id IN (SELECT group_id FROM user_group_members WHERE user_id = ?))
		 GROUP BY n.id
		 HAVING MAX(shared_cats.edit) IS NULL OR (MAX(sh.level = 'edit') = 1 AND MAX(shared_cats.edit) = 0)`,
		append(args, userID, userID, userID)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SharedNote{}
	for rows.Next() {
		var n SharedNote
		var content string
		if err := rows.Scan(&n.ID, &n.Title, &content, &n.OwnerSlug, &n.OwnerName, &n.Level); err != nil {
			return nil, err
		}
		var d notes.Doc
		if err := json.Unmarshal([]byte(content), &d); err != nil {
			return nil, err
		}
		n.FirstLine = notes.DisplayTitle(notes.Note{Content: d})
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortKey := func(n SharedNote) string {
		switch {
		case n.Title != nil:
			return strings.ToLower(*n.Title)
		case n.FirstLine != nil:
			return strings.ToLower(*n.FirstLine)
		}
		return "\uffff"
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := sortKey(out[i]), sortKey(out[j])
		if a != b {
			return a < b
		}
		return out[i].OwnerSlug < out[j].OwnerSlug
	})
	return out, nil
}
