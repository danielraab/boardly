package dashboards

import (
	"context"
	"fmt"

	"boardly/internal/db"
)

// storedWidget is a stored widget with its parent, for the merge.
type storedWidget struct {
	Widget
	parentID string
}

// flatLayout is a stored layout by widget ID, with the IDs in tree order.
type flatLayout struct {
	byID  map[string]storedWidget
	order []string
}

// loadFlat reads a dashboard's widgets by ID, in tree order.
func loadFlat(ctx context.Context, q db.Querier, dashboardID string) (flatLayout, error) {
	tree, err := loadWidgets(ctx, q, dashboardID)
	if err != nil {
		return flatLayout{}, err
	}
	f := flatLayout{byID: map[string]storedWidget{}}
	var walk func(list []Widget, parentID string)
	walk = func(list []Widget, parentID string) {
		for _, w := range list {
			children := w.Children
			w.Children = nil
			f.byID[w.ID] = storedWidget{Widget: w, parentID: parentID}
			f.order = append(f.order, w.ID)
			walk(children, w.ID)
		}
	}
	walk(tree, "")
	return f, nil
}

// merge combines a submitted layout with the stored one:
//   - a widget without an ID is new; a content widget belongs to the saver;
//   - a stored widget of someone else keeps its owner, kind and config, and
//     only its width and position come from the request;
//   - an unknown or repeated ID is dropped for a content widget and saved as
//     a new section for a section;
//   - a stored content widget missing from the request is deleted if the
//     saver owns it or the dashboard, is kept if it was added after the base
//     version, and is otherwise ErrLayoutForbidden.
//
// Sections always belong to the dashboard's owner.
type merge struct {
	s       *Store
	saverID string
	ownerID string
	// base is the version the draft was based on; next the version the
	// save creates.
	base, next int
	// desktop is the dashboard's desktop column count, the width of a
	// section the merge has to add.
	desktop int
	stored  flatLayout
	used    map[string]bool
}

// layout returns the merged tree.
func (m *merge) layout(sections []Widget) ([]Widget, error) {
	out, err := m.list(sections)
	if err != nil {
		return nil, err
	}
	var kept []storedWidget
	for _, id := range m.stored.order {
		st := m.stored.byID[id]
		if m.used[id] || st.Kind == KindSection {
			continue
		}
		if _, ok := m.s.Kinds[st.Kind]; !ok {
			// A widget of a kind that was removed goes, as before.
			continue
		}
		switch {
		case st.addedVersion > m.base:
			kept = append(kept, st)
		case m.saverID == m.ownerID || st.OwnerID == m.saverID:
			// Deleted.
		default:
			return nil, ErrLayoutForbidden
		}
	}
	for _, st := range kept {
		w := st.Widget
		w.keepConfig = true
		parent := findSection(out, st.parentID)
		if parent == nil && len(out) > 0 && out[0].Kind == KindSection {
			parent = &out[0]
		}
		if parent == nil {
			out = append(out, Widget{Kind: KindSection, Width: m.desktop, Children: []Widget{}, OwnerID: m.ownerID, addedVersion: m.next})
			parent = &out[len(out)-1]
		}
		parent.Children = append(parent.Children, w)
	}
	return out, nil
}

func (m *merge) list(list []Widget) ([]Widget, error) {
	out := make([]Widget, 0, len(list))
	for _, w := range list {
		st, known := m.stored.byID[w.ID]
		if w.ID == "" || m.used[w.ID] {
			known = false
		}
		if w.Kind == KindSection {
			if known && st.Kind != KindSection {
				return nil, fmt.Errorf("%w: widget %s can't become a section", ErrInvalidLayout, w.ID)
			}
			if known {
				m.used[w.ID] = true
				w.addedVersion = st.addedVersion
			} else {
				w.ID, w.addedVersion = "", m.next
			}
			w.OwnerID = m.ownerID
			if w.Children != nil {
				children, err := m.list(w.Children)
				if err != nil {
					return nil, err
				}
				w.Children = children
			}
			out = append(out, w)
			continue
		}
		if w.ID == "" {
			w.OwnerID, w.addedVersion = m.saverID, m.next
			out = append(out, w)
			continue
		}
		if !known {
			// Deleted in the meantime, or never one of the dashboard's.
			continue
		}
		if st.Kind == KindSection {
			return nil, fmt.Errorf("%w: section %s can't become a widget", ErrInvalidLayout, w.ID)
		}
		m.used[w.ID] = true
		w.OwnerID, w.addedVersion = st.OwnerID, st.addedVersion
		if st.OwnerID != m.saverID {
			if w.Kind != st.Kind {
				return nil, fmt.Errorf("%w: the kind of someone else's widget can't change", ErrInvalidLayout)
			}
			w.Config, w.keepConfig = st.Config, true
		} else if w.Kind == st.Kind {
			w.storedConfig = st.Config
		}
		out = append(out, w)
	}
	return out, nil
}

// findSection returns the section with the ID in list, at any depth.
func findSection(list []Widget, id string) *Widget {
	if id == "" {
		return nil
	}
	for i := range list {
		if list[i].Kind != KindSection {
			continue
		}
		if list[i].ID == id {
			return &list[i]
		}
		if found := findSection(list[i].Children, id); found != nil {
			return found
		}
	}
	return nil
}

// claim prepares an imported tree for insertion: every widget gets a new ID
// and belongs to ownerID.
func claim(list []Widget, ownerID string) {
	for i := range list {
		list[i].ID, list[i].OwnerID, list[i].addedVersion = "", ownerID, 0
		claim(list[i].Children, ownerID)
	}
}
