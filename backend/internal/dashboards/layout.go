package dashboards

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// Limits of a layout.
const (
	MaxDepth              = 5
	MaxWidgets            = 500
	MaxHeightRows         = 50
	MaxSectionTitleLength = 100
)

// Errors returned by SaveLayout.
var (
	ErrInvalidLayout  = errors.New("invalid layout")
	ErrLayoutConflict = errors.New("layout was changed in the meantime")
	// ErrLayoutForbidden means the save would delete a widget the saver
	// may not delete.
	ErrLayoutForbidden = errors.New("layout change not allowed")
)

// KindSection is the kind of a section, the only kind allowed at the top
// level and the only kind with children.
const KindSection = "section"

// Widget is one node of a layout: a section with its children, in order, or
// a content widget of another kind with its config.
type Widget struct {
	// ID is the stored ID. On save it may be empty for a new widget; an ID
	// that isn't one of the dashboard's widgets is replaced.
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Width int    `json:"width"`

	// Height is a section's height. A content widget has none: a height it
	// is sent with is cleared when its layout is normalized.
	Height Height `json:"height"`

	// Title, Border and Children are only used by sections.
	Title    *string  `json:"title"`
	Border   bool     `json:"border"`
	Children []Widget `json:"children"`

	// Config holds the settings of a content widget, as its kind defines them.
	Config json.RawMessage `json:"config"`
	// Data is what the kind resolved for a lookup. It is never stored.
	Data any `json:"data"`

	// OwnerID is the widget's owner: whoever added a content widget, and the
	// dashboard's owner for a section. It is never sent or read from a
	// request.
	OwnerID string `json:"-"`
	// addedVersion is the layout version that added the widget.
	addedVersion int
	// storedConfig is the stored config of the saver's own widget in a save,
	// nil for a new widget.
	storedConfig json.RawMessage
	// keepConfig marks someone else's widget in a save, whose stored config
	// is kept as it is.
	keepConfig bool

	// Mine, State and Owner are set for content widgets by a lookup: whether
	// the viewer owns the widget, its state, and its owner for viewers who
	// can edit and don't own it. A save accepts and ignores them, so a
	// client can send back what it loaded.
	Mine  bool         `json:"mine"`
	State string       `json:"state"`
	Owner *WidgetOwner `json:"owner"`
}

// MarshalJSON writes a section with its section fields and a content widget
// with its config and data.
func (w Widget) MarshalJSON() ([]byte, error) {
	if w.Kind == KindSection {
		children := w.Children
		if children == nil {
			children = []Widget{}
		}
		return json.Marshal(struct {
			ID       string   `json:"id"`
			Kind     string   `json:"kind"`
			Width    int      `json:"width"`
			Height   Height   `json:"height"`
			Title    *string  `json:"title"`
			Border   bool     `json:"border"`
			Children []Widget `json:"children"`
		}{w.ID, w.Kind, w.Width, w.Height, w.Title, w.Border, children})
	}
	state := w.State
	if state == "" {
		state = StateOK
	}
	if state != StateOK {
		return json.Marshal(struct {
			ID    string       `json:"id"`
			Kind  string       `json:"kind"`
			Width int          `json:"width"`
			Mine  bool         `json:"mine"`
			State string       `json:"state"`
			Owner *WidgetOwner `json:"owner,omitempty"`
		}{w.ID, w.Kind, w.Width, w.Mine, state, w.Owner})
	}
	config := w.Config
	if config == nil {
		config = json.RawMessage(`{}`)
	}
	return json.Marshal(struct {
		ID     string          `json:"id"`
		Kind   string          `json:"kind"`
		Width  int             `json:"width"`
		Config json.RawMessage `json:"config"`
		Data   any             `json:"data,omitempty"`
		Mine   bool            `json:"mine"`
		State  string          `json:"state"`
		Owner  *WidgetOwner    `json:"owner,omitempty"`
	}{w.ID, w.Kind, w.Width, config, w.Data, w.Mine, state, w.Owner})
}

