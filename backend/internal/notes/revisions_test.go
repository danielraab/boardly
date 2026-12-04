package notes

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func (f *fixture) keptVersions(noteID string) []string {
	f.t.Helper()
	rows, err := f.db.Query(`SELECT version, sent FROM note_revisions WHERE note_id = ? ORDER BY version, sent`, noteID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var v, sent int
		if err := rows.Scan(&v, &sent); err != nil {
			f.t.Fatal(err)
		}
		if sent == 1 {
			out = append(out, fmt.Sprintf("%ds", v))
		} else {
			out = append(out, fmt.Sprint(v))
		}
	}
	return out
}

func rawDoc(d Doc) json.RawMessage {
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return b
}

func TestKeptVersions(t *testing.T) {
	f := newFixture(t)
	n := f.note("Groceries", nil)
	if got := f.keptVersions(n.ID); len(got) != 0 {
		t.Errorf("new note keeps %q", got)
	}
	for v := 1; v < 60; v++ {
		if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, v, NotePatch{Content: rawDoc(doc(para(fmt.Sprint(v))))}); err != nil {
			t.Fatal(err)
		}
	}
	got := f.keptVersions(n.ID)
	if len(got) != KeptVersions || got[0] != "10" || got[len(got)-1] != "59" {
		t.Errorf("kept %d versions %q…%q, want 10…59", len(got), got[0], got[len(got)-1])
	}
	var raw string
	if err := f.db.QueryRow(`SELECT content FROM note_revisions WHERE note_id = ? AND version = 30`, n.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != string(rawDoc(doc(para("29")))) {
		t.Errorf("version 30 = %s", raw)
	}

	cat := f.category("Home", nil)
	if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, 60, NotePatch{CategoryID: ptr(&cat)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateNote(f.ctx, f.user, n.ID, 61, NotePatch{CategoryID: ptr[*string](nil)}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteCategory(f.ctx, f.user, cat); err != nil {
		t.Fatalf("delete category with a kept version that uses it: %v", err)
	}

	if err := f.s.DeleteNote(f.ctx, f.user, n.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.keptVersions(n.ID); len(got) != 0 {
		t.Errorf("deleted note keeps %q", got)
	}
}

func TestSaveFromEarlierVersion(t *testing.T) {
	f := newFixture(t)
	n := f.note("Groceries", nil)
	save := func(base Base, p NotePatch) (Note, Merge, error) {
		f.t.Helper()
		return f.s.SaveNote(f.ctx, f.user, n.ID, base, p, testMarker)
	}

	v2, m, err := save(Base{Version: 1}, NotePatch{Content: rawDoc(doc(para("eggs"), para("milk")))})
	if err != nil || m != MergeNone || v2.Version != 2 {
		t.Fatalf("current base = %v, %q, %v", v2.Version, m, err)
	}
	// Another tab changes "milk" and the colour.
	if _, _, err := save(Base{Version: 2}, NotePatch{Content: rawDoc(doc(para("eggs"), para("oat milk"))), Color: ptr(ptr("green"))}); err != nil {
		t.Fatal(err)
	}
	// This tab, still on version 2, changes "eggs" and the title.
	merged, m, err := save(Base{Version: 2}, NotePatch{Content: rawDoc(doc(para("6 eggs"), para("milk"))), Title: ptr(ptr("Shopping"))})
	if err != nil || m != MergeClean {
		t.Fatalf("merge = %q, %v", m, err)
	}
	if show(merged.Content) != "6 eggs | oat milk" || *merged.Title != "Shopping" || *merged.Color != "green" || merged.Version != 4 {
		t.Errorf("merged = %q, title %v, colour %v, version %d", show(merged.Content), *merged.Title, merged.Color, merged.Version)
	}
	if got := f.keptVersions(n.ID); fmt.Sprint(got) != "[1 2 3 4s]" {
		t.Errorf("kept = %q, want the sent content for version 4", got)
	}

	// Typing on in the same paragraph, based on what was sent.
	typed, m, err := save(Base{Version: 4, Sent: true}, NotePatch{Content: rawDoc(doc(para("6 eggs, large"), para("milk")))})
	if err != nil || m != MergeClean || show(typed.Content) != "6 eggs, large | oat milk" {
		t.Errorf("typing on = %q, %q, %v", show(typed.Content), m, err)
	}
	// A save on the current version isn't merged, so baseSent for it is
	// that version.
	if _, m, err := save(Base{Version: 5}, NotePatch{Content: rawDoc(doc(para("6 eggs, large"), para("oat milk"), para("bread")))}); err != nil || m != MergeNone {
		t.Fatalf("current base = %q, %v", m, err)
	}
	plain, m, err := save(Base{Version: 6, Sent: true}, NotePatch{Content: rawDoc(doc(para("6 eggs, large"), para("oat milk"), para("bread"), para("salt")))})
	if err != nil || m != MergeNone || show(plain.Content) != "6 eggs, large | oat milk | bread | salt" {
		t.Errorf("baseSent without a merge = %q, %q, %v", show(plain.Content), m, err)
	}

	// Conflicts keep both, and fields-only saves merge without content.
	conflict, m, err := save(Base{Version: 4}, NotePatch{Content: rawDoc(doc(para("12 eggs"), para("oat milk")))})
	if err != nil || m != MergeConflicts || show(conflict.Content) != "6 eggs, large | ! | 12 eggs | oat milk | bread | salt" {
		t.Errorf("conflict = %q, %q, %v", show(conflict.Content), m, err)
	}
	pinned, m, err := save(Base{Version: 2}, NotePatch{Pinned: ptr(true)})
	if err != nil || m != MergeClean || !pinned.Pinned || show(pinned.Content) != show(conflict.Content) {
		t.Errorf("fields only = %v, %q, %v", pinned.Pinned, m, err)
	}

	for _, base := range []Base{{Version: 99}, {Version: 0}} {
		if _, _, err := save(base, NotePatch{Title: ptr(ptr("x"))}); !errors.Is(err, ErrVersionConflict) {
			t.Errorf("base %d: %v, want ErrVersionConflict", base.Version, err)
		}
	}
	if _, err := f.db.Exec(`DELETE FROM note_revisions WHERE note_id = ? AND version = 3`, n.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := save(Base{Version: 3}, NotePatch{Title: ptr(ptr("x"))}); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("base not kept: %v, want ErrVersionConflict", err)
	}
	if _, _, err := save(Base{Version: 2}, NotePatch{Content: json.RawMessage(`{"v":1,"blocks":[{"type":"iframe"}]}`)}); !errors.Is(err, ErrInvalidDocument) {
		t.Errorf("invalid content: %v, want ErrInvalidDocument", err)
	}
}
