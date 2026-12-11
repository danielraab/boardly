package db

import (
	"context"
	"database/sql"
	"slices"
	"testing"
)

// shareRows reads every row of shares or invitations as text, in ID order.
func shareRows(t *testing.T, database *sql.DB, query string) [][]string {
	t.Helper()
	rows, err := database.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for rows.Next() {
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		row := make([]string, len(cols))
		for i, v := range vals {
			if v.Valid {
				row[i] = v.String
			} else {
				row[i] = "<null>"
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func indexNames(t *testing.T, database *sql.DB, table string) []string {
	t.Helper()
	rows, err := database.Query(`SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL ORDER BY name`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

const (
	shareColumns      = `SELECT id, owner_id, dashboard_id, note_id, note_category_id, favourite_folder_id, user_id, group_id, level, created_at FROM shares ORDER BY id`
	invitationColumns = `SELECT id, inviter_id, email, token_hash, locale, dashboard_id, note_id, note_category_id, favourite_folder_id, group_id, level, role, created_at, expires_at FROM invitations ORDER BY id`
)

func TestTodoSharingMigrationOnExistingData(t *testing.T) {
	database, err := Open(openTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx := context.Background()
	if err := Migrate(ctx, database, migrationsUpTo(t, "0038")); err != nil {
		t.Fatalf("Migrate to 0038: %v", err)
	}
	const ts = sharingNow
	for _, q := range []string{
		`INSERT INTO users (id, email, slug, created_at, updated_at) VALUES
		   ('ann', 'ann@example.org', 'ann', '` + ts + `', '` + ts + `'),
		   ('bob', 'bob@example.org', 'bob', '` + ts + `', '` + ts + `')`,
		`INSERT INTO user_groups (id, name, created_at, updated_at) VALUES ('g1', 'Family', '` + ts + `', '` + ts + `')`,
		`INSERT INTO dashboards (id, user_id, slug, title, created_at, updated_at) VALUES ('d1', 'ann', 'one', 'One', '` + ts + `', '` + ts + `')`,
		`INSERT INTO notes (id, user_id, content, created_at, updated_at) VALUES ('n1', 'ann', '{}', '` + ts + `', '` + ts + `')`,
		`INSERT INTO note_categories (id, user_id, title, created_at, updated_at) VALUES ('c1', 'ann', 'Errands', '` + ts + `', '` + ts + `')`,
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, created_at, updated_at) VALUES ('root', 'ann', NULL, 'folder', 0, '` + ts + `', '` + ts + `')`,
		`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, title, created_at, updated_at) VALUES ('f1', 'ann', 'root', 'folder', 0, 'Reading', '` + ts + `', '` + ts + `')`,
		`INSERT INTO shares (id, owner_id, dashboard_id, user_id, level, created_at) VALUES ('s1', 'ann', 'd1', 'bob', 'read', '` + ts + `')`,
		`INSERT INTO shares (id, owner_id, note_id, group_id, level, created_at) VALUES ('s2', 'ann', 'n1', 'g1', 'edit', '` + ts + `')`,
		`INSERT INTO shares (id, owner_id, note_category_id, user_id, level, created_at) VALUES ('s3', 'ann', 'c1', 'bob', 'edit', '` + ts + `')`,
		`INSERT INTO shares (id, owner_id, favourite_folder_id, group_id, level, created_at) VALUES ('s4', 'ann', 'f1', 'g1', 'read', '` + ts + `')`,
		`INSERT INTO invitations (id, inviter_id, email, token_hash, locale, dashboard_id, level, created_at, expires_at) VALUES ('i1', 'ann', 'c@example.org', 'h1', 'en', 'd1', 'read', '` + ts + `', '` + ts + `')`,
		`INSERT INTO invitations (id, inviter_id, email, locale, note_id, level, created_at, expires_at) VALUES ('i2', 'ann', 'c@example.org', 'de', 'n1', 'edit', '` + ts + `', '` + ts + `')`,
		`INSERT INTO invitations (id, inviter_id, email, locale, note_category_id, level, created_at, expires_at) VALUES ('i3', 'ann', 'c@example.org', 'en', 'c1', 'read', '` + ts + `', '` + ts + `')`,
		`INSERT INTO invitations (id, inviter_id, email, locale, favourite_folder_id, level, created_at, expires_at) VALUES ('i4', 'ann', 'c@example.org', 'en', 'f1', 'edit', '` + ts + `', '` + ts + `')`,
		`INSERT INTO invitations (id, inviter_id, email, locale, group_id, role, created_at, expires_at) VALUES ('i5', 'ann', 'c@example.org', 'en', 'g1', 'member', '` + ts + `', '` + ts + `')`,
		`INSERT INTO todo_projects (id, user_id, title, position, created_at, updated_at) VALUES ('p1', 'ann', 'Home', 0, '` + ts + `', '` + ts + `')`,
		`INSERT INTO todos (id, project_id, title, position, created_at, updated_at) VALUES ('t1', 'p1', 'Call plumber', 0, '` + ts + `', '` + ts + `')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	sharesBefore := shareRows(t, database, shareColumns)
	invitationsBefore := shareRows(t, database, invitationColumns)
	shareIndexes := indexNames(t, database, "shares")
	invitationIndexes := indexNames(t, database, "invitations")

	if err := Migrate(ctx, database, Migrations); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if got := shareRows(t, database, shareColumns); !slices.EqualFunc(got, sharesBefore, slices.Equal) {
		t.Errorf("shares after the migration = %v, want %v", got, sharesBefore)
	}
	if got := shareRows(t, database, invitationColumns); !slices.EqualFunc(got, invitationsBefore, slices.Equal) {
		t.Errorf("invitations after the migration = %v, want %v", got, invitationsBefore)
	}
	after := indexNames(t, database, "shares")
	for _, name := range append(shareIndexes, "shares_project_user", "shares_project_group", "shares_project") {
		if !slices.Contains(after, name) {
			t.Errorf("index %s missing on shares", name)
		}
	}
	after = indexNames(t, database, "invitations")
	for _, name := range append(invitationIndexes, "invitations_project_email") {
		if !slices.Contains(after, name) {
			t.Errorf("index %s missing on invitations", name)
		}
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("foreign key violations = %d, want 0", n)
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM todos WHERE created_by = 'ann'`); n != 1 {
		t.Errorf("todos created by the project's owner = %d, want 1", n)
	}
}

// openTodoSharing returns a migrated database with Ann's project "p1" and the
// todo "t1" in it that Bob created.
func openTodoSharing(t *testing.T) *sql.DB {
	t.Helper()
	database := openSharing(t)
	for _, q := range []string{
		`INSERT INTO todo_projects (id, user_id, title, position, created_at, updated_at) VALUES ('p1', 'ann', 'Home', 0, '` + sharingNow + `', '` + sharingNow + `')`,
		`INSERT INTO todos (id, project_id, created_by, title, position, created_at, updated_at) VALUES ('t1', 'p1', 'bob', 'Fix fence', 0, '` + sharingNow + `', '` + sharingNow + `')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return database
}

func insertProjectShare(database *sql.DB, id string, user, group any) error {
	_, err := database.Exec(
		`INSERT INTO shares (id, owner_id, todo_project_id, user_id, group_id, level, created_at)
		 VALUES (?, 'ann', 'p1', ?, ?, 'edit', ?)`, id, user, group, sharingNow)
	return err
}

func insertProjectInvitation(database *sql.DB, id string) error {
	_, err := database.Exec(
		`INSERT INTO invitations (id, inviter_id, email, locale, todo_project_id, level, created_at, expires_at)
		 VALUES (?, 'ann', 'c@example.org', 'en', 'p1', 'read', ?, ?)`, id, sharingNow, sharingNow)
	return err
}

func TestProjectSharePerPrincipalIsUnique(t *testing.T) {
	database := openTodoSharing(t)
	for _, s := range []struct {
		id          string
		user, group any
	}{{"s1", "bob", nil}, {"s2", nil, "g1"}} {
		if err := insertProjectShare(database, s.id, s.user, s.group); err != nil {
			t.Fatal(err)
		}
		if err := insertProjectShare(database, s.id+"x", s.user, s.group); !IsUniqueViolation(err) {
			t.Errorf("duplicate %s: %v, want a unique violation", s.id, err)
		}
	}
	if err := insertProjectInvitation(database, "i1"); err != nil {
		t.Fatal(err)
	}
	if err := insertProjectInvitation(database, "i2"); !IsUniqueViolation(err) {
		t.Errorf("second open project invitation: %v, want a unique violation", err)
	}
	if _, err := database.Exec(
		`INSERT INTO shares (id, owner_id, dashboard_id, todo_project_id, user_id, level, created_at)
		 VALUES ('s9', 'ann', 'd1', 'p1', 'bob', 'read', ?)`, sharingNow); err == nil {
		t.Error("share of a dashboard and a project accepted")
	}
}

func TestDeletingProjectRemovesSharesAndInvitations(t *testing.T) {
	database := openTodoSharing(t)
	if err := insertProjectShare(database, "s1", "bob", nil); err != nil {
		t.Fatal(err)
	}
	if err := insertProjectInvitation(database, "i1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`DELETE FROM todo_projects WHERE id = 'p1'`); err != nil {
		t.Fatal(err)
	}
	if n := sharingRows(t, database, "shares"); n != 0 {
		t.Errorf("shares after deleting the project = %d, want 0", n)
	}
	if n := sharingRows(t, database, "invitations"); n != 0 {
		t.Errorf("invitations after deleting the project = %d, want 0", n)
	}
}

func TestDeletingCreatorKeepsTodo(t *testing.T) {
	database := openTodoSharing(t)
	if _, err := database.Exec(`DELETE FROM users WHERE id = 'bob'`); err != nil {
		t.Fatal(err)
	}
	var createdBy sql.NullString
	if err := database.QueryRow(`SELECT created_by FROM todos WHERE id = 't1'`).Scan(&createdBy); err != nil {
		t.Fatalf("todo created by Bob: %v", err)
	}
	if createdBy.Valid {
		t.Errorf("created_by = %q, want NULL", createdBy.String)
	}
}
