package httpapi

import (
	"boardly/internal/users"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"boardly/internal/notes"
)

// maxNoteBytes caps a note request: the largest document plus the other fields.
const maxNoteBytes = notes.MaxDocSize + 16<<10

// notesError maps store errors to API errors; invalid fields are reported as
// invalidCode (invalid_note or invalid_category). Other errors pass through.
func notesError(err error, invalidCode string) error {
	switch {
	case errors.Is(err, notes.ErrNotFound):
		return NewError(http.StatusNotFound, "not_found", "Not found")
	case errors.Is(err, notes.ErrInvalidDocument):
		return NewError(http.StatusBadRequest, "invalid_document", "The content is not a valid note document")
	case errors.Is(err, notes.ErrVersionConflict):
		return NewError(http.StatusConflict, "version_conflict", "The note was changed elsewhere")
	case errors.Is(err, notes.ErrInvalidParent):
		return NewError(http.StatusBadRequest, "invalid_parent", "The parent must be another category of yours outside this one")
	case errors.Is(err, notes.ErrInvalidTitle):
		return NewError(http.StatusBadRequest, invalidCode, "Titles can have at most 200 characters; category titles are required")
	case errors.Is(err, notes.ErrInvalidIcon):
		return NewError(http.StatusBadRequest, invalidCode, "The icon must be a known symbol or an image you uploaded")
	case errors.Is(err, notes.ErrInvalidColor):
		return NewError(http.StatusBadRequest, invalidCode, "Unknown colour")
	case errors.Is(err, notes.ErrInvalidCategory):
		return NewError(http.StatusBadRequest, invalidCode, "The category must be one of yours")
	}
	return err
}

// decodeFields decodes a JSON object into its raw fields. A body over max
// bytes is reported as tooLarge.
func decodeFields(r *http.Request, max int64, tooLarge error) (map[string]json.RawMessage, error) {
	var body map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, max)).Decode(&body); err != nil {
		if maxErr := new(http.MaxBytesError); errors.As(err, &maxErr) {
			return nil, tooLarge
		}
		return nil, NewError(http.StatusBadRequest, "invalid_request", "The request body is not a JSON object")
	}
	if body == nil {
		return nil, NewError(http.StatusBadRequest, "invalid_request", "The request body is not a JSON object")
	}
	return body, nil
}

// field decodes body[name] into dst, which must be a pointer to a pointer
// type so that null clears the field. It reports whether the field is
// present; a value of the wrong type is reported as invalid.
func field[T any](body map[string]json.RawMessage, name string, dst **T, invalid error) (bool, error) {
	raw, ok := body[name]
	if !ok {
		return false, nil
	}
	delete(body, name)
	if err := json.Unmarshal(raw, dst); err != nil {
		return true, invalid
	}
	return true, nil
}

func invalid(code, message string) error {
	return NewError(http.StatusBadRequest, code, message)
}

// unknownFields reports fields left in body after all known ones were taken.
func unknownFields(body map[string]json.RawMessage, code string) error {
	for name := range body {
		return invalid(code, "Unknown field "+name)
	}
	return nil
}

func (a *api) listNotes(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	list, err := a.notes.ViewedNotes(r.Context(), user.ID, r.URL.Query().Get("include") == "shared")
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *api) getNote(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	n, err := a.notes.View(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return notesError(err, "invalid_note")
	}
	WriteJSON(w, http.StatusOK, n)
	return nil
}

// noteFields takes the editable fields of a note from body into p.
func noteFields(body map[string]json.RawMessage, p *notes.NotePatch) error {
	bad := invalid("invalid_note", "A field has the wrong type")
	var title *string
	if ok, err := field(body, "title", &title, bad); err != nil {
		return err
	} else if ok {
		p.Title = &title
	}
	var icon *notes.Icon
	if ok, err := field(body, "icon", &icon, bad); err != nil {
		return err
	} else if ok {
		p.Icon = &icon
	}
	var color *string
	if ok, err := field(body, "color", &color, bad); err != nil {
		return err
	} else if ok {
		p.Color = &color
	}
	var category *string
	if ok, err := field(body, "categoryId", &category, bad); err != nil {
		return err
	} else if ok {
		p.CategoryID = &category
	}
	for name, dst := range map[string]**bool{"pinned": &p.Pinned, "archived": &p.Archived} {
		var flag *bool
		if ok, err := field(body, name, &flag, bad); err != nil {
			return err
		} else if ok && flag == nil {
			return bad
		} else if ok {
			*dst = flag
		}
	}
	if raw, ok := body["content"]; ok {
		delete(body, "content")
		p.Content = raw
	}
	return unknownFields(body, "invalid_note")
}

