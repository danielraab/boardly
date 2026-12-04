package widgets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"boardly/internal/dashboards"
	"boardly/internal/favourites"
)

// Folders shared with a widget's owner (openspec change add-folder-sharing).
// A favourite explorer, link list or recent favourites widget may show a
// folder of someone else's tree that is shared with its owner. It then reads
// the folder owner's data, limited to that folder, and is shown to another
// viewer only when they have their own access to the folder.

// unavailableFolder is the data a widget's owner gets for a widget on a
// folder of someone else that they no longer have access to.
var unavailableFolder = map[string]string{"missing": "access"}

// accessKey caches a user's access to a folder within one lookup.
type accessKey struct{ userID, folderID string }

func cachedAccess(ctx context.Context, fav *favourites.Store, userID, folderID string) (favourites.Access, error) {
	return dashboards.Cached(ctx, accessKey{userID, folderID}, func() (favourites.Access, error) {
		acc, err := fav.Access(ctx, userID, folderID)
		if errors.Is(err, favourites.ErrNotFound) {
			return favourites.Access{}, nil
		}
		return acc, err
	})
}

// folderSource is whose folder a widget shows, as folderSourceFor decides it.
type folderSource struct {
	// ownerID is the owner of the folder, whose data the widget reads.
	ownerID string
	// shared is set when that isn't the widget's owner.
	shared bool
	// special, when set, is the data to show instead.
	special any
	// show is false when the viewer doesn't get the widget.
	show bool
}

// folderSourceFor decides whose data a folder widget of viewer.OwnerID reads
// and whether the viewer gets it. Anyone but the widget's owner needs the
// widget's "Show to other viewers", and for a folder of someone else also
// their own access to it. A folder that doesn't exist is left to the caller,
// as the widget owner's.
func folderSourceFor(ctx context.Context, fav *favourites.Store, viewer dashboards.Viewer, folderID string, showToOthers bool) (folderSource, error) {
	if !viewer.IsOwner && !showToOthers {
		return folderSource{}, nil
	}
	own := folderSource{ownerID: viewer.OwnerID, show: true}
	acc, err := cachedAccess(ctx, fav, viewer.OwnerID, folderID)
	if err != nil {
		return folderSource{}, err
	}
	switch {
	case acc.Node == favourites.LevelOwner:
		return own, nil
	case acc.Node == favourites.LevelNone:
		owner, err := fav.NodeOwner(ctx, folderID)
		if err != nil || owner == "" || owner == viewer.OwnerID {
			return own, err
		}
		if viewer.IsOwner {
			return folderSource{special: unavailableFolder, show: true}, nil
		}
		return folderSource{}, nil
	}
	shared := folderSource{ownerID: acc.OwnerID, shared: true, show: true}
	if viewer.IsOwner || viewer.ViewerID == acc.OwnerID {
		return shared, nil
	}
	if viewer.ViewerID == "" {
		return folderSource{}, nil
	}
	mine, err := cachedAccess(ctx, fav, viewer.ViewerID, folderID)
	if err != nil || mine.Node < favourites.LevelRead {
		return folderSource{}, err
	}
	return shared, nil
}

// checkFolder accepts a folder of the widget owner's own tree, or one that
// doesn't exist, and a folder of someone else only when it is shared with
// userID; then a tag has to be on a link inside it. Unchanged references of
// a stored widget aren't checked again.
func checkFolder(ctx context.Context, fav *favourites.Store, userID, folderID string, tagID *string, storedFolder string, storedTag *string) error {
	if folderID == storedFolder && equalRef(tagID, storedTag) {
		return nil
	}
	acc, err := fav.Access(ctx, userID, folderID)
	if errors.Is(err, favourites.ErrNotFound) {
		owner, err := fav.NodeOwner(ctx, folderID)
		if err != nil {
			return err
		}
		if owner != "" && owner != userID {
			return fmt.Errorf("%w: the folder isn't shared with you", dashboards.ErrInvalidLayout)
		}
		return nil
	}
	if err != nil || acc.Node == favourites.LevelOwner || tagID == nil {
		return err
	}
	tags, err := fav.ListTagsIn(ctx, favourites.Scope{UserID: acc.OwnerID, RootID: folderID})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(tags, func(t favourites.TagUsage) bool { return t.ID == *tagID }) {
		return fmt.Errorf("%w: the tag isn't in the shared folder", dashboards.ErrInvalidLayout)
	}
	return nil
}

func equalRef(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// storedFields decodes the folder and tag of a stored config, empty for a
// new widget.
func storedFields(stored json.RawMessage, folderKey string) (folder string, tag *string) {
	if stored == nil {
		return "", nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(stored, &m) != nil {
		return "", nil
	}
	_ = json.Unmarshal(m[folderKey], &folder)
	_ = json.Unmarshal(m["tagId"], &tag)
	return folder, tag
}
