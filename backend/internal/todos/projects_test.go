package todos

import (
	"context"
	"errors"
	"testing"
	"time"

	"boardly/internal/dbtest"
	"boardly/internal/users"
)

type fixture struct {
	t        *testing.T
	ctx      context.Context
	s        *Store
	ann, bob string
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	database := dbtest.Open(t)
	f := &fixture{t: t, ctx: context.Background(), now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	f.s = &Store{DB: database, Now: func() time.Time { return f.now }}
	u := users.NewStore(database)
	for _, dst := range []*string{&f.ann, &f.bob} {
		email := "ann@example.org"
		if dst == &f.bob {
			email = "bob@example.org"
		}
		user, err := u.EnsureByEmail(f.ctx, database, email)
		if err != nil {
			t.Fatal(err)
		}
		*dst = user.ID
	}
	return f
}

func (f *fixture) project(title string, parent *Project) Project {
	f.t.Helper()
	n := NewProject{Title: title}
	if parent != nil {
		n.ParentID = &parent.ID
	}
	p, err := f.s.CreateProject(f.ctx, f.ann, n)
	if err != nil {
		f.t.Fatalf("creating %s: %v", title, err)
	}
	return p
}

// titles returns the titles of the user's projects with the parent, in order.
func (f *fixture) projectTitles(parent *string) []string {
	f.t.Helper()
	list, err := f.s.Projects(f.ctx, f.ann, false)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for i, p := range list {
		if sameString(p.ParentID, parent) {
			if want := len(out); p.Position != want {
				f.t.Errorf("project %d %q has position %d, want %d", i, p.Title, p.Position, want)
			}
			out = append(out, p.Title)
		}
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ptr[T any](v T) *T { return &v }

func TestCreateProject(t *testing.T) {
	f := newFixture(t)
	f.project("Work", nil)
	home, err := f.s.CreateProject(f.ctx, f.ann, NewProject{Title: "  Home "})
	if err != nil {
		t.Fatal(err)
	}
	if home.Title != "Home" || home.ParentID != nil || home.Color != nil || home.Position != 1 || home.Prefs.ShowCompleted || home.Prefs.View != ViewList {
		t.Errorf("minimal project = %+v", home)
	}
	for name, n := range map[string]NewProject{
		"empty title":   {Title: "   "},
		"long title":    {Title: string(make([]rune, MaxProjectTitle+1))},
		"unknown color": {Title: "x", Color: ptr("brown")},
		"bob's parent":  {Title: "x", ParentID: ptr("nope")},
	} {
		if _, err := f.s.CreateProject(f.ctx, f.ann, n); !errors.Is(err, ErrInvalidProject) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	colored, err := f.s.CreateProject(f.ctx, f.ann, NewProject{Title: "Club", Color: ptr("teal")})
	if err != nil || *colored.Color != "teal" {
		t.Fatalf("coloured = %+v, %v", colored, err)
	}
	bobs, err := f.s.CreateProject(f.ctx, f.bob, NewProject{Title: "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateProject(f.ctx, f.ann, NewProject{Title: "x", ParentID: &bobs.ID}); !errors.Is(err, ErrInvalidProject) {
		t.Errorf("parent of another user: %v", err)
	}
}

func TestProjectDepth(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	garden := f.project("Garden", &home)
	beds := f.project("Beds", &garden)
	if _, err := f.s.CreateProject(f.ctx, f.ann, NewProject{Title: "Roses", ParentID: &beds.ID}); !errors.Is(err, ErrInvalidProject) {
		t.Fatalf("fourth level: %v", err)
	}
	if n := len(f.projectTitles(&beds.ID)); n != 0 {
		t.Errorf("%d projects below Beds", n)
	}
}

func TestMoveProject(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	garden := f.project("Garden", nil)
	beds := f.project("Beds", &garden)
	todo, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: beds.ID, Title: "Dig"})
	if err != nil {
		t.Fatal(err)
	}

	f.now = f.now.Add(time.Hour)
	moved, err := f.s.UpdateProject(f.ctx, f.ann, garden.ID, ProjectPatch{ParentID: ptr(&home.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if *moved.ParentID != home.ID || moved.Position != 0 || !moved.UpdatedAt.Equal(f.now) {
		t.Errorf("moved = %+v", moved)
	}
	if got := f.projectTitles(nil); !equal(got, []string{"Home"}) {
		t.Errorf("top level = %v", got)
	}
	if got, _ := f.s.Todo(f.ctx, f.ann, todo.ID); got.ProjectID != beds.ID {
		t.Error("todo left its project")
	}

	// Below itself.
	if _, err := f.s.UpdateProject(f.ctx, f.ann, home.ID, ProjectPatch{ParentID: ptr(&garden.ID)}); !errors.Is(err, ErrInvalidProject) {
		t.Errorf("into own subproject: %v", err)
	}
	if _, err := f.s.UpdateProject(f.ctx, f.ann, home.ID, ProjectPatch{ParentID: ptr(&home.ID)}); !errors.Is(err, ErrInvalidProject) {
		t.Errorf("into itself: %v", err)
	}

	// Subtree too deep: Garden/Beds into Work/Q1.
	work := f.project("Work", nil)
	q1 := f.project("Q1", &work)
	if _, err := f.s.UpdateProject(f.ctx, f.ann, garden.ID, ProjectPatch{ParentID: ptr(&q1.ID)}); !errors.Is(err, ErrInvalidProject) {
		t.Errorf("subtree too deep: %v", err)
	}
	if got := f.projectTitles(&home.ID); !equal(got, []string{"Garden"}) {
		t.Errorf("Home's children changed: %v", got)
	}
	// Back to the top level, at position 0.
	if _, err := f.s.UpdateProject(f.ctx, f.ann, garden.ID, ProjectPatch{ParentID: ptr[*string](nil), Position: ptr(0)}); err != nil {
		t.Fatal(err)
	}
	if got := f.projectTitles(nil); !equal(got, []string{"Garden", "Home", "Work"}) {
		t.Errorf("top level = %v", got)
	}
	if got := f.projectTitles(&home.ID); len(got) != 0 {
		t.Errorf("Home's children = %v", got)
	}
}

func TestReorderProjects(t *testing.T) {
	f := newFixture(t)
	f.project("Home", nil)
	work := f.project("Work", nil)
	club := f.project("Club", nil)
	if _, err := f.s.UpdateProject(f.ctx, f.ann, club.ID, ProjectPatch{Position: ptr(0)}); err != nil {
		t.Fatal(err)
	}
	if got := f.projectTitles(nil); !equal(got, []string{"Club", "Home", "Work"}) {
		t.Errorf("order = %v", got)
	}
	if _, err := f.s.UpdateProject(f.ctx, f.ann, club.ID, ProjectPatch{Position: ptr(99)}); err != nil {
		t.Fatal(err)
	}
	if got := f.projectTitles(nil); !equal(got, []string{"Home", "Work", "Club"}) {
		t.Errorf("order = %v", got)
	}
	if _, err := f.s.UpdateProject(f.ctx, f.ann, work.ID, ProjectPatch{Position: ptr(-1)}); !errors.Is(err, ErrInvalidPosition) {
		t.Errorf("negative position: %v", err)
	}
}

func TestUpdateProjectFields(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	p, err := f.s.UpdateProject(f.ctx, f.ann, home.ID, ProjectPatch{Title: ptr("House"), Color: ptr(ptr("red"))})
	if err != nil || p.Title != "House" || *p.Color != "red" {
		t.Fatalf("= %+v, %v", p, err)
	}
	if p, err = f.s.UpdateProject(f.ctx, f.ann, home.ID, ProjectPatch{Color: ptr[*string](nil)}); err != nil || p.Color != nil {
		t.Fatalf("clear colour = %+v, %v", p, err)
	}
	if _, err := f.s.UpdateProject(f.ctx, f.ann, home.ID, ProjectPatch{Title: ptr("")}); !errors.Is(err, ErrInvalidProject) {
		t.Errorf("empty title: %v", err)
	}
	if _, err := f.s.UpdateProject(f.ctx, f.bob, home.ID, ProjectPatch{Title: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
}

func TestDeleteProject(t *testing.T) {
	f := newFixture(t)
	f.project("Work", nil)
	home := f.project("Home", nil)
	f.project("Club", nil)
	garden := f.project("Garden", &home)
	sec, err := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Kitchen"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		n := NewTodo{ProjectID: home.ID, Title: "h"}
		if i == 0 {
			n.SectionID = &sec.ID
		}
		if _, err := f.s.CreateTodo(f.ctx, f.ann, n); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: garden.ID, Title: "g"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.SetPrefs(f.ctx, f.ann, garden.ID, PrefsPatch{ShowCompleted: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteProject(f.ctx, f.bob, home.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
	if err := f.s.DeleteProject(f.ctx, f.ann, home.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"todos", "todo_sections", "todo_project_prefs"} {
		var n int
		if err := f.s.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows left, %v", table, n, err)
		}
	}
	if got := f.projectTitles(nil); !equal(got, []string{"Work", "Club"}) {
		t.Errorf("top level = %v", got)
	}
}

func TestProjectList(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	garden := f.project("Garden", &home)
	for i := range 5 {
		if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, Title: "h", Done: i >= 3}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: garden.ID, Title: "g"}); err != nil {
		t.Fatal(err)
	}
	list, err := f.s.Projects(f.ctx, f.ann, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != home.ID || list[0].OpenCount != 3 || list[0].TodoCount != 5 ||
		list[1].ID != garden.ID || *list[1].ParentID != home.ID || list[1].OpenCount != 1 {
		t.Errorf("list = %+v", list)
	}
	if other, err := f.s.Projects(f.ctx, f.bob, false); err != nil || len(other) != 0 {
		t.Errorf("Bob's list = %+v, %v", other, err)
	}
}

func TestPrefs(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	f.now = f.now.Add(time.Hour)
	saved, err := f.s.SetPrefs(f.ctx, f.ann, home.ID, PrefsPatch{ShowCompleted: ptr(true)})
	if err != nil || saved != (Prefs{ShowCompleted: true, View: ViewList}) {
		t.Fatalf("save = %+v, %v", saved, err)
	}
	got, err := f.s.Project(f.ctx, f.ann, home.ID)
	if err != nil || got.Prefs != saved || !got.UpdatedAt.Equal(home.UpdatedAt) {
		t.Errorf("after save = %+v, %v", got, err)
	}

	// Saving one field keeps the other.
	saved, err = f.s.SetPrefs(f.ctx, f.ann, home.ID, PrefsPatch{View: ptr(ViewBoard)})
	if err != nil || saved != (Prefs{ShowCompleted: true, View: ViewBoard}) {
		t.Fatalf("view = %+v, %v", saved, err)
	}
	saved, err = f.s.SetPrefs(f.ctx, f.ann, home.ID, PrefsPatch{ShowCompleted: ptr(false)})
	if err != nil || saved != (Prefs{View: ViewBoard}) {
		t.Fatalf("turning off = %+v, %v", saved, err)
	}
	if got, _ = f.s.Project(f.ctx, f.ann, home.ID); got.Prefs != saved {
		t.Errorf("after turning off = %+v", got.Prefs)
	}

	// A view alone on a project without saved preferences.
	work := f.project("Work", nil)
	if saved, err = f.s.SetPrefs(f.ctx, f.ann, work.ID, PrefsPatch{View: ptr(ViewBoard)}); err != nil || saved != (Prefs{View: ViewBoard}) {
		t.Errorf("first view = %+v, %v", saved, err)
	}

	if _, err := f.s.SetPrefs(f.ctx, f.ann, home.ID, PrefsPatch{View: ptr("calendar")}); !errors.Is(err, ErrInvalidPrefs) {
		t.Errorf("unknown view: %v", err)
	}
	if got, _ = f.s.Project(f.ctx, f.ann, home.ID); got.Prefs != (Prefs{View: ViewBoard}) {
		t.Errorf("after unknown view = %+v", got.Prefs)
	}
	if _, err := f.s.SetPrefs(f.ctx, f.bob, home.ID, PrefsPatch{ShowCompleted: ptr(true)}); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
}

func TestSections(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	kitchen, err := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Kitchen"})
	if err != nil {
		t.Fatal(err)
	}
	garden, err := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Garden"})
	if err != nil {
		t.Fatal(err)
	}
	if kitchen.Position != 0 || garden.Position != 1 {
		t.Errorf("positions %d, %d", kitchen.Position, garden.Position)
	}
	sectionTitles := func() []string {
		secs, _, err := f.s.ProjectTodos(f.ctx, f.ann, home.ID, true)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for i, s := range secs {
			if s.Position != i {
				t.Errorf("section %q at %d", s.Title, s.Position)
			}
			out = append(out, s.Title)
		}
		return out
	}
	if got := sectionTitles(); !equal(got, []string{"Kitchen", "Garden"}) {
		t.Errorf("sections = %v", got)
	}
	if _, err := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Hall", Position: ptr(0)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateSection(f.ctx, f.ann, garden.ID, SectionPatch{Title: ptr("Yard"), Position: ptr(1)}); err != nil {
		t.Fatal(err)
	}
	if got := sectionTitles(); !equal(got, []string{"Hall", "Yard", "Kitchen"}) {
		t.Errorf("sections = %v", got)
	}
	for name, n := range map[string]NewSection{
		"empty title":   {ProjectID: home.ID, Title: " "},
		"long title":    {ProjectID: home.ID, Title: string(make([]rune, MaxSectionTitle+1))},
		"other project": {ProjectID: "nope", Title: "x"},
	} {
		if _, err := f.s.CreateSection(f.ctx, f.ann, n); !errors.Is(err, ErrInvalidSection) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.s.CreateSection(f.ctx, f.bob, NewSection{ProjectID: home.ID, Title: "x"}); !errors.Is(err, ErrInvalidSection) {
		t.Errorf("Bob in Ann's project: %v", err)
	}
	if _, err := f.s.UpdateSection(f.ctx, f.bob, garden.ID, SectionPatch{Title: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Bob renames: %v", err)
	}

	// Deleting "Yard" deletes "Mow lawn" with "Buy fuel" and keeps the rest.
	mow, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, SectionID: &garden.ID, Title: "Mow lawn"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel", Done: true}); err != nil {
		t.Fatal(err)
	}
	other, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, Title: "Call plumber"})
	if err != nil {
		t.Fatal(err)
	}
	if err := func() error { _, err := f.s.DeleteSection(f.ctx, f.bob, garden.ID); return err }(); !errors.Is(err, ErrNotFound) {
		t.Errorf("Bob deletes: %v", err)
	}
	deleted, err := f.s.DeleteSection(f.ctx, f.ann, garden.ID)
	if err != nil || deleted != 2 {
		t.Fatalf("deleted %d, %v", deleted, err)
	}
	_, todos, err := f.s.ProjectTodos(f.ctx, f.ann, home.ID, true)
	if err != nil || len(todos) != 1 || todos[0].ID != other.ID {
		t.Errorf("todos left = %+v, %v", todos, err)
	}
	if got := sectionTitles(); !equal(got, []string{"Hall", "Kitchen"}) {
		t.Errorf("sections = %v", got)
	}
}
