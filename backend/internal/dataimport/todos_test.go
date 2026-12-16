package dataimport

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"boardly/internal/export"
	"boardly/internal/todos"
)

// seedTodos gives Ann "Home/Garden", the section "Spring" in "Garden" with
// "Mow lawn" and its subtask "Buy fuel", and the done todo "Buy paint" in
// "Home" completed on 2026-12-01.
func (f *fixture) seedTodos() (home, garden todos.Project) {
	f.t.Helper()
	ts := todos.NewStore(f.db)
	ts.Now = func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC) }
	var err error
	must := func(err error) {
		f.t.Helper()
		if err != nil {
			f.t.Fatal(err)
		}
	}
	home, err = ts.CreateProject(f.ctx, f.ann, todos.NewProject{Title: "Home", Color: ptr("teal")})
	must(err)
	garden, err = ts.CreateProject(f.ctx, f.ann, todos.NewProject{Title: "Garden", ParentID: &home.ID})
	must(err)
	spring, err := ts.CreateSection(f.ctx, f.ann, todos.NewSection{ProjectID: garden.ID, Title: "Spring"})
	must(err)
	mow, err := ts.CreateTodo(f.ctx, f.ann, todos.NewTodo{ProjectID: garden.ID, SectionID: &spring.ID, Title: "Mow lawn",
		Priority: todos.PriorityHigh, Due: &todos.Due{Date: "2026-12-24", Time: ptr("18:00"), TimeZone: ptr("Europe/Vienna")},
		Description: json.RawMessage(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"front"}]}]}`)})
	must(err)
	_, err = ts.CreateTodo(f.ctx, f.ann, todos.NewTodo{ProjectID: garden.ID, ParentID: &mow.ID, Title: "Buy fuel"})
	must(err)
	_, err = ts.CreateTodo(f.ctx, f.ann, todos.NewTodo{ProjectID: home.ID, Title: "Buy paint", Done: true})
	must(err)
	return home, garden
}

func TestImportTodos(t *testing.T) {
	f := newFixture(t)
	f.seedTodos()
	ts := todos.NewStore(f.db)
	if _, err := ts.CreateProject(f.ctx, f.bob, todos.NewProject{Title: "Bob's own"}); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)
	report := f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	if report.Todos == nil || *report.Todos != (todos.ImportReport{Projects: 2, Sections: 1, Todos: 3}) {
		t.Fatalf("report = %+v", report.Todos)
	}
	if report.Notes != nil || report.Favourites != nil {
		t.Errorf("other parts imported: %+v", report)
	}
	if n := f.count(`SELECT COUNT(*) FROM todos t JOIN todo_projects p ON p.id = t.project_id
		WHERE p.user_id = ? AND t.created_by IS NOT ?`, f.bob, f.bob); n != 0 {
		t.Errorf("%d imported todos weren't created by the importer", n)
	}

	list, err := ts.Projects(f.ctx, f.bob, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].Title != "Bob's own" || list[1].Title != "Home" || list[1].Position != 1 ||
		*list[1].Color != "teal" || list[2].Title != "Garden" || *list[2].ParentID != list[1].ID {
		t.Fatalf("projects = %+v", list)
	}
	home, garden := list[1], list[2]
	secs, items, err := ts.ProjectTodos(f.ctx, f.bob, garden.ID, true)
	if err != nil || len(secs) != 1 || secs[0].Title != "Spring" || len(items) != 2 {
		t.Fatalf("Garden = %+v %+v, %v", secs, items, err)
	}
	mow, fuel := items[0], items[1]
	if mow.Title != "Mow lawn" || *mow.SectionID != secs[0].ID || mow.Priority != "high" || mow.Version != 1 ||
		*mow.Due.Time != "18:00" || *mow.Due.TimeZone != "Europe/Vienna" || mow.Description == nil {
		t.Errorf("Mow lawn = %+v", mow)
	}
	if fuel.Title != "Buy fuel" || *fuel.ParentID != mow.ID || *fuel.SectionID != secs[0].ID {
		t.Errorf("Buy fuel = %+v", fuel)
	}
	_, homeTodos, _ := ts.ProjectTodos(f.ctx, f.bob, home.ID, true)
	if len(homeTodos) != 1 || !homeTodos[0].Done || homeTodos[0].CompletedAt == nil ||
		!homeTodos[0].CompletedAt.Equal(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("done todo = %+v", homeTodos)
	}

	// Imported twice: two projects "Home", each with its own todos.
	f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	if n := f.count(`SELECT COUNT(*) FROM todo_projects WHERE user_id = ? AND title = 'Home'`, f.bob); n != 2 {
		t.Errorf("%d projects Home", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM todos t JOIN todo_projects p ON p.id = t.project_id WHERE p.user_id = ?`, f.bob); n != 6 {
		t.Errorf("%d todos", n)
	}
}

