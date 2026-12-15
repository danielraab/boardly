package notes

import (
	"encoding/json"
	"slices"
	"testing"

	"boardly/internal/db"
)

// davRev returns the note's own revision.
func (f *fixture) davRev(id string) int64 {
	f.t.Helper()
	var rev int64
	if err := f.db.QueryRow(`SELECT dav_revision FROM notes WHERE id = ?`, id).Scan(&rev); err != nil {
		f.t.Fatal(err)
	}
	return rev
}

// tombstones returns "collection viewer name" of every tombstone, viewer
// "-" for all.
func (f *fixture) tombstones() []string {
	f.t.Helper()
	rows, err := f.db.Query(`SELECT collection_id, COALESCE(viewer_id, '-'), dav_name FROM note_dav_tombstones ORDER BY revision`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c, v, n string
		if err := rows.Scan(&c, &v, &n); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, c+" "+v+" "+n)
	}
	return out
}

func (f *fixture) clearTombstones() {
	f.t.Helper()
	if _, err := f.db.Exec(`DELETE FROM note_dav_tombstones`); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) shareRev(userID string) int64 {
	f.t.Helper()
	rev, err := shareRevision(f.ctx, f.db, userID)
	if err != nil {
		f.t.Fatal(err)
	}
	return rev
}

func (f *fixture) davNote(viewer string, c DavCollection, name string) DavNote {
	f.t.Helper()
	n, err := f.s.DavNote(f.ctx, viewer, c, name)
	if err != nil {
		f.t.Fatalf("note %s: %v", name, err)
	}
	return n
}

func (f *fixture) davCollection(sc Scope, id string) DavCollection {
	f.t.Helper()
	c, err := f.s.DavCollection(f.ctx, sc, id)
	if err != nil {
		f.t.Fatalf("collection %s: %v", id, err)
	}
	return c
}

