package todos

import (
	"errors"
	"testing"

	"boardly/internal/users"
)

// sharing is a fixture with Ann's "Home" with "Garden" below it and "Beds"
// below "Garden", her unshared "Work", and Bob's own "Errands". Carol is a
// third user, and the group "Family" has Bob as its only member.
type sharing struct {
	*fixture
	carol                            string
	home, garden, beds, work, errand Project
}

func newSharing(t *testing.T) *sharing {
	t.Helper()
	f := newFixture(t)
	carol, err := users.NewStore(f.s.DB).EnsureByEmail(f.ctx, f.s.DB, "carol@example.org")
	if err != nil {
		t.Fatal(err)
	}
	s := &sharing{fixture: f, carol: carol.ID}
	s.home = f.project("Home", nil)
	s.garden = f.project("Garden", &s.home)
	s.beds = f.project("Beds", &s.garden)
	s.work = f.project("Work", nil)
	if s.errand, err = f.s.CreateProject(f.ctx, f.bob, NewProject{Title: "Errands"}); err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO user_groups (id, name, created_at, updated_at) VALUES ('family', 'Family', ?, ?)`, stamp, stamp)
	f.exec(`INSERT INTO user_group_members (group_id, user_id, role, joined_at) VALUES ('family', ?, 'member', ?)`, f.bob, stamp)
	return s
}

const stamp = "2026-12-01T10:00:00.000Z"

func (f *fixture) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.s.DB.Exec(q, args...); err != nil {
		f.t.Fatal(err)
	}
}

// share shares the project with the user or, for the user "family", with
// the group "Family".
func (s *sharing) share(project Project, user string, level Level) string {
	s.t.Helper()
	id := project.ID + "/" + user + "/" + string(level)
	var u, g any = user, nil
	if user == "family" {
		u, g = nil, "family"
	}
	s.exec(`INSERT INTO shares (id, owner_id, todo_project_id, user_id, group_id, level, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, project.Owner.ID, project.ID, u, g, string(level), stamp)
	return id
}

func wantErrIs(t *testing.T, name string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: error = %v, want %v", name, got, want)
	}
}

func TestProjectAccessLevels(t *testing.T) {
	s := newSharing(t)
	if a, err := s.s.ProjectAccess(s.ctx, s.ann, s.garden.ID); err != nil || a.Level != LevelOwner || a.Parent != LevelOwner {
		t.Errorf("owner's access to Garden = %+v, %v", a, err)
	}
	if a, err := s.s.ProjectAccess(s.ctx, s.ann, s.home.ID); err != nil || a.Level != LevelOwner || a.Parent != "" {
		t.Errorf("owner's access to Home = %+v, %v", a, err)
	}
	_, err := s.s.ProjectAccess(s.ctx, s.bob, s.home.ID)
	wantErrIs(t, "no share", err, ErrNotFound)

	// Inherited level, through a group.
	s.share(s.home, "family", LevelRead)
	for _, p := range []Project{s.home, s.garden, s.beds} {
		if a, err := s.s.ProjectAccess(s.ctx, s.bob, p.ID); err != nil || a.Level != LevelRead || a.OwnerID != s.ann {
			t.Errorf("Bob's access to %s = %+v, %v", p.Title, a, err)
		}
	}
	if a, _ := s.s.ProjectAccess(s.ctx, s.bob, s.home.ID); a.Parent != "" {
		t.Errorf("parent level of the shared project = %q, want none", a.Parent)
	}
	_, err = s.s.ProjectAccess(s.ctx, s.bob, s.work.ID)
	wantErrIs(t, "project outside the shared one", err, ErrNotFound)

	// Higher level further down; the highest wins.
	s.share(s.garden, s.bob, LevelEdit)
	if a, _ := s.s.ProjectAccess(s.ctx, s.bob, s.beds.ID); a.Level != LevelEdit || a.Parent != LevelEdit {
		t.Errorf("Bob's access to Beds = %+v", a)
	}
	if a, _ := s.s.ProjectAccess(s.ctx, s.bob, s.garden.ID); a.Level != LevelEdit || a.Parent != LevelRead {
		t.Errorf("Bob's access to Garden = %+v", a)
	}
	if a, _ := s.s.ProjectAccess(s.ctx, s.bob, s.home.ID); a.Level != LevelRead {
		t.Errorf("Bob's access to Home = %+v", a)
	}

	// Nobody has access while the owner is scheduled for deletion.
	s.exec(`UPDATE users SET delete_after = ? WHERE id = ?`, stamp, s.ann)
	_, err = s.s.ProjectAccess(s.ctx, s.bob, s.garden.ID)
	wantErrIs(t, "owner scheduled for deletion", err, ErrNotFound)
	if _, err := s.s.ProjectAccess(s.ctx, s.ann, s.garden.ID); err != nil {
		t.Errorf("owner's own access while scheduled for deletion: %v", err)
	}
}

