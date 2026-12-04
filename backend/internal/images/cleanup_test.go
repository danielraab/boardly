package images

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"boardly/internal/favourites"
)

func TestSweep(t *testing.T) {
	ctx := context.Background()
	s, ann := newStore(t)
	clock := &fakeClock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	s.Now = clock.Now

	save := func(source, user string) string {
		t.Helper()
		img, err := s.Save(ctx, source, user, pngData)
		if err != nil {
			t.Fatal(err)
		}
		return img.ID
	}
	unused := save(SourceUpload, ann)
	referenced := save(SourceUpload, ann)
	noteIcon := save(SourceUpload, ann)
	categoryIcon := save(SourceUpload, ann)
	stationIcon := save(SourceUpload, ann)
	feedIcon := save(SourceUpload, ann)
	favicon := save(SourceFavicon, "")

	// A widget refers to an image by "imageId", nested in its config.
	const ts = "2026-01-01T00:00:00.000Z"
	for _, q := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO dashboards (id, user_id, slug, title, created_at, updated_at) VALUES ('d1', ?, 'home', 'Home', ?, ?)`, []any{ann, ts, ts}},
		{`INSERT INTO dashboard_widgets (id, dashboard_id, kind, position, width, config, owner_id) VALUES ('s1', 'd1', 'section', 0, 6, '{}', ?)`, []any{ann}},
		{`INSERT INTO dashboard_widgets (id, dashboard_id, parent_id, kind, position, width, config, owner_id)
		  VALUES ('w1', 'd1', 's1', 'link', 0, 2, json_object('height', 'auto', 'config', json_object('imageId', ?)), ?)`, []any{referenced, ann}},
		// Notes and note categories refer to their icon image.
		{`INSERT INTO notes (id, user_id, icon_image_id, content, created_at, updated_at) VALUES ('n1', ?, ?, '{}', ?, ?)`, []any{ann, noteIcon, ts, ts}},
		{`INSERT INTO note_categories (id, user_id, title, icon_image_id, created_at, updated_at) VALUES ('c1', ?, 'C', ?, ?, ?)`, []any{ann, categoryIcon, ts, ts}},
		// A media source refers to its icon image.
		{`INSERT INTO media_sources (id, user_id, kind, title, url, icon_image_id, position, created_at, updated_at)
		  VALUES ('m1', ?, 'stream', 'FM4', 'https://fm4.example/', ?, 0, ?, ?)`, []any{ann, stationIcon, ts, ts}},
		// A feed subscription refers to its icon image.
		{`INSERT INTO feeds (id, url, title, next_fetch_at, created_at) VALUES ('f1', 'https://feed.example/', 'F', ?, ?)`, []any{ts, ts}},
		{`INSERT INTO feed_subscriptions (id, user_id, feed_id, icon_image_id, position, created_at, updated_at)
		  VALUES ('fs1', ?, 'f1', ?, 0, ?, ?)`, []any{ann, feedIcon, ts, ts}},
	} {
		if _, err := s.DB.Exec(q.query, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	clock.now = clock.now.Add(23 * time.Hour)
	fresh := save(SourceUpload, ann)
	clock.now = clock.now.Add(2 * time.Hour)

	// An orphan file from long ago, and one that was just written.
	oldOrphan := filepath.Join(s.Dir, "11111111-1111-1111-1111-111111111111")
	newOrphan := filepath.Join(s.Dir, ".tmp-123")
	for _, p := range []string{oldOrphan, newOrphan} {
		if err := os.WriteFile(p, pngData, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := clock.now.Add(-2 * time.Hour)
	if err := os.Chtimes(oldOrphan, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newOrphan, clock.now, clock.now); err != nil {
		t.Fatal(err)
	}

	n, err := s.Sweep(ctx)
	if err != nil || n != 1 {
		t.Fatalf("Sweep = %d, %v; want 1", n, err)
	}
	if _, _, err := s.Open(ctx, unused); !errors.Is(err, ErrNotFound) {
		t.Errorf("unused upload: %v", err)
	}
	for name, id := range map[string]string{"referenced": referenced, "note icon": noteIcon, "category icon": categoryIcon, "station icon": stationIcon, "feed icon": feedIcon, "fresh": fresh, "favicon": favicon} {
		_, f, err := s.Open(ctx, id)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		f.Close()
	}
	if _, err := os.Stat(filepath.Join(s.Dir, unused)); !os.IsNotExist(err) {
		t.Errorf("unused file still there: %v", err)
	}
	if _, err := os.Stat(oldOrphan); !os.IsNotExist(err) {
		t.Errorf("old orphan still there: %v", err)
	}
	if _, err := os.Stat(newOrphan); err != nil {
		t.Errorf("new orphan removed: %v", err)
	}
}

func TestSweepPreviewsAndRawFiles(t *testing.T) {
	ctx := context.Background()
	s, ann := newStore(t)
	clock := &fakeClock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	s.Now = clock.Now
	favs := favourites.NewStore(s.DB)

	link := func(withPreview string) string {
		t.Helper()
		n, err := favs.Create(ctx, ann, favourites.NewNode{Kind: favourites.KindLink, URL: ptr("https://example.org/")})
		if err != nil {
			t.Fatal(err)
		}
		if withPreview != "" {
			if _, err := s.DB.Exec(`UPDATE favourite_nodes SET preview_image_id = ? WHERE id = ?`, withPreview, n.ID); err != nil {
				t.Fatal(err)
			}
		}
		return n.ID
	}
	save := func() string {
		t.Helper()
		img, err := s.Save(ctx, SourcePreview, ann, jpegData)
		if err != nil {
			t.Fatal(err)
		}
		return img.ID
	}
	unused, referenced, inFolder := save(), save(), save()
	link(referenced)
	folder, err := favs.Create(ctx, ann, favourites.NewNode{Kind: favourites.KindFolder, Title: ptr("Old")})
	if err != nil {
		t.Fatal(err)
	}
	n, err := favs.Create(ctx, ann, favourites.NewNode{ParentID: folder.ID, Kind: favourites.KindLink, URL: ptr("https://example.org/x")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE favourite_nodes SET preview_image_id = ? WHERE id = ?`, inFolder, n.ID); err != nil {
		t.Fatal(err)
	}
	if err := favs.Delete(ctx, ann, folder.ID, favourites.DeleteWithChildren); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(2 * time.Hour)
	fresh := save()

	// Raw files: one named by a job, one orphan, and one written just now.
	raw := filepath.Join(s.Dir, rawDirName)
	if err := os.MkdirAll(raw, 0o750); err != nil {
		t.Fatal(err)
	}
	queued, orphan, recent := "aaaaaaaa-0000-4000-8000-000000000001", "aaaaaaaa-0000-4000-8000-000000000002", "aaaaaaaa-0000-4000-8000-000000000003"
	if _, err := s.DB.Exec(`INSERT INTO jobs (kind, payload, created_at) VALUES ('preview_convert', json_object('file', ?), '2026-01-01T00:00:00.000Z')`, queued); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{queued, orphan, recent} {
		p := filepath.Join(raw, name)
		if err := os.WriteFile(p, pngData, 0o600); err != nil {
			t.Fatal(err)
		}
		mtime := clock.now.Add(-2 * time.Hour)
		if name == recent {
			mtime = clock.now
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}

	if got, err := s.Sweep(ctx); err != nil || got != 2 {
		t.Fatalf("Sweep = %d, %v; want 2 (the unused preview and the one of the deleted folder)", got, err)
	}
	for name, id := range map[string]string{"unused": unused, "in deleted folder": inFolder} {
		if _, _, err := s.Open(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s preview: %v, want deleted", name, err)
		}
	}
	for name, id := range map[string]string{"referenced": referenced, "fresh": fresh} {
		_, f, err := s.Open(ctx, id)
		if err != nil {
			t.Errorf("%s preview: %v", name, err)
			continue
		}
		f.Close()
	}
	for name, want := range map[string]bool{queued: true, orphan: false, recent: true} {
		if _, err := os.Stat(filepath.Join(raw, name)); (err == nil) != want {
			t.Errorf("raw file %s: exists = %v, want %v", name, err == nil, want)
		}
	}
}
