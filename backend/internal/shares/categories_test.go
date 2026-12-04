package shares

import (
	"database/sql"
	"testing"
)

// categoryRows adds Ann's "Home" with "Errands" below it and "Pharmacy" below
// "Errands", her "Work", and Bob's "Mine", and Ann's note "groceries" in
// "Errands".
func categoryRows(t *testing.T, database *sql.DB) {
	t.Helper()
	for _, c := range [][5]any{
		{"home", "ann", nil, "Home", nil},
		{"errands", "ann", "home", "Errands", "cart"},
		{"pharmacy", "ann", "errands", "Pharmacy", nil},
		{"work", "ann", nil, "work", nil},
		{"mine", "bob", nil, "Mine", nil},
	} {
		if _, err := database.Exec(
			`INSERT INTO note_categories (id, user_id, parent_id, title, icon_symbol, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c[0], c[1], c[2], c[3], c[4], now, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(
		`INSERT INTO notes (id, user_id, category_id, title, content, created_at, updated_at) VALUES ('groceries', 'ann', 'errands', 'Groceries', '{"v":1,"blocks":[]}', ?, ?)`,
		now, now); err != nil {
		t.Fatal(err)
	}
}

func categoryShare(t *testing.T, database *sql.DB, id, category, user, group, level string) {
	t.Helper()
	var u, g any
	if user != "" {
		u = user
	}
	if group != "" {
		g = group
	}
	if _, err := database.Exec(
		`INSERT INTO shares (id, owner_id, note_category_id, user_id, group_id, level, created_at) VALUES (?, 'ann', ?, ?, ?, ?, ?)`,
		id, category, u, g, level, now); err != nil {
		t.Fatal(err)
	}
}

func TestCategoryShares(t *testing.T) {
	s, database := setup(t)
	categoryRows(t, database)

	if k, ok := ParseKind("category"); !ok || k != KindCategory || k.Column() != "note_category_id" {
		t.Fatalf("ParseKind(category) = %q %v", k, ok)
	}
	_, err := s.ShareWithGroup(ctx, KindCategory, "ann", "mine", "family", LevelRead)
	wantErr(t, err, ErrNotFound)
	sh, err := s.ShareWithGroup(ctx, KindCategory, "ann", "errands", "family", LevelEdit)
	if err != nil || sh.Level != LevelEdit {
		t.Fatalf("share = %+v, %v", sh, err)
	}
	_, err = s.ShareWithGroup(ctx, KindCategory, "ann", "errands", "family", LevelRead)
	wantErr(t, err, ErrAlreadyShared)
	_, err = s.List(ctx, KindCategory, "bob", "errands")
	wantErr(t, err, ErrNotFound)
	if list, err := s.List(ctx, KindCategory, "ann", "errands"); err != nil || len(list) != 1 {
		t.Errorf("list = %+v, %v", list, err)
	}
	_, err = s.SetLevel(ctx, KindCategory, "bob", "errands", sh.ID, LevelRead)
	wantErr(t, err, ErrNotFound)
	if _, err := s.SetLevel(ctx, KindCategory, "ann", "errands", sh.ID, LevelRead); err != nil {
		t.Error(err)
	}
	wantErr(t, s.Remove(ctx, KindCategory, "bob", "errands", sh.ID), ErrNotFound)
	if err := s.Remove(ctx, KindCategory, "ann", "errands", sh.ID); err != nil {
		t.Error(err)
	}
}

func TestSharedCategories(t *testing.T) {
	s, database := setup(t)
	categoryRows(t, database)
	categoryShare(t, database, "s1", "errands", "bob", "", "read")
	categoryShare(t, database, "s2", "pharmacy", "", "family", "read")
	categoryShare(t, database, "s3", "work", "bob", "", "edit")

	got, err := s.SharedCategories(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "errands" || got[1].ID != "work" {
		t.Fatalf("shared categories = %+v", got)
	}
	if got[0].Level != "read" || got[0].OwnerSlug != "ann" || got[0].Icon == nil || got[0].Icon.Name != "cart" {
		t.Errorf("Errands = %+v", got[0])
	}
	if got[1].Level != "edit" {
		t.Errorf("work = %+v", got[1])
	}

	// A higher level further down is listed.
	if _, err := database.Exec(`UPDATE shares SET level = 'edit' WHERE id = 's2'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedCategories(ctx, "bob"); len(got) != 3 || got[1].ID != "pharmacy" || got[1].Level != "edit" {
		t.Errorf("with a higher level further down = %+v", got)
	}
	if got, _ := s.SharedCategories(ctx, "ann"); len(got) != 0 {
		t.Errorf("Ann's list = %+v", got)
	}
	if _, err := database.Exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedCategories(ctx, "bob"); len(got) != 0 {
		t.Errorf("owner scheduled for deletion: %+v", got)
	}
}

func TestSharedNotesInSharedCategories(t *testing.T) {
	s, database := setup(t)
	categoryRows(t, database)
	noteShare(t, database, "n1", "groceries", "bob", "", "read")
	categoryShare(t, database, "c1", "home", "bob", "", "read")
	if got, _ := s.SharedNotes(ctx, "bob"); len(got) != 0 {
		t.Errorf("same level as the category: %+v", got)
	}
	if _, err := database.Exec(`UPDATE shares SET level = 'edit' WHERE id = 'n1'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedNotes(ctx, "bob"); len(got) != 1 || got[0].Level != "edit" {
		t.Errorf("higher than the category: %+v", got)
	}
	if _, err := database.Exec(`UPDATE shares SET level = 'edit' WHERE id = 'c1'`); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedNotes(ctx, "bob"); len(got) != 0 {
		t.Errorf("category at edit: %+v", got)
	}
}
