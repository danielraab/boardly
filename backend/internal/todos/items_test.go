package todos

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"boardly/internal/notes"
)

func (f *fixture) todo(n NewTodo) Todo {
	f.t.Helper()
	t, err := f.s.CreateTodo(f.ctx, f.ann, n)
	if err != nil {
		f.t.Fatalf("creating %s: %v", n.Title, err)
	}
	return t
}

func (f *fixture) get(id string) Todo {
	f.t.Helper()
	t, err := f.s.Todo(f.ctx, f.ann, id)
	if err != nil {
		f.t.Fatalf("reading %s: %v", id, err)
	}
	return t
}

func (f *fixture) patch(t Todo, p TodoPatch) (Todo, []Todo, error) {
	f.t.Helper()
	p.Version = f.get(t.ID).Version
	got, changed, err := f.s.UpdateTodo(f.ctx, f.ann, t.ID, p)
	f.checkInvariants()
	return got, changed, err
}

// checkInvariants fails the test when a subtask's project or section differs
// from its parent's, an open todo has a done parent, positions of a sibling
// group aren't 0..n-1, or a todo is nested too deep.
func (f *fixture) checkInvariants() {
	f.t.Helper()
	var n int
	if err := f.s.DB.QueryRow(`SELECT COUNT(*) FROM todos c JOIN todos p ON p.id = c.parent_id
		WHERE c.project_id != p.project_id OR c.section_id IS NOT p.section_id`).Scan(&n); err != nil || n != 0 {
		f.t.Errorf("invariant: %d subtasks outside their parent's project or section (%v)", n, err)
	}
	if err := f.s.DB.QueryRow(`SELECT COUNT(*) FROM todos c JOIN todos p ON p.id = c.parent_id
		WHERE c.done = 0 AND p.done = 1`).Scan(&n); err != nil || n != 0 {
		f.t.Errorf("invariant: %d open subtasks below done todos (%v)", n, err)
	}
	if err := f.s.DB.QueryRow(`SELECT COUNT(*) FROM (
		SELECT project_id, section_id, parent_id, COUNT(*) AS c, MAX(position) AS m, COUNT(DISTINCT position) AS d
		FROM todos GROUP BY project_id, section_id, parent_id) WHERE m != c - 1 OR d != c`).Scan(&n); err != nil || n != 0 {
		f.t.Errorf("invariant: %d sibling groups with gaps (%v)", n, err)
	}
	if err := f.s.DB.QueryRow(`WITH RECURSIVE d(id, depth) AS (
		SELECT id, 1 FROM todos WHERE parent_id IS NULL
		UNION ALL SELECT t.id, d.depth + 1 FROM todos t JOIN d ON t.parent_id = d.id
	) SELECT COALESCE(MAX(depth), 0) FROM d`).Scan(&n); err != nil || n > MaxTodoDepth {
		f.t.Errorf("invariant: todos %d levels deep (%v)", n, err)
	}
}

// children returns the titles of the todos in a sibling group, in order.
func (f *fixture) children(projectID string, sectionID, parentID *string) []string {
	f.t.Helper()
	ids, err := todoSiblings(f.ctx, f.s.DB, projectID, sectionID, parentID)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, id := range ids {
		out = append(out, f.get(id).Title)
	}
	return out
}