func (a *api) createNote(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxNoteBytes, notesError(notes.ErrInvalidDocument, ""))
	if err != nil {
		return err
	}
	// text is plain text that becomes the content, for notes saved from the
	// share page.
	var text *string
	hasText, err := field(body, "text", &text, invalid("invalid_request", "text must be a string"))
	if err != nil {
		return err
	}
	if hasText && text == nil {
		return invalid("invalid_request", "text must be a string")
	}
	if _, ok := body["content"]; ok && hasText {
		return invalid("invalid_request", "Send either content or text, not both")
	}
	var p notes.NotePatch
	if err := noteFields(body, &p); err != nil {
		return err
	}
	if hasText {
		if p.Content, err = json.Marshal(notes.FromText(*text)); err != nil {
			return err
		}
	}
	n := notes.NewNote{Content: p.Content}
	if p.Title != nil {
		n.Title = *p.Title
	}
	if p.Icon != nil {
		n.Icon = *p.Icon
	}
	if p.Color != nil {
		n.Color = *p.Color
	}
	if p.CategoryID != nil {
		n.CategoryID = *p.CategoryID
	}
	if p.Pinned != nil {
		n.Pinned = *p.Pinned
	}
	if p.Archived != nil {
		n.Archived = *p.Archived
	}
	user, _ := CurrentUser(r.Context())
	// A note in a category shared with the user at the level edit is the
	// category owner's note, created by the user. Its flags are the user's
	// own.
	ownerID := user.ID
	var pinned, archived *bool
	if n.CategoryID != nil {
		acc, err := a.notes.CategoryAccess(r.Context(), user.ID, *n.CategoryID)
		if err != nil && !errors.Is(err, notes.ErrNotFound) {
			return err
		}
		if err == nil && acc.Level != notes.LevelOwner {
			if acc.Level != notes.LevelEdit {
				return notesError(notes.ErrInvalidCategory, "invalid_note")
			}
			if n.Icon != nil && n.Icon.Type == notes.IconImage {
				return notesError(notes.ErrInvalidIcon, "invalid_note")
			}
			ownerID, n.CreatedBy = acc.OwnerID, user.ID
			pinned, archived, n.Pinned, n.Archived = p.Pinned, p.Archived, false, false
		}
	}
	created, err := a.notes.CreateNote(r.Context(), ownerID, n)
	if err != nil {
		return notesError(err, "invalid_note")
	}
	if err := a.notes.SetFlags(r.Context(), user.ID, created.ID, pinned, archived); err != nil {
		return err
	}
	viewed, err := a.notes.View(r.Context(), user.ID, created.ID)
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusCreated, viewed)
	return nil
}

// savedNote is the answer to a PATCH: the note and how the change was
// merged, null when it was based on the current version.
type savedNote struct {
	notes.Viewed
	Merge *notes.Merge `json:"merge"`
}

