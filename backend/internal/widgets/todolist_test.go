package widgets

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/dashboards"
	"boardly/internal/todos"
)

func todoListWidget(config string) dashboards.Widget {
	return dashboards.Widget{Kind: KindTodoList, Width: 2, Config: json.RawMessage(config)}
}

func (f *fixture) project(userID, title string, parent *todos.Project) todos.Project {
	f.t.Helper()
	n := todos.NewProject{Title: title}
	if parent != nil {
		n.ParentID = &parent.ID
	}
	p, err := f.todos.CreateProject(f.ctx, userID, n)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fixture) todo(userID string, n todos.NewTodo) todos.Todo {
	f.t.Helper()
	t, err := f.todos.CreateTodo(f.ctx, userID, n)
	if err != nil {
		f.t.Fatal(err)
	}
	return t
}

// shareProject shares the owner's project with a user at a level and
// returns the share's ID.
func (f *fixture) shareProject(ownerID, projectID, userID, level string) string {
	f.t.Helper()
	share := uuid.NewString()
	if _, err := f.todos.DB.Exec(
		`INSERT INTO shares (id, owner_id, todo_project_id, user_id, level, created_at) VALUES (?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		share, ownerID, projectID, userID, level); err != nil {
		f.t.Fatal(err)
	}
	return share
}

// resolveTodoList resolves a todo list for a viewer and returns its data as
// JSON, "" when the viewer doesn't get the widget.
func (f *fixture) resolveTodoList(viewer dashboards.Viewer, c todoListConfig) string {
	f.t.Helper()
	raw, _ := json.Marshal(c)
	data, ok, err := f.dash.Kinds[KindTodoList].Resolve(f.ctx, viewer, raw)
	if err != nil {
		f.t.Fatal(err)
	}
	if !ok {
		return ""
	}
	out, _ := json.Marshal(data)
	return string(out)
}

// todoRows returns the rows of todo list data as "title" with one "-" per
// level of depth in front, joined by commas.
func todoRows(t *testing.T, data string) string {
	t.Helper()
	var d struct {
		Todos []struct {
			Depth int    `json:"depth"`
			Title string `json:"title"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		t.Fatalf("data %s: %v", data, err)
	}
	rows := make([]string, len(d.Todos))
	for i, r := range d.Todos {
		rows[i] = strings.Repeat("-", r.Depth) + r.Title
	}
	return strings.Join(rows, ",")
}

func TestTodoListConfig(t *testing.T) {
	f := newFixture(t)
	if err := f.save(todoListWidget(`{"projectId":"gone","includeSubprojects":true,"sort":"due","count":5,"title":"  Week ","size":"L","showIfPublic":true}`)); err != nil {
		t.Fatalf("missing project: %v", err)
	}
	got, _ := json.Marshal(f.lookup(f.ann)[0]["config"])
	want := `{"count":5,"includeSubprojects":true,"projectId":"gone","showIfPublic":true,"size":"L","sort":"due","title":"Week"}`
	if string(got) != want {
		t.Fatalf("config = %s, want %s", got, want)
	}
	for name, config := range map[string]string{
		"no project":    `{"sort":"manual","count":10,"size":"M"}`,
		"long ID":       `{"projectId":"` + strings.Repeat("a", 65) + `","sort":"manual","count":10,"size":"M"}`,
		"no sort":       `{"projectId":"p","count":10,"size":"M"}`,
		"alphabetical":  `{"projectId":"p","sort":"alphabetical","count":10,"size":"M"}`,
		"no count":      `{"projectId":"p","sort":"manual","size":"M"}`,
		"count 0":       `{"projectId":"p","sort":"manual","count":0,"size":"M"}`,
		"count 101":     `{"projectId":"p","sort":"manual","count":101,"size":"M"}`,
		"size XL":       `{"projectId":"p","sort":"manual","count":10,"size":"XL"}`,
		"long title":    `{"projectId":"p","sort":"manual","count":10,"title":"` + strings.Repeat("a", 201) + `","size":"M"}`,
		"unknown field": `{"projectId":"p","sort":"manual","count":10,"size":"M","limit":3}`,
	} {
		if err := f.save(todoListWidget(config)); !errors.Is(err, dashboards.ErrInvalidLayout) {
			t.Errorf("%s: err = %v, want ErrInvalidLayout", name, err)
		}
	}
}

