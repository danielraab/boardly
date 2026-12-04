package shares

import (
	"database/sql"
	"testing"
)

// noteRows adds Ann's notes "Groceries", an untitled one starting with
// "call the plumber" and an empty one, and Bob's note "Mine".
func noteRows(t *testing.T, database *sql.DB) {
	t.Helper()
	for _, n := range [][4]any{
		{"groceries", "ann", "Groceries", `{"v":1,"blocks":[]}`},
		{"plumber", "ann", nil, `{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"call the plumber"}]}]}`},
		{"empty", "ann", nil, `{"v":1,"blocks":[]}`},
		{"mine", "bob", "Mine", `{"v":1,"blocks":[]}`},
	} {
		if _, err := database.Exec(
			`INSERT INTO notes (id, user_id, title, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			n[0], n[1], n[2], n[3], now, now); err != nil {
			t.Fatal(err)
		}
	}
}

func noteShare(t *testing.T, database *sql.DB, id, note, user, group, level string) {
	t.Helper()
	var u, g any
	if user != "" {
		u = user
	}
	if group != "" {
		g = group
	}
	if _, err := database.Exec(
		`INSERT INTO shares (id, owner_id, note_id, user_id, group_id, level, created_at) VALUES (?, 'ann', ?, ?, ?, ?, ?)`,
		id, note, u, g, level, now); err != nil {
		t.Fatal(err)
	}
}

func TestNoteShares(t *testing.T) {
	s, database := setup(t)
	noteRows(t, database)

	_, err := s.ShareWithGroup(ctx, KindNote, "ann", "mine", "family", LevelRead)
	wantErr(t, err, ErrNotFound)
	sh, err := s.ShareWithGroup(ctx, KindNote, "ann", "groceries", "family", LevelEdit)
	if err != nil || sh.Level != LevelEdit {
		t.Fatalf("share = %+v, %v", sh, err)
	}
	_, err = s.ShareWithGroup(ctx, KindNote, "ann", "groceries", "family", LevelRead)
	wantErr(t, err, ErrAlreadyShared)
	_, err = s.List(ctx, KindNote, "bob", "groceries")
	wantErr(t, err, ErrNotFound)
	if list, err := s.List(ctx, KindNote, "ann", "groceries"); err != nil || len(list) != 1 {
		t.Errorf("list = %+v, %v", list, err)
	}
	if _, err := s.SetLevel(ctx, KindNote, "ann", "groceries", sh.ID, LevelRead); err != nil {
		t.Error(err)
	}
	if err := s.Remove(ctx, KindNote, "ann", "groceries", sh.ID); err != nil {
		t.Error(err)
	}
}

func TestSharedNotes(t *testing.T) {
	s, database := setup(t)
	noteRows(t, database)
	noteShare(t, database, "s1", "groceries", "bob", "", "read")
	noteShare(t, database, "s2", "groceries", "", "family", "edit")
	noteShare(t, database, "s3", "plumber", "bob", "", "read")
	noteShare(t, database, "s4", "empty", "bob", "", "read")

	got, err := s.SharedNotes(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("shared notes = %+v", got)
	}
	if got[0].ID != "plumber" || got[0].Title != nil || got[0].FirstLine == nil || *got[0].FirstLine != "call the plumber" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].ID != "groceries" || got[1].Level != "edit" || got[1].OwnerSlug != "ann" {
		t.Errorf("second = %+v", got[1])
	}
	if got[2].ID != "empty" || got[2].FirstLine != nil {
		t.Errorf("last = %+v", got[2])
	}

	if got, _ := s.SharedNotes(ctx, "ann"); len(got) != 0 {
		t.Errorf("Ann's list = %+v", got)
	}
	if _, err := database.Exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SharedNotes(ctx, "bob"); len(got) != 0 {
		t.Errorf("owner scheduled for deletion: %+v", got)
	}
}
