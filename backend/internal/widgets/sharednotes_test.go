package widgets

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"boardly/internal/dashboards"
	"boardly/internal/notes"
	"boardly/internal/users"
)

// shareNote shares the owner's note, or with category the owner's category,
// with a user at a level and returns the share's ID.
func (f *fixture) shareNote(ownerID, id, userID, level string, category bool) string {
	f.t.Helper()
	column := "note_id"
	if category {
		column = "note_category_id"
	}
	share := uuid.NewString()
	if _, err := f.notes.DB.Exec(
		`INSERT INTO shares (id, owner_id, `+column+`, user_id, level, created_at) VALUES (?, ?, ?, ?, ?, '2026-01-01T00:00:00.000Z')`,
		share, ownerID, id, userID, level); err != nil {
		f.t.Fatal(err)
	}
	return share
}

// TestWidgetsOnSharedNotes puts Ann's note widgets on notes of Bob: his
// "Groceries", shared with Ann at the level edit, and his category
// "Errands" with the note "Hardware" and the subcategory "Pharmacy" with
// "Aspirin", shared with Ann at the level read. Carol has her own access to
// both, Dave to neither. Ann's dashboard "home" is public.
func TestWidgetsOnSharedNotes(t *testing.T) {
	f := newFixture(t)
	carol, dave := f.user("carol@example.org"), f.user("dave@example.org")
	u := users.NewStore(f.notes.DB)
	if _, err := u.SetSlug(f.ctx, f.bob, "bob"); err != nil {
		t.Fatal(err)
	}
	bobName := "Bob"
	if _, err := u.SetName(f.ctx, f.bob, &bobName); err != nil {
		t.Fatal(err)
	}
	str := func(s string) *string { return &s }
	errands, err := f.notes.CreateCategory(f.ctx, f.bob, notes.NewCategory{Title: "Errands"})
	if err != nil {
		t.Fatal(err)
	}
	pharmacy, err := f.notes.CreateCategory(f.ctx, f.bob, notes.NewCategory{Title: "Pharmacy", ParentID: &errands.ID})
	if err != nil {
		t.Fatal(err)
	}
	content := `{"v":1,"blocks":[{"type":"list","style":"task","items":[{"id":"t1","checked":false,"content":[{"type":"text","text":"milk"}]}]}]}`
	groceries := f.note(f.bob, notes.NewNote{Title: str("Groceries"), Content: json.RawMessage(content)})
	hardware := f.note(f.bob, notes.NewNote{Title: str("Hardware"), CategoryID: &errands.ID})
	aspirin := f.note(f.bob, notes.NewNote{Title: str("Aspirin"), CategoryID: &pharmacy.ID})
	f.note(f.bob, notes.NewNote{Title: str("Bob's secret")})
	plan := f.note(f.ann, notes.NewNote{Title: str("Plan")})
	// Bob's own pin doesn't pin the note for Ann.
	yes := true
	if _, err := f.notes.UpdateNote(f.ctx, f.bob, aspirin.ID, aspirin.Version, notes.NotePatch{Pinned: &yes}); err != nil {
		t.Fatal(err)
	}
	// "Groceries" was created a month ago.
	if _, err := f.notes.DB.Exec(`UPDATE notes SET created_at = '2020-01-01T00:00:00.000Z' WHERE id = ?`, groceries.ID); err != nil {
		t.Fatal(err)
	}

	noteCfg := func(id string) dashboards.Widget {
		raw, _ := json.Marshal(noteConfig{NoteID: id, Size: "M", ShowIfPublic: true})
		return noteWidget(string(raw))
	}
	listCfg := func(mode notes.SelectionMode, id *string) dashboards.Widget {
		raw, _ := json.Marshal(noteListConfig{Category: mode, CategoryID: id, Subcategories: true, Sort: notes.SortTitle, Limit: 10, Size: "M", ShowIfPublic: true})
		return noteListWidget(string(raw))
	}
	seven := 7
	recentCfg := func(days *int) dashboards.Widget {
		raw, _ := json.Marshal(recentNotesConfig{SortBy: sortByCreated, Limit: 10, Days: days, Size: "M", ShowIfPublic: true})
		return recentNotesWidget(string(raw))
	}
	selectedCfg := func(ids ...string) dashboards.Widget {
		raw, _ := json.Marshal(selectedNotesConfig{NoteIDs: ids, Size: "M", ShowIfPublic: true})
		return selectedNotesWidget(string(raw))
	}
	widgets := []dashboards.Widget{
		noteCfg(groceries.ID),
		listCfg(notes.SelectCategory, &errands.ID),
		listCfg(notes.SelectAll, nil),
		listCfg(notes.SelectUncategorized, nil),
		recentCfg(nil),
		recentCfg(&seven),
		selectedCfg(plan.ID, groceries.ID, aspirin.ID),
	}

	// Nothing is shared with Ann yet.
	for i, w := range []dashboards.Widget{widgets[0], widgets[1], widgets[6]} {
		if err := f.save(w); !errors.Is(err, dashboards.ErrInvalidLayout) {
			t.Errorf("unshared widget %d: err = %v, want ErrInvalidLayout", i, err)
		}
	}
	annNote := f.shareNote(f.bob, groceries.ID, f.ann, "edit", false)
	annCategory := f.shareNote(f.bob, errands.ID, f.ann, "read", true)
	f.shareNote(f.bob, groceries.ID, carol, "read", false)
	f.shareNote(f.bob, errands.ID, carol, "read", true)
	// Ann pins "Hardware" for herself.
	if err := f.notes.SetFlags(f.ctx, f.ann, hardware.ID, &yes, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.save(widgets...); err != nil {
		t.Fatal(err)
	}

	const owner = `"owner":{"name":"Bob","slug":"bob"}`
	ann := f.lookup(f.ann)
	if len(ann) != 7 {
		t.Fatalf("Ann sees %d widgets, want 7", len(ann))
	}
	data, _ := json.Marshal(ann[0]["data"])
	want := canonical(t, `{"id":"`+groceries.ID+`","version":1,"level":"edit","title":"Groceries","icon":null,"color":null,"content":`+content+
		`,"attachments":[],"pinned":false,"archived":false,"category":null,`+owner+`}`)
	if string(data) != want {
		t.Errorf("note widget =\n%s\nwant\n%s", data, want)
	}
	for i, want := range map[int]string{
		1: "Hardware,Aspirin",
		2: "Hardware,Aspirin,Groceries,Plan",
		3: "Plan",
		6: "Plan,Groceries,Aspirin",
	} {
		if got := noteTitles(t, ann[i]["data"]); got != want {
			t.Errorf("Ann's widget %d = %s, want %s", i, got, want)
		}
	}
	// Recent notes: by creation time, with Ann's pin; "Groceries" is too old
	// for the last 7 days.
	if got := noteTitles(t, ann[4]["data"]); !strings.HasPrefix(got, "Hardware,") || len(strings.Split(got, ",")) != 4 {
		t.Errorf("Ann's recent notes = %s", got)
	}
	if got := noteTitles(t, ann[5]["data"]); strings.Contains(got, "Groceries") || len(strings.Split(got, ",")) != 3 {
		t.Errorf("Ann's recent notes of 7 days = %s", got)
	}
	// Shared rows name their owner and the category path from the shared
	// root; a note directly in the listed category names none.
	list, _ := json.Marshal(ann[1]["data"])
	want = canonical(t, `{"notes":[`+
		`{"id":"`+hardware.ID+`","title":"Hardware","icon":null,"color":null,"pinned":true,"archived":false,"category":null,`+owner+`},`+
		`{"id":"`+aspirin.ID+`","title":"Aspirin","icon":null,"color":null,"pinned":false,"archived":false,"category":{"title":"Pharmacy","path":["Errands","Pharmacy"]},`+owner+`}]}`)
	if string(list) != want {
		t.Errorf("note list on a shared category =\n%s\nwant\n%s", list, want)
	}
	if all, _ := json.Marshal(ann[2]["data"]); strings.Count(string(all), owner) != 3 || strings.Contains(string(all), "secret") {
		t.Errorf("all notes = %s", all)
	}

	// Bob owns the notes and Carol has her own access: both get all seven,
	// without IDs.
	for name, viewer := range map[string]string{"Bob": f.bob, "Carol": carol} {
		got := f.lookup(viewer)
		if len(got) != 7 {
			t.Fatalf("%s sees %d widgets, want 7", name, len(got))
		}
		if titles := noteTitles(t, got[2]["data"]); titles != "Hardware,Aspirin,Groceries,Plan" {
			t.Errorf("%s's all notes = %s", name, titles)
		}
		for i, w := range got {
			raw, _ := json.Marshal(w["data"])
			if strings.Contains(string(raw), `"id":"`+groceries.ID) || strings.Contains(string(raw), `"version"`) || strings.Contains(string(raw), `"path"`) || strings.Contains(string(raw), `"level"`) {
				t.Errorf("%s gets IDs, paths or levels in widget %d: %s", name, i, raw)
			}
		}
	}
	// Dave and signed-out visitors get Ann's own notes only, with no trace
	// of the shared ones.
	for name, viewer := range map[string]string{"Dave": dave, "signed out": ""} {
		got := f.lookup(viewer)
		if len(got) != 5 {
			t.Fatalf("%s sees %d widgets, want 5", name, len(got))
		}
		for i, w := range got {
			if titles := noteTitles(t, w["data"]); titles != "Plan" {
				t.Errorf("%s's widget %d = %s, want Plan", name, i, titles)
			}
		}
		if raw, _ := json.Marshal(got); strings.Contains(string(raw), "Bob") {
			t.Errorf("%s sees a trace of Bob: %s", name, raw)
		}
	}

	// Ann loses access: her single-item widgets say so, lists keep her own
	// notes, others don't get the shared ones.
	for _, id := range []string{annNote, annCategory} {
		if _, err := f.notes.DB.Exec(`DELETE FROM shares WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
	}
	ann = f.lookup(f.ann)
	for i := range 2 {
		if data, _ := json.Marshal(ann[i]["data"]); string(data) != `{"missing":"access"}` {
			t.Errorf("Ann's widget %d after losing access = %s", i, data)
		}
	}
	for i := 2; i < 7; i++ {
		if titles := noteTitles(t, ann[i]["data"]); titles != "Plan" {
			t.Errorf("Ann's widget %d after losing access = %s, want Plan", i, titles)
		}
	}
	if got := f.lookup(carol); len(got) != 5 {
		t.Errorf("Carol sees %d widgets after Ann lost access, want 5", len(got))
	}
	// Saving the layout again still works.
	l, err := f.dash.Lookup(f.ctx, "ann", "home", f.ann)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.dash.SaveLayout(f.ctx, f.ann, f.dashboard, l.LayoutVersion, false, l.Sections); err != nil {
		t.Errorf("save after losing access: %v", err)
	}
}

// TestSharedNotesAfterLimit checks that a viewer without access to a shared
// note gets fewer rows rather than notes the widget's owner doesn't see.
func TestSharedNotesAfterLimit(t *testing.T) {
	f := newFixture(t)
	dave := f.user("dave@example.org")
	str := func(s string) *string { return &s }
	shared := f.note(f.bob, notes.NewNote{Title: str("Shared")})
	f.shareNote(f.bob, shared.ID, f.ann, "read", false)
	f.note(f.ann, notes.NewNote{Title: str("Older")})
	if _, err := f.notes.DB.Exec(`UPDATE notes SET created_at = '2020-01-01T00:00:00.000Z' WHERE title = 'Older'`); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(recentNotesConfig{SortBy: sortByCreated, Limit: 1, Size: "M", ShowIfPublic: true})
	if err := f.save(recentNotesWidget(string(raw))); err != nil {
		t.Fatal(err)
	}
	if got := noteTitles(t, f.lookup(f.ann)[0]["data"]); got != "Shared" {
		t.Errorf("Ann = %s, want Shared", got)
	}
	// Dave would only get the shared note: the widget is left out.
	if got := f.lookup(dave); len(got) != 0 {
		t.Errorf("Dave sees %d widgets, want 0", len(got))
	}
}
