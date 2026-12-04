package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"boardly/internal/dashboards"
	"boardly/internal/notes"
)

// Notes shared with a widget's owner (openspec change
// add-shared-notes-in-widgets). The note widget, note list, recent notes and
// selected notes may show notes of someone else that are shared with the
// widget's owner, on their own or through a category. They read them as the
// widget's owner sees them, with the owner's flags, and show them to another
// viewer only when that viewer has their own access to the note. Single-item
// widgets decide this once with noteSourceFor, lists filter each shared note
// with visibleNotes after their number of notes was applied.

// noteAccessKey and categoryAccessKey cache a user's access to a note or a
// category within one lookup.
type noteAccessKey struct{ userID, noteID string }

type categoryAccessKey struct{ userID, categoryID string }

// cachedNoteLevel returns userID's level on the note id, "" without access or
// when it doesn't exist, and the note's owner when there is access.
func cachedNoteLevel(ctx context.Context, store *notes.Store, userID, id string) (notes.Level, string, error) {
	acc, err := dashboards.Cached(ctx, noteAccessKey{userID, id}, func() (notes.Access, error) {
		acc, err := store.Access(ctx, userID, id)
		if errors.Is(err, notes.ErrNotFound) {
			return notes.Access{}, nil
		}
		return acc, err
	})
	return acc.Level, acc.OwnerID, err
}

// cachedCategoryLevel is cachedNoteLevel for a category.
func cachedCategoryLevel(ctx context.Context, store *notes.Store, userID, id string) (notes.Level, string, error) {
	acc, err := dashboards.Cached(ctx, categoryAccessKey{userID, id}, func() (notes.CategoryAccess, error) {
		acc, err := store.CategoryAccess(ctx, userID, id)
		if errors.Is(err, notes.ErrNotFound) {
			return notes.CategoryAccess{}, nil
		}
		return acc, err
	})
	return acc.Level, acc.OwnerID, err
}

// noteSource is whose note or category a widget shows, as noteSourceFor
// decides it.
type noteSource struct {
	// shared is set when the item belongs to someone other than the widget's
	// owner, who has access to it.
	shared bool
	// special, when set, is the data to show instead.
	special any
	// show is false when the viewer doesn't get the widget.
	show bool
}

// noteSourceFor decides whether a note widget on the note id, or a note list
// on the category id when category is set, shows an item of the widget's
// owner or one shared with them, and whether the viewer gets it. Anyone but
// the widget's owner needs "Show to other viewers", and for a shared item
// also their own access to it; signed-out viewers never get one. An item
// that doesn't exist is left to the caller, as the widget owner's.
func noteSourceFor(ctx context.Context, store *notes.Store, viewer dashboards.Viewer, id string, category, showToOthers bool) (noteSource, error) {
	if !viewer.IsOwner && !showToOthers {
		return noteSource{}, nil
	}
	levelOf, ownerOf := cachedNoteLevel, store.NoteOwner
	if category {
		levelOf, ownerOf = cachedCategoryLevel, store.CategoryOwner
	}
	own := noteSource{show: true}
	level, itemOwner, err := levelOf(ctx, store, viewer.OwnerID, id)
	switch {
	case err != nil:
		return noteSource{}, err
	case level == notes.LevelOwner:
		return own, nil
	case level == "":
		owner, err := ownerOf(ctx, id)
		if err != nil || owner == "" || owner == viewer.OwnerID {
			return own, err
		}
		if viewer.IsOwner {
			return noteSource{special: unavailableFolder, show: true}, nil
		}
		return noteSource{}, nil
	}
	shared := noteSource{shared: true, show: true}
	if viewer.IsOwner || viewer.ViewerID == itemOwner {
		return shared, nil
	}
	if viewer.ViewerID == "" {
		return noteSource{}, nil
	}
	if mine, _, err := levelOf(ctx, store, viewer.ViewerID, id); err != nil || mine == "" {
		return noteSource{}, err
	}
	return shared, nil
}

// noteOwner is the owner of a shared note, for its share icon.
type noteOwner struct {
	Slug string  `json:"slug"`
	Name *string `json:"name"`
}

// widgetNote is a note a widget shows: one of the widget owner's, or one
// shared with them, with Owner set and their own flags.
type widgetNote struct {
	notes.Note
	Owner *noteOwner
	// CategoryTitle is the title of a shared note's category the widget's
	// owner has no access to; CategoryID is then nil.
	CategoryTitle *string
}

func ownNotes(list []notes.Note) []widgetNote {
	out := make([]widgetNote, len(list))
	for i, n := range list {
		out[i] = widgetNote{Note: n}
	}
	return out
}

func sharedNote(v notes.Viewed) widgetNote {
	return widgetNote{Note: v.Note, Owner: &noteOwner{Slug: v.Owner.Slug, Name: v.Owner.Name}, CategoryTitle: v.CategoryTitle}
}

// sharedNotesOf returns the notes shared with userID, cached per lookup:
// recent notes and note lists of one dashboard often need them all.
func sharedNotesOf(ctx context.Context, store *notes.Store, userID string) ([]notes.Viewed, error) {
	type key struct{ userID string }
	return dashboards.Cached(ctx, key{userID}, func() ([]notes.Viewed, error) {
		return store.SharedWith(ctx, userID)
	})
}

