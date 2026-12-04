package dashboards

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"boardly/internal/db"
)

// Access levels of a viewer of a dashboard, from highest to lowest.
const (
	AccessOwner  = "owner"
	AccessEdit   = "edit"
	AccessRead   = "read"
	AccessPublic = "public"
)

// States of a content widget in a lookup.
const (
	// StateOK is a widget with its config and data.
	StateOK = "ok"
	// StateHidden is a placeholder for a widget whose kind hides it from a
	// viewer who can edit the layout.
	StateHidden = "hidden"
	// StateUnavailable is a widget whose owner no longer has edit access.
	StateUnavailable = "unavailable"
)

// WidgetOwner is who a widget belongs to, as people who can edit see it.
type WidgetOwner struct {
	Slug string  `json:"slug"`
	Name *string `json:"name"`
}

// shareLevel is the highest level of the shares of d.id with the viewer,
// directly or through a group: 'edit', 'read' or NULL. It takes the viewer's
// ID twice.
const shareLevel = `(SELECT CASE WHEN COUNT(*) = 0 THEN NULL WHEN MAX(sh.level = 'edit') = 1 THEN 'edit' ELSE 'read' END
	FROM shares sh WHERE sh.dashboard_id = d.id AND (sh.user_id = ?
	OR sh.group_id IN (SELECT m.group_id FROM user_group_members m WHERE m.user_id = ?)))`

// editAccess returns the owner and the current layout version of a dashboard
// that userID owns or can edit, or ErrNotFound. Edit access needs an edit
// share and an owner whose account isn't scheduled for deletion.
func editAccess(ctx context.Context, q db.Querier, userID, dashboardID string) (ownerID string, version int, err error) {
	var level sql.NullString
	var deleting bool
	err = q.QueryRowContext(ctx,
		`SELECT d.user_id, d.layout_version, u.delete_after IS NOT NULL, `+shareLevel+`
		 FROM dashboards d JOIN users u ON u.id = d.user_id WHERE d.id = ?`,
		userID, userID, dashboardID).Scan(&ownerID, &version, &deleting, &level)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrNotFound
	}
	if err != nil {
		return "", 0, err
	}
	if userID == "" || (ownerID != userID && (deleting || level.String != AccessEdit)) {
		return "", 0, ErrNotFound
	}
	return ownerID, version, nil
}

// resolver decides what one viewer gets of each widget of a dashboard.
type resolver struct {
	viewerID string
	ownerID  string
	// canEdit: the viewer may edit the layout.
	canEdit bool
	// shared: the viewer owns the dashboard or sees it through a share, so
	// widgets of people other than the owner are shown to them.
	shared bool
	// editors are the users whose widgets work: the dashboard's owner and
	// everyone with edit access.
	editors map[string]bool
	// owners are the widget owners by ID, only loaded when canEdit.
	owners map[string]WidgetOwner
}

// newResolver loads who has edit access to the dashboard and, for a viewer
// who can edit, the names of the widget owners in list.
func newResolver(ctx context.Context, q db.Querier, dashboardID, ownerID, viewerID string, canEdit, shared bool, list []Widget) (*resolver, error) {
	r := &resolver{viewerID: viewerID, ownerID: ownerID, canEdit: canEdit, shared: shared, editors: map[string]bool{ownerID: true}}
	rows, err := q.QueryContext(ctx,
		`SELECT sh.user_id FROM shares sh WHERE sh.dashboard_id = ? AND sh.level = 'edit' AND sh.user_id IS NOT NULL
		 UNION
		 SELECT m.user_id FROM shares sh JOIN user_group_members m ON m.group_id = sh.group_id
		 WHERE sh.dashboard_id = ? AND sh.level = 'edit'`, dashboardID, dashboardID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		r.editors[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !canEdit {
		return r, nil
	}

	ids := map[string]bool{}
	var collect func(list []Widget)
	collect = func(list []Widget) {
		for _, w := range list {
			if w.Kind == KindSection {
				collect(w.Children)
			} else if w.OwnerID != viewerID {
				ids[w.OwnerID] = true
			}
		}
	}
	collect(list)
	r.owners = map[string]WidgetOwner{}
	if len(ids) == 0 {
		return r, nil
	}
	args := make([]any, 0, len(ids))
	for id := range ids {
		args = append(args, id)
	}
	rows, err = q.QueryContext(ctx,
		`SELECT id, slug, name FROM users WHERE id IN (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var o WidgetOwner
		if err := rows.Scan(&id, &o.Slug, &o.Name); err != nil {
			return nil, err
		}
		r.owners[id] = o
	}
	return r, rows.Err()
}

// owner returns what a viewer who can edit learns of a widget's owner.
func (r *resolver) owner(w Widget) *WidgetOwner {
	if !r.canEdit || w.OwnerID == r.viewerID {
		return nil
	}
	if o, ok := r.owners[w.OwnerID]; ok {
		return &o
	}
	return nil
}
