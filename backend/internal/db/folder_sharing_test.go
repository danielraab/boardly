package db

import (
	"context"
	"database/sql"
	"testing"
)

func TestFolderSharingMigrationOnExistingData(t *testing.T) {
	database, err := Open(openTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := context.Background()
	if err := Migrate(ctx, database, migrationsUpTo(t, "0032")); err != nil {
		t.Fatalf("Migrate to 0032: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, slug, created_at, updated_at) VALUES ('ann', 'ann@example.org', 'ann', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, created_at, updated_at) VALUES ('root', 'ann', NULL, 'folder', 0, '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, title, created_at, updated_at) VALUES ('f1', 'ann', 'root', 'folder', 0, 'Recipes', '` + sharingNow + `', '` + sharingNow + `')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, database, Migrations); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM favourite_nodes WHERE created_by = 'ann'`); n != 2 {
		t.Errorf("nodes created by their owner = %d, want 2", n)
	}
}

// openFolderSharing returns a migrated database with Ann's folder "f1" and
// Bob's link "l1" in it, as if Bob added it through a share.
func openFolderSharing(t *testing.T) *sql.DB {
	t.Helper()
	database := openSharing(t)
	for _, q := range []string{
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, created_by, created_at, updated_at) VALUES ('root', 'ann', NULL, 'folder', 0, 'ann', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, title, created_by, created_at, updated_at) VALUES ('f1', 'ann', 'root', 'folder', 0, 'Recipes', 'ann', '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, url, created_by, created_at, updated_at) VALUES ('l1', 'ann', 'f1', 'link', 0, 'https://example.org', 'bob', '` + sharingNow + `', '` + sharingNow + `')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return database
}

func insertFolderShare(database *sql.DB, id string, user, group any) error {
	_, err := database.Exec(
		`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, group_id, level, created_at)
		 VALUES (?, 'ann', 'f1', ?, ?, 'edit', ?)`, id, user, group, sharingNow)
	return err
}

func TestFolderSharePerPrincipalIsUnique(t *testing.T) {
	database := openFolderSharing(t)
	for _, s := range []struct {
		id          string
		user, group any
	}{{"s1", "bob", nil}, {"s2", nil, "g1"}} {
		if err := insertFolderShare(database, s.id, s.user, s.group); err != nil {
			t.Fatal(err)
		}
		if err := insertFolderShare(database, s.id+"x", s.user, s.group); !IsUniqueViolation(err) {
			t.Errorf("duplicate %s: %v, want a unique violation", s.id, err)
		}
	}
	insert := func(id string) error {
		_, err := database.Exec(
			`INSERT INTO invitations (id, inviter_id, email, locale, favourite_folder_id, level, created_at, expires_at)
			 VALUES (?, 'ann', 'c@example.org', 'en', 'f1', 'read', ?, ?)`, id, sharingNow, sharingNow)
		return err
	}
	if err := insert("i1"); err != nil {
		t.Fatal(err)
	}
	if err := insert("i2"); !IsUniqueViolation(err) {
		t.Errorf("second open folder invitation: %v, want a unique violation", err)
	}
}

func TestDeletingCreatorKeepsNode(t *testing.T) {
	database := openFolderSharing(t)
	if _, err := database.Exec(`DELETE FROM users WHERE id = 'bob'`); err != nil {
		t.Fatal(err)
	}
	var createdBy sql.NullString
	if err := database.QueryRow(`SELECT created_by FROM favourite_nodes WHERE id = 'l1'`).Scan(&createdBy); err != nil {
		t.Fatalf("node added by Bob: %v", err)
	}
	if createdBy.Valid {
		t.Errorf("created_by = %q, want NULL", createdBy.String)
	}
}

func TestDeletingFolderRemovesItsShares(t *testing.T) {
	database := openFolderSharing(t)
	if err := insertFolderShare(database, "s1", "bob", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`DELETE FROM favourite_nodes WHERE id = 'f1'`); err != nil {
		t.Fatal(err)
	}
	if n := sharingRows(t, database, "shares"); n != 0 {
		t.Errorf("shares = %d, want 0", n)
	}
}
