package export

import (
	"encoding/json"
	"strings"
	"testing"

	"boardly/internal/notes"
)

// TestDocumentOfASharedNote: what Bob wrote into Ann's shared note is in
// Ann's export, and nothing of the note or Bob's own flags on it is in his.
func TestDocumentOfASharedNote(t *testing.T) {
	f := newFixture(t)
	store := notes.NewStore(f.db)
	title := "Groceries"
	n, err := store.CreateNote(f.ctx, f.ann.ID, notes.NewNote{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO shares (id, owner_id, note_id, user_id, level, created_at) VALUES ('s1', ?, ?, ?, 'edit', '2026-01-01T00:00:00.000Z')`,
		f.ann.ID, n.ID, f.bob.ID)
	// Bob's change is saved as the owner's, as the API does.
	content, _ := json.Marshal(notes.FromText("bread"))
	if _, err := store.UpdateNote(f.ctx, f.ann.ID, n.ID, n.Version, notes.NotePatch{Content: content}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetFlags(f.ctx, f.bob.ID, n.ID, ptr(true), nil); err != nil {
		t.Fatal(err)
	}

	marshal := func(userID string) string {
		t.Helper()
		doc, err := f.s.Document(f.ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	ann := marshal(f.ann.ID)
	if !strings.Contains(ann, "bread") || strings.Contains(ann, f.bob.ID) {
		t.Errorf("Ann's export: %s", ann)
	}
	if bob := marshal(f.bob.ID); strings.Contains(bob, "Groceries") || strings.Contains(bob, "bread") || strings.Contains(bob, n.ID) {
		t.Errorf("Bob's export contains Ann's shared note: %s", bob)
	}
}
