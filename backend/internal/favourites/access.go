package favourites

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Level is what a viewer may do with a node of a tree.
type Level int

// Levels, from none to the tree's owner.
const (
	LevelNone Level = iota
	LevelRead
	LevelEdit
	LevelOwner
)

// String returns the level as the API spells it: "read", "edit" or "owner",
// and "" for LevelNone.
func (l Level) String() string {
	switch l {
	case LevelRead:
		return "read"
	case LevelEdit:
		return "edit"
	case LevelOwner:
		return "owner"
	}
	return ""
}

// MarshalText makes a level a JSON string.
func (l Level) MarshalText() ([]byte, error) { return []byte(l.String()), nil }

// UnmarshalText reads a level as MarshalText writes it; anything else is
// LevelNone.
func (l *Level) UnmarshalText(b []byte) error {
	switch string(b) {
	case "read":
		*l = LevelRead
	case "edit":
		*l = LevelEdit
	case "owner":
		*l = LevelOwner
	default:
		*l = LevelNone
	}
	return nil
}

// Access is what a viewer may do with one node, resolved before any store
// operation on a node they don't own: the store is then called with OwnerID.
type Access struct {
	// OwnerID is the user whose tree holds the node.
	OwnerID string
	Kind    Kind
	// Node is the viewer's level on the node, the highest of the shares on it
	// and on every folder above it.
	Node Level
	// Parent is the viewer's level on the node's parent folder. It is
	// LevelNone for the root folder of a tree.
	Parent Level
	// RootID is the topmost folder above or at the node with a share that
	// matches the viewer: the root of what is shared with them. It is empty
	// for the tree's owner.
	RootID string
}

// viewerShare matches the shares with a viewer, directly or through one of
// their groups. It takes the viewer's ID twice.
const viewerShare = `(s.user_id = ? OR s.group_id IN (SELECT m.group_id FROM user_group_members m WHERE m.user_id = ?))`

// Access resolves the viewer's access to the node id. It returns ErrNotFound
// when the node doesn't exist or the viewer has no access to it, also while
// the owner's account is scheduled for deletion. A signed-out viewer ("")
// never has access.
func (s *Store) Access(ctx context.Context, viewerID, id string) (Access, error) {
	if viewerID == "" {
		return Access{}, ErrNotFound
	}
	var a Access
	var parentID sql.NullString
	var deleting bool
	err := s.DB.QueryRowContext(ctx,
		`SELECT n.user_id, n.kind, n.parent_id, u.delete_after IS NOT NULL
		 FROM favourite_nodes n JOIN users u ON u.id = n.user_id WHERE n.id = ?`, id,
	).Scan(&a.OwnerID, &a.Kind, &parentID, &deleting)
	if errors.Is(err, sql.ErrNoRows) {
		return Access{}, ErrNotFound
	}
	if err != nil {
		return Access{}, err
	}
	if a.OwnerID == viewerID {
		a.Node = LevelOwner
		if parentID.Valid {
			a.Parent = LevelOwner
		}
		return a, nil
	}
	if deleting {
		return Access{}, ErrNotFound
	}

	rows, err := s.DB.QueryContext(ctx,
		`WITH RECURSIVE up (id, parent_id, depth) AS (
			SELECT id, parent_id, 0 FROM favourite_nodes WHERE id = ?
			UNION ALL
			SELECT n.id, n.parent_id, up.depth + 1 FROM favourite_nodes n JOIN up ON n.id = up.parent_id
		 )
		 SELECT up.id, up.depth, MAX(s.level = 'edit') FROM up
		 JOIN shares s ON s.favourite_folder_id = up.id
		 WHERE `+viewerShare+`
		 GROUP BY up.id`, id, viewerID, viewerID)
	if err != nil {
		return Access{}, err
	}
	defer rows.Close()
	top := -1
	for rows.Next() {
		var folderID string
		var depth int
		var edit bool
		if err := rows.Scan(&folderID, &depth, &edit); err != nil {
			return Access{}, err
		}
		level := LevelRead
		if edit {
			level = LevelEdit
		}
		a.Node = max(a.Node, level)
		if depth > 0 {
			a.Parent = max(a.Parent, level)
		}
		if depth > top {
			top, a.RootID = depth, folderID
		}
	}
	if err := rows.Err(); err != nil {
		return Access{}, err
	}
	if a.Node == LevelNone {
		return Access{}, ErrNotFound
	}
	return a, nil
}

// Scope returns the scope of what is shared with the viewer around the node:
// the owner's tree below RootID. For the owner it is their whole tree, with
// an empty RootID.
func (a Access) Scope() Scope {
	return Scope{UserID: a.OwnerID, RootID: a.RootID}
}

// CanRead reports whether the viewer may see the node.
func (a Access) CanRead() error {
	if a.Node < LevelRead {
		return ErrNotFound
	}
	return nil
}

// CanEdit reports whether the viewer may add nodes to the folder, or request
// an offline copy of the link.
func (a Access) CanEdit() error {
	if a.Node < LevelEdit {
		return ErrNotFound
	}
	return nil
}

