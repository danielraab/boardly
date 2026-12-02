package httpapi

import (
	"context"
	"net/http"

	"boardly/internal/favourites"
)

// Favourites in folders shared with the user (openspec change
// add-folder-sharing). Every handler resolves the user's access to the node
// first and then calls the owner-scoped store with the tree's owner, so a
// handler that skips the check only finds the user's own nodes.

// changeableFavourite resolves the user's access to the node id and checks
// that they may rename, re-tag, move or delete it.
func (a *api) changeableFavourite(ctx context.Context, userID, id string) (favourites.Access, error) {
	acc, err := a.favourites.Access(ctx, userID, id)
	if err == nil {
		err = acc.CanChange()
	}
	if err != nil {
		return favourites.Access{}, favouritesError(err)
	}
	return acc, nil
}

// bulkOwner returns whose tree a bulk operation runs on: the user's own when
// every node is theirs, otherwise the one other tree that holds every node,
// where the user may change each of them and, for a move, add to the target.
// Nodes of two trees, or of a tree the user may not change, return
// ErrNotFound. Invalid operations are left to the store.
func (a *api) bulkOwner(ctx context.Context, userID string, op favourites.BulkOp) (string, error) {
	if len(op.IDs) == 0 || len(op.IDs) > favourites.MaxBulkNodes {
		return userID, nil
	}
	own, err := a.favourites.OwnsAll(ctx, userID, op.IDs)
	if err != nil || own {
		return userID, err
	}
	ownerID := ""
	for _, id := range op.IDs {
		acc, err := a.favourites.Access(ctx, userID, id)
		if err != nil {
			return "", err
		}
		if acc.Node == favourites.LevelOwner || (ownerID != "" && acc.OwnerID != ownerID) {
			return "", favourites.ErrNotFound
		}
		ownerID = acc.OwnerID
		if op.Action == favourites.BulkMove {
			target, err := a.favourites.Access(ctx, userID, op.ParentID)
			if err != nil {
				return "", err
			}
			err = acc.CanMoveInto(target)
		} else {
			err = acc.CanChange()
		}
		if err != nil {
			return "", favourites.ErrNotFound
		}
	}
	return ownerID, nil
}

// sharedFavourites is the response of GET /api/favourites?shared=<id>.
type sharedFavourites struct {
	Node  *favourites.Node  `json:"node"`
	Owner favourites.Person `json:"owner"`
	Level favourites.Level  `json:"level"`
}

// getSharedFavourites lists a folder of another user shared with the user,
// with everything below it and the user's level on each folder where it
// rises.
func (a *api) getSharedFavourites(w http.ResponseWriter, r *http.Request, userID, id string) error {
	ctx := r.Context()
	acc, err := a.favourites.Access(ctx, userID, id)
	if err == nil && (acc.Node == favourites.LevelOwner || acc.Kind != favourites.KindFolder) {
		err = favourites.ErrNotFound
	}
	if err != nil {
		return favouritesError(err)
	}
	node, err := a.favourites.SharedTree(ctx, acc.OwnerID, id)
	if err != nil {
		return favouritesError(err)
	}
	levels, err := a.favourites.SharedLevels(ctx, userID, acc.OwnerID, id)
	if err != nil {
		return err
	}
	favourites.SetLevels(node, acc.Node, levels)
	owner, err := a.favourites.Person(ctx, acc.OwnerID)
	if err != nil {
		return favouritesError(err)
	}
	if err := a.withIcons(ctx, node); err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, sharedFavourites{Node: node, Owner: owner, Level: acc.Node})
	return nil
}

// suggestSharedTags answers GET /api/tags?shared=<id>: the suggestions, or
// with all=true the list, of the tags on links inside a folder the user can
// see.
func (a *api) suggestSharedTags(w http.ResponseWriter, r *http.Request, userID, id string) error {
	ctx := r.Context()
	acc, err := a.favourites.Access(ctx, userID, id)
	if err == nil && acc.Kind != favourites.KindFolder {
		err = favourites.ErrNotFound
	}
	if err != nil {
		return favouritesError(err)
	}
	sc := favourites.Scope{UserID: acc.OwnerID, RootID: id}
	if r.URL.Query().Get("all") == "true" {
		tags, err := a.favourites.ListTagsIn(ctx, sc)
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, tags)
		return nil
	}
	tags, err := a.favourites.SuggestTagsIn(ctx, sc, r.URL.Query().Get("q"))
	if err != nil {
		return err
	}
	WriteJSON(w, http.StatusOK, tags)
	return nil
}
