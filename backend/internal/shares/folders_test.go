package shares

import (
	"database/sql"
	"reflect"
	"testing"
)

// folders adds Ann's tree: root, Recipes, Recipes/Italian, a link in
// Italian, and Bob's tree with the folder Mine.
func folders(t *testing.T, database *sql.DB) {
	t.Helper()
	for _, n := range [][5]any{
		{"root", "ann", nil, "folder", nil},
		{"recipes", "ann", "root", "folder", "Recipes"},
		{"italian", "ann", "recipes", "folder", "Italian"},
		{"apples", "ann", "root", "folder", "apples"},
		{"broot", "bob", nil, "folder", nil},
		{"mine", "bob", "broot", "folder", "Mine"},
	} {
		if _, err := database.Exec(
			`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, title, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?, ?)`,
			n[0], n[1], n[2], n[3], n[4], now, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, url, created_at, updated_at) VALUES ('pasta', 'ann', 'italian', 'link', 0, 'https://example.org', ?, ?)`,
		now, now); err != nil {
		t.Fatal(err)
	}
}

func folderShare(t *testing.T, database *sql.DB, id, folder, user, group, level string) {
	t.Helper()
	var u, g any
	if user != "" {
		u = user
	}
	if group != "" {
		g = group
	}
	if _, err := database.Exec(
		`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, group_id, level, created_at) VALUES (?, 'ann', ?, ?, ?, ?, ?)`,
		id, folder, u, g, level, now); err != nil {
		t.Fatal(err)
	}
}

func TestFolderShares(t *testing.T) {
	s, database := setup(t)
	folders(t, database)

	_, err := s.ShareWithGroup(ctx, KindFolder, "ann", "root", "family", LevelRead)
	wantErr(t, err, ErrRoot)
	_, err = s.ShareWithGroup(ctx, KindFolder, "ann", "pasta", "family", LevelRead)
	wantErr(t, err, ErrNotFound)
	_, err = s.ShareWithGroup(ctx, KindFolder, "bob", "recipes", "family", LevelRead)
	wantErr(t, err, ErrNotFound)
	_, err = s.ShareWithGroup(ctx, KindDashboard, "ann", "recipes", "family", LevelRead)
	wantErr(t, err, ErrNotFound)

	sh, err := s.ShareWithGroup(ctx, KindFolder, "ann", "recipes", "family", LevelEdit)
	if err != nil || sh.Level != LevelEdit || sh.Group.Name != "Family" {
		t.Fatalf("share = %+v, %v", sh, err)
	}
	_, err = s.ShareWithGroup(ctx, KindFolder, "ann", "recipes", "family", LevelRead)
	wantErr(t, err, ErrAlreadyShared)

	list, err := s.List(ctx, KindFolder, "ann", "recipes")
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if got, err := s.SetLevel(ctx, KindFolder, "ann", "recipes", sh.ID, LevelRead); err != nil || got.Level != LevelRead {
		t.Errorf("set level = %+v, %v", got, err)
	}
	wantErr(t, s.Remove(ctx, KindDashboard, "ann", "recipes", sh.ID), ErrNotFound)
	if err := s.Remove(ctx, KindFolder, "ann", "recipes", sh.ID); err != nil {
		t.Errorf("remove: %v", err)
	}
}

func TestSharedFolders(t *testing.T) {
	s, database := setup(t)
	folders(t, database)
	folderShare(t, database, "s1", "recipes", "bob", "", "read")
	folderShare(t, database, "s2", "italian", "", "family", "read")
	folderShare(t, database, "s3", "apples", "", "family", "edit")

	got, err := s.SharedFolders(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	want := []SharedFolder{
		{ID: "apples", Name: "apples", OwnerSlug: "ann", OwnerName: "ann", Level: "edit"},
		{ID: "recipes", Name: "Recipes", OwnerSlug: "ann", OwnerName: "ann", Level: "read"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("shared folders = %+v, want %+v", got, want)
	}

	// A higher level further down is listed as well.
	if _, err := database.Exec(`UPDATE shares SET level = 'edit' WHERE id = 's2'`); err != nil {
		t.Fatal(err)
	}
	got, _ = s.SharedFolders(ctx, "bob")
	if len(got) != 3 || got[1].ID != "italian" || got[1].Level != "edit" {
		t.Errorf("with a higher level below = %+v", got)
	}

	// The owner's own folders shared with her group aren't listed for her.
	if got, _ := s.SharedFolders(ctx, "ann"); len(got) != 0 {
		t.Errorf("Ann's list = %+v", got)
	}

	// Owner scheduled for deletion.
	if _, err := database.Exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedFolders(ctx, "bob"); len(got) != 0 {
		t.Errorf("owner scheduled for deletion: %+v", got)
	}
}
