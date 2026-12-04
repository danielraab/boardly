package favourites

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

// share shares Ann's folder with a user or a group at a level.
func (f *fixture) share(folderID, userID, groupID, level string) {
	f.t.Helper()
	var user, group any
	if userID != "" {
		user = userID
	}
	if groupID != "" {
		group = groupID
	}
	if _, err := f.s.DB.ExecContext(f.ctx,
		`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, group_id, level, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		uuid.NewString(), f.user, folderID, user, group, level); err != nil {
		f.t.Fatal(err)
	}
}

// group creates a group with the given members.
func (f *fixture) group(members ...string) string {
	f.t.Helper()
	id := uuid.NewString()
	if _, err := f.s.DB.ExecContext(f.ctx,
		`INSERT INTO user_groups (id, name, created_at, updated_at) VALUES (?, 'Family', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z')`, id); err != nil {
		f.t.Fatal(err)
	}
	for _, m := range members {
		if _, err := f.s.DB.ExecContext(f.ctx,
			`INSERT INTO user_group_members (group_id, user_id, role, joined_at) VALUES (?, ?, 'member', '2026-01-01T00:00:00.000Z')`, id, m); err != nil {
			f.t.Fatal(err)
		}
	}
	return id
}

func (f *fixture) access(viewerID, id string) Access {
	f.t.Helper()
	a, err := f.s.Access(f.ctx, viewerID, id)
	if err != nil {
		f.t.Fatalf("Access(%s): %v", id, err)
	}
	return a
}

func TestAccessOwner(t *testing.T) {
	f := newFixture(t)
	recipes := f.folder("", "Recipes")
	if a := f.access(f.user, recipes); a.Node != LevelOwner || a.Parent != LevelOwner || a.OwnerID != f.user || a.RootID != "" {
		t.Errorf("owner access = %+v", a)
	}
	if a := f.access(f.user, f.tree().ID); a.Node != LevelOwner || a.Parent != LevelNone {
		t.Errorf("owner's root = %+v", a)
	}
}

func TestAccessThroughShares(t *testing.T) {
	f := newFixture(t)
	recipes := f.folder("", "Recipes")
	italian := f.folder(recipes, "Italian")
	pasta := f.link(italian, "Pasta")
	work := f.folder("", "Work")

	if _, err := f.s.Access(f.ctx, f.other, recipes); !errors.Is(err, ErrNotFound) {
		t.Fatalf("without a share: %v", err)
	}
	if _, err := f.s.Access(f.ctx, "", recipes); !errors.Is(err, ErrNotFound) {
		t.Fatalf("signed out: %v", err)
	}

	f.share(recipes, f.other, "", "read")
	for id, want := range map[string]Access{
		recipes: {OwnerID: f.user, Kind: KindFolder, Node: LevelRead, Parent: LevelNone, RootID: recipes},
		italian: {OwnerID: f.user, Kind: KindFolder, Node: LevelRead, Parent: LevelRead, RootID: recipes},
		pasta:   {OwnerID: f.user, Kind: KindLink, Node: LevelRead, Parent: LevelRead, RootID: recipes},
	} {
		if got := f.access(f.other, id); got != want {
			t.Errorf("read share, %s: %+v, want %+v", id, got, want)
		}
	}
	if _, err := f.s.Access(f.ctx, f.other, work); !errors.Is(err, ErrNotFound) {
		t.Errorf("node outside: %v", err)
	}
	if _, err := f.s.Access(f.ctx, f.other, "unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown ID: %v", err)
	}

	// A higher level further down, through a group.
	f.share(italian, "", f.group(f.other), "edit")
	if got := f.access(f.other, italian); got.Node != LevelEdit || got.Parent != LevelRead || got.RootID != recipes {
		t.Errorf("italian with an edit share = %+v", got)
	}
	if got := f.access(f.other, pasta); got.Node != LevelEdit || got.Parent != LevelEdit {
		t.Errorf("pasta below an edit share = %+v", got)
	}
}

func TestAccessOwnerScheduledForDeletion(t *testing.T) {
	f := newFixture(t)
	recipes := f.folder("", "Recipes")
	f.share(recipes, f.other, "", "edit")
	if _, err := f.s.DB.ExecContext(f.ctx, `UPDATE users SET delete_after = '2099-01-01T00:00:00.000Z' WHERE id = ?`, f.user); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Access(f.ctx, f.other, recipes); !errors.Is(err, ErrNotFound) {
		t.Errorf("owner scheduled for deletion: %v", err)
	}
	if a := f.access(f.user, recipes); a.Node != LevelOwner {
		t.Errorf("the owner keeps access: %+v", a)
	}
}

