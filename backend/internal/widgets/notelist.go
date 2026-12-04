package widgets

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"boardly/internal/dashboards"
	"boardly/internal/notes"
)

// KindNoteList shows the owner's notes of one category, of all categories or
// of none.
const KindNoteList = "note_list"

type noteListConfig struct {
	Category      notes.SelectionMode `json:"category"`
	CategoryID    *string             `json:"categoryId"`
	Subcategories bool                `json:"subcategories"`
	Sort          string              `json:"sort"`
	Limit         int                 `json:"limit"`
	Title         *string             `json:"title"`
	Size          Size                `json:"size"`
	ShowIfPublic  bool                `json:"showIfPublic"`
}

// listedNote is what a visitor gets of a shown note: only what the row
// shows. Title is the note's display title, and Category is only set for
// notes that aren't directly in the chosen category.
type listedNote struct {
	Title    *string             `json:"title"`
	Icon     *notes.Icon         `json:"icon"`
	Color    *string             `json:"color"`
	Pinned   bool                `json:"pinned"`
	Archived bool                `json:"archived"`
	Category *recentNoteCategory `json:"category"`
	// Owner is set for a note shared with the widget's owner.
	Owner *noteOwner `json:"owner,omitempty"`
}

// ownerListedNote adds the ID the owner needs to open the note.
type ownerListedNote struct {
	ID string `json:"id"`
	listedNote
}

type noteListData struct {
	Notes []listedNote `json:"notes"`
}

type ownerNoteListData struct {
	Notes []ownerListedNote `json:"notes"`
}

// NoteList returns the note list kind. Like the link list's folder, its
// category doesn't have to exist when the layout is saved.
func NoteList(store *notes.Store) dashboards.Kind {
	return dashboards.Kind{
		Normalize: func(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
			var c noteListConfig
			if err := decodeConfig(raw, &c); err != nil {
				return nil, err
			}
			if !c.Size.valid() {
				return nil, fmt.Errorf("%w: size must be S, M or L", dashboards.ErrInvalidLayout)
			}
			switch c.Category {
			case notes.SelectAll, notes.SelectUncategorized:
				c.CategoryID = nil
			case notes.SelectCategory:
				if c.CategoryID == nil || *c.CategoryID == "" || len(*c.CategoryID) > maxIDLength {
					return nil, fmt.Errorf("%w: invalid category", dashboards.ErrInvalidLayout)
				}
			default:
				return nil, fmt.Errorf("%w: category must be all, none or category", dashboards.ErrInvalidLayout)
			}
			if c.Sort != notes.SortUpdated && c.Sort != notes.SortCreated && c.Sort != notes.SortTitle {
				return nil, fmt.Errorf("%w: sort must be updated, created or title", dashboards.ErrInvalidLayout)
			}
			if c.Limit < 1 || c.Limit > maxRecentLimit {
				return nil, fmt.Errorf("%w: limit must be 1 to %d", dashboards.ErrInvalidLayout, maxRecentLimit)
			}
			var err error
			if c.Title, err = normalizeTitle(c.Title); err != nil {
				return nil, err
			}
			return json.Marshal(c)
		},
		Resolve: func(ctx context.Context, viewer dashboards.Viewer, raw json.RawMessage) (any, bool, error) {
			var c noteListConfig
			if err := json.Unmarshal(raw, &c); err != nil {
				return nil, false, err
			}
			sel := notes.Selection{Mode: c.Category, Subcategories: c.Subcategories}
			if c.Category == notes.SelectCategory {
				sel.CategoryID = *c.CategoryID
			}
			found, ok, err := listNotes(ctx, store, viewer, sel, c)
			listed, isList := found.([]widgetNote)
			if err != nil || !ok || !isList {
				return found, ok, err
			}
			categories, err := noteCategoriesOf(ctx, store, viewer.OwnerID, listed)
			if err != nil {
				return nil, false, err
			}
			rows := listedRows(categories, listed, viewer.IsOwner, func(n widgetNote) bool {
				// Only notes of another category than the chosen one say
				// which they are in.
				return n.CategoryID == nil || *n.CategoryID != sel.CategoryID
			})
			if !viewer.IsOwner {
				return noteListData{Notes: rows}, true, nil
			}
			owned := make([]ownerListedNote, len(listed))
			for i, n := range listed {
				owned[i] = ownerListedNote{ID: n.ID, listedNote: rows[i]}
			}
			return ownerNoteListData{Notes: owned}, true, nil
		},
		Check: func(ctx context.Context, userID string, raw, stored json.RawMessage) error {
			var c noteListConfig
			if err := json.Unmarshal(raw, &c); err != nil {
				return err
			}
			if c.CategoryID == nil {
				return nil
			}
			old := ""
			if ids := storedIDs(stored, "categoryId"); len(ids) == 1 {
				old = ids[0]
			}
			return checkCategory(ctx, store, userID, *c.CategoryID, old)
		},
	}
}

