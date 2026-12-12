package todos

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// revision returns a todo's dav_revision.
func (f *fixture) revision(id string) int64 {
	f.t.Helper()
	var r int64
	if err := f.s.DB.QueryRow(`SELECT dav_revision FROM todos WHERE id = ?`, id).Scan(&r); err != nil {
		f.t.Fatal(err)
	}
	return r
}

// ctag returns the CTag of Ann's collection of the project.
func (f *fixture) ctag(projectID string) int64 {
	f.t.Helper()
	c, err := f.s.DavCollection(f.ctx, f.ann, DavScope{}, projectID)
	if err != nil {
		f.t.Fatal(err)
	}
	return c.CTag
}

// removed returns the resource names removed from the project after since.
func (f *fixture) removed(projectID string, since int64) []string {
	f.t.Helper()
	_, names, err := f.s.DavChanges(f.ctx, projectID, since)
	if err != nil {
		f.t.Fatal(err)
	}
	return names
}

const recurringData = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:w\r\nRRULE:FREQ=DAILY\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"

func noCheck(*Todo) error  { return nil }
func allScope(string) bool { return true }

func TestTodoUIDAndName(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	todo := f.todo(NewTodo{ProjectID: home.ID, Title: "Call plumber"})
	if todo.UID != todo.ID || todo.DavName != todo.ID+".ics" || todo.Recurring {
		t.Errorf("uid %q, name %q, recurring %v; want the ID, ID.ics and false", todo.UID, todo.DavName, todo.Recurring)
	}
	// UIDs are unique per owner, resource names per project.
	if _, err := f.s.DB.Exec(`UPDATE todos SET uid = 'x'`); err != nil {
		t.Fatal(err)
	}
	f.todo(NewTodo{ProjectID: home.ID, Title: "Second"})
	if _, err := f.s.DB.Exec(`UPDATE todos SET uid = 'x'`); err == nil {
		t.Error("two todos of one owner got the same UID")
	}
	if _, err := f.s.DB.Exec(`UPDATE todos SET dav_name = 'a.ics'`); err == nil {
		t.Error("two todos of one project got the same resource name")
	}
}