func TestCreateTodo(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	call := f.todo(NewTodo{ProjectID: home.ID, Title: " Call plumber "})
	if call.Title != "Call plumber" || call.Description != nil || call.Priority != PriorityNormal || call.Due != nil ||
		call.Done || call.CompletedAt != nil || call.SectionID != nil || call.ParentID != nil || call.Version != 1 || call.Position != 0 {
		t.Errorf("minimal todo = %+v", call)
	}
	urgent := f.todo(NewTodo{ProjectID: home.ID, Title: "Pay", Priority: PriorityUrgent, Due: &Due{Date: "2026-12-24"}})
	if urgent.Priority != PriorityUrgent || urgent.Due.Date != "2026-12-24" || urgent.Due.Time != nil || urgent.Due.TimeZone != nil || urgent.Position != 1 {
		t.Errorf("with due date = %+v", urgent)
	}
	first := f.todo(NewTodo{ProjectID: home.ID, Title: "First", Position: ptr(0)})
	if got := f.children(home.ID, nil, nil); !equal(got, []string{"First", "Call plumber", "Pay"}) || first.Position != 0 {
		t.Errorf("order = %v", got)
	}
	done := f.todo(NewTodo{ProjectID: home.ID, Title: "Old", Done: true})
	if !done.Done || done.CompletedAt == nil || !done.CompletedAt.Equal(f.now) {
		t.Errorf("done = %+v", done)
	}

	bad := map[string]NewTodo{
		"empty title":    {ProjectID: home.ID, Title: "  "},
		"line break":     {ProjectID: home.ID, Title: "Call\nplumber"},
		"long title":     {ProjectID: home.ID, Title: string(make([]rune, MaxTodoTitle+1))},
		"priority":       {ProjectID: home.ID, Title: "x", Priority: "p1"},
		"zone, no time":  {ProjectID: home.ID, Title: "x", Due: &Due{Date: "2026-12-24", TimeZone: ptr("Europe/Vienna")}},
		"unknown zone":   {ProjectID: home.ID, Title: "x", Due: &Due{Date: "2026-12-24", Time: ptr("18:00"), TimeZone: ptr("Mars/Olympus")}},
		"bad date":       {ProjectID: home.ID, Title: "x", Due: &Due{Date: "2026-02-30"}},
		"bad time":       {ProjectID: home.ID, Title: "x", Due: &Due{Date: "2026-12-24", Time: ptr("24:00")}},
		"short time":     {ProjectID: home.ID, Title: "x", Due: &Due{Date: "2026-12-24", Time: ptr("9:30")}},
		"local zone":     {ProjectID: home.ID, Title: "x", Due: &Due{Date: "2026-12-24", Time: ptr("09:30"), TimeZone: ptr("Local")}},
		"no project":     {ProjectID: "nope", Title: "x"},
		"unknown parent": {ProjectID: home.ID, Title: "x", ParentID: ptr("nope")},
		"unknown sect":   {ProjectID: home.ID, Title: "x", SectionID: ptr("nope")},
	}
	for name, n := range bad {
		if _, err := f.s.CreateTodo(f.ctx, f.ann, n); !errors.Is(err, ErrInvalidTodo) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := f.s.CreateTodo(f.ctx, f.bob, NewTodo{ProjectID: home.ID, Title: "x"}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("Bob in Ann's project: %v", err)
	}
	zoned := f.todo(NewTodo{ProjectID: home.ID, Title: "z", Due: &Due{Date: "2026-12-24", Time: ptr("18:00"), TimeZone: ptr("Europe/Vienna")}})
	if got := f.get(zoned.ID).Due; got.Date != "2026-12-24" || *got.Time != "18:00" || *got.TimeZone != "Europe/Vienna" {
		t.Errorf("zoned due = %+v", got)
	}
	floating := f.todo(NewTodo{ProjectID: home.ID, Title: "f", Due: &Due{Date: "2026-12-24", Time: ptr("07:05")}})
	if got := f.get(floating.ID).Due; *got.Time != "07:05" || got.TimeZone != nil {
		t.Errorf("floating due = %+v", got)
	}
}

func TestDescription(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	desc := json.RawMessage(`{"v":1,"blocks":[{"type":"heading","level":2,"content":[{"type":"text","text":"Notes"}]},
		{"type":"list","style":"bullet","items":[{"content":[{"type":"text","text":"kitchen sink"}]},{"content":[{"type":"text","text":"bathroom"}]}]}]}`)
	call := f.todo(NewTodo{ProjectID: home.ID, Title: "Call plumber", Description: desc})
	got := f.get(call.ID)
	if got.Description == nil || got.Description.V != 1 || len(got.Description.Blocks) != 2 {
		t.Fatalf("description = %+v", got.Description)
	}
	task := json.RawMessage(`{"v":1,"blocks":[{"type":"list","style":"task","items":[{"content":[{"type":"text","text":"milk"}]}]}]}`)
	if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, Title: "x", Description: task}); !errors.Is(err, notes.ErrInvalidDocument) {
		t.Errorf("task list: %v", err)
	}
	if _, _, err := f.patch(call, TodoPatch{Description: task}); !errors.Is(err, notes.ErrInvalidDocument) {
		t.Errorf("task list in patch: %v", err)
	}
	empty := json.RawMessage(`{"v":1,"blocks":[{"type":"paragraph","content":[]}]}`)
	if got, _, err := f.patch(call, TodoPatch{Description: empty}); err != nil || got.Description != nil {
		t.Errorf("empty description = %+v, %v", got.Description, err)
	}
	if got := f.todo(NewTodo{ProjectID: home.ID, Title: "e", Description: empty}); got.Description != nil {
		t.Error("empty description on create was stored")
	}
	f.patch(call, TodoPatch{Description: desc})
	if got, _, err := f.patch(call, TodoPatch{Description: json.RawMessage("null")}); err != nil || got.Description != nil {
		t.Errorf("null description = %+v, %v", got.Description, err)
	}
}