// TestTodoListResolve uses Ann's "Home" with the section "Later", the
// subproject "Garden" and these todos: "Mow lawn" with the subtask "Buy
// fuel", "Call plumber", the done "Buy paint", "Fix door" in "Later", and
// "Water roses" in "Garden".
func TestTodoListResolve(t *testing.T) {
	f := newFixture(t)
	home := f.project(f.ann, "Home", nil)
	garden := f.project(f.ann, "Garden", &home)
	later, err := f.todos.CreateSection(f.ctx, f.ann, todos.NewSection{ProjectID: home.ID, Title: "Later"})
	if err != nil {
		t.Fatal(err)
	}
	due := func(date string) *todos.Due { return &todos.Due{Date: date} }
	// Created first, so it is the oldest and sorts last by "Added".
	fix := f.todo(f.ann, todos.NewTodo{ProjectID: home.ID, SectionID: &later.ID, Title: "Fix door", Priority: todos.PriorityUrgent})
	mow := f.todo(f.ann, todos.NewTodo{ProjectID: home.ID, Title: "Mow lawn", Due: due("2026-12-12"),
		Description: json.RawMessage(`{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"secret"}]}]}`)})
	f.todo(f.ann, todos.NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel", Due: due("2026-12-11")})
	f.todo(f.ann, todos.NewTodo{ProjectID: home.ID, Title: "Call plumber", Priority: todos.PriorityHigh, Due: due("2026-12-13")})
	f.todo(f.ann, todos.NewTodo{ProjectID: home.ID, Title: "Buy paint", Done: true})
	f.todo(f.ann, todos.NewTodo{ProjectID: garden.ID, Title: "Water roses", Due: due("2026-12-10")})
	for i, id := range []string{fix.ID, mow.ID} {
		if _, err := f.todos.DB.Exec(`UPDATE todos SET created_at = ? WHERE id = ?`, []string{"2020-01-01T00:00:00.000Z", "2020-01-02T00:00:00.000Z"}[i], id); err != nil {
			t.Fatal(err)
		}
	}

	owner := dashboards.Viewer{OwnerID: f.ann, IsOwner: true, ViewerID: f.ann}
	cfg := func(sort string, sub bool, count int) todoListConfig {
		return todoListConfig{ProjectID: home.ID, IncludeSubprojects: sub, Sort: sort, Count: count, Size: "M"}
	}
	for _, c := range []struct {
		name string
		cfg  todoListConfig
		want string
	}{
		{"manual", cfg(todoSortManual, true, 10), "Mow lawn,-Buy fuel,Call plumber,Fix door,Water roses"},
		{"without subprojects", cfg(todoSortManual, false, 10), "Mow lawn,-Buy fuel,Call plumber,Fix door"},
		{"due keeps subtasks below their parent", cfg(todoSortDue, false, 10), "Mow lawn,-Buy fuel,Call plumber,Fix door"},
		{"due across projects", cfg(todoSortDue, true, 10), "Water roses,Mow lawn,-Buy fuel,Call plumber,Fix door"},
		{"priority", cfg(todoSortPriority, true, 10), "Fix door,Call plumber,Water roses,Mow lawn,-Buy fuel"},
		{"created", cfg(todoSortCreated, false, 10), "Call plumber,Mow lawn,-Buy fuel,Fix door"},
		{"count counts subtasks", cfg(todoSortManual, false, 2), "Mow lawn,-Buy fuel"},
	} {
		if got := todoRows(t, f.resolveTodoList(owner, c.cfg)); got != c.want {
			t.Errorf("%s = %s, want %s", c.name, got, c.want)
		}
	}

	// The owner gets what opening and ticking off needs.
	data := f.resolveTodoList(owner, cfg(todoSortManual, true, 1))
	want := canonical(t, `{"todos":[{"id":"`+mow.ID+`","projectId":"`+home.ID+`","projectTitle":"Home","depth":0,"title":"Mow lawn",`+
		`"priority":"normal","due":{"date":"2026-12-12","time":null,"timeZone":null},"hasDescription":true,"version":1,"canComplete":true,"recurring":false}]}`)
	if canonical(t, data) != want {
		t.Errorf("owner data =\n%s\nwant\n%s", data, want)
	}
	if data := f.resolveTodoList(owner, cfg(todoSortManual, false, 1)); strings.Contains(data, "projectTitle") {
		t.Errorf("without subprojects the rows name their project: %s", data)
	}

	// Visitors only get the rows, and only with "Show to other viewers".
	public := cfg(todoSortManual, true, 10)
	for _, viewer := range []string{"", f.bob} {
		v := dashboards.Viewer{OwnerID: f.ann, ViewerID: viewer}
		if data := f.resolveTodoList(v, public); data != "" {
			t.Errorf("visitor %q gets a hidden todo list: %s", viewer, data)
		}
		public.ShowIfPublic = true
		data := f.resolveTodoList(v, public)
		public.ShowIfPublic = false
		if got := todoRows(t, data); got != "Mow lawn,-Buy fuel,Call plumber,Fix door,Water roses" {
			t.Errorf("visitor %q rows = %s", viewer, got)
		}
		if !strings.Contains(data, `"projectTitle":"Garden"`) || !strings.Contains(data, `"due":{"date":"2026-12-12"`) {
			t.Errorf("visitor %q misses project titles or due dates: %s", viewer, data)
		}
		for _, hidden := range []string{mow.ID, home.ID, "version", "hasDescription", "canComplete", "secret", "Later", "Buy paint", "createdAt"} {
			if strings.Contains(data, hidden) {
				t.Errorf("visitor %q data contains %s: %s", viewer, hidden, data)
			}
		}
	}

	// Everything done.
	empty := f.project(f.ann, "Empty", nil)
	f.todo(f.ann, todos.NewTodo{ProjectID: empty.ID, Title: "Done", Done: true})
	if data := f.resolveTodoList(owner, todoListConfig{ProjectID: empty.ID, Sort: todoSortManual, Count: 10, Size: "M"}); data != `{"todos":[]}` {
		t.Errorf("empty project data = %s", data)
	}

	// A deleted project: the owner is told, visitors don't get the widget.
	if err := f.todos.DeleteProject(f.ctx, f.ann, garden.ID); err != nil {
		t.Fatal(err)
	}
	gone := todoListConfig{ProjectID: garden.ID, Sort: todoSortManual, Count: 10, Size: "M", ShowIfPublic: true}
	if data := f.resolveTodoList(owner, gone); data != `{"missing":true}` {
		t.Errorf("deleted project data = %s", data)
	}
	if data := f.resolveTodoList(dashboards.Viewer{OwnerID: f.ann, ViewerID: f.bob}, gone); data != "" {
		t.Errorf("visitor gets a todo list on a deleted project: %s", data)
	}

	// Through the dashboard: a visitor's lookup leaves out the hidden list
	// and the one on the deleted project.
	raw := func(c todoListConfig) dashboards.Widget {
		b, _ := json.Marshal(c)
		return todoListWidget(string(b))
	}
	public.ShowIfPublic = true
	if err := f.save(raw(cfg(todoSortManual, true, 10)), raw(gone), raw(public)); err != nil {
		t.Fatal(err)
	}
	if got := len(f.lookup(f.ann)); got != 3 {
		t.Errorf("owner sees %d widgets, want 3", got)
	}
	visitor := f.lookup("")
	if len(visitor) != 1 {
		t.Fatalf("visitor sees %d widgets, want 1", len(visitor))
	}
	b, _ := json.Marshal(visitor[0]["data"])
	if got := todoRows(t, string(b)); got != "Mow lawn,-Buy fuel,Call plumber,Fix door" {
		t.Errorf("visitor's lookup rows = %s", got)
	}
}

// TestTodoListShared puts Bob's todo list on Ann's "Home", shared with him.
func TestTodoListShared(t *testing.T) {
	f := newFixture(t)
	home := f.project(f.ann, "Home", nil)
	garden := f.project(f.ann, "Garden", &home)
	f.todo(f.ann, todos.NewTodo{ProjectID: home.ID, Title: "Mow lawn"})
	f.todo(f.ann, todos.NewTodo{ProjectID: garden.ID, Title: "Water roses"})
	f.todo(f.bob, todos.NewTodo{ProjectID: f.project(f.bob, "Bob's", nil).ID, Title: "Bob's own"})

	bob := dashboards.Viewer{OwnerID: f.bob, IsOwner: true, ViewerID: f.bob}
	c := todoListConfig{ProjectID: home.ID, IncludeSubprojects: true, Sort: todoSortManual, Count: 10, Size: "M", ShowIfPublic: true}
	if data := f.resolveTodoList(bob, c); data != `{"missing":true}` {
		t.Errorf("unshared project data = %s", data)
	}

	// At the level read he sees Ann's todos and can't tick them off, unless
	// a subproject is shared with him at the level edit.
	share := f.shareProject(f.ann, home.ID, f.bob, "read")
	gardenShare := f.shareProject(f.ann, garden.ID, f.bob, "edit")
	data := f.resolveTodoList(bob, c)
	if got := todoRows(t, data); got != "Mow lawn,Water roses" {
		t.Errorf("shared rows = %s", got)
	}
	var d struct {
		Todos []struct {
			CanComplete bool `json:"canComplete"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(data), &d); err != nil || len(d.Todos) != 2 || d.Todos[0].CanComplete || !d.Todos[1].CanComplete {
		t.Errorf("canComplete at read with an edit subproject: %s", data)
	}
	if _, err := f.todos.DB.Exec(`DELETE FROM shares WHERE id = ?`, gardenShare); err != nil {
		t.Fatal(err)
	}
	if _, err := f.todos.DB.Exec(`UPDATE shares SET level = 'edit' WHERE id = ?`, share); err != nil {
		t.Fatal(err)
	}
	if data := f.resolveTodoList(bob, c); !strings.Contains(data, `"canComplete":true`) || strings.Contains(data, `"canComplete":false`) {
		t.Errorf("canComplete at edit: %s", data)
	}

	// Ann views the list Bob added to her dashboard as a visitor does.
	ann := dashboards.Viewer{OwnerID: f.bob, ViewerID: f.ann}
	data = f.resolveTodoList(ann, c)
	if got := todoRows(t, data); got != "Mow lawn,Water roses" || strings.Contains(data, "canComplete") || strings.Contains(data, `"id"`) {
		t.Errorf("dashboard owner gets %s", data)
	}
	c.ShowIfPublic = false
	if data := f.resolveTodoList(ann, c); data != "" {
		t.Errorf("dashboard owner gets an editor's hidden list: %s", data)
	}
	c.ShowIfPublic = true

	// The share is removed.
	if _, err := f.todos.DB.Exec(`DELETE FROM shares WHERE id = ?`, share); err != nil {
		t.Fatal(err)
	}
	if data := f.resolveTodoList(bob, c); data != `{"missing":true}` {
		t.Errorf("data after the share was removed = %s", data)
	}
	if data := f.resolveTodoList(ann, c); data != "" {
		t.Errorf("others get a list whose share was removed: %s", data)
	}
}