// Kind is a content widget kind. Normalize validates and canonicalises a
// config of userID's widget; it returns an error wrapping ErrInvalidLayout for
// a config it doesn't accept. Resolve returns the data of a widget for a
// lookup, or ok=false to leave the widget out of the response. Resolve may
// be nil when a kind has no data and is shown to everyone.
type Kind struct {
	Normalize func(ctx context.Context, userID string, config json.RawMessage) (json.RawMessage, error)
	Resolve   func(ctx context.Context, viewer Viewer, config json.RawMessage) (data any, ok bool, err error)
	// VisitorConfig, if set, returns what anyone but the owner gets of the
	// stored config.
	VisitorConfig func(config json.RawMessage) (json.RawMessage, error)
	// Check, if set, validates a normalized config of userID's widget that is
	// new (stored is nil) or that userID changed: what they may refer to can
	// change after a save, and a widget saved earlier mustn't block a save.
	// It returns an error wrapping ErrInvalidLayout for a config it doesn't
	// accept.
	Check func(ctx context.Context, userID string, config, stored json.RawMessage) error
}

// Viewer is who a content widget is resolved for: OwnerID is the widget's
// owner, whose data it shows, and IsOwner whether the viewer is that owner.
// ViewerID is the viewer, "" when signed out.
type Viewer struct {
	OwnerID  string
	IsOwner  bool
	ViewerID string
}

// Height is a section's height in rows; 0 means "auto". In JSON it is the
// string "auto" or the number of rows.
type Height int

func (h Height) MarshalJSON() ([]byte, error) {
	if h == 0 {
		return []byte(`"auto"`), nil
	}
	return json.Marshal(int(h))
}

func (h *Height) UnmarshalJSON(data []byte) error {
	if string(data) == `"auto"` {
		*h = 0
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err != nil || n < 1 {
		return fmt.Errorf("height must be \"auto\" or a positive number of rows")
	}
	*h = Height(n)
	return nil
}

// sectionConfig is what a section stores in dashboard_widgets.config.
type sectionConfig struct {
	Title  *string `json:"title"`
	Border bool    `json:"border"`
	Height Height  `json:"height"`
}

// Layout is a saved layout with its version.
type Layout struct {
	Version  int      `json:"version"`
	Sections []Widget `json:"sections"`
}

// SaveLayout replaces the layout of a dashboard the user owns or can edit,
// merged with the stored layout as described in mergeLayout. Without
// override, version must still be the current layout version. The returned
// layout is resolved for the user.
func (s *Store) SaveLayout(ctx context.Context, userID, dashboardID string, version int, override bool, sections []Widget) (Layout, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Layout{}, err
	}
	defer func() { _ = tx.Rollback() }()

	ownerID, current, err := editAccess(ctx, tx, userID, dashboardID)
	if err != nil {
		return Layout{}, err
	}
	if !override && version != current {
		return Layout{}, ErrLayoutConflict
	}
	var desktop int
	if err := tx.QueryRowContext(ctx, `SELECT desktop_columns FROM dashboards WHERE id = ?`, dashboardID).Scan(&desktop); err != nil {
		return Layout{}, err
	}
	stored, err := loadFlat(ctx, tx, dashboardID)
	if err != nil {
		return Layout{}, err
	}
	next := current + 1
	m := merge{s: s, saverID: userID, ownerID: ownerID, base: version, next: next, desktop: desktop, stored: stored, used: map[string]bool{}}
	sections, err = m.layout(sections)
	if err != nil {
		return Layout{}, err
	}
	if err := s.normalizeLayout(ctx, userID, sections, true); err != nil {
		return Layout{}, err
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE dashboards SET layout_version = ?, updated_at = ? WHERE id = ? AND layout_version = ?`,
		next, db.FormatTime(s.Now()), dashboardID, current)
	if err != nil {
		return Layout{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return Layout{}, err
	} else if n == 0 {
		return Layout{}, ErrLayoutConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dashboard_widgets WHERE dashboard_id = ?`, dashboardID); err != nil {
		return Layout{}, err
	}
	if err := insertWidgets(ctx, tx, dashboardID, nil, sections); err != nil {
		return Layout{}, err
	}
	saved, err := loadWidgets(ctx, tx, dashboardID)
	if err != nil {
		return Layout{}, err
	}
	r, err := newResolver(ctx, tx, dashboardID, ownerID, userID, true, true, saved)
	if err != nil {
		return Layout{}, err
	}
	if err := tx.Commit(); err != nil {
		return Layout{}, err
	}
	saved, err = s.resolve(ctx, r, saved)
	if err != nil {
		return Layout{}, err
	}
	return Layout{Version: next, Sections: saved}, nil
}