func TestImportTodosPartNotChosen(t *testing.T) {
	f := newFixture(t)
	f.seed()
	f.seedTodos()
	report := f.importInto(f.bob, f.exportOf(f.ann, false), Options{Parts: Parts{Dashboards: true}})
	if report.Todos != nil {
		t.Errorf("report = %+v", report.Todos)
	}
	if n := f.count(`SELECT COUNT(*) FROM todo_projects WHERE user_id = ?`, f.bob); n != 0 {
		t.Errorf("%d projects imported", n)
	}
}

func TestImportTodosVersionFour(t *testing.T) {
	f := newFixture(t)
	f.seed()
	f.seedTodos()
	var doc map[string]any
	if err := json.Unmarshal(f.exportOf(f.ann, false), &doc); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"todoProjects", "todoSections", "todos"} {
		delete(doc, k)
	}
	doc["version"] = 4
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	report := f.importInto(f.bob, data, Options{Parts: Parts{Todos: true, Notes: true}})
	if report.Notes == nil || report.Notes.Notes != 1 || report.Todos == nil || report.Todos.Projects != 0 {
		t.Errorf("report = %+v %+v", report.Notes, report.Todos)
	}
	if _, err := Parse(withVersion(f.exportOf(f.ann, false), export.Version+1)); err == nil {
		t.Error("version 7 accepted")
	}
}

