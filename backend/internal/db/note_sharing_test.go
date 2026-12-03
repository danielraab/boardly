package db

import (
	"context"
	"database/sql"
	"testing"
)

func TestNoteSharingMigrationOnExistingData(t *testing.T) {
	database, err := Open(openTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := context.Background()
	if err := Migrate(ctx, database, migrationsUpTo(t, "0034")); err != nil {
		t.Fatalf("Migrate to 0034: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, slug, created_at, updated_at) VALUES ('ann', 'ann@example.org', 'ann', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO app_tokens (id, user_id, name, app, token_hash, prefix, created_at, note_scope) VALUES ('t1', 'ann', 'Phone', 'memos', x'00', 'bdly_abcdefg', '` + sharingNow + `', 'all')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, database, Migrations); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM app_tokens WHERE include_shared = 0`); n != 1 {
		t.Errorf("tokens without shared notes = %d, want 1", n)
	}
}

// openNoteSharing returns a migrated database with Ann's note "n1".
func openNoteSharing(t *testing.T) *sql.DB {
	t.Helper()
	database := openSharing(t)
	if _, err := database.Exec(
		`INSERT INTO notes (id, user_id, content, created_at, updated_at) VALUES ('n1', 'ann', '{}', ?, ?)`,
		sharingNow, sharingNow); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestNoteSharePerPrincipalIsUnique(t *testing.T) {
	database := openNoteSharing(t)
	for _, s := range []struct {
		id          string
		user, group any
	}{{"s1", "bob", nil}, {"s2", nil, "g1"}} {
		if err := insertShare(database, s.id, nil, "n1", s.user, s.group); err != nil {
			t.Fatal(err)
		}
		if err := insertShare(database, s.id+"x", nil, "n1", s.user, s.group); !IsUniqueViolation(err) {
			t.Errorf("duplicate %s: %v, want a unique violation", s.id, err)
		}
	}
	insert := func(id string) error {
		_, err := database.Exec(
			`INSERT INTO invitations (id, inviter_id, email, locale, note_id, level, created_at, expires_at)
			 VALUES (?, 'ann', 'c@example.org', 'en', 'n1', 'read', ?, ?)`, id, sharingNow, sharingNow)
		return err
	}
	if err := insert("i1"); err != nil {
		t.Fatal(err)
	}
	if err := insert("i2"); !IsUniqueViolation(err) {
		t.Errorf("second open note invitation: %v, want a unique violation", err)
	}
}

func TestDeletingNoteOrUserRemovesFlagsAndShares(t *testing.T) {
	database := openNoteSharing(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO note_flags (note_id, user_id, pinned) VALUES ('n1', 'bob', 1)`)
	if err := insertShare(database, "s1", nil, "n1", "bob", nil); err != nil {
		t.Fatal(err)
	}
	exec(`DELETE FROM users WHERE id = 'bob'`)
	if n := sharingRows(t, database, "note_flags"); n != 0 {
		t.Errorf("flags after deleting the user = %d, want 0", n)
	}
	if n := sharingRows(t, database, "shares"); n != 0 {
		t.Errorf("shares after deleting the user = %d, want 0", n)
	}

	exec(`INSERT INTO users (id, email, slug, created_at, updated_at) VALUES ('carl', 'carl@example.org', 'carl', ?, ?)`, sharingNow, sharingNow)
	exec(`INSERT INTO note_flags (note_id, user_id, archived) VALUES ('n1', 'carl', 1)`)
	if err := insertShare(database, "s2", nil, "n1", "carl", nil); err != nil {
		t.Fatal(err)
	}
	exec(`DELETE FROM notes WHERE id = 'n1'`)
	if n := sharingRows(t, database, "note_flags"); n != 0 {
		t.Errorf("flags after deleting the note = %d, want 0", n)
	}
	if n := sharingRows(t, database, "shares"); n != 0 {
		t.Errorf("shares after deleting the note = %d, want 0", n)
	}
}
