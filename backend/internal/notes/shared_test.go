package notes

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// share shares the note id of Ann with the user or group at the level.
func (f *fixture) share(id string, user, group any, level string) {
	f.t.Helper()
	if _, err := f.db.Exec(
		`INSERT INTO shares (id, owner_id, note_id, user_id, group_id, level, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), f.user, id, user, group, level, db.FormatTime(f.now)); err != nil {
		f.t.Fatal(err)
	}
}

// group creates a group with the members and returns its ID.
func (f *fixture) group(members ...string) string {
	f.t.Helper()
	id := uuid.NewString()
	now := db.FormatTime(f.now)
	if _, err := f.db.Exec(`INSERT INTO user_groups (id, name, created_at, updated_at) VALUES (?, 'Family', ?, ?)`, id, now, now); err != nil {
		f.t.Fatal(err)
	}
	for _, m := range members {
		if _, err := f.db.Exec(`INSERT INTO user_group_members (group_id, user_id, role, joined_at) VALUES (?, ?, 'member', ?)`, id, m, now); err != nil {
			f.t.Fatal(err)
		}
	}
	return id
}

func TestAccess(t *testing.T) {
	f := newFixture(t)
	n := f.note("Groceries", nil)
	check := func(name, viewer string, want Level) {
		t.Helper()
		owner, level, err := f.s.Access(f.ctx, viewer, n.ID)
		if want == "" {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: %v %q, want ErrNotFound", name, err, level)
			}
			return
		}
		if err != nil || level != want || owner != f.user {
			t.Errorf("%s: %q %q %v, want %q", name, owner, level, err, want)
		}
	}
	check("owner", f.user, LevelOwner)
	check("no share", f.other, "")
	check("signed out", "", "")

	f.share(n.ID, f.other, nil, "read")
	check("direct read", f.other, LevelRead)

	f.share(n.ID, nil, f.group(f.other), "edit")
	check("highest of direct and group", f.other, LevelEdit)

	if _, err := f.db.Exec(`UPDATE users SET delete_after = ? WHERE id = ?`, db.FormatTime(f.now), f.user); err != nil {
		t.Fatal(err)
	}
	check("owner scheduled for deletion", f.other, "")
	check("owner while scheduled", f.user, LevelOwner)

	if _, _, err := f.s.Access(f.ctx, f.other, "doesnotexist"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown note: %v", err)
	}
}

func TestOwnFlagsDontChangeTheNote(t *testing.T) {
	f := newFixture(t)
	n := f.note("Groceries", nil)
	f.share(n.ID, f.other, nil, "read")
	f.tick()
	if err := f.s.SetFlags(f.ctx, f.other, n.ID, ptr(true), nil); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetFlags(f.ctx, f.other, n.ID, nil, ptr(true)); err != nil {
		t.Fatal(err)
	}
	v, err := f.s.View(f.ctx, f.other, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Pinned || !v.Archived || v.Version != n.Version || !v.UpdatedAt.Equal(n.UpdatedAt) {
		t.Errorf("Bob's view: pinned %v archived %v version %d updated %v", v.Pinned, v.Archived, v.Version, v.UpdatedAt)
	}
	own, err := f.s.View(f.ctx, f.user, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if own.Pinned || own.Archived || !own.Shared || own.Level != LevelOwner {
		t.Errorf("Ann's view: %+v", own)
	}

	// Access lost and given again: the flags apply again.
	if _, err := f.db.Exec(`DELETE FROM shares`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.View(f.ctx, f.other, n.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("without a share: %v", err)
	}
	f.share(n.ID, f.other, nil, "read")
	if v, err := f.s.View(f.ctx, f.other, n.ID); err != nil || !v.Archived {
		t.Errorf("shared again: archived %v, %v", v.Archived, err)
	}
}

func TestViewedNotes(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	errands := f.category("Errands", &home)
	shared := f.note("Groceries", &errands)
	f.tick()
	f.note("Plan", nil)
	f.share(shared.ID, f.other, nil, "edit")
	f.tick()
	bobs, err := f.s.CreateNote(f.ctx, f.other, NewNote{Title: ptr("Bob's")})
	if err != nil {
		t.Fatal(err)
	}

	own, err := f.s.ViewedNotes(f.ctx, f.other, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 || own[0].ID != bobs.ID || own[0].Level != LevelOwner {
		t.Fatalf("own only: %+v", own)
	}

	all, err := f.s.ViewedNotes(f.ctx, f.other, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != bobs.ID || all[1].ID != shared.ID {
		t.Fatalf("with shared: %+v", all)
	}
	g := all[1]
	if g.Level != LevelEdit || g.Owner.ID != f.user || g.Owner.Slug == "" || g.Shared ||
		g.CategoryID != nil || g.CategoryTitle == nil || *g.CategoryTitle != "Errands" {
		t.Errorf("shared note: %+v", g)
	}

	anns, err := f.s.ViewedNotes(f.ctx, f.user, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(anns) != 2 {
		t.Fatalf("Ann's notes: %d", len(anns))
	}
	for _, v := range anns {
		if v.ID == shared.ID && (!v.Shared || v.CategoryID == nil || v.CategoryTitle != nil) {
			t.Errorf("Ann's shared note: %+v", v)
		}
		if v.ID != shared.ID && v.Shared {
			t.Errorf("Ann's unshared note marked shared")
		}
	}
}