func TestSharedProjectsList(t *testing.T) {
	s := newSharing(t)
	s.share(s.garden, s.bob, LevelRead)
	s.share(s.beds, "family", LevelEdit)

	own, err := s.s.Projects(s.ctx, s.bob, false)
	if err != nil || len(own) != 1 || own[0].ID != s.errand.ID || own[0].Level != LevelOwner || own[0].Shared {
		t.Fatalf("Bob's own projects = %+v, %v", own, err)
	}
	all, err := s.s.Projects(s.ctx, s.bob, true)
	if err != nil || len(all) != 3 {
		t.Fatalf("with shared = %+v, %v", all, err)
	}
	garden, beds := all[1], all[2]
	if garden.ID != s.garden.ID || garden.ParentID != nil || garden.Level != LevelRead || garden.Owner.ID != s.ann || garden.Shared {
		t.Errorf("Garden = %+v", garden)
	}
	if beds.ID != s.beds.ID || beds.ParentID == nil || *beds.ParentID != s.garden.ID || beds.Level != LevelEdit {
		t.Errorf("Beds = %+v", beds)
	}

	// The single project as Bob sees it: nothing above Garden.
	if p, err := s.s.Project(s.ctx, s.bob, s.garden.ID); err != nil || p.ParentID != nil || p.Level != LevelRead {
		t.Errorf("Garden for Bob = %+v, %v", p, err)
	}
	_, err = s.s.Project(s.ctx, s.bob, s.home.ID)
	wantErrIs(t, "Home for Bob", err, ErrNotFound)

	// The owner's shared flag covers the subprojects.
	list, err := s.s.Projects(s.ctx, s.ann, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		want := p.ID == s.garden.ID || p.ID == s.beds.ID
		if p.Shared != want || p.Level != LevelOwner {
			t.Errorf("Ann's %s: shared %v, level %s", p.Title, p.Shared, p.Level)
		}
	}
	if p, _ := s.s.Project(s.ctx, s.ann, s.beds.ID); !p.Shared {
		t.Errorf("Ann's Beds isn't shared")
	}

	// The owner's own preferences stay their own.
	if _, err := s.s.SetPrefs(s.ctx, s.bob, s.garden.ID, PrefsPatch{View: ptr(ViewBoard)}); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.s.Project(s.ctx, s.ann, s.garden.ID); p.Prefs.View != ViewList {
		t.Errorf("Ann's view = %s, want list", p.Prefs.View)
	}
	if p, _ := s.s.Project(s.ctx, s.bob, s.garden.ID); p.Prefs.View != ViewBoard {
		t.Errorf("Bob's view = %s, want board", p.Prefs.View)
	}
	_, err = s.s.SetPrefs(s.ctx, s.bob, s.work.ID, PrefsPatch{View: ptr(ViewBoard)})
	wantErrIs(t, "prefs of an unshared project", err, ErrNotFound)

	// Owner scheduled for deletion.
	s.exec(`UPDATE users SET delete_after = ? WHERE id = ?`, stamp, s.ann)
	if all, _ := s.s.Projects(s.ctx, s.bob, true); len(all) != 1 {
		t.Errorf("while Ann is scheduled for deletion = %+v", all)
	}
}

