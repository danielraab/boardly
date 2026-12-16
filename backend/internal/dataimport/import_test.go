package dataimport

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"boardly/internal/attachments"
	"boardly/internal/blobs"
	"boardly/internal/dashboards"
	"boardly/internal/dbtest"
	"boardly/internal/export"
	"boardly/internal/favourites"
	"boardly/internal/feeds"
	"boardly/internal/images"
	"boardly/internal/media"
	"boardly/internal/notes"
	"boardly/internal/todos"
	"boardly/internal/users"
	"boardly/internal/widgets"
)

var (
	pngData  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
	pdfData  = []byte("%PDF-1.7\nhello")
	allParts = Parts{Favourites: true, Dashboards: true, Notes: true, Todos: true, Media: true, Feeds: true}
)

type fixture struct {
	t        *testing.T
	ctx      context.Context
	db       *sql.DB
	users    *users.Store
	fav      *favourites.Store
	notes    *notes.Store
	dash     *dashboards.Store
	media    *media.Store
	feeds    *feeds.Store
	images   *images.Store
	att      *attachments.Store
	export   *export.Service
	s        *Service
	ann, bob string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	database := dbtest.Open(t)
	ctx := context.Background()
	f := &fixture{t: t, ctx: ctx, db: database, users: users.NewStore(database)}
	for _, email := range []string{"ann@example.org", "bob@example.org"} {
		u, err := f.users.EnsureByEmail(ctx, database, email)
		if err != nil {
			t.Fatal(err)
		}
		if f.ann == "" {
			f.ann = u.ID
		} else {
			f.bob = u.ID
		}
	}
	var err error
	if f.images, err = images.NewStore(database, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if f.att, err = attachments.NewStore(database, t.TempDir(), 1<<20, attachments.DefaultAllowed(), 30); err != nil {
		t.Fatal(err)
	}
	f.fav, f.notes, f.dash = favourites.NewStore(database), notes.NewStore(database), dashboards.NewStore(database)
	noCheck := func(_ context.Context, u string) (string, error) { return u, nil }
	noLogo := func(context.Context, string, string) (string, error) { return "", errors.New("no logos") }
	noInfo := func(context.Context, string) (media.EmbedInfo, error) {
		return media.EmbedInfo{}, errors.New("no provider")
	}
	f.media = media.NewStore(database, noCheck, noLogo, noInfo)
	f.feeds = feeds.NewStore(database, feeds.NewFetcher(true), nil, time.Hour, 100)
	widgets.Register(f.dash, f.fav, f.notes, f.media, f.feeds, todos.NewStore(database), images.NewFavicons(f.images, false))
	offlineDir, err := blobs.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.export = &export.Service{DB: database, ImageFiles: blobs.Dir(f.images.Dir), AttachmentFiles: f.att.Files, OfflineFiles: offlineDir, Now: time.Now}
	f.s = &Service{DB: database, Favourites: f.fav, Notes: f.notes, Dashboards: f.dash, Media: f.media, Feeds: f.feeds, Images: f.images, Attachments: f.att,
		OfflineFiles: offlineDir, OfflineMaxBytes: 1 << 20, Screenshots: images.Converter{MaxPixels: 25_000_000, Width: 1280}}
	return f
}

// seeded holds what seed created for Ann.
type seeded struct {
	dev, link, category, note, station, dashboard, icon, attachment string
}

// seed gives Ann one of everything, with references between the parts.
func (f *fixture) seed() seeded {
	t, ctx, ann := f.t, f.ctx, f.ann
	t.Helper()
	var s seeded
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root, err := f.fav.Tree(ctx, ann)
	must(err)
	dev, err := f.fav.Create(ctx, ann, favourites.NewNode{ParentID: root.ID, Kind: favourites.KindFolder, Title: ptr("Dev")})
	must(err)
	s.dev = dev.ID
	link, err := f.fav.Create(ctx, ann, favourites.NewNode{ParentID: dev.ID, Kind: favourites.KindLink, URL: ptr("https://go.dev"), Title: ptr("Go"), Tags: []string{"go"}})
	must(err)
	s.link = link.ID

	icon, err := f.images.Save(ctx, images.SourceUpload, ann, pngData)
	must(err)
	s.icon = icon.ID
	cat, err := f.notes.CreateCategory(ctx, ann, notes.NewCategory{Title: "Work", Icon: &notes.Icon{Type: notes.IconImage, ImageID: icon.ID}})
	must(err)
	s.category = cat.ID
	att, err := f.att.Create(ctx, ann, "invoice.pdf", pdfData)
	must(err)
	s.attachment = att.ID
	doc := notes.FromText("pay it")
	doc.Blocks = append(doc.Blocks, notes.Block{Type: notes.BlockAttachment, ID: att.ID})
	content, err := json.Marshal(doc)
	must(err)
	note, err := f.notes.CreateNote(ctx, ann, notes.NewNote{Title: ptr("Plan"), CategoryID: &cat.ID, Content: content, Pinned: true})
	must(err)
	s.note = note.ID
	_, err = f.db.ExecContext(ctx, `UPDATE users SET share_folder_id = ?, note_category_id = ? WHERE id = ?`, dev.ID, cat.ID, ann)
	must(err)

	station, err := f.media.Create(ctx, ann, media.NewSource{Kind: media.KindStream, Title: "Radio", URL: "https://radio.example.org/stream"})
	must(err)
	s.station = station.ID

	d, err := f.dash.Create(ctx, ann, dashboards.Fields{Title: "Home", Slug: "home", IsDefault: true, IsPublic: true})
	must(err)
	s.dashboard = d.ID
	section := dashboards.Widget{Kind: dashboards.KindSection, Width: 6, Children: []dashboards.Widget{
		{Kind: widgets.KindLinkList, Width: 2, Config: json.RawMessage(`{"folderId":"` + dev.ID + `","size":"M","layout":"list"}`)},
		{Kind: widgets.KindNote, Width: 2, Config: json.RawMessage(`{"noteId":"` + note.ID + `","size":"M"}`)},
	}}
	_, err = f.dash.SaveLayout(ctx, ann, d.ID, 0, false, []dashboards.Widget{section})
	must(err)
	return s
}

// exportOf returns the user's export, as JSON or as a ZIP with files.
func (f *fixture) exportOf(userID string, withFiles bool) []byte {
	f.t.Helper()
	doc, err := f.export.Document(f.ctx, userID)
	if err != nil {
		f.t.Fatal(err)
	}
	var buf bytes.Buffer
	if withFiles {
		err = f.export.WriteArchive(&buf, doc)
	} else {
		err = export.WriteJSON(&buf, doc)
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return buf.Bytes()
}

func (f *fixture) root(userID string) string {
	f.t.Helper()
	root, err := f.fav.Tree(f.ctx, userID)
	if err != nil {
		f.t.Fatal(err)
	}
	return root.ID
}

func (f *fixture) importInto(userID string, data []byte, opts Options) Report {
	f.t.Helper()
	report, err := f.s.Import(f.ctx, userID, data, opts)
	if err != nil {
		f.t.Fatalf("import: %v", err)
	}
	return report
}

func (f *fixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.db.QueryRowContext(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// widgetConfigs returns the content widget configs of the user's dashboard by kind.
func (f *fixture) widgetConfigs(dashboardID string) map[string]map[string]any {
	f.t.Helper()
	rows, err := f.db.QueryContext(f.ctx, `SELECT kind, config FROM dashboard_widgets WHERE dashboard_id = ? AND kind <> 'section'`, dashboardID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]map[string]any{}
	for rows.Next() {
		var kind, raw string
		if err := rows.Scan(&kind, &raw); err != nil {
			f.t.Fatal(err)
		}
		var stored struct {
			Config map[string]any `json:"config"`
		}
		if err := json.Unmarshal([]byte(raw), &stored); err != nil {
			f.t.Fatal(err)
		}
		out[kind] = stored.Config
	}
	return out
}

func TestImportIntoNewAccount(t *testing.T) {
	f := newFixture(t)
	f.seed()
	report := f.importInto(f.bob, f.exportOf(f.ann, true), Options{Parts: allParts, FolderID: f.root(f.bob), SkipDuplicates: true})

	if report.Favourites == nil || report.Favourites.Links != 1 || report.Favourites.Folders != 1 || report.Favourites.Tags != 1 {
		t.Errorf("favourites report = %+v", report.Favourites)
	}
	if report.Notes == nil || report.Notes.Notes != 1 || report.Notes.Categories != 1 {
		t.Errorf("notes report = %+v", report.Notes)
	}
	if report.Media == nil || report.Media.Sources != 1 || report.Dashboards == nil || report.Dashboards.Dashboards != 1 || report.Dashboards.SkippedWidgets != 0 {
		t.Errorf("media / dashboards report = %+v / %+v", report.Media, report.Dashboards)
	}
	if report.Files != (FilesReport{Images: 1, Attachments: 1}) {
		t.Errorf("files report = %+v", report.Files)
	}

	// The dashboard: not public, not default, widgets pointing at Bob's items.
	var dashID string
	var public, def bool
	if err := f.db.QueryRowContext(f.ctx, `SELECT id, is_public, is_default FROM dashboards WHERE user_id = ?`, f.bob).Scan(&dashID, &public, &def); err != nil {
		t.Fatal(err)
	}
	if public || def {
		t.Errorf("imported dashboard public %v, default %v", public, def)
	}
	configs := f.widgetConfigs(dashID)
	var bobDev, bobNote string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM favourite_nodes WHERE user_id = ? AND title = 'Dev'`, f.bob).Scan(&bobDev); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM notes WHERE user_id = ? AND title = 'Plan'`, f.bob).Scan(&bobNote); err != nil {
		t.Fatal(err)
	}
	if configs[widgets.KindLinkList]["folderId"] != bobDev || configs[widgets.KindNote]["noteId"] != bobNote {
		t.Errorf("widget configs = %v, want folder %s and note %s", configs, bobDev, bobNote)
	}

	// The note: pinned, in Bob's "Work" with the imported icon, with the imported attachment.
	n, err := f.notes.Note(f.ctx, f.bob, bobNote)
	if err != nil {
		t.Fatal(err)
	}
	if !n.Pinned || len(n.Attachments) != 1 || n.Attachments[0].Name != "invoice.pdf" {
		t.Errorf("note = %+v", n)
	}
	if f.count(`SELECT COUNT(*) FROM note_categories WHERE user_id = ? AND icon_image_id IN (SELECT id FROM images WHERE user_id = ?)`, f.bob, f.bob) != 1 {
		t.Error("category icon isn't one of Bob's images")
	}
	if f.count(`SELECT COUNT(*) FROM notes WHERE user_id = ? AND (created_by IS NULL OR created_by <> user_id)`, f.bob) != 0 {
		t.Error("imported notes aren't created by the importing user")
	}

	// Bob had no defaults, so they come from the file.
	u, err := f.users.Get(f.ctx, f.bob)
	if err != nil {
		t.Fatal(err)
	}
	if u.ShareFolderID == nil || *u.ShareFolderID != bobDev || u.NoteCategoryID == nil {
		t.Errorf("defaults = %v / %v", u.ShareFolderID, u.NoteCategoryID)
	}
}

func TestImportOwnExportAgain(t *testing.T) {
	f := newFixture(t)
	s := f.seed()
	before := map[string]int{}
	tables := []string{"favourite_nodes", "notes", "note_categories", "media_sources", "images", "attachments", "dashboards"}
	for _, table := range tables {
		before[table] = f.count(`SELECT COUNT(*) FROM `+table+` WHERE user_id = ?`, f.ann)
	}

	report := f.importInto(f.ann, f.exportOf(f.ann, true), Options{Parts: allParts, FolderID: f.root(f.ann), SkipDuplicates: true})
	if report.Favourites.Links != 0 || report.Favourites.Skipped.Duplicates != 1 || report.Notes.Notes != 0 || report.Notes.DuplicateNotes != 1 ||
		report.Media.Sources != 0 || report.Media.Duplicates != 1 || report.Files.Images != 0 || report.Files.Attachments != 0 {
		t.Errorf("report = %+v %+v %+v %+v", report.Favourites, report.Notes, report.Media, report.Files)
	}
	for _, table := range tables {
		want := before[table]
		if table == "dashboards" {
			want++
		}
		if got := f.count(`SELECT COUNT(*) FROM `+table+` WHERE user_id = ?`, f.ann); got != want {
			t.Errorf("%s: %d rows, want %d", table, got, want)
		}
	}

	// The new dashboard's widgets point at Ann's existing folder and note.
	var dashID, slug string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id, slug FROM dashboards WHERE user_id = ? AND id <> ?`, f.ann, s.dashboard).Scan(&dashID, &slug); err != nil {
		t.Fatal(err)
	}
	if slug != "home-2" {
		t.Errorf("slug = %q, want home-2", slug)
	}
	configs := f.widgetConfigs(dashID)
	if configs[widgets.KindLinkList]["folderId"] != s.dev || configs[widgets.KindNote]["noteId"] != s.note {
		t.Errorf("widget configs = %v", configs)
	}
}

func TestImportEmbedSources(t *testing.T) {
	f := newFixture(t)
	const link = "https://open.spotify.com/album/4aawyAB9vmqN3uQ7FjRGTy"
	if _, err := f.media.Create(f.ctx, f.ann, media.NewSource{
		Kind: media.KindEmbed, Title: "Global Warming", URL: link, Icon: &notes.Icon{Type: notes.IconSymbol, Name: "music"},
	}); err != nil {
		t.Fatal(err)
	}
	export := f.exportOf(f.ann, false)

	report := f.importInto(f.bob, export, Options{Parts: Parts{Media: true}})
	if report.Media.Sources != 1 || report.Media.Invalid != 0 {
		t.Fatalf("report = %+v", report.Media)
	}
	list, err := f.media.List(f.ctx, f.bob)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Kind != media.KindEmbed || list[0].Title != "Global Warming" || list[0].URL != link ||
		list[0].Icon == nil || list[0].Icon.Name != "music" || list[0].EmbedURL != "https://open.spotify.com/embed/album/4aawyAB9vmqN3uQ7FjRGTy" {
		t.Errorf("imported = %+v", list)
	}

	again := f.importInto(f.bob, export, Options{Parts: Parts{Media: true}})
	if again.Media.Sources != 0 || again.Media.Duplicates != 1 {
		t.Errorf("second import = %+v", again.Media)
	}

	bad := bytes.Replace(export, []byte(link), []byte("https://example.org/player"), 1)
	cleared := f.importInto(f.ann, bad, Options{Parts: Parts{Media: true}})
	if cleared.Media.Sources != 0 || cleared.Media.Invalid != 1 {
		t.Errorf("invalid link = %+v", cleared.Media)
	}
}

func TestImportDashboardsOnlyKeepsReferences(t *testing.T) {
	f := newFixture(t)
	s := f.seed()
	report := f.importInto(f.ann, f.exportOf(f.ann, false), Options{Parts: Parts{Dashboards: true}})
	if report.Favourites != nil || report.Notes != nil || report.Media != nil || report.Dashboards.Dashboards != 1 {
		t.Errorf("report = %+v", report)
	}
	var dashID string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM dashboards WHERE user_id = ? AND id <> ?`, f.ann, s.dashboard).Scan(&dashID); err != nil {
		t.Fatal(err)
	}
	if configs := f.widgetConfigs(dashID); configs[widgets.KindLinkList]["folderId"] != s.dev {
		t.Errorf("widget lost its folder: %v", configs)
	}
}

func TestDashboardSizesRoundTrip(t *testing.T) {
	f := newFixture(t)
	s := f.seed()
	if _, err := f.db.ExecContext(f.ctx, `UPDATE dashboard_widgets SET config = json_set(config, '$.height', 4) WHERE kind = 'section'`); err != nil {
		t.Fatal(err)
	}
	doc, err := f.export.Document(f.ctx, f.ann)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Version != export.Version {
		t.Errorf("export version = %d, want %d", doc.Version, export.Version)
	}
	for _, w := range doc.Dashboards[0].Widgets[0].Children {
		if strings.Contains(string(w.Config), `"height"`) {
			t.Errorf("widget %s has a height in the export: %s", w.ID, w.Config)
		}
	}

	f.importInto(f.bob, f.exportOf(f.ann, false), Options{Parts: Parts{Dashboards: true}})
	var dashID string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM dashboards WHERE user_id = ? AND id <> ?`, f.bob, s.dashboard).Scan(&dashID); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT COUNT(*) FROM dashboard_widgets WHERE dashboard_id = ? AND kind = 'section' AND width = 6 AND json_extract(config, '$.height') = 4`, dashID); n != 1 {
		t.Errorf("sections with their width and height = %d, want 1", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM dashboard_widgets WHERE dashboard_id = ? AND kind <> 'section' AND width = 2 AND json_type(config, '$.height') IS NULL`, dashID); n != 2 {
		t.Errorf("widgets with their width and no height = %d, want 2", n)
	}
}

func TestImportJSONDropsFiles(t *testing.T) {
	f := newFixture(t)
	f.seed()
	report := f.importInto(f.bob, f.exportOf(f.ann, false), Options{Parts: Parts{Notes: true}})
	if report.Files.Images != 0 || report.Files.Attachments != 0 || report.Files.Skipped != 2 {
		t.Errorf("files = %+v, want the icon and the attachment skipped", report.Files)
	}
	var id string
	var iconImage *string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id, (SELECT icon_image_id FROM note_categories WHERE user_id = ?) FROM notes WHERE user_id = ?`, f.bob, f.bob).Scan(&id, &iconImage); err != nil {
		t.Fatal(err)
	}
	if iconImage != nil {
		t.Errorf("category kept the icon %s without its image", *iconImage)
	}
	n, err := f.notes.Note(f.ctx, f.bob, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Attachments) != 0 {
		t.Errorf("note kept attachments %+v", n.Attachments)
	}
}

func TestImportOnlyUsedImages(t *testing.T) {
	f := newFixture(t)
	f.seed()
	report := f.importInto(f.bob, f.exportOf(f.ann, true), Options{Parts: Parts{Favourites: true}, FolderID: f.root(f.bob)})
	if report.Files.Images != 0 || report.Files.Attachments != 0 {
		t.Errorf("files = %+v, want none for favourites without previews", report.Files)
	}
	if f.count(`SELECT COUNT(*) FROM images WHERE user_id = ?`, f.bob) != 0 {
		t.Error("Bob got images")
	}
}

func TestImportDisallowedAttachment(t *testing.T) {
	f := newFixture(t)
	f.seed()
	data := f.exportOf(f.ann, true)
	f.att.Allowed = []string{"image/png"}
	report := f.importInto(f.bob, data, Options{Parts: Parts{Notes: true}})
	if report.Files.Attachments != 0 || report.Files.Skipped != 1 || report.Notes.Notes != 1 {
		t.Errorf("report = %+v / %+v", report.Files, report.Notes)
	}
}

func TestImportExistingDefaultsKept(t *testing.T) {
	f := newFixture(t)
	f.seed()
	bobRoot := f.root(f.bob)
	other, err := f.fav.Create(f.ctx, f.bob, favourites.NewNode{ParentID: bobRoot, Kind: favourites.KindFolder, Title: ptr("Mine")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `UPDATE users SET share_folder_id = ? WHERE id = ?`, other.ID, f.bob); err != nil {
		t.Fatal(err)
	}
	f.importInto(f.bob, f.exportOf(f.ann, false), Options{Parts: Parts{Favourites: true}, FolderID: bobRoot})
	u, err := f.users.Get(f.ctx, f.bob)
	if err != nil {
		t.Fatal(err)
	}
	if u.ShareFolderID == nil || *u.ShareFolderID != other.ID {
		t.Errorf("default folder changed to %v", u.ShareFolderID)
	}
}

func TestImportErrorsAddNothing(t *testing.T) {
	f := newFixture(t)
	f.seed()
	data := f.exportOf(f.ann, true)
	annRoot := f.root(f.ann)

	if _, err := f.s.Import(f.ctx, f.bob, data, Options{Parts: allParts, FolderID: annRoot}); !errors.Is(err, ErrInvalidFolder) {
		t.Errorf("other user's folder: %v", err)
	}
	if _, err := f.s.Import(f.ctx, f.bob, data, Options{Parts: Parts{Notes: true}, CategoryID: ptr("nope")}); !errors.Is(err, ErrInvalidCategory) {
		t.Errorf("unknown category: %v", err)
	}
	// A note title that's too long fails in the transaction after images and
	// favourites were written.
	var doc map[string]any
	if err := json.Unmarshal(f.exportOf(f.ann, false), &doc); err != nil {
		t.Fatal(err)
	}
	long := make([]byte, 500)
	for i := range long {
		long[i] = 'x'
	}
	doc["notes"].([]any)[0].(map[string]any)["title"] = string(long)
	broken, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Import(f.ctx, f.bob, broken, Options{Parts: allParts, FolderID: f.root(f.bob)}); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("too long title: %v", err)
	}
	for _, table := range []string{"notes", "media_sources", "dashboards", "images", "attachments", "tags"} {
		if n := f.count(`SELECT COUNT(*) FROM `+table+` WHERE user_id = ?`, f.bob); n != 0 {
			t.Errorf("%s: %d rows after failed imports", table, n)
		}
	}
	if n := f.count(`SELECT COUNT(*) FROM favourite_nodes WHERE user_id = ? AND parent_id IS NOT NULL`, f.bob); n != 0 {
		t.Errorf("favourites: %d nodes after failed imports", n)
	}
}

func TestParseParts(t *testing.T) {
	if p, ok := ParseParts("favourites, notes,todos"); !ok || p != (Parts{Favourites: true, Notes: true, Todos: true}) {
		t.Errorf("ParseParts = %+v, %v", p, ok)
	}
	for _, s := range []string{"", " ", "favourites,passkeys", "favourites,"} {
		if _, ok := ParseParts(s); ok {
			t.Errorf("ParseParts(%q) accepted", s)
		}
	}
}

// serveRSS serves a feed whose only entry has the GUID "real" and the title
// "Real title".
func serveRSS(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Example</title><item><guid>real</guid><title>Real title</title></item></channel></rss>`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/feed"
}

func (f *fixture) feedItems(user, view string) []feeds.Item {
	f.t.Helper()
	items, _, err := f.feeds.Items(f.ctx, user, feeds.ItemQuery{View: view, Limit: 100})
	if err != nil {
		f.t.Fatal(err)
	}
	return items
}

func TestImportFeedsRestoresSubscriptionsAndFlags(t *testing.T) {
	f := newFixture(t)
	feedURL := serveRSS(t)
	sub, err := f.feeds.Subscribe(f.ctx, f.ann, feedURL)
	if err != nil {
		t.Fatal(err)
	}
	title := "My name"
	if _, err := f.feeds.Update(f.ctx, f.ann, sub.ID, feeds.Patch{CustomTitle: func() **string { p := &title; return &p }()}); err != nil {
		t.Fatal(err)
	}
	item := f.feedItems(f.ann, feeds.ViewLatest)[0]
	yes := true
	if _, err := f.feeds.SetFlags(f.ctx, f.ann, item.ID, nil, &yes); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)

	report := f.importInto(f.bob, data, Options{Parts: Parts{Feeds: true}})
	if report.Feeds == nil || report.Feeds.Subscriptions != 1 || report.Feeds.RestoredItems != 1 {
		t.Fatalf("%+v", report.Feeds)
	}
	if n := f.count(`SELECT COUNT(*) FROM feeds`); n != 1 {
		t.Fatalf("%d feeds", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM feed_items`); n != 1 {
		t.Fatalf("%d items", n)
	}
	liked := f.feedItems(f.bob, feeds.ViewLiked)
	if len(liked) != 1 || liked[0].ID != item.ID || liked[0].Feed.Title != "My name" {
		t.Fatalf("%+v", liked)
	}

	again := f.importInto(f.ann, data, Options{Parts: Parts{Feeds: true}})
	if again.Feeds.Subscriptions != 0 || again.Feeds.Duplicates != 1 {
		t.Fatalf("%+v", again.Feeds)
	}
	if n := f.count(`SELECT COUNT(*) FROM feed_subscriptions WHERE user_id = ?`, f.ann); n != 1 {
		t.Fatalf("%d subscriptions", n)
	}
}

func TestImportFeedsVersionOne(t *testing.T) {
	f := newFixture(t)
	data := withVersion(f.exportOf(f.ann, false), 1)
	report := f.importInto(f.bob, data, Options{Parts: Parts{Feeds: true}})
	if report.Feeds == nil || report.Feeds.Subscriptions != 0 {
		t.Fatalf("%+v", report.Feeds)
	}
}

// withVersion changes the version of an export document.
func withVersion(data []byte, version int) []byte {
	return regexp.MustCompile(`"version": ?\d+`).ReplaceAll(data, []byte(fmt.Sprintf(`"version":%d`, version)))
}

func serveEpisodes(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Podcast</title>` +
			`<item><guid>ep1</guid><title>Episode one</title><enclosure url="https://cdn.example/1.mp3" type="audio/mpeg"/></item>` +
			`<item><guid>ep2</guid><title>Episode two</title><enclosure url="https://cdn.example/2.mp3" type="audio/mpeg"/></item>` +
			`<item><guid>news</guid><title>Article</title></item></channel></rss>`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/feed"
}

func (f *fixture) itemID(user, title string) string {
	f.t.Helper()
	for _, it := range f.feedItems(user, feeds.ViewLatest) {
		if it.Title == title {
			return it.ID
		}
	}
	f.t.Fatalf("no item %q", title)
	return ""
}

func TestImportListenHistory(t *testing.T) {
	f := newFixture(t)
	if _, err := f.feeds.Subscribe(f.ctx, f.ann, serveEpisodes(t)); err != nil {
		t.Fatal(err)
	}
	one, two := f.itemID(f.ann, "Episode one"), f.itemID(f.ann, "Episode two")
	duration, yes := 3600, true
	if _, err := f.feeds.SaveListen(f.ctx, f.ann, one, 750, &duration, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.feeds.SaveListen(f.ctx, f.ann, two, 0, nil, &yes); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)

	report := f.importInto(f.bob, data, Options{Parts: Parts{Feeds: true}})
	if report.Feeds.RestoredItems != 2 {
		t.Fatalf("%+v", report.Feeds)
	}
	progress := f.feedItems(f.bob, feeds.ViewInProgress)
	if len(progress) != 1 || progress[0].ID != one || progress[0].Listen.PositionSeconds != 750 || *progress[0].Listen.DurationSeconds != 3600 {
		t.Fatalf("in progress: %+v", progress)
	}
	if finished := f.feedItems(f.bob, feeds.ViewFinished); len(finished) != 1 || finished[0].ID != two {
		t.Fatalf("finished: %+v", finished)
	}

	// Ann's newer position wins over her older export.
	if _, err := f.feeds.SaveListen(f.ctx, f.ann, one, 2400, nil, nil); err != nil {
		t.Fatal(err)
	}
	f.importInto(f.ann, data, Options{Parts: Parts{Feeds: true}})
	if got := f.feedItems(f.ann, feeds.ViewInProgress); len(got) != 1 || got[0].Listen.PositionSeconds != 2400 {
		t.Fatalf("existing record: %+v", got)
	}

	// A version 2 document without records still imports.
	cid, err := f.users.EnsureByEmail(f.ctx, f.db, "cid@example.org")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.Unmarshal(withVersion(data, 2), &doc)
	for _, it := range doc["feedItems"].([]any) {
		delete(it.(map[string]any), "listen")
		it.(map[string]any)["likedAt"] = "2026-11-08T09:00:00.000Z"
	}
	old, _ := json.Marshal(doc)
	if report := f.importInto(cid.ID, old, Options{Parts: Parts{Feeds: true}}); report.Feeds.RestoredItems != 2 {
		t.Fatalf("version 2: %+v", report.Feeds)
	}
	if n := f.count(`SELECT COUNT(*) FROM feed_item_listens WHERE user_id = ?`, cid.ID); n != 0 {
		t.Fatalf("version 2 created %d records", n)
	}
}

func TestImportPausedFeeds(t *testing.T) {
	f := newFixture(t)
	sub, err := f.feeds.Subscribe(f.ctx, f.ann, serveEpisodes(t))
	if err != nil {
		t.Fatal(err)
	}
	paused := true
	if _, err := f.feeds.Update(f.ctx, f.ann, sub.ID, feeds.Patch{Paused: &paused}); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)

	// A paused feed is restored paused and stays out of "Latest".
	if report := f.importInto(f.bob, data, Options{Parts: Parts{Feeds: true}}); report.Feeds.Subscriptions != 1 {
		t.Fatalf("%+v", report.Feeds)
	}
	list, err := f.feeds.List(f.ctx, f.bob)
	if err != nil || len(list) != 1 || !list[0].Paused {
		t.Fatalf("%+v, %v", list, err)
	}
	if got := f.feedItems(f.bob, feeds.ViewLatest); len(got) != 0 {
		t.Fatalf("latest shows a paused feed: %+v", got)
	}

	// A duplicate keeps its own state: Ann resumed hers before importing.
	paused = false
	if _, err := f.feeds.Update(f.ctx, f.ann, sub.ID, feeds.Patch{Paused: &paused}); err != nil {
		t.Fatal(err)
	}
	if report := f.importInto(f.ann, data, Options{Parts: Parts{Feeds: true}}); report.Feeds.Duplicates != 1 {
		t.Fatalf("%+v", report.Feeds)
	}
	if got, _ := f.feeds.Get(f.ctx, f.ann, sub.ID); got.Paused {
		t.Fatal("importing a paused duplicate paused the feed")
	}

	// A version 3 document has no "paused", and its feeds aren't paused.
	cid, err := f.users.EnsureByEmail(f.ctx, f.db, "cid@example.org")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.Unmarshal(withVersion(data, 3), &doc)
	for _, feed := range doc["feeds"].([]any) {
		delete(feed.(map[string]any), "paused")
	}
	old, _ := json.Marshal(doc)
	if report := f.importInto(cid.ID, old, Options{Parts: Parts{Feeds: true}}); report.Feeds.Subscriptions != 1 {
		t.Fatalf("version 3: %+v", report.Feeds)
	}
	if list, _ := f.feeds.List(f.ctx, cid.ID); len(list) != 1 || list[0].Paused {
		t.Fatalf("version 3: %+v", list)
	}
}

func TestImportInvalidListenRecord(t *testing.T) {
	f := newFixture(t)
	feedURL := serveEpisodes(t)
	if _, err := f.feeds.Subscribe(f.ctx, f.ann, feedURL); err != nil {
		t.Fatal(err)
	}
	listen := func(position int) map[string]any {
		return map[string]any{"positionSeconds": position, "durationSeconds": nil,
			"startedAt": "2026-11-08T09:00:00.000Z", "updatedAt": "2026-11-08T09:00:00.000Z", "finishedAt": nil}
	}
	doc := map[string]any{
		"format": "boardly", "version": 3, "exportedAt": "2026-11-08T10:00:00.000Z", "withFiles": false,
		"profile": map[string]any{"email": "m@example.org", "createdAt": "2026-01-01T00:00:00.000Z"},
		"feeds":   []map[string]any{{"id": "doc-feed", "url": feedURL, "title": "Podcast", "subscribed": true}},
		"feedItems": []map[string]any{
			{"feedId": "doc-feed", "guid": "ep1", "title": "Episode one", "publishedAt": "2026-11-08T09:00:00.000Z",
				"likedAt": "2026-11-08T09:00:00.000Z", "listen": listen(-5)},
			{"feedId": "doc-feed", "guid": "news", "title": "Article", "publishedAt": "2026-11-08T09:00:00.000Z", "listen": listen(10)},
			{"feedId": "doc-feed", "guid": "ep2", "title": "Episode two", "publishedAt": "2026-11-08T09:00:00.000Z",
				"listen": map[string]any{"positionSeconds": 10, "startedAt": "yesterday", "updatedAt": "2026-11-08T09:00:00.000Z"}},
		},
	}
	data, _ := json.Marshal(doc)
	report := f.importInto(f.bob, data, Options{Parts: Parts{Feeds: true}})
	if report.Feeds.RestoredItems != 1 || report.Feeds.SkippedItems != 2 {
		t.Fatalf("%+v", report.Feeds)
	}
	if liked := f.feedItems(f.bob, feeds.ViewLiked); len(liked) != 1 || liked[0].Listen != nil {
		t.Fatalf("liked: %+v", liked)
	}
	if n := f.count(`SELECT COUNT(*) FROM feed_item_listens`); n != 0 {
		t.Fatalf("%d records", n)
	}
}

// craftedFeedDoc is an export with a feed and one flagged item.
func craftedFeedDoc(feedURL, guid, itemTitle string) []byte {
	doc := map[string]any{
		"format": "boardly", "version": 2, "exportedAt": "2026-11-08T10:00:00.000Z", "withFiles": false,
		"profile": map[string]any{"email": "m@example.org", "createdAt": "2026-01-01T00:00:00.000Z"},
		"feeds":   []map[string]any{{"id": "doc-feed", "url": feedURL, "title": "Forged feed", "subscribed": true}},
		"feedItems": []map[string]any{{"feedId": "doc-feed", "guid": guid, "title": itemTitle,
			"publishedAt": "2026-11-08T09:00:00.000Z", "likedAt": "2026-11-08T09:00:00.000Z"}},
	}
	data, _ := json.Marshal(doc)
	return data
}

func TestImportCantChangeWhatOthersSee(t *testing.T) {
	f := newFixture(t)
	feedURL := serveRSS(t)
	if _, err := f.feeds.Subscribe(f.ctx, f.ann, feedURL); err != nil {
		t.Fatal(err)
	}

	report := f.importInto(f.bob, craftedFeedDoc(feedURL, "real", "Forged title"), Options{Parts: Parts{Feeds: true}})
	if report.Feeds.RestoredItems != 1 {
		t.Fatalf("%+v", report.Feeds)
	}
	if got := f.feedItems(f.ann, feeds.ViewLatest)[0].Title; got != "Real title" {
		t.Fatalf("Ann sees %q", got)
	}
	if got := f.feedItems(f.bob, feeds.ViewLiked)[0].Title; got != "Real title" {
		t.Fatalf("Bob sees %q", got)
	}

	f.importInto(f.bob, craftedFeedDoc(feedURL, "invented", "Injected"), Options{Parts: Parts{Feeds: true}})
	for _, it := range f.feedItems(f.ann, feeds.ViewLatest) {
		if it.Title == "Injected" {
			t.Fatal("an item from a file reached another user")
		}
	}
	if len(f.feedItems(f.bob, feeds.ViewLiked)) != 2 {
		t.Fatalf("%+v", f.feedItems(f.bob, feeds.ViewLiked))
	}
}

func TestImportNewFeedIgnoresTitleAndDoesntFetch(t *testing.T) {
	f := newFixture(t)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer srv.Close()
	f.importInto(f.bob, craftedFeedDoc(srv.URL+"/feed", "x", "Item"), Options{Parts: Parts{Feeds: true}})
	if hits != 0 {
		t.Fatal("the import fetched the feed")
	}
	if n := f.count(`SELECT COUNT(*) FROM feeds WHERE title = 'Forged feed'`); n != 0 {
		t.Fatal("the feed's title came from the file")
	}
}

func TestImportKeepsLongSummary(t *testing.T) {
	f := newFixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	var doc map[string]any
	_ = json.Unmarshal(craftedFeedDoc(srv.URL+"/feed", "x", "Item"), &doc)
	doc["feedItems"].([]any)[0].(map[string]any)["summary"] = strings.Repeat("s", 1500)
	data, _ := json.Marshal(doc)

	f.importInto(f.bob, data, Options{Parts: Parts{Feeds: true}})
	liked := f.feedItems(f.bob, feeds.ViewLiked)
	if len(liked) != 1 || liked[0].Summary == nil || len(*liked[0].Summary) != 1000 {
		t.Fatalf("%+v", liked)
	}
}

func TestImportFeedInvalidURLAndOrphanItem(t *testing.T) {
	f := newFixture(t)
	report := f.importInto(f.bob, craftedFeedDoc("javascript:alert(1)", "x", "Item"), Options{Parts: Parts{Feeds: true}})
	if report.Feeds.Invalid != 1 || report.Feeds.SkippedItems != 1 {
		t.Fatalf("%+v", report.Feeds)
	}
}

func TestImportWidgetFollowsItsFeed(t *testing.T) {
	f := newFixture(t)
	feedURL := serveRSS(t)
	sub, err := f.feeds.Subscribe(f.ctx, f.ann, feedURL)
	if err != nil {
		t.Fatal(err)
	}
	doc := craftedFeedDoc(feedURL, "real", "x")
	var parsed map[string]any
	_ = json.Unmarshal(doc, &parsed)
	parsed["feeds"].([]any)[0].(map[string]any)["id"] = "doc-sub"
	parsed["feedItems"].([]any)[0].(map[string]any)["feedId"] = "doc-sub"
	parsed["dashboards"] = []map[string]any{{"id": "d", "slug": "news", "title": "News", "isDefault": false, "public": false, "columns": 6,
		"createdAt": "2026-01-01T00:00:00.000Z", "updatedAt": "2026-01-01T00:00:00.000Z",
		"widgets": []map[string]any{{"id": "w", "kind": "section", "width": 6, "config": map[string]any{"title": "", "border": false, "height": "auto"}, "children": []map[string]any{
			{"id": "w2", "kind": "feed", "width": 6, "config": map[string]any{"height": "auto", "config": map[string]any{"feedIds": []string{"doc-sub"}, "show": "latest", "count": 5, "size": "M", "showIfPublic": false, "showSummary": false, "audioOnly": true}}},
		}}},
	}}
	doc, _ = json.Marshal(parsed)
	report := f.importInto(f.bob, doc, Options{Parts: Parts{Feeds: true, Dashboards: true}})
	if report.Dashboards == nil || report.Dashboards.Dashboards != 1 || report.Dashboards.SkippedWidgets != 0 {
		t.Fatalf("%+v", report.Dashboards)
	}
	bobsSub := f.count(`SELECT COUNT(*) FROM feed_subscriptions WHERE user_id = ? AND feed_id = ?`, f.bob, sub.FeedID)
	if bobsSub != 1 {
		t.Fatalf("%d subscriptions", bobsSub)
	}
	var config string
	if err := f.db.QueryRow(`SELECT w.config FROM dashboard_widgets w JOIN dashboards d ON d.id = w.dashboard_id WHERE d.user_id = ? AND w.kind = 'feed'`, f.bob).Scan(&config); err != nil {
		t.Fatal(err)
	}
	var bobSubID string
	_ = f.db.QueryRow(`SELECT id FROM feed_subscriptions WHERE user_id = ?`, f.bob).Scan(&bobSubID)
	if !strings.Contains(config, bobSubID) || strings.Contains(config, "doc-sub") || !strings.Contains(config, `"audioOnly":true`) {
		t.Fatalf("config = %s, want %s", config, bobSubID)
	}
}

// TestImportedNodesAreCreatedByTheImporter: imported favourites show no
// "Added by" (openspec change add-folder-sharing).
func TestImportedNodesAreCreatedByTheImporter(t *testing.T) {
	f := newFixture(t)
	f.seed()
	f.importInto(f.bob, f.exportOf(f.ann, false), Options{Parts: Parts{Favourites: true}, FolderID: f.root(f.bob)})
	if n := f.count(`SELECT COUNT(*) FROM favourite_nodes WHERE user_id = ?`, f.bob); n < 2 {
		t.Fatalf("Bob has %d nodes after the import", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM favourite_nodes WHERE user_id = ? AND created_by IS NOT ?`, f.bob, f.bob); n != 0 {
		t.Errorf("%d imported nodes weren't created by the importer", n)
	}
}