func TestRevisionsOnEveryWrite(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	work := f.project("Work", nil)
	mow := f.todo(NewTodo{ProjectID: home.ID, Title: "Mow lawn"})
	fuel := f.todo(NewTodo{ProjectID: home.ID, Title: "Buy fuel", ParentID: &mow.ID})

	steps := []struct {
		name string
		do   func()
		ids  []string
	}{
		{"rename", func() { f.patch(mow, TodoPatch{Title: ptr("Mow the lawn")}) }, []string{mow.ID}},
		{"complete with cascade", func() { f.patch(mow, TodoPatch{Done: ptr(true)}) }, []string{mow.ID, fuel.ID}},
		{"reopen subtask with cascade", func() { f.patch(fuel, TodoPatch{Done: ptr(false)}) }, []string{mow.ID, fuel.ID}},
		{"reorder", func() {
			f.todo(NewTodo{ProjectID: home.ID, Title: "Other", Position: ptr(0)})
		}, []string{mow.ID}},
	}
	for _, st := range steps {
		before := map[string]int64{}
		for _, id := range st.ids {
			before[id] = f.revision(id)
		}
		ctag := f.ctag(home.ID)
		st.do()
		for _, id := range st.ids {
			if f.revision(id) <= before[id] {
				t.Errorf("%s: revision of %s didn't go up", st.name, f.get(id).Title)
			}
		}
		if f.ctag(home.ID) <= ctag {
			t.Errorf("%s: CTag of Home didn't go up", st.name)
		}
	}

	// Moving out leaves tombstones for the todo and its subtask in Home.
	since := f.ctag(home.ID)
	workTag := f.ctag(work.ID)
	f.patch(f.get(mow.ID), TodoPatch{ProjectID: &work.ID})
	if got := f.removed(home.ID, since); !slices.Contains(got, mow.DavName) || !slices.Contains(got, fuel.DavName) {
		t.Errorf("removed after move = %v, want both resources", got)
	}
	if f.ctag(work.ID) <= workTag {
		t.Error("CTag of Work didn't go up when a todo moved in")
	}

	// Deleting leaves tombstones, also for subtasks removed by the cascade.
	since = f.ctag(work.ID)
	if err := f.s.DeleteTodo(f.ctx, f.ann, mow.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.removed(work.ID, since); len(got) != 2 {
		t.Errorf("removed after delete = %v, want both resources", got)
	}

	// Renaming the project changes the CTag of its subprojects too.
	garden := f.project("Garden", &home)
	gardenTag := f.ctag(garden.ID)
	if _, err := f.s.UpdateProject(f.ctx, f.ann, home.ID, ProjectPatch{Title: ptr("House")}); err != nil {
		t.Fatal(err)
	}
	if f.ctag(garden.ID) <= gardenTag {
		t.Error("CTag of Garden didn't go up when Home was renamed")
	}

	// Deleting a section deletes its todos and leaves tombstones.
	sec, err := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Spring"})
	if err != nil {
		t.Fatal(err)
	}
	weed := f.todo(NewTodo{ProjectID: home.ID, SectionID: &sec.ID, Title: "Weed"})
	since = f.ctag(home.ID)
	if _, err := f.s.DeleteSection(f.ctx, f.ann, sec.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.removed(home.ID, since); !slices.Equal(got, []string{weed.DavName}) {
		t.Errorf("removed after section delete = %v", got)
	}
}

func TestRecurringTodos(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	chores := f.todo(NewTodo{ProjectID: home.ID, Title: "Garden chores"})
	weed := f.todo(NewTodo{ProjectID: home.ID, Title: "Weed beds", ParentID: &chores.ID})
	water := f.todo(NewTodo{ProjectID: home.ID, Title: "Water plants", ParentID: &chores.ID})
	f.exec(`UPDATE todos SET ical_extra = ?, recurring = 1 WHERE id = ?`, recurringData, water.ID)

	if !f.get(water.ID).Recurring {
		t.Fatal("Water plants isn't recurring")
	}
	if _, _, err := f.patch(water, TodoPatch{Done: ptr(true)}); !errors.Is(err, ErrRecurringTodo) {
		t.Errorf("completing a recurring todo: %v, want ErrRecurringTodo", err)
	}
	if _, _, err := f.patch(water, TodoPatch{Title: ptr("Water the plants")}); err != nil {
		t.Errorf("renaming a recurring todo: %v", err)
	}
	// The cascade leaves the recurring subtask open.
	if _, _, err := f.s.UpdateTodo(f.ctx, f.ann, chores.ID, TodoPatch{Version: f.get(chores.ID).Version, Done: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if !f.get(weed.ID).Done || f.get(water.ID).Done || !f.get(chores.ID).Done {
		t.Errorf("after completing the parent: weed %v, water %v, chores %v; want true, false, true",
			f.get(weed.ID).Done, f.get(water.ID).Done, f.get(chores.ID).Done)
	}
}

func TestStoredDataAdjusted(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	todo := f.todo(NewTodo{ProjectID: home.ID, Title: "Call"})
	data := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:a\r\nX-ALT-DESC:<b>x</b>\r\n" +
		"DURATION:PT1H\r\nPERCENT-COMPLETE:40\r\nSTATUS:IN-PROCESS\r\nCATEGORIES:Phone\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	f.exec(`UPDATE todos SET ical_extra = ?, ical_priority = 7, priority = 'low' WHERE id = ?`, data, todo.ID)
	f.patch(todo, TodoPatch{Title: ptr("Call plumber")})
	if got := *f.get(todo.ID).ICalExtra; got != data || *f.get(todo.ID).ICalPriority != 7 {
		t.Errorf("a rename changed the stored data: %q", got)
	}
	f.patch(todo, TodoPatch{Description: []byte(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"x"}]}]}`)})
	f.patch(todo, TodoPatch{Due: ptr(&Due{Date: "2026-12-24"})})
	f.patch(todo, TodoPatch{Done: ptr(true)})
	f.patch(todo, TodoPatch{Priority: ptr(PriorityUrgent)})
	got := f.get(todo.ID)
	want := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:a\r\nCATEGORIES:Phone\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	if *got.ICalExtra != want {
		t.Errorf("stored data = %q, want %q", *got.ICalExtra, want)
	}
	if got.ICalPriority != nil {
		t.Errorf("raw priority = %v after a change in Boardly, want nil", *got.ICalPriority)
	}
}

func TestDavPut(t *testing.T) {
	s := newSharing(t)
	f := s.fixture
	in := DavInput{UID: "a1b2", Title: "Buy milk", Priority: PriorityNormal}
	got, created, err := f.s.DavPut(f.ctx, f.ann, s.home.ID, "a1b2.ics", in, allScope, noCheck)
	if err != nil || !created {
		t.Fatalf("creating: %v, created %v", err, created)
	}
	if got.UID != "a1b2" || got.DavName != "a1b2.ics" || got.SectionID != nil || got.ParentID != nil {
		t.Errorf("created %+v", got)
	}
	// A subtask of it.
	sub := DavInput{UID: "c3", Title: "Oat milk", Priority: PriorityNormal, ParentUID: ptr("a1b2")}
	child, _, err := f.s.DavPut(f.ctx, f.ann, s.home.ID, "c3.ics", sub, allScope, noCheck)
	if err != nil || child.ParentID == nil || *child.ParentID != got.ID {
		t.Fatalf("subtask: %v, %+v", err, child)
	}
	// Parents that don't work.
	for name, uid := range map[string]string{"missing": "nope", "itself": "a1b2"} {
		bad := DavInput{UID: "a1b2", Title: "Buy milk", Priority: PriorityNormal, ParentUID: ptr(uid)}
		if name == "missing" {
			bad.UID = "new"
		}
		if _, _, err := f.s.DavPut(f.ctx, f.ann, s.home.ID, bad.UID+".ics", bad, allScope, noCheck); !errors.Is(err, ErrInvalidParent) {
			t.Errorf("parent %s: %v, want ErrInvalidParent", name, err)
		}
	}
	cycle := DavInput{UID: "a1b2", Title: "Buy milk", Priority: PriorityNormal, ParentUID: ptr("c3")}
	if _, _, err := f.s.DavPut(f.ctx, f.ann, s.home.ID, "a1b2.ics", cycle, allScope, noCheck); !errors.Is(err, ErrInvalidParent) {
		t.Errorf("cycle: %v, want ErrInvalidParent", err)
	}
	// Completing cascades with the client's completion time.
	at := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	done := in
	done.Done, done.CompletedAt = true, &at
	if _, created, err := f.s.DavPut(f.ctx, f.ann, s.home.ID, "a1b2.ics", done, allScope, noCheck); err != nil || created {
		t.Fatalf("completing: %v, created %v", err, created)
	}
	if c := f.get(child.ID); !c.Done || !c.CompletedAt.Equal(at) {
		t.Errorf("subtask after completing: done %v at %v", c.Done, c.CompletedAt)
	}
	// The same UID under another name in the same collection.
	var conflict *UIDConflictError
	if _, _, err := f.s.DavPut(f.ctx, f.ann, s.home.ID, "other.ics", in, allScope, noCheck); !errors.As(err, &conflict) || conflict.DavName != "a1b2.ics" {
		t.Errorf("UID conflict: %v", err)
	}
	// A PUT into Work with the same UID moves the todo with its subtask.
	before := f.ctag(s.home.ID)
	moved, created, err := f.s.DavPut(f.ctx, f.ann, s.work.ID, "milk.ics", in, allScope, noCheck)
	if err != nil || !created || moved.ID != got.ID || moved.ProjectID != s.work.ID {
		t.Fatalf("move by PUT: %v, created %v, %+v", err, created, moved)
	}
	if c := f.get(child.ID); c.ProjectID != s.work.ID || c.DavName != "c3.ics" {
		t.Errorf("subtask after the move: %+v", c)
	}
	if got := f.removed(s.home.ID, before); len(got) != 2 {
		t.Errorf("removed from Home = %v", got)
	}
	if _, err := f.s.DavTodo(f.ctx, s.home.ID, "a1b2.ics"); !errors.Is(err, ErrNotFound) {
		t.Errorf("old resource: %v, want ErrNotFound", err)
	}
	// Read-only for Bob at the level read.
	s.share(s.home, f.bob, LevelRead)
	if _, _, err := f.s.DavPut(f.ctx, f.bob, s.home.ID, "x.ics", DavInput{UID: "x", Title: "x", Priority: PriorityNormal}, allScope, noCheck); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Bob's PUT: %v, want ErrReadOnly", err)
	}
	// MOVE back to Home under a new name.
	if created, err := f.s.DavMove(f.ctx, f.ann, s.work.ID, "milk.ics", s.home.ID, "m.ics", false, noCheck); err != nil || !created {
		t.Fatalf("MOVE: %v, created %v", err, created)
	}
	if m := f.get(got.ID); m.ProjectID != s.home.ID || m.DavName != "m.ics" || m.ParentID != nil {
		t.Errorf("after MOVE: %+v", m)
	}
	if _, err := f.s.DavMove(f.ctx, f.ann, s.home.ID, "m.ics", s.errand.ID, "m.ics", false, noCheck); !errors.Is(err, ErrNotFound) {
		t.Errorf("MOVE to Bob's project: %v, want ErrNotFound", err)
	}
	// DELETE takes the subtask along.
	if err := f.s.DavDelete(f.ctx, f.ann, s.home.ID, "m.ics", noCheck); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Todo(f.ctx, f.ann, child.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("subtask after DELETE: %v", err)
	}
	f.checkInvariants()
}

func TestDavCollections(t *testing.T) {
	s := newSharing(t)
	f := s.fixture
	s.share(s.home, f.bob, LevelRead)
	names := func(user string, scope DavScope) []string {
		t.Helper()
		list, err := f.s.DavCollections(f.ctx, user, scope)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range list {
			out = append(out, c.DisplayName)
		}
		return out
	}
	if got := names(f.ann, DavScope{}); !slices.Equal(got, []string{"Home", "Home / Garden", "Home / Garden / Beds", "Work"}) {
		t.Errorf("Ann's collections = %v", got)
	}
	if got := names(f.ann, DavScope{RootProjectID: &s.garden.ID}); !slices.Equal(got, []string{"Garden", "Garden / Beds"}) {
		t.Errorf("Ann's collections below Garden = %v", got)
	}
	if got := names(f.bob, DavScope{}); !slices.Equal(got, []string{"Errands"}) {
		t.Errorf("Bob's collections without shared = %v", got)
	}
	ann := " (" + s.home.Owner.Slug + ")"
	if got := names(f.bob, DavScope{IncludeShared: true}); !slices.Equal(got, []string{"Errands", "Home" + ann, "Home / Garden" + ann, "Home / Garden / Beds" + ann}) {
		t.Errorf("Bob's collections with shared = %v", got)
	}
	if _, err := f.s.DavCollection(f.ctx, f.ann, DavScope{RootProjectID: &s.garden.ID}, s.work.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Work outside the root: %v", err)
	}
}

func TestSweepTombstones(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	todo := f.todo(NewTodo{ProjectID: home.ID, Title: "Old"})
	if err := f.s.DeleteTodo(f.ctx, f.ann, todo.ID); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE todo_dav_tombstones SET deleted_at = '2026-10-01T00:00:00.000Z'`)
	n, err := f.s.SweepTombstones(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("sweep: %d, %v", n, err)
	}
	c, err := f.s.DavCollection(f.ctx, f.ann, DavScope{}, home.ID)
	if err != nil || c.Pruned == 0 {
		t.Errorf("pruned = %d, %v; want the removed revision", c.Pruned, err)
	}
}