func TestReadLevel(t *testing.T) {
	s := newSharing(t)
	plumber := s.todo(NewTodo{ProjectID: s.home.ID, Title: "Call plumber"})
	sec, err := s.s.CreateSection(s.ctx, s.ann, NewSection{ProjectID: s.home.ID, Title: "Inside"})
	if err != nil {
		t.Fatal(err)
	}
	s.share(s.home, s.bob, LevelRead)

	if got, err := s.s.Todo(s.ctx, s.bob, plumber.ID); err != nil || got.Title != "Call plumber" {
		t.Errorf("reading a todo = %+v, %v", got, err)
	}
	secs, list, err := s.s.ProjectTodos(s.ctx, s.bob, s.home.ID, true)
	if err != nil || len(secs) != 1 || len(list) != 1 {
		t.Errorf("project todos = %v %v, %v", secs, list, err)
	}

	_, _, err = s.s.UpdateTodo(s.ctx, s.bob, plumber.ID, TodoPatch{Version: plumber.Version, Done: ptr(true)})
	wantErrIs(t, "tick off", err, ErrNotFound)
	if got := s.get(plumber.ID); got.Done {
		t.Error("reader ticked off the todo")
	}
	_, err = s.s.CreateTodo(s.ctx, s.bob, NewTodo{ProjectID: s.home.ID, Title: "x"})
	wantErrIs(t, "add a todo", err, ErrInvalidTodo)
	wantErrIs(t, "delete a todo", s.s.DeleteTodo(s.ctx, s.bob, plumber.ID), ErrNotFound)
	_, err = s.s.CreateSection(s.ctx, s.bob, NewSection{ProjectID: s.home.ID, Title: "x"})
	wantErrIs(t, "add a section", err, ErrInvalidSection)
	_, err = s.s.UpdateSection(s.ctx, s.bob, sec.ID, SectionPatch{Title: ptr("x")})
	wantErrIs(t, "rename a section", err, ErrNotFound)
	_, err = s.s.DeleteSection(s.ctx, s.bob, sec.ID)
	wantErrIs(t, "delete a section", err, ErrNotFound)
	_, err = s.s.CreateProject(s.ctx, s.bob, NewProject{Title: "x", ParentID: &s.home.ID})
	wantErrIs(t, "add a subproject", err, ErrInvalidProject)
	_, err = s.s.UpdateProject(s.ctx, s.bob, s.garden.ID, ProjectPatch{Title: ptr("x")})
	wantErrIs(t, "rename a subproject", err, ErrNotFound)
	wantErrIs(t, "delete a subproject", s.s.DeleteProject(s.ctx, s.bob, s.garden.ID), ErrNotFound)
}