func TestSubtasks(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	work := f.project("Work", nil)
	garden, _ := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Garden"})
	kitchen, _ := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Kitchen"})
	mow := f.todo(NewTodo{ProjectID: home.ID, SectionID: &garden.ID, Title: "Mow lawn"})

	fuel := f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel"})
	if fuel.SectionID == nil || *fuel.SectionID != garden.ID || *fuel.ParentID != mow.ID {
		t.Errorf("subtask = %+v", fuel)
	}
	if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, ParentID: &mow.ID, SectionID: &kitchen.ID, Title: "x"}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("subtask in another section: %v", err)
	}
	if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: work.ID, ParentID: &mow.ID, Title: "x"}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("parent in another project: %v", err)
	}
	if _, _, err := f.patch(fuel, TodoPatch{SectionID: ptr(&kitchen.ID)}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("patch subtask into another section: %v", err)
	}
	// Five levels; a sixth is rejected.
	parent := fuel
	for i := 3; i <= MaxTodoDepth; i++ {
		parent = f.todo(NewTodo{ProjectID: home.ID, ParentID: &parent.ID, Title: "level"})
	}
	if _, err := f.s.CreateTodo(f.ctx, f.ann, NewTodo{ProjectID: home.ID, ParentID: &parent.ID, Title: "too deep"}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("sixth level: %v", err)
	}
	f.checkInvariants()
}