func TestImportTodosRepairs(t *testing.T) {
	f := newFixture(t)
	now := "2026-12-01T00:00:00.000Z"
	str := func(s string) *string { return &s }
	doc := export.Document{Format: export.Format, Version: export.Version, ExportedAt: now,
		Profile: export.Profile{Email: "ann@example.org", CreatedAt: now}}
	// Four levels of projects; the fourth lands on the third.
	parent := (*string)(nil)
	for i, id := range []string{"p1", "p2", "p3", "p4"} {
		doc.TodoProjects = append(doc.TodoProjects, export.TodoProject{ID: id, ParentID: parent, Title: "P" + string(rune('1'+i)), CreatedAt: now, UpdatedAt: now})
		parent = str(id)
	}
	// A cycle of projects, and a project whose parent is missing.
	doc.TodoProjects = append(doc.TodoProjects,
		export.TodoProject{ID: "c1", ParentID: str("c2"), Title: "C1", CreatedAt: now, UpdatedAt: now},
		export.TodoProject{ID: "c2", ParentID: str("c1"), Title: "C2", CreatedAt: now, UpdatedAt: now},
		export.TodoProject{ID: "o1", ParentID: str("gone"), Title: "Orphan", CreatedAt: now, UpdatedAt: now})
	// Six levels of todos, an invalid description, due date and priority, a
	// done todo with an open subtask, a todo of a missing project, and a
	// todo in a section of another project.
	doc.TodoSections = []export.TodoSection{{ID: "s1", ProjectID: "p2", Title: "S", CreatedAt: now, UpdatedAt: now}}
	parent = nil
	for i := range 6 {
		id := "t" + string(rune('1'+i))
		doc.Todos = append(doc.Todos, export.Todo{ID: id, ProjectID: "p1", ParentID: parent, Title: id, Priority: "normal",
			Description: json.RawMessage("null"), Done: i == 0, CompletedAt: str(now), CreatedAt: now, UpdatedAt: now})
		parent = str(id)
	}
	doc.Todos = append(doc.Todos,
		export.Todo{ID: "bad", ProjectID: "p1", Title: "Bad", Priority: "p1", Due: &export.TodoDue{Date: "2026-12-24", TimeZone: str("Europe/Vienna")},
			Description: json.RawMessage(`{"v":1,"blocks":[{"type":"attachment","id":"x"}]}`), CreatedAt: now, UpdatedAt: now},
		export.Todo{ID: "lost", ProjectID: "gone", Title: "Lost", Priority: "normal", CreatedAt: now, UpdatedAt: now},
		export.Todo{ID: "moved", ProjectID: "p1", SectionID: str("s1"), Title: "Moved", Priority: "normal", CreatedAt: now, UpdatedAt: now})
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	report := f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	if *report.Todos != (todos.ImportReport{Projects: 7, Sections: 1, Todos: 8}) {
		t.Errorf("report = %+v", report.Todos)
	}
	if n := f.count(`WITH RECURSIVE d(id, depth) AS (
		SELECT id, 1 FROM todo_projects WHERE parent_id IS NULL AND user_id = ?
		UNION ALL SELECT p.id, d.depth + 1 FROM todo_projects p JOIN d ON p.parent_id = d.id
	) SELECT MAX(depth) FROM d`, f.bob); n != 3 {
		t.Errorf("project depth %d", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM todo_projects WHERE user_id = ?`, f.bob); n != 7 {
		t.Errorf("%d projects", n)
	}
	if n := f.count(`WITH RECURSIVE d(id, depth) AS (
		SELECT id, 1 FROM todos WHERE parent_id IS NULL
		UNION ALL SELECT t.id, d.depth + 1 FROM todos t JOIN d ON t.parent_id = d.id
	) SELECT MAX(depth) FROM d`); n != todos.MaxTodoDepth {
		t.Errorf("todo depth %d", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM todos WHERE done = 1`); n != 0 {
		t.Errorf("%d done todos with open subtasks", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM todos WHERE title = 'Bad' AND priority = 'normal' AND description IS NULL AND due_date IS NULL`); n != 1 {
		t.Error("invalid fields not dropped")
	}
	if n := f.count(`SELECT COUNT(*) FROM todos WHERE title = 'Moved' AND section_id IS NULL`); n != 1 {
		t.Error("section of another project kept")
	}
}

func TestImportTodosMapsProjectIDs(t *testing.T) {
	f := newFixture(t)
	home, _ := f.seedTodos()
	file, err := Parse(f.exportOf(f.ann, false))
	if err != nil {
		t.Fatal(err)
	}
	r := &run{s: f.s, ctx: f.ctx, userID: f.bob, file: file, doc: file.Doc, opts: Options{Parts: Parts{Todos: true}}, ids: map[string]string{}}
	tx, err := f.db.BeginTx(f.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.importTodos(tx); err != nil {
		t.Fatal(err)
	}
	newID, ok := r.ids[home.ID]
	if !ok || newID == home.ID {
		t.Fatalf("ids = %v", r.ids)
	}
	// A widget configuration that names the project refers to the new one.
	config, err := rewriteIDs(json.RawMessage(`{"projectId":"`+home.ID+`"}`), r.ids)
	if err != nil || !strings.Contains(string(config), newID) {
		t.Errorf("config = %s, %v", config, err)
	}
}

// seedCalendarTodo gives Ann the project "Lists" with "Water plants", a
// recurring todo made in a CalDAV client with UID "a1b2".
func (f *fixture) seedCalendarTodo() {
	f.t.Helper()
	ts := todos.NewStore(f.db)
	p, err := ts.CreateProject(f.ctx, f.ann, todos.NewProject{Title: "Lists"})
	if err != nil {
		f.t.Fatal(err)
	}
	extra := "BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nRRULE:FREQ=DAILY\r\nCATEGORIES:Phone\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	if _, _, err := ts.DavPut(f.ctx, f.ann, p.ID, "water.ics", todos.DavInput{UID: "a1b2", Title: "Water plants",
		Priority: todos.PriorityNormal, Extra: &extra}, func(string) bool { return true }, func(*todos.Todo) error { return nil }); err != nil {
		f.t.Fatal(err)
	}
}

func TestImportTodoCalendar(t *testing.T) {
	f := newFixture(t)
	f.seedTodos()
	f.seedCalendarTodo()
	data := f.exportOf(f.ann, false)

	// Into another account: UID, resource name and calendar data kept.
	f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	var uid, name string
	var extra *string
	var recurring bool
	row := func(user, title string) {
		t.Helper()
		if err := f.db.QueryRow(`SELECT t.uid, t.dav_name, t.ical_extra, t.recurring FROM todos t
			JOIN todo_projects p ON p.id = t.project_id WHERE p.user_id = ? AND t.title = ? ORDER BY t.created_at DESC, t.rowid DESC LIMIT 1`,
			user, title).Scan(&uid, &name, &extra, &recurring); err != nil {
			t.Fatal(err)
		}
	}
	row(f.bob, "Water plants")
	if uid != "a1b2" || name != "water.ics" || extra == nil || !strings.Contains(*extra, "CATEGORIES:Phone") || !recurring {
		t.Errorf("Bob's Water plants: %s %s %v %v", uid, name, extra, recurring)
	}
	// Todos without calendar data get their new ID.
	var id string
	if err := f.db.QueryRow(`SELECT t.id, t.uid, t.dav_name FROM todos t JOIN todo_projects p ON p.id = t.project_id
		WHERE p.user_id = ? AND t.title = 'Mow lawn'`, f.bob).Scan(&id, &uid, &name); err != nil {
		t.Fatal(err)
	}
	if uid != id || name != id+".ics" {
		t.Errorf("Bob's Mow lawn: id %s uid %s name %s", id, uid, name)
	}

	// Into the same account: the UID is taken, so the todo gets its new
	// ID; the resource name is free in the new project and kept.
	f.importInto(f.ann, data, Options{Parts: Parts{Todos: true}})
	if n := f.count(`SELECT COUNT(*) FROM todos WHERE owner_id = ? AND uid = 'a1b2'`, f.ann); n != 1 {
		t.Errorf("%d of Ann's todos with UID a1b2", n)
	}
	if err := f.db.QueryRow(`SELECT t.id, t.uid, t.dav_name FROM todos t JOIN todo_projects p ON p.id = t.project_id
		WHERE p.user_id = ? AND t.title = 'Water plants' AND t.uid != 'a1b2'`, f.ann).Scan(&id, &uid, &name); err != nil {
		t.Fatal(err)
	}
	if uid != id || name != "water.ics" {
		t.Errorf("re-imported Water plants: id %s uid %s name %s", id, uid, name)
	}
}

func TestImportTodoCalendarRepairs(t *testing.T) {
	f := newFixture(t)
	f.seedCalendarTodo()
	var doc map[string]any
	if err := json.Unmarshal(f.exportOf(f.ann, false), &doc); err != nil {
		t.Fatal(err)
	}
	for _, td := range doc["todos"].([]any) {
		td.(map[string]any)["calendar"] = map[string]any{"uid": "", "resourceName": "a/b.ics", "data": "not iCalendar"}
	}
	data, _ := json.Marshal(doc)
	f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	var id, uid, name string
	var extra *string
	var recurring bool
	if err := f.db.QueryRow(`SELECT t.id, t.uid, t.dav_name, t.ical_extra, t.recurring FROM todos t
		JOIN todo_projects p ON p.id = t.project_id WHERE p.user_id = ?`, f.bob).Scan(&id, &uid, &name, &extra, &recurring); err != nil {
		t.Fatal(err)
	}
	if uid != id || name != id+".ics" || extra != nil || recurring {
		t.Errorf("repaired: id %s uid %s name %s extra %v recurring %v", id, uid, name, extra, recurring)
	}
}

func TestImportInbox(t *testing.T) {
	f := newFixture(t)
	_, garden := f.seedTodos()
	if _, err := f.db.ExecContext(f.ctx, `UPDATE users SET inbox_project_id = ? WHERE id = ?`, garden.ID, f.ann); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)
	inbox := func(user string) *string {
		t.Helper()
		var id *string
		if err := f.db.QueryRowContext(f.ctx, `SELECT inbox_project_id FROM users WHERE id = ?`, user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// Without the todos the inbox isn't set.
	f.importInto(f.bob, data, Options{Parts: Parts{Notes: true}})
	if id := inbox(f.bob); id != nil {
		t.Errorf("inbox without todos = %s", *id)
	}

	// With them it is the imported "Garden".
	f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	var bobsGarden string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM todo_projects WHERE user_id = ? AND title = 'Garden'`, f.bob).Scan(&bobsGarden); err != nil {
		t.Fatal(err)
	}
	if id := inbox(f.bob); id == nil || *id != bobsGarden {
		t.Errorf("inbox = %v, want %s", id, bobsGarden)
	}

	// An existing inbox is kept.
	f.importInto(f.bob, data, Options{Parts: Parts{Todos: true}})
	if id := inbox(f.bob); id == nil || *id != bobsGarden {
		t.Errorf("inbox after a second import = %v, want %s", id, bobsGarden)
	}
}
