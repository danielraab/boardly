package db

import (
	"context"
	"testing"
)

func TestNoteCalDAVMigrationOnExistingData(t *testing.T) {
	db, err := Open(openTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := Migrate(ctx, db, migrationsUpTo(t, "0040")); err != nil {
		t.Fatalf("Migrate to 0040: %v", err)
	}
	const t1 = "2026-01-01T00:00:00.000Z"
	for _, q := range [][]any{
		{`INSERT INTO users (id, email, created_at, updated_at) VALUES ('ann', 'ann@example.org', ?, ?), ('bob', 'bob@example.org', ?, ?)`, t1, t1, t1, t1},
		{`INSERT INTO note_categories (id, user_id, title, created_at, updated_at) VALUES ('home', 'ann', 'Home', ?, ?)`, t1, t1},
		{`INSERT INTO notes (id, user_id, category_id, title, content, created_at, updated_at) VALUES
			('n1', 'ann', 'home', 'One', '{"v":1,"blocks":[]}', ?, ?),
			('n2', 'ann', NULL, 'Two', '{"v":1,"blocks":[]}', ?, ?)`, t1, t1, t1, t1},
		{`INSERT INTO shares (id, owner_id, note_id, user_id, level, created_at) VALUES ('s1', 'ann', 'n2', 'bob', 'read', ?)`, t1},
		{`INSERT INTO shares (id, owner_id, note_category_id, user_id, level, created_at) VALUES ('s2', 'ann', 'home', 'bob', 'edit', ?)`, t1},
		{`INSERT INTO note_flags (note_id, user_id, pinned, archived) VALUES ('n2', 'bob', 1, 0)`},
	} {
		if _, err := db.Exec(q[0].(string), q[1:]...); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, db, Migrations); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	rows, err := db.Query(`SELECT id, uid, dav_name, ical_extra IS NULL, journal_date IS NULL FROM notes ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id, uid, name string
		var noExtra, noJournal bool
		if err := rows.Scan(&id, &uid, &name, &noExtra, &noJournal); err != nil {
			t.Fatal(err)
		}
		if uid != id || name != id+".ics" || !noExtra || !noJournal {
			t.Errorf("note %s: uid %q, name %q, no extra %v, no journal %v", id, uid, name, noExtra, noJournal)
		}
		n++
	}
	if err := rows.Err(); err != nil || n != 2 {
		t.Fatalf("notes: %d, %v", n, err)
	}
	// New notes get their defaults; a second note with the same UID doesn't.
	if _, err := db.Exec(`INSERT INTO notes (id, user_id, title, content, created_at, updated_at) VALUES ('n3', 'ann', 'Three', '{"v":1,"blocks":[]}', ?, ?)`, t1, t1); err != nil {
		t.Fatal(err)
	}
	var uid, name string
	if err := db.QueryRow(`SELECT uid, dav_name FROM notes WHERE id = 'n3'`).Scan(&uid, &name); err != nil || uid != "n3" || name != "n3.ics" {
		t.Errorf("new note: %q %q %v", uid, name, err)
	}
	if _, err := db.Exec(`INSERT INTO notes (id, user_id, title, content, created_at, updated_at, uid, dav_name) VALUES ('n4', 'ann', 'Four', '{"v":1,"blocks":[]}', ?, ?, 'n3', 'x.ics')`, t1, t1); err == nil {
		t.Errorf("a second note with the UID n3 was stored")
	}
	if _, err := db.Exec(`INSERT INTO notes (id, user_id, title, content, created_at, updated_at, uid, dav_name) VALUES ('n5', 'ann', 'Five', '{"v":1,"blocks":[]}', ?, ?, 'u5', 'n3.ics')`, t1, t1); err == nil {
		t.Errorf("a second note named n3.ics without a category was stored")
	}
}
