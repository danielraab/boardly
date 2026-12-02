package invitations

import (
	"strings"
	"testing"

	"boardly/internal/shares"
)

// folders adds Ann's tree with the root folder, "Recipes" and a link in it.
func (f *fixture) folders() {
	f.t.Helper()
	f.exec(`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, title, created_at, updated_at) VALUES
	  ('root', 'ann', NULL, 'folder', 0, NULL, ?, ?),
	  ('recipes', 'ann', 'root', 'folder', 0, 'Recipes', ?, ?)`, stamp, stamp, stamp, stamp)
	f.exec(`INSERT INTO favourite_nodes (id, user_id, parent_id, kind, position, url, created_at, updated_at) VALUES
	  ('pasta', 'ann', 'recipes', 'link', 0, 'https://example.org', ?, ?)`, stamp, stamp)
}

func TestFolderInvitationErrors(t *testing.T) {
	f := setup(t)
	f.folders()
	_, err := f.s.Invite(ctx, shares.KindFolder, ann, "root", "bob@example.org", "read", "en")
	wantErr(t, err, shares.ErrRoot)
	_, err = f.s.Invite(ctx, shares.KindFolder, ann, "pasta", "bob@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	_, err = f.s.Invite(ctx, shares.KindFolder, bob, "recipes", "eve@example.org", "read", "en")
	wantErr(t, err, ErrNotFound)
	_, err = f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "admin", "en")
	wantErr(t, err, ErrInvalidLevel)
	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	_, err = f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "read", "en")
	wantErr(t, err, ErrDeletionScheduled)
}

func TestFolderInvitationFlow(t *testing.T) {
	f := setup(t)
	f.folders()
	inv, err := f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "edit", "en")
	if err != nil {
		t.Fatal(err)
	}
	if list, err := f.s.ListFor(ctx, shares.KindFolder, "recipes"); err != nil || len(list) != 1 || list[0].Level != "edit" {
		t.Errorf("list = %+v, %v", list, err)
	}
	_, err = f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "read", "en")
	wantErr(t, err, ErrAlreadyInvited)

	f.deliver(inv.ID)
	if text := f.mails.sent[0].Text; !strings.Contains(text, `edit the folder "Recipes"`) {
		t.Errorf("mail = %q", text)
	}
	token := f.lastToken()
	p, err := f.s.Preview(ctx, bob, token)
	if err != nil || p.Type != TypeFolder || p.Title != "Recipes" || p.Level != "edit" {
		t.Errorf("preview = %+v, %v", p, err)
	}
	open, err := f.s.ListOpen(ctx, "bob@example.org")
	if err != nil || len(open) != 1 || open[0].Type != TypeFolder {
		t.Errorf("open = %+v, %v", open, err)
	}

	// An existing read share is raised.
	f.exec(`INSERT INTO shares (id, owner_id, favourite_folder_id, user_id, level, created_at) VALUES ('s1', 'ann', 'recipes', 'bob', 'read', ?)`, stamp)
	got, err := f.s.Accept(ctx, bob, token, "")
	if err != nil || got.Type != TypeFolder || got.FolderID != "recipes" {
		t.Fatalf("accept = %+v, %v", got, err)
	}
	if n := f.count(`SELECT COUNT(*) FROM shares WHERE favourite_folder_id = 'recipes' AND user_id = 'bob' AND level = 'edit'`); n != 1 {
		t.Errorf("edit shares = %d, want 1", n)
	}
}

func TestFolderInvitationRevokeAndDelete(t *testing.T) {
	f := setup(t)
	f.folders()
	inv, err := f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "read", "en")
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, f.s.Revoke(ctx, shares.KindFolder, "bob", "recipes", inv.ID), ErrNotFound)
	wantErr(t, f.s.Revoke(ctx, shares.KindDashboard, "ann", "recipes", inv.ID), ErrNotFound)
	if err := f.s.Revoke(ctx, shares.KindFolder, "ann", "recipes", inv.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "read", "en"); err != nil {
		t.Fatal(err)
	}
	f.exec(`DELETE FROM favourite_nodes WHERE id = 'recipes'`)
	if n := f.count(`SELECT COUNT(*) FROM invitations`); n != 0 {
		t.Errorf("invitations after deleting the folder = %d", n)
	}
}

func TestFolderInvitationOfOwnerScheduledForDeletion(t *testing.T) {
	f := setup(t)
	f.folders()
	inv, err := f.s.Invite(ctx, shares.KindFolder, ann, "recipes", "bob@example.org", "read", "en")
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE users SET delete_after = ? WHERE id = 'ann'`, stamp)
	if open, _ := f.s.ListOpen(ctx, "bob@example.org"); len(open) != 0 {
		t.Errorf("open = %+v", open)
	}
	f.deliver(inv.ID)
	if n := f.count(`SELECT COUNT(*) FROM invitations`); n != 0 || len(f.mails.sent) != 0 {
		t.Errorf("invitations = %d, mails = %d; want both 0", n, len(f.mails.sent))
	}
}
