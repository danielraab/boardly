package export

import (
	"encoding/json"
	"strings"
	"testing"

	"boardly/internal/notes"
	"boardly/internal/todos"
)

func TestDocumentTodos(t *testing.T) {
	f := newFixture(t)
	ts := todos.NewStore(f.db)
	home, err := ts.CreateProject(f.ctx, f.ann.ID, todos.NewProject{Title: "Home", Color: ptr("teal")})
	if err != nil {
		t.Fatal(err)
	}
	garden, err := ts.CreateSection(f.ctx, f.ann.ID, todos.NewSection{ProjectID: home.ID, Title: "Garden"})
	if err != nil {
		t.Fatal(err)
	}
	mow, err := ts.CreateTodo(f.ctx, f.ann.ID, todos.NewTodo{ProjectID: home.ID, SectionID: &garden.ID, Title: "Mow lawn",
		Priority: todos.PriorityHigh, Due: &todos.Due{Date: "2026-12-24", Time: ptr("18:00"), TimeZone: ptr("Europe/Vienna")},
		Description: json.RawMessage(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"front"}]}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	fuel, err := ts.CreateTodo(f.ctx, f.ann.ID, todos.NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel", Done: true})
	if err != nil {
		t.Fatal(err)
	}
	show, view := true, todos.ViewBoard
	if _, err := ts.SetPrefs(f.ctx, f.ann.ID, home.ID, todos.PrefsPatch{ShowCompleted: &show, View: &view}); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.CreateProject(f.ctx, f.bob.ID, todos.NewProject{Title: "Bob's"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET inbox_project_id = ?, todos_show_completed = 1 WHERE id = ?`, home.ID, f.ann.ID); err != nil {
		t.Fatal(err)
	}

	doc, err := f.s.Document(f.ctx, f.ann.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p := doc.Profile.InboxProjectID; p == nil || *p != home.ID {
		t.Errorf("inbox = %v, want Home", p)
	}
	if len(doc.TodoProjects) != 1 || doc.TodoProjects[0].ID != home.ID || *doc.TodoProjects[0].Color != "teal" {
		t.Errorf("projects = %+v", doc.TodoProjects)
	}
	if len(doc.TodoSections) != 1 || doc.TodoSections[0].ProjectID != home.ID || doc.TodoSections[0].Title != "Garden" {
		t.Errorf("sections = %+v", doc.TodoSections)
	}
	if len(doc.Todos) != 2 {
		t.Fatalf("todos = %+v", doc.Todos)
	}
	m, b := doc.Todos[0], doc.Todos[1]
	if m.ID != mow.ID || *m.SectionID != garden.ID || m.Priority != "high" || m.Due.Date != "2026-12-24" ||
		*m.Due.Time != "18:00" || *m.Due.TimeZone != "Europe/Vienna" || !strings.Contains(string(m.Description), "front") {
		t.Errorf("Mow lawn = %+v", m)
	}
	if b.ID != fuel.ID || *b.ParentID != mow.ID || !b.Done || b.CompletedAt == nil || *b.SectionID != garden.ID ||
		string(b.Description) != "null" || b.Due != nil {
		t.Errorf("Buy fuel = %+v", b)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, left := range []string{"showCompleted", "includeShared", "todoPrefs", "prefs", `"board"`, "Bob's", `"version"` + ":1,"} {
		if strings.Contains(string(raw), left) {
			t.Errorf("document contains %s", left)
		}
	}
}

// TestDocumentTodoAddedBySomeoneElse: Bob's todo in Ann's shared project is in
// Ann's export without saying who created it, and Bob's export contains
// nothing of Ann's project.
func TestDocumentTodoAddedBySomeoneElse(t *testing.T) {
	f := newFixture(t)
	ts := todos.NewStore(f.db)
	home, err := ts.CreateProject(f.ctx, f.ann.ID, todos.NewProject{Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO shares (id, owner_id, todo_project_id, user_id, level, created_at) VALUES ('s1', ?, ?, ?, 'edit', ?)`,
		f.ann.ID, home.ID, f.bob.ID, "2026-11-01T00:00:00.000Z")
	fence, err := ts.CreateTodo(f.ctx, f.bob.ID, todos.NewTodo{ProjectID: home.ID, Title: "Fix fence"})
	if err != nil || fence.CreatedBy == nil {
		t.Fatalf("Bob's todo = %+v, %v", fence, err)
	}

	doc, err := f.s.Document(f.ctx, f.ann.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Todos) != 1 || doc.Todos[0].ID != fence.ID || doc.Todos[0].ProjectID != home.ID {
		t.Errorf("Ann's todos = %+v", doc.Todos)
	}
	if strings.Contains(string(raw), "createdBy") || strings.Contains(string(raw), f.bob.ID) {
		t.Errorf("Ann's document names who created the todo: %s", raw)
	}

	doc, err = f.s.Document(f.ctx, f.bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.TodoProjects) != 0 || len(doc.Todos) != 0 {
		t.Errorf("Bob's document = %+v %+v", doc.TodoProjects, doc.Todos)
	}
}

func TestDocumentTodoCalendar(t *testing.T) {
	f := newFixture(t)
	ts := todos.NewStore(f.db)
	home, err := ts.CreateProject(f.ctx, f.ann.ID, todos.NewProject{Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ts.CreateTodo(f.ctx, f.ann.ID, todos.NewTodo{ProjectID: home.ID, Title: "Call plumber"})
	if err != nil {
		t.Fatal(err)
	}
	extra := "BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nRRULE:FREQ=DAILY\r\nCATEGORIES:Phone\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	if _, _, err := ts.DavPut(f.ctx, f.ann.ID, home.ID, "a1b2.ics", todos.DavInput{UID: "a1b2", Title: "Water plants",
		Priority: todos.PriorityNormal, Extra: &extra}, func(string) bool { return true }, func(*todos.Todo) error { return nil }); err != nil {
		t.Fatal(err)
	}

	doc, err := f.s.Document(f.ctx, f.ann.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, td := range doc.Todos {
		switch td.Title {
		case plain.Title:
			if td.Calendar != nil {
				t.Errorf("web todo has calendar data: %+v", td.Calendar)
			}
		case "Water plants":
			if c := td.Calendar; c == nil || c.UID != "a1b2" || c.ResourceName != "a1b2.ics" || c.Data == nil || !strings.Contains(*c.Data, "RRULE:FREQ=DAILY") {
				t.Errorf("calendar = %+v", c)
			}
		default:
			t.Errorf("unexpected todo %q", td.Title)
		}
	}
	data, err := json.Marshal(doc.Todos)
	if err != nil || !strings.Contains(string(data), `"calendar":null`) {
		t.Errorf("calendar not exported as null for a web todo: %s", data)
	}
}

func TestDocumentNoteCalendar(t *testing.T) {
	f := newFixture(t)
	ns := notes.NewStore(f.db)
	web, err := ns.CreateNote(f.ctx, f.ann.ID, notes.NewNote{Title: ptrTo("Groceries")})
	if err != nil {
		t.Fatal(err)
	}
	all, err := ns.DavCollection(f.ctx, notes.Scope{UserID: f.ann.ID, Mode: notes.ScopeAll}, notes.DavNotesID)
	if err != nil {
		t.Fatal(err)
	}
	extra := "BEGIN:VCALENDAR\r\nBEGIN:VJOURNAL\r\nCATEGORIES:meeting\r\nEND:VJOURNAL\r\nEND:VCALENDAR\r\n"
	if _, err := ns.DavPut(f.ctx, f.ann.ID, all, "standup.ics", notes.DavNoteInput{UID: "abc", Title: ptrTo("Standup"), Extra: &extra,
		Journal: &notes.JournalStart{Date: "2026-12-15"}}, func(string) bool { return true }, func(*notes.DavNote) error { return nil }); err != nil {
		t.Fatal(err)
	}
	doc, err := f.s.Document(f.ctx, f.ann.ID)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Version != 6 {
		t.Errorf("version %d", doc.Version)
	}
	for _, n := range doc.Notes {
		switch {
		case n.ID == web.ID:
			if n.Calendar != nil || n.JournalStart != nil {
				t.Errorf("web note: %+v %+v", n.Calendar, n.JournalStart)
			}
		case *n.Title == "Standup":
			if c := n.Calendar; c == nil || c.UID != "abc" || c.ResourceName != "standup.ics" || c.Data == nil || !strings.Contains(*c.Data, "CATEGORIES:meeting") {
				t.Errorf("calendar = %+v", c)
			}
			if j := n.JournalStart; j == nil || j.Date != "2026-12-15" || j.Time != nil || j.TimeZone != nil {
				t.Errorf("journal = %+v", j)
			}
		}
	}
	data, err := json.Marshal(doc.Notes)
	if err != nil || !strings.Contains(string(data), `"journalStart":null,"calendar":null`) ||
		!strings.Contains(string(data), `"journalStart":{"date":"2026-12-15","time":null,"timeZone":null}`) {
		t.Errorf("notes JSON: %s %v", data, err)
	}
}

func ptrTo[T any](v T) *T { return &v }