// CanChange reports whether the viewer may rename, re-tag, move or delete
// the node: they need edit access to its parent. The folder an edit share is
// on answers ErrRootImmutable, as the root of an app token's scope does;
// everything else they may not change answers ErrNotFound.
func (a Access) CanChange() error {
	switch {
	case a.Node == LevelOwner, a.Parent >= LevelEdit:
		// The store itself refuses the owner's root folder.
		return nil
	case a.Node >= LevelEdit:
		return ErrRootImmutable
	default:
		return ErrNotFound
	}
}

// CanMoveInto reports whether the viewer, who may change the node a, may
// move it into the folder target: they need edit access there, and both
// have to be in the same tree.
func (a Access) CanMoveInto(target Access) error {
	if err := a.CanChange(); err != nil {
		return err
	}
	if target.OwnerID != a.OwnerID || target.Node < LevelEdit {
		return ErrNotFound
	}
	return nil
}

// SharedLevels returns, for the viewer and the owner's subtree below rootID,
// the folders with a share that matches the viewer, each with the highest
// level of those shares.
func (s *Store) SharedLevels(ctx context.Context, viewerID, ownerID, rootID string) (map[string]Level, error) {
	rows, err := s.DB.QueryContext(ctx, subtreeCTE+`
		SELECT sub.id, MAX(s.level = 'edit') FROM sub
		JOIN shares s ON s.favourite_folder_id = sub.id
		WHERE `+viewerShare+`
		GROUP BY sub.id`, rootID, ownerID, viewerID, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Level{}
	for rows.Next() {
		var id string
		var edit bool
		if err := rows.Scan(&id, &edit); err != nil {
			return nil, err
		}
		out[id] = LevelRead
		if edit {
			out[id] = LevelEdit
		}
	}
	return out, rows.Err()
}

// SuggestTagsIn returns up to MaxTagSuggestions of the owner's tags that are
// on links in the subtree below rootID and whose name starts with prefix,
// ignoring case, sorted by name.
func (s *Store) SuggestTagsIn(ctx context.Context, sc Scope, prefix string) ([]Tag, error) {
	pattern := likeEscaper.Replace(tagKey(strings.TrimSpace(prefix))) + "%"
	rows, err := s.DB.QueryContext(ctx, subtreeCTE+`
		SELECT DISTINCT t.id, t.name, t.name_key FROM tags t
		JOIN favourite_node_tags nt ON nt.tag_id = t.id JOIN sub ON sub.id = nt.node_id
		WHERE t.name_key LIKE ? ESCAPE '\'
		ORDER BY t.name_key LIMIT ?`, sc.RootID, sc.UserID, pattern, MaxTagSuggestions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := []Tag{}
	for rows.Next() {
		var t Tag
		var key string
		if err := rows.Scan(&t.ID, &t.Name, &key); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

// ListTagsIn returns the owner's tags that are on links in the subtree below
// the scope's root, with the number of those links, sorted by name ignoring
// case.
func (s *Store) ListTagsIn(ctx context.Context, sc Scope) ([]TagUsage, error) {
	rows, err := s.DB.QueryContext(ctx, subtreeCTE+`
		SELECT t.id, t.name, COUNT(nt.node_id) FROM tags t
		JOIN favourite_node_tags nt ON nt.tag_id = t.id JOIN sub ON sub.id = nt.node_id
		GROUP BY t.id ORDER BY t.name_key`, sc.RootID, sc.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := []TagUsage{}
	for rows.Next() {
		var t TagUsage
		if err := rows.Scan(&t.ID, &t.Name, &t.LinkCount); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

// Person returns the user as others see them, or ErrNotFound.
func (s *Store) Person(ctx context.Context, userID string) (Person, error) {
	p := Person{ID: userID}
	err := s.DB.QueryRowContext(ctx, `SELECT slug, name FROM users WHERE id = ?`, userID).Scan(&p.Slug, &p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return Person{}, ErrNotFound
	}
	return p, err
}

// SetLevels sets Level on every folder below and at root where the viewer's
// level is higher than on the folder above: root gets rootLevel, and folders
// with a share of a higher level in shared get theirs.
func SetLevels(root *Node, rootLevel Level, shared map[string]Level) {
	var walk func(n *Node, inherited Level)
	walk = func(n *Node, inherited Level) {
		if n.Kind != KindFolder {
			return
		}
		level := max(inherited, shared[n.ID])
		if level > inherited {
			n.Level = level
		}
		for _, c := range n.Children {
			walk(c, level)
		}
	}
	root.Level = rootLevel
	for _, c := range root.Children {
		walk(c, rootLevel)
	}
}

// OwnsAll reports whether every one of ids is a node of the user's tree.
// Duplicate IDs count once.
func (s *Store) OwnsAll(ctx context.Context, userID string, ids []string) (bool, error) {
	unique := map[string]bool{}
	args := []any{userID}
	marks := make([]string, 0, len(ids))
	for _, id := range ids {
		if !unique[id] {
			unique[id] = true
			args = append(args, id)
			marks = append(marks, "?")
		}
	}
	var n int
	err := s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM favourite_nodes WHERE user_id = ? AND id IN (`+strings.Join(marks, ", ")+`)`, args...,
	).Scan(&n)
	return n == len(unique), err
}

// NodeOwner returns the user whose tree holds the node, or "" when there is
// no such node.
func (s *Store) NodeOwner(ctx context.Context, id string) (string, error) {
	var owner string
	err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM favourite_nodes WHERE id = ?`, id).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return owner, err
}
