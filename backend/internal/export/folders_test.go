package export

import (
	"encoding/json"
	"strings"
	"testing"

	"boardly/internal/dbtest"
	"boardly/internal/favourites"
)

// notExportedColumns are columns of exported tables that are left out on
// purpose: who created a node or a note refers to another account.
var notExportedColumns = map[string][]string{
	"favourite_nodes": {"created_by"},
	"notes":           {"created_by"},
}

// TestLeftOutColumnsExist keeps the list of left-out columns accurate.
func TestLeftOutColumnsExist(t *testing.T) {
	database := dbtest.Open(t)
	for table, columns := range notExportedColumns {
		for _, column := range columns {
			var n int
			if err := database.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Errorf("left-out column %s.%s doesn't exist (renamed or dropped?)", table, column)
			}
		}
	}
}

// TestDocumentOfASharedFolder: a link Bob added to Ann's shared folder is in
// Ann's export without who added it, and in nothing of Bob's.
func TestDocumentOfASharedFolder(t *testing.T) {
	f := newFixture(t)
	fav := favourites.NewStore(f.db)
	recipes, err := fav.Create(f.ctx, f.ann.ID, favourites.NewNode{Kind: favourites.KindFolder, Title: ptr("Recipes")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fav.Create(f.ctx, f.ann.ID, favourites.NewNode{
		ParentID: recipes.ID, Kind: favourites.KindLink, URL: ptr("https://example.org/risotto"), CreatedBy: f.bob.ID,
	}); err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, level, created_at) VALUES ('s1', ?, ?, ?, 'edit', '2026-01-01T00:00:00.000Z')`,
		f.ann.ID, recipes.ID, f.bob.ID)

	marshal := func(userID string) string {
		t.Helper()
		doc, err := f.s.Document(f.ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	ann := marshal(f.ann.ID)
	if !strings.Contains(ann, "https://example.org/risotto") {
		t.Errorf("Ann's export lacks the link Bob added: %s", ann)
	}
	if strings.Contains(ann, f.bob.ID) || strings.Contains(ann, "createdBy") {
		t.Errorf("Ann's export refers to Bob: %s", ann)
	}
	if bob := marshal(f.bob.ID); strings.Contains(bob, "risotto") || strings.Contains(bob, "Recipes") {
		t.Errorf("Bob's export contains Ann's shared folder: %s", bob)
	}
}