func TestAccessChecks(t *testing.T) {
	none := Access{OwnerID: "ann"}
	reader := Access{OwnerID: "ann", Node: LevelRead, Parent: LevelRead}
	readRoot := Access{OwnerID: "ann", Node: LevelRead}
	editor := Access{OwnerID: "ann", Node: LevelEdit, Parent: LevelEdit}
	editRoot := Access{OwnerID: "ann", Node: LevelEdit, Parent: LevelRead}
	owner := Access{OwnerID: "ann", Node: LevelOwner, Parent: LevelOwner}
	otherTree := Access{OwnerID: "bob", Node: LevelOwner, Parent: LevelOwner}

	for name, c := range map[string]struct {
		err, want error
	}{
		"read: none":           {none.CanRead(), ErrNotFound},
		"read: reader":         {reader.CanRead(), nil},
		"create: reader":       {reader.CanEdit(), ErrNotFound},
		"create: share root":   {editRoot.CanEdit(), nil},
		"create: owner":        {owner.CanEdit(), nil},
		"change: reader":       {reader.CanChange(), ErrNotFound},
		"change: read root":    {readRoot.CanChange(), ErrNotFound},
		"change: editor":       {editor.CanChange(), nil},
		"change: edit root":    {editRoot.CanChange(), ErrRootImmutable},
		"change: owner":        {owner.CanChange(), nil},
		"move: within":         {editor.CanMoveInto(editRoot), nil},
		"move: into read":      {editor.CanMoveInto(reader), ErrNotFound},
		"move: into own tree":  {editor.CanMoveInto(otherTree), ErrNotFound},
		"move: the share root": {editRoot.CanMoveInto(editor), ErrRootImmutable},
	} {
		if !errors.Is(c.err, c.want) || (c.want == nil && c.err != nil) {
			t.Errorf("%s: %v, want %v", name, c.err, c.want)
		}
	}
}

func TestSharedLevels(t *testing.T) {
	f := newFixture(t)
	recipes := f.folder("", "Recipes")
	italian := f.folder(recipes, "Italian")
	f.folder(recipes, "French")
	f.share(recipes, f.other, "", "read")
	f.share(italian, "", f.group(f.other), "edit")
	got, err := f.s.SharedLevels(f.ctx, f.other, f.user, recipes)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Level{recipes: LevelRead, italian: LevelEdit}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("levels = %v, want %v", got, want)
	}
}

func TestTagsInScope(t *testing.T) {
	f := newFixture(t)
	recipes := f.folder("", "Recipes")
	work := f.folder("", "Work")
	f.link(recipes, "Pasta", "italian", "quick")
	f.link(work, "Payslip", "salary", "Quick")
	sc := Scope{UserID: f.user, RootID: recipes}

	names := func(tags []Tag) []string {
		out := []string{}
		for _, t := range tags {
			out = append(out, t.Name)
		}
		return out
	}
	for prefix, want := range map[string][]string{"": {"italian", "quick"}, "s": {}, "Q": {"quick"}} {
		tags, err := f.s.SuggestTagsIn(f.ctx, sc, prefix)
		if err != nil {
			t.Fatal(err)
		}
		if got := names(tags); !reflect.DeepEqual(got, want) {
			t.Errorf("suggestions for %q = %v, want %v", prefix, got, want)
		}
	}
	usage, err := f.s.ListTagsIn(f.ctx, sc)
	if err != nil {
		t.Fatal(err)
	}
	if len(usage) != 2 || usage[0].Name != "italian" || usage[1].Name != "quick" || usage[1].LinkCount != 1 {
		t.Errorf("tags in scope = %+v", usage)
	}

	// An editor's tag in another case attaches the owner's existing tag.
	n, err := f.s.Create(f.ctx, f.user, NewNode{ParentID: recipes, Kind: KindLink, URL: ptr("https://example.org/r"), Tags: []string{"SALARY"}, CreatedBy: f.other})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(n.Tags, []string{"salary"}) {
		t.Errorf("tags = %v, want the owner's tag salary", n.Tags)
	}
}

func TestTreeMarksSharedFolders(t *testing.T) {
	f := newFixture(t)
	recipes := f.folder("", "Recipes")
	f.folder("", "Work")
	// Two shares mark the folder once.
	f.share(recipes, "", f.group(f.other), "read")
	f.share(recipes, f.other, "", "edit")
	for _, n := range f.tree().Children {
		if n.Shared != (n.ID == recipes) {
			t.Errorf("%v shared = %v", *n.Title, n.Shared)
		}
	}
}