func TestEditLevel(t *testing.T) {
	s := newSharing(t)
	plumber := s.todo(NewTodo{ProjectID: s.home.ID, Title: "Call plumber"})
	s.share(s.home, s.bob, LevelEdit)

	// Adding a todo: it is Ann's, and records Bob.
	fence, err := s.s.CreateTodo(s.ctx, s.bob, NewTodo{ProjectID: s.home.ID, Title: "Fix fence"})
	if err != nil {
		t.Fatal(err)
	}
	if fence.CreatedBy == nil || fence.CreatedBy.ID != s.bob {
		t.Errorf("createdBy = %+v", fence.CreatedBy)
	}
	if got, _ := s.s.Todo(s.ctx, s.ann, fence.ID); got.CreatedBy == nil || got.CreatedBy.ID != s.bob {
		t.Errorf("Ann's view of createdBy = %+v", got.CreatedBy)
	}
	if plumber.CreatedBy != nil {
		t.Errorf("owner's own todo has createdBy %+v", plumber.CreatedBy)
	}
	if _, list, _ := s.s.ProjectTodos(s.ctx, s.ann, s.home.ID, false); len(list) != 2 {
		t.Errorf("Ann's todos in Home = %+v", list)
	}

	// Completing.
	done, _, err := s.s.UpdateTodo(s.ctx, s.bob, plumber.ID, TodoPatch{Version: plumber.Version, Done: ptr(true)})
	if err != nil || !done.Done {
		t.Fatalf("tick off = %+v, %v", done, err)
	}
	if !s.get(plumber.ID).Done {
		t.Error("not done for Ann")
	}

	// Moves: within the shared tree yes, out of it no.
	moved, _, err := s.s.UpdateTodo(s.ctx, s.bob, fence.ID, TodoPatch{Version: fence.Version, ProjectID: &s.garden.ID})
	if err != nil || moved.ProjectID != s.garden.ID {
		t.Fatalf("move to Garden = %+v, %v", moved, err)
	}
	for name, target := range map[string]string{"own project": s.errand.ID, "unshared project": s.work.ID} {
		_, _, err := s.s.UpdateTodo(s.ctx, s.bob, moved.ID, TodoPatch{Version: moved.Version, ProjectID: &target})
		wantErrIs(t, "move to "+name, err, ErrInvalidTodo)
	}
	if got := s.get(moved.ID); got.ProjectID != s.garden.ID {
		t.Errorf("todo moved to %s", got.ProjectID)
	}
	// Not to a project of the same owner shared only to read.
	s.share(s.work, s.bob, LevelRead)
	_, _, err = s.s.UpdateTodo(s.ctx, s.bob, moved.ID, TodoPatch{Version: moved.Version, ProjectID: &s.work.ID})
	wantErrIs(t, "move to a project with read", err, ErrInvalidTodo)
	// Bob can't move his own todo into Ann's project either.
	mine, err := s.s.CreateTodo(s.ctx, s.bob, NewTodo{ProjectID: s.errand.ID, Title: "Mine"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = s.s.UpdateTodo(s.ctx, s.bob, mine.ID, TodoPatch{Version: mine.Version, ProjectID: &s.home.ID})
	wantErrIs(t, "move own todo into a shared project", err, ErrInvalidTodo)

	// Sections.
	sec, err := s.s.CreateSection(s.ctx, s.bob, NewSection{ProjectID: s.home.ID, Title: "Outside"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.s.UpdateSection(s.ctx, s.bob, sec.ID, SectionPatch{Title: ptr("Yard")}); err != nil {
		t.Error(err)
	}
	if _, err := s.s.DeleteSection(s.ctx, s.bob, sec.ID); err != nil {
		t.Error(err)
	}

	// Deleting a todo.
	if err := s.s.DeleteTodo(s.ctx, s.bob, plumber.ID); err != nil {
		t.Error(err)
	}
	s.checkInvariants()
}

func TestEditorAndProjects(t *testing.T) {
	s := newSharing(t)
	s.share(s.home, s.bob, LevelEdit)

	// A subproject belongs to the owner.
	garage, err := s.s.CreateProject(s.ctx, s.bob, NewProject{Title: "Garage", ParentID: &s.home.ID})
	if err != nil {
		t.Fatal(err)
	}
	if garage.Owner.ID != s.ann || garage.Level != LevelEdit || garage.ParentID == nil || *garage.ParentID != s.home.ID {
		t.Errorf("Garage = %+v", garage)
	}
	if own, _ := s.s.Projects(s.ctx, s.ann, false); len(own) != 5 {
		t.Errorf("Ann has %d projects, want 5", len(own))
	}

	// The shared project stays fixed.
	_, err = s.s.UpdateProject(s.ctx, s.bob, s.home.ID, ProjectPatch{Title: ptr("Mine now")})
	wantErrIs(t, "rename the shared project", err, ErrNotFound)
	wantErrIs(t, "delete the shared project", s.s.DeleteProject(s.ctx, s.bob, s.home.ID), ErrNotFound)

	// Subprojects can be changed and moved within the tree.
	if p, err := s.s.UpdateProject(s.ctx, s.bob, s.garden.ID, ProjectPatch{Title: ptr("Yard"), Color: ptr(ptr("green"))}); err != nil || p.Title != "Yard" {
		t.Errorf("rename Garden = %+v, %v", p, err)
	}
	if p, err := s.s.UpdateProject(s.ctx, s.bob, garage.ID, ProjectPatch{ParentID: ptr(&s.garden.ID)}); err != nil || *p.ParentID != s.garden.ID {
		t.Errorf("move Garage into Garden = %+v, %v", p, err)
	}
	if _, err := s.s.UpdateProject(s.ctx, s.bob, garage.ID, ProjectPatch{Position: ptr(0)}); err != nil {
		t.Errorf("reorder Garage: %v", err)
	}
	for name, parent := range map[string]*string{"top level": nil, "own project": &s.errand.ID, "unshared project": &s.work.ID} {
		_, err := s.s.UpdateProject(s.ctx, s.bob, garage.ID, ProjectPatch{ParentID: &parent})
		wantErrIs(t, "move to "+name, err, ErrInvalidProject)
	}
	// Bob can't move his own project into Ann's tree.
	_, err = s.s.UpdateProject(s.ctx, s.bob, s.errand.ID, ProjectPatch{ParentID: ptr(&s.home.ID)})
	wantErrIs(t, "move own project into a shared one", err, ErrInvalidProject)

	// A subproject that is shared on its own, or has an open invitation,
	// can't be deleted by an editor; the owner can.
	s.share(s.beds, s.carol, LevelRead)
	wantErrIs(t, "delete Garden with Beds shared", s.s.DeleteProject(s.ctx, s.bob, s.garden.ID), ErrProjectInUse)
	wantErrIs(t, "delete Beds", s.s.DeleteProject(s.ctx, s.bob, s.beds.ID), ErrProjectInUse)
	if n := count(t, s.fixture, `SELECT COUNT(*) FROM shares WHERE user_id = ?`, s.carol); n != 1 {
		t.Errorf("Carol's shares = %d", n)
	}
	s.exec(`DELETE FROM shares WHERE user_id = ?`, s.carol)
	s.exec(`INSERT INTO invitations (id, inviter_id, email, locale, todo_project_id, level, created_at, expires_at)
		VALUES ('i1', ?, 'c@example.org', 'en', ?, 'read', ?, '2099-01-01T00:00:00.000Z')`, s.ann, s.beds.ID, stamp)
	wantErrIs(t, "delete Beds with an invitation", s.s.DeleteProject(s.ctx, s.bob, s.beds.ID), ErrProjectInUse)
	s.exec(`DELETE FROM invitations`)
	if err := s.s.DeleteProject(s.ctx, s.bob, s.beds.ID); err != nil {
		t.Errorf("delete Beds: %v", err)
	}
	// The owner moves the shared project; the share stays. Garage goes
	// first, so that the tree fits below Work.
	if err := s.s.DeleteProject(s.ctx, s.ann, garage.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.s.UpdateProject(s.ctx, s.ann, s.home.ID, ProjectPatch{ParentID: ptr(&s.work.ID)}); err != nil {
		t.Fatal(err)
	}
	if a, err := s.s.ProjectAccess(s.ctx, s.bob, s.home.ID); err != nil || a.Level != LevelEdit {
		t.Errorf("after the owner's move = %+v, %v", a, err)
	}
	if p, _ := s.s.Project(s.ctx, s.bob, s.home.ID); p.ParentID != nil {
		t.Errorf("Home's parent for Bob = %v, want nil", *p.ParentID)
	}
	if err := s.s.DeleteProject(s.ctx, s.ann, s.work.ID); err != nil {
		t.Errorf("owner deletes Work with the shared Home: %v", err)
	}
}

func TestTodoMovedOutOfSharedProject(t *testing.T) {
	s := newSharing(t)
	mow := s.todo(NewTodo{ProjectID: s.garden.ID, Title: "Mow lawn"})
	s.share(s.home, s.bob, LevelRead)
	if _, err := s.s.Todo(s.ctx, s.bob, mow.ID); err != nil {
		t.Fatalf("todo in a subproject: %v", err)
	}
	later := s.todo(NewTodo{ProjectID: s.home.ID, Title: "Call plumber"})
	if _, err := s.s.Todo(s.ctx, s.bob, later.ID); err != nil {
		t.Errorf("todo added later: %v", err)
	}
	if _, _, err := s.s.UpdateTodo(s.ctx, s.ann, mow.ID, TodoPatch{Version: mow.Version, ProjectID: &s.work.ID}); err != nil {
		t.Fatal(err)
	}
	_, err := s.s.Todo(s.ctx, s.bob, mow.ID)
	wantErrIs(t, "todo moved out", err, ErrNotFound)
}

func TestCreatorDeleted(t *testing.T) {
	s := newSharing(t)
	s.share(s.home, s.bob, LevelEdit)
	fence, err := s.s.CreateTodo(s.ctx, s.bob, NewTodo{ProjectID: s.home.ID, Title: "Fix fence"})
	if err != nil {
		t.Fatal(err)
	}
	s.exec(`DELETE FROM users WHERE id = ?`, s.bob)
	if got := s.get(fence.ID); got.CreatedBy != nil {
		t.Errorf("createdBy after deleting Bob = %+v", got.CreatedBy)
	}
}

func count(t *testing.T, f *fixture, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.s.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