func TestCompleting(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	mow := f.todo(NewTodo{ProjectID: home.ID, Title: "Mow lawn"})
	fuel := f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel"})
	blade := f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Sharpen blade"})
	oil := f.todo(NewTodo{ProjectID: home.ID, ParentID: &blade.ID, Title: "Oil"})

	f.now = f.now.Add(time.Hour)
	got, changed, err := f.patch(mow, TodoPatch{Done: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Done || !got.CompletedAt.Equal(f.now) || got.Version != 2 {
		t.Errorf("mow = %+v", got)
	}
	if len(changed) != 3 {
		t.Fatalf("changed = %+v", changed)
	}
	for _, c := range changed {
		if !c.Done || !c.CompletedAt.Equal(f.now) || c.Version != 2 {
			t.Errorf("changed %s = %+v", c.Title, c)
		}
	}

	// Setting a done todo done changes nothing.
	if got, changed, err := f.patch(mow, TodoPatch{Done: ptr(true)}); err != nil || got.Version != 2 || len(changed) != 0 {
		t.Errorf("done again = %+v, %+v, %v", got, changed, err)
	}

	// Reopening "Oil" reopens "Sharpen blade" and "Mow lawn", not "Buy fuel".
	f.now = f.now.Add(time.Hour)
	got, changed, err = f.patch(oil, TodoPatch{Done: ptr(false)})
	if err != nil || got.Done || got.CompletedAt != nil {
		t.Fatalf("oil = %+v, %v", got, err)
	}
	if len(changed) != 2 {
		t.Fatalf("changed = %+v", changed)
	}
	if f.get(mow.ID).Done || f.get(blade.ID).Done || !f.get(fuel.ID).Done {
		t.Error("wrong todos reopened")
	}

	// Reopening a parent leaves its done subtasks done.
	f.patch(mow, TodoPatch{Done: ptr(true)})
	if _, changed, err := f.patch(mow, TodoPatch{Done: ptr(false)}); err != nil || len(changed) != 0 {
		t.Fatalf("reopen parent: %+v, %v", changed, err)
	}
	if f.get(mow.ID).Done || !f.get(fuel.ID).Done || !f.get(blade.ID).Done || !f.get(oil.ID).Done {
		t.Error("subtasks of a reopened parent changed")
	}

	// A new open subtask below a done todo reopens it.
	f.patch(mow, TodoPatch{Done: ptr(true)})
	f.todo(NewTodo{ProjectID: home.ID, ParentID: &blade.ID, Title: "New"})
	if f.get(mow.ID).Done || f.get(blade.ID).Done {
		t.Error("ancestors of a new open subtask stay done")
	}
	f.checkInvariants()
}

func TestVersions(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	call := f.todo(NewTodo{ProjectID: home.ID, Title: "Call plumber"})
	f.todo(NewTodo{ProjectID: home.ID, Title: "Other"})
	f.now = f.now.Add(time.Minute)
	got, _, err := f.patch(call, TodoPatch{Title: ptr("Call the plumber"), Priority: ptr(PriorityHigh),
		Due: ptr(&Due{Date: "2026-12-24", Time: ptr("18:00"), TimeZone: ptr("Europe/Vienna")})})
	if err != nil || got.Version != 2 || !got.UpdatedAt.Equal(f.now) || got.Title != "Call the plumber" || got.Priority != PriorityHigh {
		t.Fatalf("= %+v, %v", got, err)
	}
	if got, _, _ = f.patch(call, TodoPatch{Due: ptr[*Due](nil)}); got.Due != nil || got.Version != 3 {
		t.Errorf("remove due = %+v", got)
	}
	// Stale version.
	if _, _, err := f.s.UpdateTodo(f.ctx, f.ann, call.ID, TodoPatch{Version: 2, Title: ptr("x")}); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("stale version: %v", err)
	}
	if f.get(call.ID).Title != "Call the plumber" {
		t.Error("conflicting change was saved")
	}
	// A reorder doesn't change the version.
	if got, _, err = f.patch(call, TodoPatch{Position: ptr(1)}); err != nil || got.Version != 3 || got.Position != 1 {
		t.Errorf("reorder = %+v, %v", got, err)
	}
	for name, p := range map[string]TodoPatch{
		"title":    {Title: ptr("a\nb")},
		"priority": {Priority: ptr("p1")},
		"due":      {Due: ptr(&Due{Date: "24.12.2026"})},
	} {
		if _, _, err := f.patch(call, p); !errors.Is(err, ErrInvalidTodo) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := f.s.UpdateTodo(f.ctx, f.bob, call.ID, TodoPatch{Version: 3, Title: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
}

func TestMoveTodos(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	garden := f.project("Garden", nil)
	spring, _ := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: garden.ID, Title: "Spring"})
	beds, _ := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Beds"})
	mow := f.todo(NewTodo{ProjectID: home.ID, Title: "Mow lawn"})
	fuel := f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel"})
	can := f.todo(NewTodo{ProjectID: home.ID, ParentID: &fuel.ID, Title: "Find can"})
	call := f.todo(NewTodo{ProjectID: home.ID, Title: "Call plumber"})

	// Into another project: no section, subtasks follow.
	got, changed, err := f.patch(mow, TodoPatch{ProjectID: &garden.ID})
	if err != nil || got.ProjectID != garden.ID || got.SectionID != nil || got.ParentID != nil || got.Version != 2 {
		t.Fatalf("moved = %+v, %v", got, err)
	}
	if len(changed) != 2 || f.get(fuel.ID).ProjectID != garden.ID || *f.get(can.ID).ParentID != fuel.ID {
		t.Errorf("subtasks = %+v", changed)
	}
	if got := f.children(home.ID, nil, nil); !equal(got, []string{"Call plumber"}) {
		t.Errorf("Home = %v", got)
	}

	// Into a section of that project, at the top.
	f.todo(NewTodo{ProjectID: garden.ID, SectionID: &spring.ID, Title: "Rake"})
	if _, _, err := f.patch(mow, TodoPatch{SectionID: ptr(&spring.ID), Position: ptr(0)}); err != nil {
		t.Fatal(err)
	}
	if got := f.children(garden.ID, &spring.ID, nil); !equal(got, []string{"Mow lawn", "Rake"}) {
		t.Errorf("Spring = %v", got)
	}
	if *f.get(can.ID).SectionID != spring.ID {
		t.Error("subtask's section not moved")
	}

	// Section of another project.
	if _, _, err := f.patch(mow, TodoPatch{SectionID: ptr(&beds.ID)}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("section of another project: %v", err)
	}
	// Into its own subtask.
	if _, _, err := f.patch(mow, TodoPatch{ParentID: ptr(&fuel.ID)}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("into own subtask: %v", err)
	}
	if _, _, err := f.patch(mow, TodoPatch{ParentID: ptr(&mow.ID)}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("into itself: %v", err)
	}
	if f.get(mow.ID).ParentID != nil {
		t.Error("rejected move changed the todo")
	}

	// Indent: "Call plumber" becomes the last subtask of "Mow lawn" and takes
	// its section and project.
	got, _, err = f.patch(call, TodoPatch{ProjectID: &garden.ID, ParentID: ptr(&mow.ID)})
	if err != nil || *got.ParentID != mow.ID || *got.SectionID != spring.ID || got.Position != 1 {
		t.Fatalf("indent = %+v, %v", got, err)
	}
	// Outdent keeps the section and goes after... the end of the group.
	got, _, err = f.patch(call, TodoPatch{ParentID: ptr[*string](nil)})
	if err != nil || got.ParentID != nil || *got.SectionID != spring.ID {
		t.Fatalf("outdent = %+v, %v", got, err)
	}
	if got := f.children(garden.ID, &spring.ID, nil); !equal(got, []string{"Mow lawn", "Rake", "Call plumber"}) {
		t.Errorf("Spring = %v", got)
	}

	// Depth over the whole subtree: Mow lawn (3 levels) below a todo on the
	// third level would reach the sixth.
	a := f.todo(NewTodo{ProjectID: garden.ID, Title: "a"})
	b := f.todo(NewTodo{ProjectID: garden.ID, ParentID: &a.ID, Title: "b"})
	c := f.todo(NewTodo{ProjectID: garden.ID, ParentID: &b.ID, Title: "c"})
	d := f.todo(NewTodo{ProjectID: garden.ID, ParentID: &c.ID, Title: "d"})
	if _, _, err := f.patch(mow, TodoPatch{ParentID: ptr(&d.ID)}); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("subtree too deep: %v", err)
	}
	if _, _, err := f.patch(mow, TodoPatch{ParentID: ptr(&b.ID)}); err != nil {
		t.Errorf("subtree to fifth level: %v", err)
	}

	// An open todo moved below a done one reopens it.
	f.patch(a, TodoPatch{Done: ptr(true)})
	open := f.todo(NewTodo{ProjectID: garden.ID, Title: "open"})
	if _, changed, err := f.patch(open, TodoPatch{ParentID: ptr(&a.ID)}); err != nil || len(changed) != 1 || f.get(a.ID).Done {
		t.Errorf("move below done = %+v, %v", changed, err)
	}
}

func TestDeleteTodo(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	f.todo(NewTodo{ProjectID: home.ID, Title: "First"})
	mow := f.todo(NewTodo{ProjectID: home.ID, Title: "Mow lawn"})
	fuel := f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel"})
	f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Sharpen blade"})
	f.todo(NewTodo{ProjectID: home.ID, ParentID: &fuel.ID, Title: "Find can"})
	f.todo(NewTodo{ProjectID: home.ID, Title: "Last"})
	if err := f.s.DeleteTodo(f.ctx, f.bob, mow.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
	if err := f.s.DeleteTodo(f.ctx, f.ann, mow.ID); err != nil {
		t.Fatal(err)
	}
	_, todos, _ := f.s.ProjectTodos(f.ctx, f.ann, home.ID, true)
	if len(todos) != 2 {
		t.Errorf("todos left = %d", len(todos))
	}
	f.checkInvariants()
}

func TestProjectTodos(t *testing.T) {
	f := newFixture(t)
	home := f.project("Home", nil)
	garden, _ := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Garden"})
	kitchen, _ := f.s.CreateSection(f.ctx, f.ann, NewSection{ProjectID: home.ID, Title: "Kitchen", Position: ptr(0)})
	mow := f.todo(NewTodo{ProjectID: home.ID, SectionID: &garden.ID, Title: "Mow lawn"})
	f.todo(NewTodo{ProjectID: home.ID, ParentID: &mow.ID, Title: "Buy fuel"})
	f.todo(NewTodo{ProjectID: home.ID, SectionID: &kitchen.ID, Title: "Sink"})
	f.todo(NewTodo{ProjectID: home.ID, Title: "Call plumber"})
	f.todo(NewTodo{ProjectID: home.ID, Title: "Buy paint", Done: true})

	secs, open, err := f.s.ProjectTodos(f.ctx, f.ann, home.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(secs) != 2 || secs[0].Title != "Kitchen" || secs[1].Title != "Garden" || secs[1].TodoCount != 2 {
		t.Errorf("sections = %+v", secs)
	}
	titles := []string{}
	for _, td := range open {
		titles = append(titles, td.Title)
	}
	if !equal(titles, []string{"Call plumber", "Sink", "Mow lawn", "Buy fuel"}) {
		t.Errorf("open = %v", titles)
	}
	if _, all, _ := f.s.ProjectTodos(f.ctx, f.ann, home.ID, true); len(all) != 5 {
		t.Errorf("all = %d", len(all))
	}
	if _, _, err := f.s.ProjectTodos(f.ctx, f.bob, home.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("other user: %v", err)
	}
}