func (a *api) updateNote(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxNoteBytes, notesError(notes.ErrInvalidDocument, ""))
	if err != nil {
		return err
	}
	var version *int
	if ok, err := field(body, "version", &version, nil); err != nil || !ok || version == nil {
		return invalid("invalid_request", "The version the change is based on is required")
	}
	var baseSent *bool
	if _, err := field(body, "baseSent", &baseSent, invalid("invalid_request", "baseSent must be a boolean")); err != nil {
		return err
	}
	var p notes.NotePatch
	if err := noteFields(body, &p); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	id := r.PathValue("id")
	acc, err := a.notes.Access(r.Context(), user.ID, id)
	if err != nil {
		return notesError(err, "invalid_note")
	}
	ownerID := acc.OwnerID
	// People a note is shared with have their own flags, which never change
	// the note. Its category changes only within a category shared with them
	// at the level edit.
	var pinned, archived *bool
	save := true
	if acc.Level != notes.LevelOwner {
		pinned, archived, p.Pinned, p.Archived = p.Pinned, p.Archived, nil, nil
		hasChanges := p.Title != nil || p.Icon != nil || p.Color != nil || p.CategoryID != nil || p.Content != nil
		if hasChanges && !acc.Level.CanEdit() {
			return notesError(notes.ErrNotFound, "")
		}
		if p.CategoryID != nil {
			if err := a.checkNoteMove(r, user.ID, acc, *p.CategoryID); err != nil {
				return err
			}
		}
		// Only the flags of someone else need no version.
		save = hasChanges
	}
	merge := notes.MergeNone
	if save {
		base := notes.Base{Version: *version, Sent: baseSent != nil && *baseSent}
		if _, merge, err = a.notes.SaveNote(r.Context(), ownerID, id, base, p, mergeMarker(r)); err != nil {
			return notesError(err, "invalid_note")
		}
	}
	if err := a.notes.SetFlags(r.Context(), user.ID, id, pinned, archived); err != nil {
		return err
	}
	n, err := a.notes.View(r.Context(), user.ID, id)
	if err != nil {
		return notesError(err, "invalid_note")
	}
	out := savedNote{Viewed: n}
	if merge != notes.MergeNone {
		out.Merge = &merge
	}
	WriteJSON(w, http.StatusOK, out)
	return nil
}

// mergeMarker is the conflict marker in the language the request prefers:
// German when Accept-Language names German before English, else English.
func mergeMarker(r *http.Request) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		lang, _, _ := strings.Cut(strings.ToLower(tag), "-")
		switch lang {
		case "de":
			return notes.MergeMarkerGerman
		case "en":
			return notes.MergeMarkerEnglish
		}
	}
	return notes.MergeMarkerEnglish
}

// checkNoteMove answers 400 invalid_note unless someone other than the
// note's owner may move it to the category target: they need the level edit
// on its category and on target, which has to be a category of the same
// owner.
func (a *api) checkNoteMove(r *http.Request, viewerID string, acc notes.Access, target *string) error {
	refused := invalid("invalid_note", "The note can only be moved between categories you can edit, within the same owner's categories")
	if !acc.CanChangeCategory() || target == nil {
		return refused
	}
	to, err := a.notes.CategoryAccess(r.Context(), viewerID, *target)
	if errors.Is(err, notes.ErrNotFound) {
		return refused
	}
	if err != nil {
		return err
	}
	if to.OwnerID != acc.OwnerID || to.Level != notes.LevelEdit {
		return refused
	}
	return nil
}

