package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"boardly/internal/favourites"
)

// favouritesError maps store errors to API errors; other errors pass through.
func favouritesError(err error) error {
	switch {
	case errors.Is(err, favourites.ErrNotFound):
		return NewError(http.StatusNotFound, "not_found", "Favourite not found")
	case errors.Is(err, favourites.ErrInvalidTitle):
		return NewError(http.StatusBadRequest, "invalid_title", "Folder names need 1 to 100 characters, link titles at most 1000")
	case errors.Is(err, favourites.ErrInvalidURL):
		return NewError(http.StatusBadRequest, "invalid_url", "The URL must be an http or https address of at most 2048 characters")
	case errors.Is(err, favourites.ErrInvalidTag):
		return NewError(http.StatusBadRequest, "invalid_tag", "Tag names need 1 to 100 characters")
	case errors.Is(err, favourites.ErrInvalidDescription):
		return NewError(http.StatusBadRequest, "invalid_description", "Descriptions can have at most 2048 characters")
	case errors.Is(err, favourites.ErrInvalidKind):
		return NewError(http.StatusBadRequest, "invalid_kind", "The kind must be folder or link")
	case errors.Is(err, favourites.ErrInvalidField):
		return NewError(http.StatusBadRequest, "invalid_field", "Folders can't have a URL, tags, a description or a preview")
	case errors.Is(err, favourites.ErrInvalidParent):
		return NewError(http.StatusBadRequest, "invalid_parent", "The parent must be a folder")
	case errors.Is(err, favourites.ErrInvalidMove):
		return NewError(http.StatusBadRequest, "invalid_move", "A folder can't be moved into itself")
	case errors.Is(err, favourites.ErrFolderNotEmpty):
		return NewError(http.StatusBadRequest, "folder_not_empty", "Choose whether to delete or keep the folder's contents")
	case errors.Is(err, favourites.ErrRootImmutable):
		return NewError(http.StatusBadRequest, "root_immutable", "The root folder can't be changed")
	}
	return err
}

// withIcons sets the known favicon on every link in the trees.
func (a *api) withIcons(ctx context.Context, roots ...*favourites.Node) error {
	if a.favicons == nil {
		return nil
	}
	return a.favicons.SetIcons(ctx, roots...)
}

func (a *api) getFavourites(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if id := r.URL.Query().Get("shared"); id != "" {
		return a.getSharedFavourites(w, r, user.ID, id)
	}
	root, err := a.favourites.Tree(r.Context(), user.ID)
	if err != nil {
		return err
	}
	if err := a.withIcons(r.Context(), root); err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, root)
	return nil
}

func (a *api) createFavourite(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ParentID string          `json:"parentId"`
		Kind     favourites.Kind `json:"kind"`
		Title    *string         `json:"title"`
		URL      *string         `json:"url"`
		Tags     []string        `json:"tags"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	ownerID, createdBy := user.ID, ""
	if body.ParentID != "" {
		acc, err := a.favourites.Access(r.Context(), user.ID, body.ParentID)
		if err != nil {
			return favouritesError(err)
		}
		if acc.Node != favourites.LevelOwner {
			if err := acc.CanEdit(); err != nil {
				return favouritesError(err)
			}
			ownerID, createdBy = acc.OwnerID, user.ID
		}
	}
	node, err := a.favourites.Create(r.Context(), ownerID, favourites.NewNode{
		ParentID: body.ParentID, Kind: body.Kind, Title: body.Title, URL: body.URL, Tags: body.Tags, CreatedBy: createdBy,
	})
	if err != nil {
		return favouritesError(err)
	}
	if err := a.favourites.SetCreatedBy(r.Context(), node); err != nil {
		return err
	}
	if err := a.withIcons(r.Context(), node); err != nil {
		return err
	}
	WriteJSON(w, http.StatusCreated, node)
	return nil
}

func (a *api) updateFavourite(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Title         *string   `json:"title"`
		URL           *string   `json:"url"`
		Tags          *[]string `json:"tags"`
		Description   *string   `json:"description"`
		RemovePreview bool      `json:"removePreview"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	acc, err := a.changeableFavourite(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	node, err := a.favourites.Update(r.Context(), acc.OwnerID, r.PathValue("id"), favourites.Patch{
		Title: body.Title, URL: body.URL, Tags: body.Tags, Description: body.Description, RemovePreview: body.RemovePreview,
	})
	if err != nil {
		return favouritesError(err)
	}
	if err := a.favourites.SetCreatedBy(r.Context(), node); err != nil {
		return err
	}
	if err := a.withIcons(r.Context(), node); err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, node)
	return nil
}

