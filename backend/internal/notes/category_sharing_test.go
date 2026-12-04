package notes

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/db"
)

// shareCategory shares Ann's category id with the user or group at the level.
func (f *fixture) shareCategory(id string, user, group any, level string) {
	f.t.Helper()
	if _, err := f.db.Exec(
		`INSERT INTO shares (id, owner_id, note_category_id, user_id, group_id, level, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), f.user, id, user, group, level, db.FormatTime(f.now)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) scheduleDeletion(userID string) {
	f.t.Helper()
	if _, err := f.db.Exec(`UPDATE users SET delete_after = ? WHERE id = ?`, db.FormatTime(f.now), userID); err != nil {
		f.t.Fatal(err)
	}
}

func TestCategoryAccess(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	errands := f.category("Errands", &home)
	pharmacy := f.category("Pharmacy", &errands)
	work := f.category("Work", nil)
	check := func(name, viewer, id string, want, wantParent Level, wantRoot string) {
		t.Helper()
		acc, err := f.s.CategoryAccess(f.ctx, viewer, id)
		if want == "" {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: %+v %v, want ErrNotFound", name, acc, err)
			}
			return
		}
		if err != nil || acc.Level != want || acc.Parent != wantParent || acc.OwnerID != f.user || acc.RootID != wantRoot {
			t.Errorf("%s: %+v %v, want %q parent %q root %q", name, acc, err, want, wantParent, wantRoot)
		}
	}
	check("owner", f.user, errands, LevelOwner, LevelOwner, "")
	check("owner, top level", f.user, home, LevelOwner, "", "")
	check("no share", f.other, errands, "", "", "")
	check("signed out", "", errands, "", "", "")
	check("unknown", f.other, "doesnotexist", "", "", "")

	f.shareCategory(errands, f.other, nil, "read")
	check("direct", f.other, errands, LevelRead, "", errands)
	check("inherited", f.other, pharmacy, LevelRead, LevelRead, errands)
	check("above the shared category", f.other, home, "", "", "")
	check("outside", f.other, work, "", "", "")

	f.shareCategory(pharmacy, nil, f.group(f.other), "edit")
	check("higher level further down, through a group", f.other, pharmacy, LevelEdit, LevelRead, errands)
	check("level above stays", f.other, errands, LevelRead, "", errands)

	if _, err := f.db.Exec(`UPDATE shares SET level = 'edit' WHERE note_category_id = ?`, errands); err != nil {
		t.Fatal(err)
	}
	check("edit on the shared category itself", f.other, errands, LevelEdit, "", errands)
	check("subcategory of an edit share", f.other, pharmacy, LevelEdit, LevelEdit, errands)

	f.scheduleDeletion(f.user)
	check("owner scheduled for deletion", f.other, pharmacy, "", "", "")
	check("owner while scheduled", f.user, pharmacy, LevelOwner, LevelOwner, "")
}

func TestAccessThroughCategory(t *testing.T) {
	f := newFixture(t)
	errands := f.category("Errands", nil)
	groceries := f.note("Groceries", &errands)
	check := func(name string, wantLevel, wantCategory Level) {
		t.Helper()
		acc, err := f.s.Access(f.ctx, f.other, groceries.ID)
		if err != nil || acc.Level != wantLevel || acc.Category != wantCategory || acc.OwnerID != f.user {
			t.Errorf("%s: %+v %v, want %q/%q", name, acc, err, wantLevel, wantCategory)
		}
	}
	f.shareCategory(errands, f.other, nil, "read")
	check("only through the category", LevelRead, LevelRead)
	if acc, _ := f.s.Access(f.ctx, f.other, groceries.ID); acc.CanChangeCategory() {
		t.Error("read on the category may change the category")
	}

	f.share(groceries.ID, f.other, nil, "edit")
	check("note share higher than the category", LevelEdit, LevelRead)
	if acc, _ := f.s.Access(f.ctx, f.other, groceries.ID); acc.CanChangeCategory() {
		t.Error("an edit share of the note may change the category")
	}

	f2 := newFixture(t)
	c := f2.category("Errands", nil)
	n := f2.note("Groceries", &c)
	f2.share(n.ID, f2.other, nil, "read")
	f2.shareCategory(c, f2.other, nil, "edit")
	acc, err := f2.s.Access(f2.ctx, f2.other, n.ID)
	if err != nil || acc.Level != LevelEdit || acc.Category != LevelEdit || !acc.CanChangeCategory() {
		t.Errorf("category level higher than the note share: %+v %v", acc, err)
	}
	own, err := f2.s.Access(f2.ctx, f2.user, n.ID)
	if err != nil || own.Level != LevelOwner || !own.CanChangeCategory() {
		t.Errorf("owner: %+v %v", own, err)
	}
}

func TestSharedCategories(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	errands := f.category("Errands", &home)
	pharmacy := f.category("Pharmacy", &errands)
	f.category("Work", nil)
	f.shareCategory(errands, f.other, nil, "read")
	f.shareCategory(pharmacy, f.other, nil, "edit")

	list, err := f.s.SharedCategories(f.ctx, f.other)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("shared categories: %+v", list)
	}
	byID := map[string]SharedCategory{}
	for _, c := range list {
		byID[c.ID] = c
		if c.Owner.ID != f.user {
			t.Errorf("%s: owner %q", c.Title, c.Owner.ID)
		}
	}
	if c := byID[errands]; c.ParentID != nil || c.Level != LevelRead {
		t.Errorf("Errands: %+v, want no parent and read", c)
	}
	if c := byID[pharmacy]; c.ParentID == nil || *c.ParentID != errands || c.Level != LevelEdit {
		t.Errorf("Pharmacy: %+v, want parent Errands and edit", c)
	}
	if _, ok := byID[home]; ok {
		t.Error("Home above the shared category is listed")
	}

	if own, err := f.s.SharedCategories(f.ctx, f.user); err != nil || len(own) != 0 {
		t.Errorf("owner's shared categories: %+v %v", own, err)
	}
	shared, err := f.s.OwnSharedCategories(f.ctx, f.user)
	if err != nil || len(shared) != 2 || !shared[errands] {
		t.Errorf("own shared categories: %v %v", shared, err)
	}

	f.scheduleDeletion(f.user)
	if list, err := f.s.SharedCategories(f.ctx, f.other); err != nil || len(list) != 0 {
		t.Errorf("owner scheduled for deletion: %+v %v", list, err)
	}
}

func TestViewedNotesOfSharedCategories(t *testing.T) {
	f := newFixture(t)
	home := f.category("Home", nil)
	errands := f.category("Errands", &home)
	pharmacy := f.category("Pharmacy", &errands)
	groceries := f.note("Groceries", &errands)
	prescriptions := f.note("Prescriptions", &pharmacy)
	garden := f.note("Garden", &home)
	single := f.note("Single", &home)
	f.shareCategory(errands, f.other, nil, "read")
	f.share(single.ID, f.other, nil, "edit")

	list, err := f.s.ViewedNotes(f.ctx, f.other, true)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Viewed{}
	for _, v := range list {
		byID[v.ID] = v
	}
	if _, ok := byID[garden.ID]; ok || len(list) != 3 {
		t.Fatalf("notes: %d, Garden listed %v", len(list), ok)
	}
	for _, n := range []Note{groceries, prescriptions} {
		v := byID[n.ID]
		if v.Level != LevelRead || v.CategoryID == nil || *v.CategoryID != *n.CategoryID || v.CategoryTitle != nil {
			t.Errorf("%v: %+v", n.Title, v)
		}
	}
	if v := byID[single.ID]; v.Level != LevelEdit || v.CategoryID != nil || v.CategoryTitle == nil || *v.CategoryTitle != "Home" {
		t.Errorf("single shared note outside: %+v", v)
	}

	one, err := f.s.View(f.ctx, f.other, prescriptions.ID)
	if err != nil || one.CategoryID == nil || *one.CategoryID != pharmacy || one.Level != LevelRead {
		t.Errorf("View of Prescriptions: %+v %v", one, err)
	}
	if _, err := f.s.View(f.ctx, f.other, garden.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("View of Garden: %v", err)
	}

	anns, err := f.s.View(f.ctx, f.user, prescriptions.ID)
	if err != nil || !anns.Shared {
		t.Errorf("Ann's note in a shared category isn't shared: %+v %v", anns, err)
	}
	if v, _ := f.s.View(f.ctx, f.user, garden.ID); v.Shared {
		t.Error("Ann's note outside is shared")
	}
}

func TestCreatedBy(t *testing.T) {
	f := newFixture(t)
	errands := f.category("Errands", nil)
	f.shareCategory(errands, f.other, nil, "edit")
	own := f.note("Groceries", &errands)
	hardware, err := f.s.CreateNote(f.ctx, f.user, NewNote{Title: ptr("Hardware"), CategoryID: &errands, CreatedBy: f.other})
	if err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []string{f.user, f.other} {
		v, err := f.s.View(f.ctx, viewer, hardware.ID)
		if err != nil || v.CreatedBy == nil || v.CreatedBy.ID != f.other || v.Owner.ID != f.user {
			t.Errorf("Hardware for %s: %+v %v", viewer, v.CreatedBy, err)
		}
		if v, _ := f.s.View(f.ctx, viewer, own.ID); v.CreatedBy != nil {
			t.Errorf("Groceries for %s has createdBy", viewer)
		}
	}
	if _, err := f.db.Exec(`DELETE FROM users WHERE id = ?`, f.other); err != nil {
		t.Fatal(err)
	}
	if v, err := f.s.View(f.ctx, f.user, hardware.ID); err != nil || v.CreatedBy != nil {
		t.Errorf("after deleting the creator: %+v %v", v.CreatedBy, err)
	}
}
