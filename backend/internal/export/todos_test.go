package export

import (
	"encoding/json"
	"strings"
	"testing"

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

	doc, err := f.s.Document(f.ctx, f.ann.ID)
	if err != nil {
		t.Fatal(err)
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
	for _, left := range []string{"showCompleted", "prefs", `"board"`, "Bob's", `"version"` + ":1,"} {
		if strings.Contains(string(raw), left) {
			t.Errorf("document contains %s", left)
		}
	}
}
