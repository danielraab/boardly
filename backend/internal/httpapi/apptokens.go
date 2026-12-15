package httpapi

import (
	"errors"
	"net/http"
	"time"

	"boardly/internal/apptokens"
)

// appTokensError maps store errors to API errors; other errors pass through.
func appTokensError(err error) error {
	switch {
	case errors.Is(err, apptokens.ErrNotFound):
		return NewError(http.StatusNotFound, "not_found", "App token not found")
	case errors.Is(err, apptokens.ErrInvalidName):
		return NewError(http.StatusBadRequest, "invalid_name", "The name needs 1 to 100 characters")
	case errors.Is(err, apptokens.ErrInvalidApp):
		return NewError(http.StatusBadRequest, "invalid_app", "Unknown app")
	case errors.Is(err, apptokens.ErrInvalidRoot):
		return NewError(http.StatusBadRequest, "invalid_root", "The root must be one of your folders, and Memos apps have none")
	case errors.Is(err, apptokens.ErrInvalidRootCategory):
		return NewError(http.StatusBadRequest, "invalid_root_category", "The root category must be one of your categories, and only Karakeep, Memos and CalDAV apps have one")
	case errors.Is(err, apptokens.ErrInvalidRootProject):
		return NewError(http.StatusBadRequest, "invalid_root_project", "The root project must be one of your own projects, and only CalDAV apps have one")
	case errors.Is(err, apptokens.ErrInvalidNoteScope):
		return NewError(http.StatusBadRequest, "invalid_request", "The note scope must be none, all or category, and only CalDAV apps take one")
	case errors.Is(err, apptokens.ErrInvalidIncludeShared):
		return NewError(http.StatusBadRequest, "invalid_request", "Only Karakeep, Memos and CalDAV tokens can include shared items")
	case errors.Is(err, apptokens.ErrInvalidExpiry):
		return errInvalidExpiry
	case errors.Is(err, apptokens.ErrInactive):
		return NewError(http.StatusConflict, "token_inactive", "Only active tokens can be revoked or changed")
	case errors.Is(err, apptokens.ErrActive):
		return NewError(http.StatusConflict, "token_active", "Revoke the token before deleting it")
	}
	return err
}

var errInvalidExpiry = NewError(http.StatusBadRequest, "invalid_expiry", "The expiry must be a time in the future")

func (a *api) listAppTokens(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	list, err := a.appTokens.List(r.Context(), user.ID)
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *api) createAppToken(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name           string        `json:"name"`
		App            apptokens.App `json:"app"`
		RootID         string        `json:"rootId"`
		RootCategoryID *string       `json:"rootCategoryId"`
		RootProjectID  *string       `json:"rootProjectId"`
		NoteScope      *string       `json:"noteScope"`
		IncludeShared  bool          `json:"includeShared"`
		ExpiresAt      *string       `json:"expiresAt"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	n := apptokens.NewToken{Name: body.Name, App: body.App, RootID: body.RootID, RootCategoryID: body.RootCategoryID,
		RootProjectID: body.RootProjectID, IncludeShared: body.IncludeShared}
	if body.NoteScope != nil {
		n.NoteScope = apptokens.NoteScope(*body.NoteScope)
		if n.NoteScope == "" {
			return appTokensError(apptokens.ErrInvalidNoteScope)
		}
	}
	if body.ExpiresAt != nil {
		t, err := time.Parse(time.RFC3339, *body.ExpiresAt)
		if err != nil {
			return errInvalidExpiry
		}
		n.ExpiresAt = &t
	}
	user, _ := CurrentUser(r.Context())
	token, secret, err := a.appTokens.Create(r.Context(), user.ID, n)
	if err != nil {
		return appTokensError(err)
	}
	WriteJSON(w, http.StatusCreated, struct {
		apptokens.Token
		Secret string `json:"secret"`
	}{token, secret})
	return nil
}

// updateAppToken changes the root folder (rootId), the root category
// (rootCategoryId, null for all notes), the note scope of a CalDAV token
// (noteScope), the root project (rootProjectId, null for all projects) and
// whether shared items are included (includeShared) of an active token. Nothing else of a
// token can be changed.
func (a *api) updateAppToken(w http.ResponseWriter, r *http.Request) error {
	body, err := decodeFields(r, maxBodyBytes, invalid("invalid_request", "The request body is too large"))
	if err != nil {
		return err
	}
	var p apptokens.Patch
	if ok, err := field(body, "rootId", &p.RootID, appTokensError(apptokens.ErrInvalidRoot)); err != nil {
		return err
	} else if ok && p.RootID == nil {
		// null is only valid for a token without a root folder (Memos).
		p.RootID = new(string)
	}
	var category *string
	if ok, err := field(body, "rootCategoryId", &category, appTokensError(apptokens.ErrInvalidRootCategory)); err != nil {
		return err
	} else if ok {
		p.RootCategoryID = &category
	}
	var scope *string
	badScope := appTokensError(apptokens.ErrInvalidNoteScope)
	if ok, err := field(body, "noteScope", &scope, badScope); err != nil {
		return err
	} else if ok && (scope == nil || *scope == "") {
		return badScope
	} else if ok {
		s := apptokens.NoteScope(*scope)
		p.NoteScope = &s
	}
	var project *string
	if ok, err := field(body, "rootProjectId", &project, appTokensError(apptokens.ErrInvalidRootProject)); err != nil {
		return err
	} else if ok {
		p.RootProjectID = &project
	}
	var includeShared *bool
	badShared := invalid("invalid_request", "includeShared must be a boolean")
	if ok, err := field(body, "includeShared", &includeShared, badShared); err != nil {
		return err
	} else if ok && includeShared == nil {
		return badShared
	} else if ok {
		p.IncludeShared = includeShared
	}
	if err := unknownFields(body, "invalid_request"); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	token, err := a.appTokens.Update(r.Context(), user.ID, r.PathValue("id"), p)
	if err != nil {
		return appTokensError(err)
	}
	WriteJSON(w, http.StatusOK, token)
	return nil
}

func (a *api) revokeAppToken(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	token, err := a.appTokens.Revoke(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return appTokensError(err)
	}
	WriteJSON(w, http.StatusOK, token)
	return nil
}

func (a *api) deleteAppToken(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if err := a.appTokens.Delete(r.Context(), user.ID, r.PathValue("id")); err != nil {
		return appTokensError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
