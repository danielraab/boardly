package todos

import (
	"slices"
	"testing"
	"time"

	"boardly/internal/db"
)

func TestAllTodos(t *testing.T) {
	s := newSharing(t)
	mow := s.todo(NewTodo{ProjectID: s.home.ID, Title: "Mow lawn"})
	s.todo(NewTodo{ProjectID: s.home.ID, ParentID: &mow.ID, Title: "Buy fuel", Done: true})
	s.todo(NewTodo{ProjectID: s.home.ID, ParentID: &mow.ID, Title: "Rake leaves"})
	s.todo(NewTodo{ProjectID: s.beds.ID, Title: "Weed beds"})
	s.todo(NewTodo{ProjectID: s.work.ID, Title: "Draft report"})
	if _, err := s.s.CreateTodo(s.ctx, s.bob, NewTodo{ProjectID: s.errand.ID, Title: "Buy stamps"}); err != nil {
		t.Fatal(err)
	}

	titles := func(list []ListedTodo) []string {
		out := []string{}
		for _, t := range list {
			out = append(out, t.Title)
		}
		slices.Sort(out)
		return out
	}
	projectTitles := func(list []ListedProject) []string {
		out := []string{}
		for _, p := range list {
			out = append(out, p.Title)
		}
		return out
	}

	// Ann's own projects, depth first, open todos only, with counts.
	projects, todos, err := s.s.AllTodos(s.ctx, s.ann, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := projectTitles(projects), []string{"Home", "Garden", "Beds", "Work"}; !slices.Equal(got, want) {
		t.Errorf("Ann's projects = %v, want %v", got, want)
	}
	if got, want := titles(todos), []string{"Draft report", "Mow lawn", "Rake leaves", "Weed beds"}; !slices.Equal(got, want) {
		t.Errorf("Ann's open todos = %v, want %v", got, want)
	}
	for _, td := range todos {
		if td.Title == "Mow lawn" && (td.SubtaskCount != 2 || td.SubtaskDoneCount != 1) {
			t.Errorf("Mow lawn counts = %d/%d, want 1/2", td.SubtaskDoneCount, td.SubtaskCount)
		}
		if td.Title == "Weed beds" && td.SectionPosition != -1 {
			t.Errorf("section position without a section = %d", td.SectionPosition)
		}
	}

	// Recently completed ones on request, but not those completed longer
	// ago or without a completion time.
	fence := s.todo(NewTodo{ProjectID: s.work.ID, Title: "Fix fence", Done: true})
	paint := s.todo(NewTodo{ProjectID: s.work.ID, Title: "Buy paint", Done: true})
	old := db.FormatTime(s.s.Now().Add(-RecentlyCompleted - time.Minute))
	recent := db.FormatTime(s.s.Now().Add(-RecentlyCompleted + time.Minute))
	for id, at := range map[string]any{fence.ID: old, paint.ID: recent} {
		if _, err := s.s.DB.ExecContext(s.ctx, `UPDATE todos SET completed_at = ? WHERE id = ?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	_, todos, _ = s.s.AllTodos(s.ctx, s.ann, true, true)
	if got, want := titles(todos), []string{"Buy fuel", "Buy paint", "Draft report", "Mow lawn", "Rake leaves", "Weed beds"}; !slices.Equal(got, want) {
		t.Errorf("with recently completed = %v, want %v", got, want)
	}
	if _, err := s.s.DB.ExecContext(s.ctx, `UPDATE todos SET completed_at = NULL WHERE id = ?`, paint.ID); err != nil {
		t.Fatal(err)
	}
	if _, todos, _ = s.s.AllTodos(s.ctx, s.ann, true, true); slices.Contains(titles(todos), "Buy paint") {
		t.Errorf("done todo without completion time listed: %v", titles(todos))
	}

	// Bob: his own project, then Home's tree shared at read, with levels.
	s.share(s.home, s.bob, LevelRead)
	projects, todos, err = s.s.AllTodos(s.ctx, s.bob, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := projectTitles(projects), []string{"Errands", "Home", "Garden", "Beds"}; !slices.Equal(got, want) {
		t.Errorf("Bob's projects = %v, want %v", got, want)
	}
	if projects[0].Level != LevelOwner || projects[1].Level != LevelRead || projects[3].Level != LevelRead {
		t.Errorf("Bob's levels = %+v", projects)
	}
	if got, want := titles(todos), []string{"Buy stamps", "Mow lawn", "Rake leaves", "Weed beds"}; !slices.Equal(got, want) {
		t.Errorf("Bob's todos = %v, want %v", got, want)
	}

	// Without shared projects.
	if _, todos, _ = s.s.AllTodos(s.ctx, s.bob, false, false); !slices.Equal(titles(todos), []string{"Buy stamps"}) {
		t.Errorf("Bob's own todos = %v", titles(todos))
	}

	// A removed share removes the todos.
	s.exec(`DELETE FROM shares`)
	if _, todos, _ = s.s.AllTodos(s.ctx, s.bob, true, false); !slices.Equal(titles(todos), []string{"Buy stamps"}) {
		t.Errorf("after the share was removed = %v", titles(todos))
	}

	// Carol has nothing.
	if projects, todos, err := s.s.AllTodos(s.ctx, s.carol, true, false); err != nil || len(projects) != 0 || len(todos) != 0 {
		t.Errorf("Carol = %v, %v, %v", projects, todos, err)
	}
}
