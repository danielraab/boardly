package favourites

import (
	"database/sql"
	"testing"
)

func (f *fixture) createdBy(id string) sql.NullString {
	f.t.Helper()
	var by sql.NullString
	if err := f.s.DB.QueryRowContext(f.ctx, `SELECT created_by FROM favourite_nodes WHERE id = ?`, id).Scan(&by); err != nil {
		f.t.Fatal(err)
	}
	return by
}

func TestCreatedBy(t *testing.T) {
	f := newFixture(t)
	folder := f.folder("", "Recipes")
	link := f.link(folder, "Pasta")
	if got := f.createdBy(f.tree().ID); got.String != f.user {
		t.Errorf("root created_by = %v, want the owner", got)
	}
	for _, id := range []string{folder, link} {
		if got := f.createdBy(id); got.String != f.user {
			t.Errorf("%s created_by = %v, want the owner", id, got)
		}
	}

	n, err := f.s.Create(f.ctx, f.user, NewNode{ParentID: folder, Kind: KindLink, URL: ptr("https://example.org/risotto"), CreatedBy: f.other})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.createdBy(n.ID); got.String != f.other {
		t.Errorf("created_by = %v, want the acting user", got)
	}
}

func TestImportSetsCreatedByToOwner(t *testing.T) {
	f := newFixture(t)
	f.importItems(f.tree().ID, importFolder("Dev", importLink("https://go.dev")))
	dev := f.child("", "Dev")
	for _, id := range []string{dev, f.child(dev, "https://go.dev")} {
		if got := f.createdBy(id); got.String != f.user {
			t.Errorf("%s created_by = %v, want the importing user", id, got)
		}
	}
}
