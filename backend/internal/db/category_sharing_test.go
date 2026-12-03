package db

import (
	"context"
	"database/sql"
	"testing"
)

func TestCategorySharingMigrationOnExistingData(t *testing.T) {
	database, err := Open(openTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := context.Background()
	if err := Migrate(ctx, database, migrationsUpTo(t, "0035")); err != nil {
		t.Fatalf("Migrate to 0035: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, slug, created_at, updated_at) VALUES ('ann', 'ann@example.org', 'ann', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO notes (id, user_id, content, created_at, updated_at) VALUES ('n1', 'ann', '{}', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO notes (id, user_id, content, created_at, updated_at) VALUES ('n2', 'ann', '{}', '` + sharingNow + `', '` + sharingNow + `')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, database, Migrations); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM notes WHERE created_by = 'ann'`); n != 2 {
		t.Errorf("notes created by their owner = %d, want 2", n)
	}
}

// openCategorySharing returns a migrated database with Ann's category "c1"
// and Bob's note "n1" in it, as if Bob created it through a share.
func openCategorySharing(t *testing.T) *sql.DB {
	t.Helper()
	database := openSharing(t)
	for _, q := range []string{
		`INSERT INTO note_categories (id, user_id, title, created_at, updated_at) VALUES ('c1', 'ann', 'Errands', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO notes (id, user_id, category_id, created_by, content, created_at, updated_at) VALUES ('n1', 'ann', 'c1', 'bob', '{}', '` + sharingNow + `', '` + sharingNow + `')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return database
}

func insertCategoryShare(database *sql.DB, id string, user, group any) error {
	_, err := database.Exec(
		`INSERT INTO shares (id, owner_id, note_category_id, user_id, group_id, level, created_at)
		 VALUES (?, 'ann', 'c1', ?, ?, 'edit', ?)`, id, user, group, sharingNow)
	return err
}

func insertCategoryInvitation(database *sql.DB, id string) error {
	_, err := database.Exec(
		`INSERT INTO invitations (id, inviter_id, email, locale, note_category_id, level, created_at, expires_at)
		 VALUES (?, 'ann', 'c@example.org', 'en', 'c1', 'read', ?, ?)`, id, sharingNow, sharingNow)
	return err
}

func TestCategorySharePerPrincipalIsUnique(t *testing.T) {
	database := openCategorySharing(t)
	for _, s := range []struct {
		id          string
		user, group any
	}{{"s1", "bob", nil}, {"s2", nil, "g1"}} {
		if err := insertCategoryShare(database, s.id, s.user, s.group); err != nil {
			t.Fatal(err)
		}
		if err := insertCategoryShare(database, s.id+"x", s.user, s.group); !IsUniqueViolation(err) {
			t.Errorf("duplicate %s: %v, want a unique violation", s.id, err)
		}
	}
	if err := insertCategoryInvitation(database, "i1"); err != nil {
		t.Fatal(err)
	}
	if err := insertCategoryInvitation(database, "i2"); !IsUniqueViolation(err) {
		t.Errorf("second open category invitation: %v, want a unique violation", err)
	}
}

func TestDeletingCategoryRemovesSharesAndInvitations(t *testing.T) {
	database := openCategorySharing(t)
	if err := insertCategoryShare(database, "s1", "bob", nil); err != nil {
		t.Fatal(err)
	}
	if err := insertCategoryInvitation(database, "i1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE notes SET category_id = NULL WHERE id = 'n1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`DELETE FROM note_categories WHERE id = 'c1'`); err != nil {
		t.Fatal(err)
	}
	if n := sharingRows(t, database, "shares"); n != 0 {
		t.Errorf("shares after deleting the category = %d, want 0", n)
	}
	if n := sharingRows(t, database, "invitations"); n != 0 {
		t.Errorf("invitations after deleting the category = %d, want 0", n)
	}
}

func TestDeletingCreatorKeepsNote(t *testing.T) {
	database := openCategorySharing(t)
	if _, err := database.Exec(`DELETE FROM users WHERE id = 'bob'`); err != nil {
		t.Fatal(err)
	}
	var createdBy sql.NullString
	if err := database.QueryRow(`SELECT created_by FROM notes WHERE id = 'n1'`).Scan(&createdBy); err != nil {
		t.Fatalf("note created by Bob: %v", err)
	}
	if createdBy.Valid {
		t.Errorf("created_by = %q, want NULL", createdBy.String)
	}
}
