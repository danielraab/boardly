package widgets

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/dashboards"
	"boardly/internal/favourites"
	"boardly/internal/users"
)

func (f *fixture) user(email string) string {
	f.t.Helper()
	u, err := users.NewStore(f.fav.DB).EnsureByEmail(f.ctx, f.fav.DB, email)
	if err != nil {
		f.t.Fatal(err)
	}
	return u.ID
}

// shareFolder shares the owner's folder with a user at a level and returns
// the share's ID.
func (f *fixture) shareFolder(ownerID, folderID, userID, level string) string {
	f.t.Helper()
	id := uuid.NewString()
	if _, err := f.fav.DB.Exec(
		`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, level, created_at) VALUES (?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		id, ownerID, folderID, userID, level); err != nil {
		f.t.Fatal(err)
	}
	return id
}

// TestWidgetsOnSharedFolder puts Ann's widgets on Bob's folder "Recipes",
// which Bob shared with Ann and Carol but not with Dave. Ann's dashboard
// "home" is public, so everyone can open it.
func TestWidgetsOnSharedFolder(t *testing.T) {
	f := newFixture(t)
	carol, dave := f.user("carol@example.org"), f.user("dave@example.org")
	recipes := f.node(f.bob, "", favourites.KindFolder, "Recipes", "")
	pasta := f.node(f.bob, recipes, favourites.KindLink, "Pasta", "https://example.org/pasta")
	if _, err := f.fav.Update(f.ctx, f.bob, pasta, favourites.Patch{Tags: &[]string{"italian"}}); err != nil {
		t.Fatal(err)
	}
	salary := f.node(f.bob, "", favourites.KindLink, "Pay", "https://example.org/pay")
	if _, err := f.fav.Update(f.ctx, f.bob, salary, favourites.Patch{Tags: &[]string{"salary"}}); err != nil {
		t.Fatal(err)
	}
	italian, err := f.fav.TagByName(f.ctx, f.bob, "italian")
	if err != nil {
		t.Fatal(err)
	}
	salaryTag, err := f.fav.TagByName(f.ctx, f.bob, "salary")
	if err != nil {
		t.Fatal(err)
	}

	list := func(public bool, tag *string) dashboards.Widget {
		c, _ := json.Marshal(linkListConfig{FolderID: recipes, TagID: tag, Sort: sortFavourites, Layout: "list", Size: "M", ShowIfPublic: public})
		return linkList(string(c))
	}
	// Not shared with Ann yet.
	if err := f.save(list(true, nil)); !errors.Is(err, dashboards.ErrInvalidLayout) {
		t.Fatalf("unshared folder: %v, want ErrInvalidLayout", err)
	}
	annShare := f.shareFolder(f.bob, recipes, f.ann, "read")
	f.shareFolder(f.bob, recipes, carol, "read")
	// A tag from outside the shared folder is refused.
	if err := f.save(list(true, &salaryTag.ID)); !errors.Is(err, dashboards.ErrInvalidLayout) {
		t.Fatalf("tag outside: %v, want ErrInvalidLayout", err)
	}
	explorerCfg, _ := json.Marshal(explorerConfig{RootFolderID: recipes, Size: "M", ShowIfPublic: true})
	recentCfg, _ := json.Marshal(recentConfig{FolderID: recipes, Limit: 5, Size: "M", ShowIfPublic: true})
	if err := f.save(list(true, &italian.ID), list(false, nil), explorer(string(explorerCfg)), recentWidget(string(recentCfg))); err != nil {
		t.Fatal(err)
	}

	shown := func(viewer string) []map[string]any {
		t.Helper()
		out := f.lookup(viewer)
		for _, w := range out {
			raw, _ := json.Marshal(w)
			if strings.Contains(string(raw), "createdBy") {
				t.Errorf("lookup contains createdBy: %s", raw)
			}
		}
		return out
	}

	ann := shown(f.ann)
	if len(ann) != 4 {
		t.Fatalf("Ann sees %d widgets, want 4", len(ann))
	}
	for i, w := range ann {
		data, _ := json.Marshal(w["data"])
		if !strings.Contains(string(data), `"shared":true`) || !strings.Contains(string(data), "Pasta") {
			t.Errorf("Ann's widget %d data = %s", i, data)
		}
	}
	// Bob owns the folder, Carol has her own access: both get the three
	// widgets with "Show to other viewers".
	for name, viewer := range map[string]string{"Bob": f.bob, "Carol": carol} {
		if got := shown(viewer); len(got) != 3 {
			t.Errorf("%s sees %d widgets, want 3", name, len(got))
		}
	}
	// Dave has no access to the folder, and visitors never see it.
	for name, viewer := range map[string]string{"Dave": dave, "signed out": ""} {
		if got := shown(viewer); len(got) != 0 {
			t.Errorf("%s sees %d widgets, want 0", name, len(got))
		}
	}

	// Ann loses access: her widgets show it, others don't get them.
	if _, err := f.fav.DB.Exec(`DELETE FROM shares WHERE id = ?`, annShare); err != nil {
		t.Fatal(err)
	}
	for _, w := range shown(f.ann) {
		if data, _ := json.Marshal(w["data"]); string(data) != `{"missing":"access"}` {
			t.Errorf("Ann's data after losing access = %s", data)
		}
	}
	if got := shown(carol); len(got) != 0 {
		t.Errorf("Carol sees %d widgets after Ann lost access, want 0", len(got))
	}
	// Saving the layout again still works.
	l, err := f.dash.Lookup(f.ctx, "ann", "home", f.ann)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.dash.SaveLayout(f.ctx, f.ann, f.dashboard, l.LayoutVersion, false, l.Sections); err != nil {
		t.Errorf("save after losing access: %v", err)
	}
}
