package invitations

import (
	"strings"
	"testing"

	"boardly/internal/shares"
)

// notes adds Ann's note "Groceries" and her untitled, empty note "blank".
func (f *fixture) notes() {
	f.t.Helper()
	f.exec(`INSERT INTO notes (id, user_id, title, content, created_at, updated_at) VALUES
	  ('groceries', 'ann', 'Groceries', '{"v":1,"blocks":[]}', ?, ?),
	  ('blank', 'ann', NULL, '{"v":1,"blocks":[]}', ?, ?)`, stamp, stamp, stamp, stamp)
}

func TestNoteInvitationErrors(t *testing.T) {
	f := setup(t)
	f.notes()
	_, err := f.s.Invite(ctx, shares.KindNote, bob, "groceries", "eve@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	_, err = f.s.Invite(ctx, shares.KindNote, ann, "doesnotexist", "bob@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	_, err = f.s.Invite(ctx, shares.KindNote, ann, "groceries", "bob@example.org", "read", "en")
	wantErr(t, err, ErrDeletionScheduled)
}

func TestNoteInvitationFlow(t *testing.T) {
	f := setup(t)
	f.notes()
	inv, err := f.s.Invite(ctx, shares.KindNote, ann, "groceries", "bob@example.org", "edit", "en")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.Invite(ctx, shares.KindNote, ann, "groceries", "bob@example.org", "read", "en")
	wantErr(t, err, ErrAlreadyInvited)

	f.deliver(inv.ID)
	if text := f.mails.sent[0].Text; !strings.Contains(text, `edit the note "Groceries"`) {
		t.Errorf("mail = %q", text)
	}
	token := f.lastToken()
	p, err := f.s.Preview(ctx, bob, token)
	if err != nil || p.Type != TypeNote || p.Title != "Groceries" || p.Level != "edit" {
		t.Errorf("preview = %+v, %v", p, err)
	}
	got, err := f.s.Accept(ctx, bob, token, "")
	if err != nil || got.Type != TypeNote || got.NoteID != "groceries" {
		t.Fatalf("accept = %+v, %v", got, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM shares WHERE note_id = 'groceries' AND user_id = 'bob' AND level = 'edit'`); n != 1 {
		t.Errorf("edit shares = %d, want 1", n)
	}
}

func TestNoteInvitationUntitledAndDeleted(t *testing.T) {
	f := setup(t)
	f.notes()
	inv, err := f.s.Invite(ctx, shares.KindNote, ann, "blank", "bob@example.org", "read", "de")
	if err != nil {
		t.Fatal(err)
	}
	open, err := f.s.ListOpen(ctx, "bob@example.org")
	if err != nil || len(open) != 1 || open[0].Type != TypeNote || open[0].Title != "Unbenannte Notiz" {
		t.Errorf("open = %+v, %v", open, err)
	}
	wantErr(t, f.s.Revoke(ctx, shares.KindNote, "bob", "blank", inv.ID), ErrNotFound)
	f.exec(`DELETE FROM notes WHERE id = 'blank'`)
	if n := f.count(`SELECT COUNT(*) FROM invitations`); n != 0 {
		t.Errorf("invitations after deleting the note = %d", n)
	}
}
