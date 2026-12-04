package invitations

import (
	"strings"
	"testing"

	"boardly/internal/shares"
)

// categories adds Ann's category "Errands".
func (f *fixture) categories() {
	f.t.Helper()
	f.exec(`INSERT INTO note_categories (id, user_id, title, created_at, updated_at) VALUES ('errands', 'ann', 'Errands', ?, ?)`, stamp, stamp)
}

func TestCategoryInvitationErrors(t *testing.T) {
	f := setup(t)
	f.categories()
	_, err := f.s.Invite(ctx, shares.KindCategory, bob, "errands", "eve@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	_, err = f.s.Invite(ctx, shares.KindCategory, ann, "doesnotexist", "bob@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	_, err = f.s.Invite(ctx, shares.KindCategory, ann, "errands", "bob@example.org", "read", "en")
	wantErr(t, err, ErrDeletionScheduled)
}

func TestCategoryInvitationFlow(t *testing.T) {
	f := setup(t)
	f.categories()
	f.exec(`INSERT INTO shares (id, owner_id, note_category_id, user_id, level, created_at) VALUES ('s1', 'ann', 'errands', 'bob', 'read', ?)`, stamp)
	inv, err := f.s.Invite(ctx, shares.KindCategory, ann, "errands", "bob@example.org", "edit", "en")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.Invite(ctx, shares.KindCategory, ann, "errands", "bob@example.org", "read", "en")
	wantErr(t, err, ErrAlreadyInvited)
	if list, err := f.s.ListFor(ctx, shares.KindCategory, "errands"); err != nil || len(list) != 1 || list[0].Level != "edit" {
		t.Errorf("list for the category = %+v, %v", list, err)
	}

	f.deliver(inv.ID)
	if text := f.mails.sent[0].Text; !strings.Contains(text, `edit the notes in the category "Errands"`) {
		t.Errorf("mail = %q", text)
	}
	open, err := f.s.ListOpen(ctx, "bob@example.org")
	if err != nil || len(open) != 1 || open[0].Type != TypeCategory || open[0].Title != "Errands" {
		t.Errorf("open = %+v, %v", open, err)
	}
	token := f.lastToken()
	p, err := f.s.Preview(ctx, bob, token)
	if err != nil || p.Type != TypeCategory || p.Title != "Errands" || p.Level != "edit" {
		t.Errorf("preview = %+v, %v", p, err)
	}
	got, err := f.s.Accept(ctx, bob, token, "")
	if err != nil || got.Type != TypeCategory || got.CategoryID != "errands" {
		t.Fatalf("accept = %+v, %v", got, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM shares WHERE note_category_id = 'errands' AND user_id = 'bob' AND level = 'edit'`); n != 1 {
		t.Errorf("raised edit shares = %d, want 1", n)
	}
}

func TestCategoryInvitationRevokedDeletedAndOwnerScheduled(t *testing.T) {
	f := setup(t)
	f.categories()
	inv, err := f.s.Invite(ctx, shares.KindCategory, ann, "errands", "bob@example.org", "read", "de")
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, f.s.Revoke(ctx, shares.KindCategory, "bob", "errands", inv.ID), ErrNotFound)

	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	if open, err := f.s.ListOpen(ctx, "bob@example.org"); err != nil || len(open) != 0 {
		t.Errorf("open while the owner is scheduled for deletion = %+v, %v", open, err)
	}
	_, err = f.s.Accept(ctx, bob, "", inv.ID)
	wantErr(t, err, ErrInvitationNotFound)
	f.exec(`UPDATE users SET delete_after = NULL WHERE id = 'ann'`)

	if err := f.s.Revoke(ctx, shares.KindCategory, "ann", "errands", inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Invite(ctx, shares.KindCategory, ann, "errands", "bob@example.org", "read", "de"); err != nil {
		t.Fatal(err)
	}
	f.exec(`DELETE FROM note_categories WHERE id = 'errands'`)
	if n := f.count(`SELECT COUNT(*) FROM invitations`); n != 0 {
		t.Errorf("invitations after deleting the category = %d", n)
	}
}