// sortWidgetNotes sorts list as notes.SortNotes does.
func sortWidgetNotes(list []widgetNote, order string) []widgetNote {
	byID := make(map[string]widgetNote, len(list))
	plain := make([]notes.Note, len(list))
	for i, n := range list {
		byID[n.ID] = n
		plain[i] = n.Note
	}
	plain = notes.SortNotes(plain, order)
	for i, n := range plain {
		list[i] = byID[n.ID]
	}
	return list
}

// visibleNotes returns the notes of list a viewer other than the widget's
// owner gets: the owner's own notes, and shared notes only with the viewer's
// own access. show is false when that leaves none of a non-empty list.
func visibleNotes(ctx context.Context, store *notes.Store, viewer dashboards.Viewer, list []widgetNote) (out []widgetNote, show bool, err error) {
	if viewer.IsOwner {
		return list, true, nil
	}
	out = make([]widgetNote, 0, len(list))
	for _, n := range list {
		if n.Owner == nil {
			out = append(out, n)
			continue
		}
		if viewer.ViewerID == "" {
			continue
		}
		if viewer.ViewerID != n.OwnerID {
			level, _, err := cachedNoteLevel(ctx, store, viewer.ViewerID, n.ID)
			if err != nil {
				return nil, false, err
			}
			if level == "" {
				continue
			}
		}
		out = append(out, n)
	}
	return out, len(out) > 0 || len(list) == 0, nil
}

// noteCategoriesOf returns the categories the notes of a widget of ownerID
// may be in: the owner's own and, when list has shared notes in a category
// shared with them, those too. A shared category's ParentID is only set when
// its parent is shared with the owner too, so paths start at the topmost
// shared category.
func noteCategoriesOf(ctx context.Context, store *notes.Store, ownerID string, list []widgetNote) ([]notes.Category, error) {
	own, shared := false, false
	for _, n := range list {
		if n.CategoryID == nil {
			continue
		}
		if n.Owner == nil {
			own = true
		} else {
			shared = true
		}
	}
	var out []notes.Category
	if own {
		cats, err := store.Categories(ctx, ownerID)
		if err != nil {
			return nil, err
		}
		out = append(out, cats...)
	}
	if shared {
		cats, err := sharedCategoriesOf(ctx, store, ownerID)
		if err != nil {
			return nil, err
		}
		for _, c := range cats {
			out = append(out, c.Category)
		}
	}
	return out, nil
}

func sharedCategoriesOf(ctx context.Context, store *notes.Store, userID string) ([]notes.SharedCategory, error) {
	type key struct{ userID string }
	return dashboards.Cached(ctx, key{userID}, func() ([]notes.SharedCategory, error) {
		return store.SharedCategories(ctx, userID)
	})
}

// widgetNoteCategory returns the category of n, with its path when withPath
// is set, or nil when it has none.
func widgetNoteCategory(categories []notes.Category, n widgetNote, withPath bool) *noteCategory {
	if n.CategoryID != nil {
		return categoryOf(categories, *n.CategoryID, withPath)
	}
	if n.CategoryTitle != nil {
		return &noteCategory{Title: *n.CategoryTitle}
	}
	return nil
}

// rowCategory is widgetNoteCategory for the rows of lists.
func rowCategory(categories []notes.Category, n widgetNote, withPath bool) *recentNoteCategory {
	if cat := widgetNoteCategory(categories, n, withPath); cat != nil {
		return &recentNoteCategory{Title: cat.Title, Path: cat.Path}
	}
	return nil
}

// checkNoteRef accepts a note or category of userID, one that doesn't
// exist, and one of someone else only when userID has access to it.
func checkNoteRef(ctx context.Context, store *notes.Store, userID, id string, category bool) error {
	var err error
	var owner string
	if category {
		_, err = store.CategoryAccess(ctx, userID, id)
	} else {
		_, err = store.Access(ctx, userID, id)
	}
	if !errors.Is(err, notes.ErrNotFound) {
		return err
	}
	if category {
		owner, err = store.CategoryOwner(ctx, id)
	} else {
		owner, err = store.NoteOwner(ctx, id)
	}
	if err != nil {
		return err
	}
	if owner != "" && owner != userID {
		if category {
			return fmt.Errorf("%w: the category isn't shared with you", dashboards.ErrInvalidLayout)
		}
		return fmt.Errorf("%w: the note isn't shared with you", dashboards.ErrInvalidLayout)
	}
	return nil
}

// checkNote checks the note IDs of a widget that the stored widget doesn't
// have yet.
func checkNote(ctx context.Context, store *notes.Store, userID string, ids []string, stored []string) error {
	old := make(map[string]bool, len(stored))
	for _, id := range stored {
		old[id] = true
	}
	for _, id := range ids {
		if old[id] {
			continue
		}
		if err := checkNoteRef(ctx, store, userID, id, false); err != nil {
			return err
		}
	}
	return nil
}

// checkCategory checks a note list's category unless the stored widget
// already has it.
func checkCategory(ctx context.Context, store *notes.Store, userID, id, stored string) error {
	if id == stored {
		return nil
	}
	return checkNoteRef(ctx, store, userID, id, true)
}

// storedIDs decodes the string or list of strings at key of a stored
// config, nil for a new widget.
func storedIDs(stored json.RawMessage, key string) []string {
	if stored == nil {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(stored, &m) != nil {
		return nil
	}
	var one string
	if json.Unmarshal(m[key], &one) == nil {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(m[key], &many)
	return many
}