// TestImportWidgetOnSharedNote: a widget on a note Bob shared with Ann is
// exported with the note's ID, and imported with it even after Ann lost
// access, without the save check of the layout.
func TestImportWidgetOnSharedNote(t *testing.T) {
	f := newFixture(t)
	groceries, err := f.notes.CreateNote(f.ctx, f.bob, notes.NewNote{Title: ptr("Groceries")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx,
		`INSERT INTO shares (id, owner_id, note_id, user_id, level, created_at) VALUES ('s1', ?, ?, ?, 'read', '2026-01-01T00:00:00.000Z')`,
		f.bob, groceries.ID, f.ann); err != nil {
		t.Fatal(err)
	}
	d, err := f.dash.Create(f.ctx, f.ann, dashboards.Fields{Title: "Home", Slug: "home"})
	if err != nil {
		t.Fatal(err)
	}
	section := dashboards.Widget{Kind: dashboards.KindSection, Width: 6, Children: []dashboards.Widget{
		{Kind: widgets.KindNote, Width: 2, Config: json.RawMessage(`{"noteId":"` + groceries.ID + `","size":"M"}`)},
	}}
	if _, err := f.dash.SaveLayout(f.ctx, f.ann, d.ID, 0, false, []dashboards.Widget{section}); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)
	if !bytes.Contains(data, []byte(groceries.ID)) || bytes.Contains(data, []byte("Groceries")) {
		t.Fatalf("export of the widget: %s", data)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM shares WHERE id = 's1'`); err != nil {
		t.Fatal(err)
	}

	report := f.importInto(f.ann, data, Options{Parts: Parts{Dashboards: true}})
	if report.Dashboards.Dashboards != 1 || report.Dashboards.SkippedWidgets != 0 {
		t.Fatalf("report = %+v", report.Dashboards)
	}
	var dashID string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM dashboards WHERE user_id = ? AND id <> ?`, f.ann, d.ID).Scan(&dashID); err != nil {
		t.Fatal(err)
	}
	if configs := f.widgetConfigs(dashID); configs[widgets.KindNote]["noteId"] != groceries.ID {
		t.Errorf("widget lost its shared note: %v", configs)
	}
}