func TestDavRevisionsOnEveryWrite(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	n := f.note("Groceries", &home)
	f.shareCategory(home, f.other, nil, "edit")
	ann := Scope{UserID: f.user, Mode: ScopeAll}
	bob := Scope{UserID: f.other, Mode: ScopeAll, IncludeShared: true}
	annHome := f.davCollection(ann, home)
	bobHome := f.davCollection(bob, home)
	rev := func(sc Scope, c DavCollection) int64 { return f.davNote(sc.UserID, c, n.ID+".ics").Revision }

	steps := []struct {
		name       string
		do         func()
		annChanges bool
	}{
		{"web edit", func() {
			if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, f.s.mustNote(t, n.ID).Version, NotePatch{Title: ptr(ptr("Shopping"))}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"owner's pin", func() {
			if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, f.s.mustNote(t, n.ID).Version, NotePatch{Pinned: ptr(true)}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"connected app", func() {
			sc := Scope{UserID: f.other, Mode: ScopeAll, IncludeShared: true}
			cur, err := f.s.ScopedNote(f.ctx, sc, n.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.SaveScoped(f.ctx, sc, cur, cur.Version, NotePatch{Content: json.RawMessage(`{"v":1,"blocks":[]}`)}); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"merged edit", func() {
			if _, _, err := f.s.SaveNote(f.ctx, f.user, n.ID, Base{Version: 1}, NotePatch{Title: ptr(ptr("Merged"))}, MergeMarkerEnglish); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"viewer's pin", func() {
			if err := f.s.SetFlags(f.ctx, f.other, n.ID, ptr(true), nil); err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, step := range steps {
		annBefore, bobBefore := rev(ann, annHome), rev(bob, bobHome)
		step.do()
		annAfter, bobAfter := rev(ann, annHome), rev(bob, bobHome)
		if bobAfter <= bobBefore {
			t.Errorf("%s: Bob's revision %d, was %d", step.name, bobAfter, bobBefore)
		}
		if (annAfter > annBefore) != step.annChanges {
			t.Errorf("%s: Ann's revision %d, was %d", step.name, annAfter, annBefore)
		}
	}

	// Category changes move the collection's ctag.
	before := f.davCollection(ann, home).CTag
	if _, err := f.s.UpdateCategory(f.ctx, f.user, home, CategoryPatch{Title: ptr("House")}); err != nil {
		t.Fatal(err)
	}
	if after := f.davCollection(ann, home); after.CTag <= before || after.DisplayName != "House" {
		t.Errorf("after the rename: %+v, ctag was %d", after, before)
	}

	// Deleting the category gives its notes a new revision in Notes.
	before = f.davRev(n.ID)
	if err := f.s.DeleteCategory(f.ctx, f.user, home); err != nil {
		t.Fatal(err)
	}
	if after := f.davNote(f.user, f.davCollection(ann, DavNotesID), n.ID+".ics"); after.Revision <= before {
		t.Errorf("after deleting the category: revision %d, was %d", after.Revision, before)
	}
}

func (s *Store) mustNote(t *testing.T, id string) Note {
	t.Helper()
	var owner string
	if err := s.DB.QueryRow(`SELECT user_id FROM notes WHERE id = ?`, id).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	n, err := s.Note(t.Context(), owner, id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDavTombstones(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	work := f.category("Work", nil)
	a := f.note("A", &home)
	b := f.note("B", &home)
	f.share(a.ID, f.other, nil, "read")

	// Archived by the owner: for the owner only.
	if _, err := f.s.UpdateNote(f.ctx, f.user, b.ID, 1, NotePatch{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if got := f.tombstones(); !slices.Equal(got, []string{home + " " + f.user + " " + b.ID + ".ics"}) {
		t.Errorf("owner's archive: %v", got)
	}
	f.clearTombstones()

	// Archived by a viewer: for the viewer, in the category and in Shared
	// notes.
	if err := f.s.SetFlags(f.ctx, f.other, a.ID, nil, ptr(true)); err != nil {
		t.Fatal(err)
	}
	want := []string{home + " " + f.other + " " + a.ID + ".ics", "shared-notes:" + f.other + " " + f.other + " " + a.ID + ".ics"}
	if got := f.tombstones(); !slices.Equal(got, want) {
		t.Errorf("viewer's archive: %v, want %v", got, want)
	}
	f.clearTombstones()

	// A category change keeps the resource name, unless the target has it.
	if _, err := f.s.UpdateNote(f.ctx, f.user, a.ID, 1, NotePatch{CategoryID: ptr(&work)}); err != nil {
		t.Fatal(err)
	}
	want = []string{home + " - " + a.ID + ".ics", "shared-notes:" + f.other + " " + f.other + " " + a.ID + ".ics"}
	if got := f.tombstones(); !slices.Equal(got, want) {
		t.Errorf("category change: %v, want %v", got, want)
	}
	f.clearTombstones()
	c := f.note("C", &home)
	if _, err := f.db.Exec(`UPDATE notes SET dav_name = 'same.ics' WHERE id IN (?, ?)`, c.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateNote(f.ctx, f.user, c.ID, 1, NotePatch{CategoryID: ptr(&work)}); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := f.db.QueryRow(`SELECT dav_name FROM notes WHERE id = ?`, c.ID).Scan(&name); err != nil || name != c.ID+".ics" {
		t.Errorf("clashing name: %q, %v", name, err)
	}
	// Deleting Work moves its notes to the top level; clashes get their ID.
	d := f.note("D", nil)
	if _, err := f.db.Exec(`UPDATE notes SET dav_name = 'same.ics' WHERE id = ?`, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteCategory(f.ctx, f.user, work); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT dav_name FROM notes WHERE id = ?`, a.ID).Scan(&name); err != nil || name != a.ID+".ics" {
		t.Errorf("clash on category deletion: %q, %v", name, err)
	}
	f.clearTombstones()

	// Delete: everywhere, and in Shared notes of the note's viewers.
	if err := f.s.DeleteNote(f.ctx, f.user, a.ID); err != nil {
		t.Fatal(err)
	}
	want = []string{"notes:" + f.user + " - " + a.ID + ".ics", "shared-notes:" + f.other + " " + f.other + " " + a.ID + ".ics"}
	if got := f.tombstones(); !slices.Equal(got, want) {
		t.Errorf("delete: %v, want %v", got, want)
	}
}

func TestDavShareRevision(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	errands := f.category("Errands", nil)
	n := f.note("Groceries", nil)
	group := f.group()
	steps := []struct {
		name string
		do   func(t *testing.T)
	}{
		{"note shared", func(t *testing.T) { f.share(n.ID, f.other, nil, "read") }},
		{"level changed", func(t *testing.T) {
			if _, err := f.db.Exec(`UPDATE shares SET level = 'edit' WHERE note_id = ?`, n.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{"note unshared", func(t *testing.T) {
			if _, err := f.db.Exec(`DELETE FROM shares WHERE note_id = ?`, n.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{"group joined", func(t *testing.T) {
			if _, err := f.db.Exec(`INSERT INTO user_group_members (group_id, user_id, role, joined_at) VALUES (?, ?, 'member', ?)`,
				group, f.other, db.FormatTime(f.now)); err != nil {
				t.Fatal(err)
			}
		}},
		{"category shared with a group", func(t *testing.T) { f.shareCategory(home, nil, group, "read") }},
		{"category moved", func(t *testing.T) {
			if _, err := f.s.UpdateCategory(f.ctx, f.user, errands, CategoryPatch{ParentID: ptr(&home)}); err != nil {
				t.Fatal(err)
			}
		}},
		{"owner scheduled for deletion", func(t *testing.T) { f.scheduleDeletion(f.user) }},
		{"group left", func(t *testing.T) {
			if _, err := f.db.Exec(`DELETE FROM user_group_members WHERE user_id = ?`, f.other); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, step := range steps {
		before := f.shareRev(f.other)
		step.do(t)
		if after := f.shareRev(f.other); after <= before {
			t.Errorf("%s: share revision %d, was %d", step.name, after, before)
		}
	}
	if f.shareRev(f.user) != 0 {
		t.Errorf("the owner's share revision changed: %d", f.shareRev(f.user))
	}
}

func TestDavDataKeptThroughWebWrites(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	sc := Scope{UserID: f.user, Mode: ScopeAll}
	c := f.davCollection(sc, home)
	extra := "BEGIN:VCALENDAR\r\nBEGIN:VJOURNAL\r\nCATEGORIES:meeting\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n"
	in := DavNoteInput{UID: "abc", Title: ptr("Standup"), Extra: &extra, Journal: &JournalStart{Date: "2026-12-15"}}
	created, err := f.s.DavPut(f.ctx, f.user, c, "standup.ics", in, func(string) bool { return true }, func(*DavNote) error { return nil })
	if err != nil || !created {
		t.Fatalf("put: %v %v", created, err)
	}
	n := f.davNote(f.user, c, "standup.ics")
	for _, p := range []NotePatch{
		{Content: json.RawMessage(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"x"}]}]}`)},
		{Pinned: ptr(true)},
		{Title: ptr(ptr("Standup!"))},
	} {
		cur := f.s.mustNote(t, n.ID)
		if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, cur.Version, p); err != nil {
			t.Fatal(err)
		}
	}
	// A merged save based on an older version.
	if _, _, err := f.s.SaveNote(f.ctx, f.user, n.ID, Base{Version: 2}, NotePatch{Content: json.RawMessage(`{"v":1,"blocks":[]}`)}, MergeMarkerEnglish); err != nil {
		t.Fatal(err)
	}
	got := f.davNote(f.user, c, "standup.ics")
	if got.UID != "abc" || got.ICalExtra == nil || *got.ICalExtra != extra || got.Journal == nil || got.Journal.Date != "2026-12-15" {
		t.Errorf("after web writes: uid %q, extra %v, journal %+v", got.UID, got.ICalExtra, got.Journal)
	}
	// Archiving takes it out of the collection, unarchiving brings it back
	// under its name.
	cur := f.s.mustNote(t, n.ID)
	if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, cur.Version, NotePatch{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DavNote(f.ctx, f.user, c, "standup.ics"); err != ErrNotFound {
		t.Errorf("archived note: %v", err)
	}
	if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, cur.Version+1, NotePatch{Archived: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if got := f.davNote(f.user, c, "standup.ics"); got.UID != "abc" {
		t.Errorf("unarchived: %+v", got)
	}
}

func TestSweepDavTombstones(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	sc := Scope{UserID: f.user, Mode: ScopeAll}
	a := f.note("A", &home)
	if err := f.s.DeleteNote(f.ctx, f.user, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE note_dav_tombstones SET deleted_at = '2026-01-01T00:00:00.000Z'`); err != nil {
		t.Fatal(err)
	}
	b := f.note("B", &home)
	if err := f.s.DeleteNote(f.ctx, f.user, b.ID); err != nil {
		t.Fatal(err)
	}
	removedRev := int64(0)
	if err := f.db.QueryRow(`SELECT MAX(revision) FROM note_dav_tombstones WHERE dav_name = ?`, a.ID+".ics").Scan(&removedRev); err != nil {
		t.Fatal(err)
	}
	n, err := f.s.SweepDavTombstones(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	if got := f.tombstones(); !slices.Equal(got, []string{home + " - " + b.ID + ".ics"}) {
		t.Errorf("left: %v", got)
	}
	if got := f.davCollection(sc, home).Pruned; got != removedRev {
		t.Errorf("pruned %d, want %d", got, removedRev)
	}
}