// normalizeLayout checks the limits and the kinds, trims section titles
// (empty becomes nil), drops data and lets each kind normalize its config,
// and with check also check what new and changed configs refer to. Only
// sections count as nesting levels.
func (s *Store) normalizeLayout(ctx context.Context, userID string, sections []Widget, check bool) error {
	count := 0
	var walk func(list []Widget, level int) error
	walk = func(list []Widget, level int) error {
		for i := range list {
			w := &list[i]
			count++
			if count > MaxWidgets {
				return fmt.Errorf("%w: at most %d widgets", ErrInvalidLayout, MaxWidgets)
			}
			if w.Width < 1 || w.Width > MaxColumns {
				return fmt.Errorf("%w: width must be 1 to %d", ErrInvalidLayout, MaxColumns)
			}
			w.Data = nil
			if w.Kind != KindSection && w.keepConfig {
				if level == 1 {
					return fmt.Errorf("%w: only sections are allowed at the top level", ErrInvalidLayout)
				}
				w.Height, w.Title, w.Border, w.Children = 0, nil, false, nil
				continue
			}
			if w.Kind != KindSection {
				if err := s.normalizeContent(ctx, userID, w, level, check); err != nil {
					return err
				}
				continue
			}
			if w.Height < 0 || w.Height > MaxHeightRows {
				return fmt.Errorf("%w: height must be \"auto\" or 1 to %d rows", ErrInvalidLayout, MaxHeightRows)
			}
			if level > MaxDepth {
				return fmt.Errorf("%w: sections nest at most %d levels deep", ErrInvalidLayout, MaxDepth)
			}
			if w.Config != nil {
				return fmt.Errorf("%w: sections have no config", ErrInvalidLayout)
			}
			if w.Title != nil {
				title := strings.TrimSpace(*w.Title)
				if utf8.RuneCountInString(title) > MaxSectionTitleLength {
					return fmt.Errorf("%w: titles have at most %d characters", ErrInvalidLayout, MaxSectionTitleLength)
				}
				if title == "" {
					w.Title = nil
				} else {
					w.Title = &title
				}
			}
			if err := walk(w.Children, level+1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(sections, 1)
}

// normalizeContent checks a content widget at level (1 is the top level).
func (s *Store) normalizeContent(ctx context.Context, userID string, w *Widget, level int, check bool) error {
	kind, ok := s.Kinds[w.Kind]
	if !ok {
		return fmt.Errorf("%w: unknown widget kind %q", ErrInvalidLayout, w.Kind)
	}
	if level == 1 {
		return fmt.Errorf("%w: only sections are allowed at the top level", ErrInvalidLayout)
	}
	if w.Title != nil || w.Border || w.Children != nil {
		return fmt.Errorf("%w: only sections have a title, a border and children", ErrInvalidLayout)
	}
	config := w.Config
	if config == nil || string(config) == "null" {
		config = json.RawMessage(`{}`)
	}
	normalized, err := kind.Normalize(ctx, userID, config)
	if err != nil {
		return err
	}
	if check && kind.Check != nil && !bytes.Equal(normalized, w.storedConfig) {
		if err := kind.Check(ctx, userID, normalized, w.storedConfig); err != nil {
			return err
		}
	}
	w.Config, w.Height = normalized, 0
	return nil
}

// resolveCacheKey is the context key of the cache of one resolve.
type resolveCacheKey struct{}

// Cached returns the value that load returned for key earlier in the same
// lookup, or calls load and remembers its result. Kinds use it so several
// widgets showing the same thing load it once. Outside a lookup it calls load.
func Cached[T any](ctx context.Context, key any, load func() (T, error)) (T, error) {
	cache, _ := ctx.Value(resolveCacheKey{}).(map[any]any)
	if v, ok := cache[key]; ok {
		return v.(T), nil
	}
	v, err := load()
	if err == nil && cache != nil {
		cache[key] = v
	}
	return v, err
}

// resolve fills in the data of content widgets for the viewer of r and
// leaves out or replaces the widgets they may not see, with one cache for the
// whole tree.
func (s *Store) resolve(ctx context.Context, r *resolver, list []Widget) ([]Widget, error) {
	return s.resolveWidgets(context.WithValue(ctx, resolveCacheKey{}, map[any]any{}), r, list)
}

// resolveWidgets is resolve without a new cache. It returns a new tree. Each
// content widget is resolved as its owner. A widget of someone other than the
// dashboard's owner is only shown to viewers with a share, a widget whose
// owner lost edit access is unavailable, and a widget its kind hides is a
// placeholder for viewers who can edit and left out for everyone else.
func (s *Store) resolveWidgets(ctx context.Context, r *resolver, list []Widget) ([]Widget, error) {
	out := make([]Widget, 0, len(list))
	for _, w := range list {
		if w.Kind == KindSection {
			children, err := s.resolveWidgets(ctx, r, w.Children)
			if err != nil {
				return nil, err
			}
			w.Children = children
			out = append(out, w)
			continue
		}
		kind, ok := s.Kinds[w.Kind]
		if !ok {
			// A kind that was removed from the binary isn't shown.
			continue
		}
		if w.OwnerID != r.ownerID && !r.shared {
			continue
		}
		w.Mine = r.viewerID != "" && w.OwnerID == r.viewerID
		w.Owner = r.owner(w)
		if !r.editors[w.OwnerID] {
			w.State, w.Config, w.Data = StateUnavailable, nil, nil
			out = append(out, w)
			continue
		}
		w.State = StateOK
		if kind.Resolve != nil {
			data, show, err := kind.Resolve(ctx, Viewer{OwnerID: w.OwnerID, IsOwner: w.Mine, ViewerID: r.viewerID}, w.Config)
			if err != nil {
				return nil, fmt.Errorf("resolving widget %s: %w", w.ID, err)
			}
			if !show {
				if !r.canEdit {
					continue
				}
				w.State, w.Config, w.Data = StateHidden, nil, nil
				out = append(out, w)
				continue
			}
			w.Data = data
		}
		if kind.VisitorConfig != nil && !w.Mine {
			config, err := kind.VisitorConfig(w.Config)
			if err != nil {
				return nil, fmt.Errorf("resolving widget %s: %w", w.ID, err)
			}
			w.Config = config
		}
		out = append(out, w)
	}
	return out, nil
}

// contentConfig is what a content widget stores in dashboard_widgets.config:
// the config of its kind.
type contentConfig struct {
	Config json.RawMessage `json:"config"`
}

// widgetConfig returns what a widget stores in dashboard_widgets.config.
func widgetConfig(w Widget) ([]byte, error) {
	if w.Kind != KindSection {
		return json.Marshal(contentConfig{Config: w.Config})
	}
	return json.Marshal(sectionConfig{Title: w.Title, Border: w.Border, Height: w.Height})
}

// insertWidgets inserts the tree depth-first, so parents exist before their
// children, with each widget's owner and added version. A widget without an
// ID gets a new one.
func insertWidgets(ctx context.Context, q db.Querier, dashboardID string, parentID *string, list []Widget) error {
	for pos, w := range list {
		id := w.ID
		if id == "" {
			id = uuid.NewString()
		}
		config, err := widgetConfig(w)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx,
			`INSERT INTO dashboard_widgets (id, dashboard_id, parent_id, kind, position, width, config, owner_id, added_version)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, dashboardID, parentID, w.Kind, pos, w.Width, string(config), w.OwnerID, w.addedVersion); err != nil {
			return err
		}
		if err := insertWidgets(ctx, q, dashboardID, &id, w.Children); err != nil {
			return err
		}
	}
	return nil
}

// loadWidgets reads a dashboard's widgets as a tree.
func loadWidgets(ctx context.Context, q db.Querier, dashboardID string) ([]Widget, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, parent_id, kind, width, config, owner_id, added_version FROM dashboard_widgets
		 WHERE dashboard_id = ? ORDER BY position`, dashboardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byParent := map[string][]Widget{}
	for rows.Next() {
		var w Widget
		var parentID sql.NullString
		var config string
		if err := rows.Scan(&w.ID, &parentID, &w.Kind, &w.Width, &config, &w.OwnerID, &w.addedVersion); err != nil {
			return nil, err
		}
		if w.Kind == KindSection {
			var c sectionConfig
			if err := json.Unmarshal([]byte(config), &c); err != nil {
				return nil, fmt.Errorf("section %s: %w", w.ID, err)
			}
			w.Title, w.Border, w.Height = c.Title, c.Border, c.Height
		} else {
			var c contentConfig
			if err := json.Unmarshal([]byte(config), &c); err != nil {
				return nil, fmt.Errorf("widget %s: %w", w.ID, err)
			}
			w.Config = c.Config
		}
		byParent[parentID.String] = append(byParent[parentID.String], w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var build func(parentID string) []Widget
	build = func(parentID string) []Widget {
		list := byParent[parentID]
		if list == nil {
			return []Widget{}
		}
		for i := range list {
			if list[i].Kind == KindSection {
				list[i].Children = build(list[i].ID)
			}
		}
		return list
	}
	return build(""), nil
}