func (a *api) deleteNote(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	id := r.PathValue("id")
	// Others may delete a note only with the level edit on its category.
	acc, err := a.notes.Access(r.Context(), user.ID, id)
	if err != nil {
		return notesError(err, "invalid_note")
	}
	if !acc.CanChangeCategory() {
		return notesError(notes.ErrNotFound, "invalid_note")
	}
	if err := a.notes.DeleteNote(r.Context(), acc.OwnerID, id); err != nil {
		return notesError(err, "invalid_note")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// listedCategory is a category in the list with include=shared: the
// user's own with owner, level owner and shared, and those shared with them
// with owner and their level.
type listedCategory struct {
	notes.Category
	Owner  notes.Person `json:"owner"`
	Level  notes.Level  `json:"level"`
	Shared *bool        `json:"shared,omitempty"`
}

func (a *api) listNoteCategories(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	list, err := a.notes.Categories(r.Context(), user.ID)
	if err != nil {
		return err
	}
	if r.URL.Query().Get("include") != "shared" {
		WriteJSON(w, http.StatusOK, list)
		return nil
	}
	sharedOwn, err := a.notes.OwnSharedCategories(r.Context(), user.ID)
	if err != nil {
		return err
	}
	others, err := a.notes.SharedCategories(r.Context(), user.ID)
	if err != nil {
		return err
	}
	me := notes.Person{ID: user.ID, Slug: user.Slug, Name: user.Name}
	out := make([]listedCategory, 0, len(list)+len(others))
	for _, c := range list {
		shared := sharedOwn[c.ID]
		out = append(out, listedCategory{Category: c, Owner: me, Level: notes.LevelOwner, Shared: &shared})
	}
	for _, c := range others {
		out = append(out, listedCategory{Category: c.Category, Owner: c.Owner, Level: c.Level})
	}
	WriteJSON(w, http.StatusOK, out)
	return nil
}

// categoryFields takes the editable fields of a category from body into p.
func categoryFields(body map[string]json.RawMessage, p *notes.CategoryPatch) error {
	bad := invalid("invalid_category", "A field has the wrong type")
	var title *string
	if ok, err := field(body, "title", &title, bad); err != nil {
		return err
	} else if ok {
		if title == nil {
			return invalid("invalid_category", "The title is required")
		}
		p.Title = title
	}
	var icon *notes.Icon
	if ok, err := field(body, "icon", &icon, bad); err != nil {
		return err
	} else if ok {
		p.Icon = &icon
	}
	var color *string
	if ok, err := field(body, "color", &color, bad); err != nil {
		return err
	} else if ok {
		p.Color = &color
	}
	var parent *string
	if ok, err := field(body, "parentId", &parent, invalid("invalid_parent", "The parent must be a category ID or null")); err != nil {
		return err
	} else if ok {
		p.ParentID = &parent
	}
	return unknownFields(body, "invalid_category")
}

func (a *api) createNoteCategory(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	var p notes.CategoryPatch
	if err := categoryFields(body, &p); err != nil {
		return err
	}
	if p.Title == nil {
		return invalid("invalid_category", "The title is required")
	}
	n := notes.NewCategory{Title: *p.Title}
	if p.Icon != nil {
		n.Icon = *p.Icon
	}
	if p.Color != nil {
		n.Color = *p.Color
	}
	if p.ParentID != nil {
		n.ParentID = *p.ParentID
	}
	user, _ := CurrentUser(r.Context())
	// A subcategory of a category shared with the user at the level edit
	// belongs to that category's owner.
	ownerID := user.ID
	if n.ParentID != nil {
		acc, err := a.notes.CategoryAccess(r.Context(), user.ID, *n.ParentID)
		if err != nil {
			return notesError(parentErr(err), "invalid_category")
		}
		if acc.Level != notes.LevelOwner {
			if acc.Level != notes.LevelEdit {
				return notesError(notes.ErrInvalidParent, "invalid_category")
			}
			if err := checkSharedCategoryIcon(p); err != nil {
				return err
			}
			ownerID = acc.OwnerID
		}
	}
	c, err := a.notes.CreateCategory(r.Context(), ownerID, n)
	if err != nil {
		return notesError(err, "invalid_category")
	}
	return a.writeCategory(w, r, http.StatusCreated, user.ID, ownerID, c)
}

// parentErr turns ErrNotFound for a parent category into ErrInvalidParent.
func parentErr(err error) error {
	if errors.Is(err, notes.ErrNotFound) {
		return notes.ErrInvalidParent
	}
	return err
}

// checkSharedCategoryIcon refuses image icons on others' categories: only
// symbols or no icon.
func checkSharedCategoryIcon(p notes.CategoryPatch) error {
	if p.Icon != nil && *p.Icon != nil && (*p.Icon).Type == notes.IconImage {
		return notesError(notes.ErrInvalidIcon, "invalid_category")
	}
	return nil
}

// writeCategory answers with the category c of ownerID. A category of
// someone else is answered with its owner and the viewer's level, as in the
// list with include=shared.
func (a *api) writeCategory(w http.ResponseWriter, r *http.Request, status int, viewerID, ownerID string, c notes.Category) error {
	if ownerID == viewerID {
		WriteJSON(w, status, c)
		return nil
	}
	others, err := a.notes.SharedCategories(r.Context(), viewerID)
	if err != nil {
		return err
	}
	for _, s := range others {
		if s.ID == c.ID {
			WriteJSON(w, status, listedCategory{Category: s.Category, Owner: s.Owner, Level: s.Level})
			return nil
		}
	}
	return notesError(notes.ErrNotFound, "invalid_category")
}

// changeableCategory resolves the viewer's access to the category id and
// returns its owner, when the viewer may change it: they own it, or have the
// level edit on its parent. Everything else answers 404.
func (a *api) changeableCategory(r *http.Request, viewerID, id string) (notes.CategoryAccess, error) {
	acc, err := a.notes.CategoryAccess(r.Context(), viewerID, id)
	if err != nil {
		return acc, notesError(err, "invalid_category")
	}
	if acc.Level != notes.LevelOwner && !acc.Parent.CanEdit() {
		return acc, notesError(notes.ErrNotFound, "invalid_category")
	}
	return acc, nil
}

func (a *api) updateNoteCategory(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	var p notes.CategoryPatch
	if err := categoryFields(body, &p); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	id := r.PathValue("id")
	acc, err := a.changeableCategory(r, user.ID, id)
	if err != nil {
		return err
	}
	if acc.Level != notes.LevelOwner {
		if err := checkSharedCategoryIcon(p); err != nil {
			return err
		}
		// Others move categories only to a parent of the same owner on which
		// they have the level edit, never to the top level.
		if p.ParentID != nil {
			target := *p.ParentID
			if target == nil {
				return notesError(notes.ErrInvalidParent, "invalid_category")
			}
			to, err := a.notes.CategoryAccess(r.Context(), user.ID, *target)
			if err != nil {
				return notesError(parentErr(err), "invalid_category")
			}
			if to.OwnerID != acc.OwnerID || to.Level != notes.LevelEdit {
				return notesError(notes.ErrInvalidParent, "invalid_category")
			}
		}
	}
	c, err := a.notes.UpdateCategory(r.Context(), acc.OwnerID, id, p)
	if err != nil {
		return notesError(err, "invalid_category")
	}
	return a.writeCategory(w, r, http.StatusOK, user.ID, acc.OwnerID, c)
}

func (a *api) deleteNoteCategory(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	id := r.PathValue("id")
	acc, err := a.changeableCategory(r, user.ID, id)
	if err != nil {
		return err
	}
	// Others may not end the owner's shares or revoke the owner's app tokens
	// by deleting a category.
	if acc.Level != notes.LevelOwner {
		used, err := a.notes.CategoryInUse(r.Context(), id)
		if err != nil {
			return err
		}
		if used {
			return NewError(http.StatusConflict, "category_in_use", "The category is shared on its own or used by a connected app of its owner")
		}
	}
	if err := a.notes.DeleteCategory(r.Context(), acc.OwnerID, id); err != nil {
		return notesError(err, "invalid_category")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// clientIDRe matches the client ID an editor chooses for presence.
var clientIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// presenceKey keeps the client IDs of people who share a note apart, so
// nobody can renew or remove another person's record.
func presenceKey(userID, clientID string) string { return userID + "/" + clientID }

// presenceName is how a user is listed to other editors of a note.
func presenceName(u users.User) string {
	if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
		return *u.Name
	}
	return u.Slug
}

func (a *api) notePresence(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ClientID string `json:"clientId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<10)).Decode(&body); err != nil || !clientIDRe.MatchString(body.ClientID) {
		return invalid("invalid_request", "A client ID of 1 to 64 letters, digits, - or _ is required")
	}
	user, _ := CurrentUser(r.Context())
	n, err := a.notes.View(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return notesError(err, "")
	}
	others := []map[string]string{}
	for _, name := range a.presence.Record(n.ID, presenceKey(user.ID, body.ClientID), presenceName(user)) {
		others = append(others, map[string]string{"name": name})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"version": n.Version, "others": others})
	return nil
}

func (a *api) leaveNote(w http.ResponseWriter, r *http.Request) error {
	clientID := r.PathValue("clientId")
	if !clientIDRe.MatchString(clientID) {
		return invalid("invalid_request", "A client ID of 1 to 64 letters, digits, - or _ is required")
	}
	user, _ := CurrentUser(r.Context())
	if _, err := a.notes.Access(r.Context(), user.ID, r.PathValue("id")); err != nil {
		return notesError(err, "")
	}
	a.presence.Remove(r.PathValue("id"), presenceKey(user.ID, clientID))
	w.WriteHeader(http.StatusNoContent)
	return nil
}