func (a *api) moveFavourite(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ParentID string `json:"parentId"`
		Position int    `json:"position"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	acc, err := a.favourites.Access(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return favouritesError(err)
	}
	if acc.Node != favourites.LevelOwner {
		target, err := a.favourites.Access(r.Context(), user.ID, body.ParentID)
		if err != nil {
			return favouritesError(err)
		}
		if err := acc.CanMoveInto(target); err != nil {
			return favouritesError(err)
		}
	}
	if err := a.favourites.Move(r.Context(), acc.OwnerID, r.PathValue("id"), body.ParentID, body.Position); err != nil {
		return favouritesError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) deleteFavourite(w http.ResponseWriter, r *http.Request) error {
	mode := favourites.DeleteMode(r.URL.Query().Get("children"))
	if mode != favourites.DeleteKeepNone && mode != favourites.DeleteWithChildren && mode != favourites.DeleteMoveChildren {
		return NewError(http.StatusBadRequest, "invalid_request", "children must be delete or move")
	}
	user, _ := CurrentUser(r.Context())
	acc, err := a.changeableFavourite(r.Context(), user.ID, r.PathValue("id"))
	if err != nil {
		return err
	}
	if err := a.favourites.Delete(r.Context(), acc.OwnerID, r.PathValue("id"), mode); err != nil {
		return favouritesError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) bulkFavourites(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs      []string              `json:"ids"`
		Action   favourites.BulkAction `json:"action"`
		Tags     *[]string             `json:"tags"`
		ParentID string                `json:"parentId"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	invalid := NewError(http.StatusBadRequest, "invalid_field", "Send 1 to 1000 different IDs, an action and its tags or folder; tag actions and delete only take links")
	op := favourites.BulkOp{IDs: body.IDs, Action: body.Action, ParentID: body.ParentID}
	switch body.Action {
	case favourites.BulkAddTags, favourites.BulkRemoveTags, favourites.BulkSetTags:
		if body.Tags == nil {
			return invalid
		}
		op.Tags = *body.Tags
	}
	user, _ := CurrentUser(r.Context())
	ownerID, err := a.bulkOwner(r.Context(), user.ID, op)
	if err != nil {
		return favouritesError(err)
	}
	err = a.favourites.Bulk(r.Context(), ownerID, op)
	if errors.Is(err, favourites.ErrInvalidField) {
		return invalid
	}
	if err != nil {
		return favouritesError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *api) suggestTags(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if id := r.URL.Query().Get("shared"); id != "" {
		return a.suggestSharedTags(w, r, user.ID, id)
	}
	if r.URL.Query().Get("all") == "true" {
		tags, err := a.favourites.ListTags(r.Context(), user.ID)
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, tags)
		return nil
	}
	tags, err := a.favourites.SuggestTags(r.Context(), user.ID, r.URL.Query().Get("q"))
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, tags)
	return nil
}

// tagsError maps store errors of the tag routes to API errors.
func tagsError(err error) error {
	switch {
	case errors.Is(err, favourites.ErrNotFound):
		return NewError(http.StatusNotFound, "not_found", "Tag not found")
	case errors.Is(err, favourites.ErrTagExists):
		return NewError(http.StatusConflict, "tag_exists", "Another tag already has this name")
	}
	return favouritesError(err)
}

func (a *api) renameTag(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name  string `json:"name"`
		Merge bool   `json:"merge"`
	}
	if err := decodeJSON(r, &body); err != nil {
		return err
	}
	user, _ := CurrentUser(r.Context())
	id := r.PathValue("id")
	tag, err := a.favourites.RenameTag(r.Context(), user.ID, id, body.Name)
	if errors.Is(err, favourites.ErrTagExists) && body.Merge {
		var target favourites.Tag
		if target, err = a.favourites.TagByName(r.Context(), user.ID, strings.TrimSpace(body.Name)); err == nil {
			tag, err = a.favourites.MergeTag(r.Context(), user.ID, id, target.ID)
		}
	}
	if err != nil {
		return tagsError(err)
	}
	WriteJSON(w, http.StatusOK, tag)
	return nil
}

func (a *api) deleteTag(w http.ResponseWriter, r *http.Request) error {
	user, _ := CurrentUser(r.Context())
	if err := a.favourites.DeleteTag(r.Context(), user.ID, r.PathValue("id")); err != nil {
		return tagsError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