// listNotes returns the notes a note list shows to the viewer, as
// []widgetNote, or the data to show instead, with ok false when the viewer
// doesn't get the widget.
func listNotes(ctx context.Context, store *notes.Store, viewer dashboards.Viewer, sel notes.Selection, c noteListConfig) (any, bool, error) {
	if sel.Mode == notes.SelectCategory {
		src, err := noteSourceFor(ctx, store, viewer, sel.CategoryID, true, c.ShowIfPublic)
		if err != nil || !src.show || src.special != nil {
			return src.special, src.show, err
		}
		if src.shared {
			return sharedCategoryNotes(ctx, store, viewer, sel, c)
		}
		categories, err := store.Categories(ctx, viewer.OwnerID)
		if err != nil {
			return nil, false, err
		}
		if !slices.ContainsFunc(categories, func(cat notes.Category) bool { return cat.ID == sel.CategoryID }) {
			if viewer.IsOwner {
				return missingFolder, true, nil
			}
			return nil, false, nil
		}
	} else if !viewer.IsOwner && !c.ShowIfPublic {
		return nil, false, nil
	}
	own, err := store.ListedNotes(ctx, viewer.OwnerID, sel, c.Sort, c.Limit)
	if err != nil {
		return nil, false, err
	}
	found := ownNotes(own)
	if sel.Mode != notes.SelectAll {
		return found, true, nil
	}
	// "All notes" adds the notes shared with the owner.
	shared, err := sharedNotesOf(ctx, store, viewer.OwnerID)
	if err != nil {
		return nil, false, err
	}
	for _, v := range shared {
		found = append(found, sharedNote(v))
	}
	found = sortWidgetNotes(found, c.Sort)
	if len(found) > c.Limit {
		found = found[:c.Limit]
	}
	found, show, err := visibleNotes(ctx, store, viewer, found)
	if err != nil || !show {
		return nil, false, err
	}
	return found, true, nil
}

// sharedCategoryNotes returns the notes of a note list on a category shared
// with its owner, which the viewer has access to as noteSourceFor decided.
func sharedCategoryNotes(ctx context.Context, store *notes.Store, viewer dashboards.Viewer, sel notes.Selection, c noteListConfig) (any, bool, error) {
	in := map[string]bool{sel.CategoryID: true}
	if sel.Subcategories {
		cats, err := sharedCategoriesOf(ctx, store, viewer.OwnerID)
		if err != nil {
			return nil, false, err
		}
		// Shared categories come oldest first, so a parent may follow its
		// child: repeat until nothing is added.
		for added := true; added; {
			added = false
			for _, cat := range cats {
				if !in[cat.ID] && cat.ParentID != nil && in[*cat.ParentID] {
					in[cat.ID], added = true, true
				}
			}
		}
	}
	shared, err := sharedNotesOf(ctx, store, viewer.OwnerID)
	if err != nil {
		return nil, false, err
	}
	found := []widgetNote{}
	for _, v := range shared {
		if v.CategoryID != nil && in[*v.CategoryID] {
			found = append(found, sharedNote(v))
		}
	}
	found = sortWidgetNotes(found, c.Sort)
	if len(found) > c.Limit {
		found = found[:c.Limit]
	}
	return found, true, nil
}

// listedRows returns the rows of notes, with the category of those for which
// withCategory is true.
func listedRows(categories []notes.Category, list []widgetNote, withPath bool, withCategory func(widgetNote) bool) []listedNote {
	rows := make([]listedNote, len(list))
	for i, n := range list {
		rows[i] = listedNote{Title: notes.DisplayTitle(n.Note), Icon: n.Icon, Color: n.Color, Pinned: n.Pinned, Archived: n.Archived, Owner: n.Owner}
		if withCategory(n) {
			rows[i].Category = rowCategory(categories, n, withPath)
		}
	}
	return rows
}