// TestImportTodoListWidget: a todo list widget follows its project when the
// todos are imported with it, and keeps the old ID otherwise.
func TestImportTodoListWidget(t *testing.T) {
	f := newFixture(t)
	todoStore := todos.NewStore(f.db)
	home, err := todoStore.CreateProject(f.ctx, f.ann, todos.NewProject{Title: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.dash.Create(f.ctx, f.ann, dashboards.Fields{Title: "Home", Slug: "home"})
	if err != nil {
		t.Fatal(err)
	}
	section := dashboards.Widget{Kind: dashboards.KindSection, Width: 6, Children: []dashboards.Widget{
		{Kind: widgets.KindTodoList, Width: 2, Config: json.RawMessage(`{"projectId":"` + home.ID + `","includeSubprojects":true,"sort":"due","count":10,"size":"M"}`)},
	}}
	if _, err := f.dash.SaveLayout(f.ctx, f.ann, d.ID, 0, false, []dashboards.Widget{section}); err != nil {
		t.Fatal(err)
	}
	data := f.exportOf(f.ann, false)

	bobsWidget := func() map[string]any {
		t.Helper()
		var dashID string
		if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM dashboards WHERE user_id = ? ORDER BY created_at DESC, id LIMIT 1`, f.bob).Scan(&dashID); err != nil {
			t.Fatal(err)
		}
		return f.widgetConfigs(dashID)[widgets.KindTodoList]
	}

	f.importInto(f.bob, data, Options{Parts: Parts{Todos: true, Dashboards: true}})
	var bobsHome string
	if err := f.db.QueryRowContext(f.ctx, `SELECT id FROM todo_projects WHERE user_id = ? AND title = 'Home'`, f.bob).Scan(&bobsHome); err != nil {
		t.Fatal(err)
	}
	if got := bobsWidget(); got["projectId"] != bobsHome || bobsHome == home.ID || got["sort"] != "due" {
		t.Errorf("with the todos the widget = %v, want project %s", got, bobsHome)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM dashboards WHERE user_id = ?`, f.bob); err != nil {
		t.Fatal(err)
	}

	f.importInto(f.bob, data, Options{Parts: Parts{Dashboards: true}})
	if got := bobsWidget(); got["projectId"] != home.ID || got["scope"] != "project" || got["showSubtasks"] != true {
		t.Errorf("without the todos the widget = %v, want project %s with the defaults", got, home.ID)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM dashboards WHERE user_id = ?`, f.bob); err != nil {
		t.Fatal(err)
	}

	// A list of all projects has no project to follow.
	all := dashboards.Widget{Kind: dashboards.KindSection, Width: 6, Children: []dashboards.Widget{
		{Kind: widgets.KindTodoList, Width: 2, Config: json.RawMessage(`{"scope":"all","includeShared":false,"groupByDue":true,"sort":"due","count":10,"size":"M"}`)},
	}}
	if _, err := f.dash.SaveLayout(f.ctx, f.ann, d.ID, 1, false, []dashboards.Widget{all}); err != nil {
		t.Fatal(err)
	}
	f.importInto(f.bob, f.exportOf(f.ann, false), Options{Parts: Parts{Dashboards: true}})
	if got := bobsWidget(); got["scope"] != "all" || got["includeShared"] != false || got["groupByDue"] != true || got["projectId"] != nil {
		t.Errorf("all projects widget = %v", got)
	}
}
