package httpapi

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"boardly/internal/apptokens"
	"boardly/internal/todos"
)

// davClient talks CalDAV to the server with a token as Basic password.
type davClient struct {
	s      *server
	user   string // the user's ID
	secret string
}

// caldavToken creates a caldav token for the cookie's user with the body's
// extra fields and returns a client for it.
func (s *server) caldavToken(t *testing.T, cookie string, extra map[string]any) davClient {
	t.Helper()
	body := map[string]any{"name": "Phone", "app": "caldav"}
	for k, v := range extra {
		body[k] = v
	}
	rec := s.req("POST", "/api/app-tokens", mustJSON(body), withCookie(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("caldav token: %d %s", rec.Code, rec.Body)
	}
	created := decodeJSONBody[createdToken](t, rec)
	me := decodeJSONBody[map[string]any](t, s.req("GET", "/api/me", "", withCookie(cookie)))
	return davClient{s: s, user: me["id"].(string), secret: created.Secret}
}

func basic(user, pass string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+pass)))
	}
}

func header(name, value string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(name, value) }
}

// do sends a CalDAV request; opts can add headers.
func (c davClient) do(method, path, body string, opts ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "192.0.2.1:4000"
	basic("ann@example.org", c.secret)(r)
	for _, o := range opts {
		o(r)
	}
	rec := httptest.NewRecorder()
	c.s.h.ServeHTTP(rec, r)
	return rec
}

func (c davClient) home() string { return "/dav/calendars/" + c.user + "/" }

func (c davClient) collection(projectID string) string { return c.home() + projectID + "/" }

func (c davClient) propfind(t *testing.T, path, depth, props string) string {
	t.Helper()
	rec := c.do("PROPFIND", path, `<?xml version="1.0"?><D:propfind xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CS="http://calendarserver.org/ns/" xmlns:ICAL="http://apple.com/ns/ical/"><D:prop>`+props+`</D:prop></D:propfind>`,
		header("Depth", depth))
	if rec.Code != http.StatusMultiStatus {
		t.Fatalf("PROPFIND %s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func (c davClient) put(path, data string, opts ...func(*http.Request)) *httptest.ResponseRecorder {
	return c.do("PUT", path, data, append([]func(*http.Request){header("Content-Type", "text/calendar; charset=utf-8")}, opts...)...)
}

func (c davClient) get(t *testing.T, path string) (string, string) {
	t.Helper()
	rec := c.do("GET", path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
	}
	return unfoldICal(rec.Body.String()), rec.Header().Get("ETag")
}

// unfoldICal joins folded lines so that tests can look for whole lines.
func unfoldICal(s string) string { return strings.ReplaceAll(s, "\r\n ", "") }

func vtodo(lines ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VTODO\r\n" +
		strings.Join(lines, "\r\n") + "\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
}

func wantStatus(t *testing.T, name string, rec *httptest.ResponseRecorder, code int, contains ...string) {
	t.Helper()
	if rec.Code != code {
		t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, code)
		return
	}
	for _, c := range contains {
		if !strings.Contains(rec.Body.String(), c) {
			t.Errorf("%s: body %s doesn't contain %q", name, rec.Body, c)
		}
	}
}

func (s *server) webTodo(t *testing.T, cookie string, body map[string]any) todos.Todo {
	t.Helper()
	rec := s.req("POST", "/api/todos", mustJSON(body), withCookie(cookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("todo: %d %s", rec.Code, rec.Body)
	}
	return decodeJSONBody[todos.Todo](t, rec)
}

func (s *server) patchTodo(t *testing.T, cookie, id string, fields map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	cur := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+id, "", withCookie(cookie)))
	fields["version"] = cur.Version
	return s.req("PATCH", "/api/todos/"+id, mustJSON(fields), withCookie(cookie))
}

func TestCalDAVTokens(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	home := s.todoProject(t, ann, "Home", "")
	work := s.todoProject(t, ann, "Work", "")

	// Token for all projects.
	rec := s.req("POST", "/api/app-tokens", `{"name":"Phone","app":"caldav"}`, withCookie(ann))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	all := decodeJSONBody[createdToken](t, rec)
	if all.App != apptokens.AppCalDAV || all.RootProjectID != nil || all.RootID != nil || all.NoteScope != apptokens.NoteScopeNone || all.Secret == "" {
		t.Errorf("created = %+v", all)
	}
	if !strings.Contains(rec.Body.String(), `"rootProjectId":null`) {
		t.Errorf("rootProjectId missing in %s", rec.Body)
	}

	// Shared project as root, and fields of other apps.
	s.inviteToProject(t, ann, bob, home.ID, "bob@example.org", "read")
	for name, tc := range map[string]struct {
		cookie, body, code string
	}{
		"shared root":            {bob, `{"name":"x","app":"caldav","rootProjectId":"` + home.ID + `"}`, "invalid_root_project"},
		"unknown root":           {ann, `{"name":"x","app":"caldav","rootProjectId":"nope"}`, "invalid_root_project"},
		"root project for memos": {ann, `{"name":"x","app":"memos","rootProjectId":"` + home.ID + `"}`, "invalid_root_project"},
		"root folder for caldav": {ann, `{"name":"x","app":"caldav","rootId":"x"}`, "invalid_root"},
		"category for caldav":    {ann, `{"name":"x","app":"caldav","rootCategoryId":"x"}`, "invalid_root_category"},
	} {
		rec := s.req("POST", "/api/app-tokens", tc.body, withCookie(tc.cookie))
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != tc.code {
			t.Errorf("%s: %d %s, want 400 %s", name, rec.Code, rec.Body, tc.code)
		}
	}

	// Edit the scope of an active token.
	rec = s.req("PATCH", "/api/app-tokens/"+all.ID, `{"rootProjectId":"`+work.ID+`","includeShared":true}`, withCookie(ann))
	if got := decodeJSONBody[apptokens.Token](t, rec); rec.Code != http.StatusOK || got.RootProjectID == nil || *got.RootProjectID != work.ID || !got.IncludeShared {
		t.Errorf("edit: %d %s", rec.Code, rec.Body)
	}
	rec = s.req("PATCH", "/api/app-tokens/"+all.ID, `{"rootProjectId":null}`, withCookie(ann))
	if got := decodeJSONBody[apptokens.Token](t, rec); rec.Code != http.StatusOK || got.RootProjectID != nil {
		t.Errorf("edit to all projects: %d %s", rec.Code, rec.Body)
	}

	// Root project deleted.
	rooted := s.caldavToken(t, ann, map[string]any{"rootProjectId": home.ID})
	garden := s.todoProject(t, ann, "Garden", home.ID)
	belowGarden := s.caldavToken(t, ann, map[string]any{"rootProjectId": garden.ID})
	if rec := s.req("DELETE", "/api/todo-projects/"+home.ID, "", withCookie(ann)); rec.Code != http.StatusNoContent {
		t.Fatalf("delete Home: %d %s", rec.Code, rec.Body)
	}
	for _, tok := range decodeJSONBody[[]apptokens.Token](t, s.req("GET", "/api/app-tokens", "", withCookie(ann))) {
		if tok.ID == all.ID {
			if tok.Status != apptokens.StatusActive {
				t.Errorf("all-projects token: %s, want active", tok.Status)
			}
			continue
		}
		if tok.RootProjectID != nil || tok.Status != apptokens.StatusRevoked {
			t.Errorf("token with a deleted root: rootProjectId %v, status %s", tok.RootProjectID, tok.Status)
		}
	}
	wantStatus(t, "revoked token", rooted.do("PROPFIND", "/dav/", "", header("Depth", "0")), http.StatusUnauthorized)
	wantStatus(t, "revoked token below", belowGarden.do("PROPFIND", "/dav/", "", header("Depth", "0")), http.StatusUnauthorized)
}

func TestCalDAVAuthentication(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	c := s.caldavToken(t, ann, nil)

	// Basic credentials with any username, and Bearer.
	wantStatus(t, "basic", c.do("PROPFIND", "/dav/", "", header("Depth", "0")), http.StatusMultiStatus, "current-user-principal")
	wantStatus(t, "bearer", c.do("PROPFIND", "/dav/", "", header("Depth", "0"), header("Authorization", "Bearer "+c.secret)), http.StatusMultiStatus)
	wantStatus(t, "other username", c.do("PROPFIND", "/dav/", "", header("Depth", "0"), basic("whatever", c.secret)), http.StatusMultiStatus)

	// The same 401 for every rejection.
	memos := s.req("POST", "/api/app-tokens", `{"name":"m","app":"memos"}`, withCookie(ann))
	memosSecret := decodeJSONBody[createdToken](t, memos).Secret
	for name, opt := range map[string]func(*http.Request){
		"memos token":    basic("ann", memosSecret),
		"unknown token":  basic("ann", "bdly_NOPE"),
		"no credentials": header("Authorization", ""),
		"session cookie": func(r *http.Request) {
			r.Header.Del("Authorization")
			withCookie(ann)(r)
		},
	} {
		rec := c.do("PROPFIND", "/dav/", "", header("Depth", "0"), opt)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != `Basic realm="Boardly", charset="UTF-8"` {
			t.Errorf("%s: %d, WWW-Authenticate %q", name, rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
	}
	wantStatus(t, "well-known without token", c.do("PROPFIND", "/.well-known/caldav", "", header("Authorization", "")), http.StatusUnauthorized)

	// A CalDAV token reaches no favourites or notes.
	for _, path := range []string{karakeepV1 + "/users/me", memosPrefix + "/api/v1/memos"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+c.secret)
		rec := httptest.NewRecorder()
		s.h.ServeHTTP(rec, r)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("caldav token on %s: %d", path, rec.Code)
		}
	}

	// Last use is recorded.
	for _, tok := range decodeJSONBody[[]apptokens.Token](t, s.req("GET", "/api/app-tokens", "", withCookie(ann))) {
		if tok.App == apptokens.AppCalDAV && tok.LastUsedAt == nil {
			t.Error("last use of the caldav token not recorded")
		}
	}
}

func TestCalDAVDiscoveryAndCollections(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	bob := s.signIn(t, "bob@example.org")
	home := s.todoProject(t, ann, "Home", "")
	garden := s.todoProject(t, ann, "Garden", home.ID)
	work := s.todoProject(t, ann, "Work", "")
	if rec := s.req("PATCH", "/api/todo-projects/"+home.ID, `{"color":"blue"}`, withCookie(ann)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	c := s.caldavToken(t, ann, nil)

	// Discovery.
	rec := c.do("PROPFIND", "/.well-known/caldav", "", header("Depth", "0"))
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/dav/" {
		t.Errorf("well-known: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	root := c.propfind(t, "/dav/", "0", "<D:current-user-principal/>")
	principal := "/dav/principals/" + c.user + "/"
	if !strings.Contains(root, principal) {
		t.Errorf("root: %s", root)
	}
	p := c.propfind(t, principal, "0", "<C:calendar-home-set/><D:displayname/><C:calendar-user-address-set/><D:principal-URL/>")
	for _, want := range []string{c.home(), "mailto:ann@example.org", principal} {
		if !strings.Contains(p, want) {
			t.Errorf("principal lacks %q: %s", want, p)
		}
	}
	wantStatus(t, "OPTIONS", c.do("OPTIONS", c.home(), ""), http.StatusOK)
	if got := c.do("OPTIONS", c.home(), "").Header().Get("DAV"); got != "1, 3, calendar-access" {
		t.Errorf("DAV header = %q", got)
	}

	// Flattened names, colours and only VTODO.
	list := c.propfind(t, c.home(), "1", "<D:displayname/><D:resourcetype/><C:supported-calendar-component-set/><ICAL:calendar-color/><ICAL:calendar-order/><CS:getctag/><D:sync-token/><D:current-user-privilege-set/><C:max-resource-size/><D:supported-report-set/><B:unknown xmlns:B=\"urn:x\"/>")
	for _, want := range []string{
		"<D:displayname>Home</D:displayname>", "<D:displayname>Home / Garden</D:displayname>", "<D:displayname>Work</D:displayname>",
		`<C:comp name="VTODO"/>`, "<ICAL:calendar-color>#3B82F6</ICAL:calendar-color>", "<C:calendar/>", "<D:write-content/>",
		"<C:max-resource-size>1048576</C:max-resource-size>", "<D:sync-collection/>", "HTTP/1.1 404 Not Found",
		c.collection(garden.ID), c.collection(work.ID),
	} {
		if !strings.Contains(list, want) {
			t.Errorf("home listing lacks %q", want)
		}
	}
	if strings.Contains(list, "VEVENT") {
		t.Error("a collection supports VEVENT")
	}

	// Another user's home, infinite depth, and changes to collections.
	bobClient := s.caldavToken(t, bob, nil)
	wantStatus(t, "another user's home", bobClient.do("PROPFIND", c.home(), "", header("Depth", "0")), http.StatusNotFound)
	wantStatus(t, "infinite depth", c.do("PROPFIND", c.home(), "", header("Depth", "infinity")), http.StatusForbidden, "propfind-finite-depth")
	wantStatus(t, "delete collection", c.do("DELETE", c.collection(home.ID), ""), http.StatusForbidden)
	wantStatus(t, "rename collection", c.do("PROPPATCH", c.collection(home.ID),
		`<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><D:displayname>House</D:displayname></D:prop></D:set></D:propertyupdate>`),
		http.StatusMultiStatus, "403 Forbidden")
	for _, m := range []string{"COPY", "MKCOL", "LOCK", "UNLOCK"} {
		wantStatus(t, m, c.do(m, c.collection(home.ID), ""), http.StatusForbidden)
	}
	if got := decodeJSONBody[todos.Project](t, s.req("PATCH", "/api/todo-projects/"+home.ID, `{}`, withCookie(ann))); got.Title != "Home" {
		t.Errorf("Home renamed to %q", got.Title)
	}

	// Root project scope.
	rooted := s.caldavToken(t, ann, map[string]any{"rootProjectId": home.ID})
	wantStatus(t, "outside the root", rooted.do("PROPFIND", rooted.collection(work.ID), "", header("Depth", "0")), http.StatusNotFound)

	// Shared projects: off by default, then with the owner's name, read-only.
	s.inviteToProject(t, ann, bob, home.ID, "bob@example.org", "read")
	if l := bobClient.propfind(t, bobClient.home(), "1", "<D:displayname/>"); strings.Contains(l, "Home") {
		t.Errorf("shared projects listed without includeShared: %s", l)
	}
	shared := s.caldavToken(t, bob, map[string]any{"includeShared": true})
	l := shared.propfind(t, shared.home(), "1", "<D:displayname/><D:current-user-privilege-set/>")
	slug := decodeJSONBody[map[string]any](t, s.req("GET", "/api/me", "", withCookie(ann)))["slug"].(string)
	if !strings.Contains(l, "<D:displayname>Home ("+slug+")</D:displayname>") {
		t.Errorf("shared listing: %s", l)
	}
	wantStatus(t, "PUT into a read share", shared.put(shared.collection(home.ID)+"x.ics", vtodo("UID:x", "SUMMARY:x")),
		http.StatusForbidden, "need-privileges")

	// MKCALENDAR.
	rec = c.do("MKCALENDAR", c.home()+"errands/", `<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:ICAL="http://apple.com/ns/ical/"><D:set><D:prop><D:displayname>Errands</D:displayname><ICAL:calendar-color>#22C55EFF</ICAL:calendar-color></D:prop></D:set></C:mkcalendar>`)
	if rec.Code != http.StatusCreated || !strings.HasPrefix(rec.Header().Get("Location"), c.home()) {
		t.Fatalf("MKCALENDAR: %d %s", rec.Code, rec.Body)
	}
	if l := c.propfind(t, c.home(), "1", "<D:displayname/>"); !strings.Contains(l, "<D:displayname>Errands</D:displayname>") {
		t.Errorf("Errands not listed: %s", l)
	}
	wantStatus(t, "MKCALENDAR for events", c.do("MKCALENDAR", c.home()+"events/", `<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:set><D:prop><C:supported-calendar-component-set><C:comp name="VEVENT"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`),
		http.StatusForbidden, "supported-calendar-component")
	rec = rooted.do("MKCALENDAR", rooted.home()+"beds/", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("MKCALENDAR below the root: %d %s", rec.Code, rec.Body)
	}
	if l := rooted.propfind(t, rooted.home(), "1", "<D:displayname/>"); !strings.Contains(l, "Home / beds") {
		t.Errorf("new project not below the root: %s", l)
	}
}

func TestCalDAVTodos(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	home := s.todoProject(t, ann, "Home", "")
	work := s.todoProject(t, ann, "Work", "")
	c := s.caldavToken(t, ann, nil)
	col := c.collection(home.ID)

	// A todo made on the web.
	plumber := s.webTodo(t, ann, map[string]any{"projectId": home.ID, "title": "Call plumber"})
	if plumber.UID != plumber.ID || plumber.Recurring {
		t.Errorf("web todo uid %q recurring %v", plumber.UID, plumber.Recurring)
	}
	data, tag := c.get(t, col+plumber.ID+".ics")
	for _, want := range []string{"UID:" + plumber.ID, "SUMMARY:Call plumber", "PRODID:-//Boardly//Todos//EN", "STATUS:NEEDS-ACTION", "PRIORITY:5"} {
		if !strings.Contains(data, want) {
			t.Errorf("GET lacks %q: %s", want, data)
		}
	}
	s.patchTodo(t, ann, plumber.ID, map[string]any{"title": "Call the plumber"})
	if _, tag2 := c.get(t, col+plumber.ID+".ics"); tag2 == tag || tag2 == "" {
		t.Errorf("ETag %q didn't change from %q", tag2, tag)
	}

	// New todo from Tasks.org.
	rec := c.put(col+"a1b2.ics", vtodo("UID:a1b2", "SUMMARY:Buy milk", "DTSTAMP:20261201T100000Z"), header("If-None-Match", "*"))
	wantStatus(t, "new todo", rec, http.StatusCreated)
	if rec.Header().Get("ETag") != "" {
		t.Error("PUT answered with an ETag")
	}
	_, tag = c.get(t, col+"a1b2.ics")
	wantStatus(t, "create again", c.put(col+"a1b2.ics", vtodo("UID:a1b2", "SUMMARY:x"), header("If-None-Match", "*")), http.StatusPreconditionFailed)

	// Stale edit.
	var milk todos.Todo
	for _, td := range decodeJSONBody[map[string][]todos.Todo](t, s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", withCookie(ann)))["todos"] {
		if td.UID == "a1b2" {
			milk = td
		}
	}
	if milk.ID == "" || milk.SectionID != nil || milk.Position != 1 {
		t.Fatalf("Buy milk on the web: %+v", milk)
	}
	s.patchTodo(t, ann, milk.ID, map[string]any{"title": "Buy oat milk"})
	wantStatus(t, "stale edit", c.put(col+"a1b2.ics", vtodo("UID:a1b2", "SUMMARY:Buy milk"), header("If-Match", tag)), http.StatusPreconditionFailed)

	// Errors of PUT.
	for name, tc := range map[string]struct {
		body, ct, cond string
	}{
		"event":           {"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:e\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", "", "supported-calendar-component"},
		"missing summary": {vtodo("UID:n1"), "", "valid-calendar-object-resource"},
		"two UIDs":        {"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:a\r\nSUMMARY:a\r\nEND:VTODO\r\nBEGIN:VTODO\r\nUID:b\r\nSUMMARY:b\r\nEND:VTODO\r\nEND:VCALENDAR\r\n", "", "valid-calendar-object-resource"},
		"not iCalendar":   {"hello", "", "valid-calendar-data"},
		"wrong type":      {vtodo("UID:j", "SUMMARY:j"), "application/json", "supported-calendar-data"},
		"uid conflict":    {vtodo("UID:a1b2", "SUMMARY:x"), "", "no-uid-conflict"},
		"parent missing":  {vtodo("UID:p1", "SUMMARY:x", "RELATED-TO:nope"), "", "valid-parent"},
		"too large":       {vtodo("UID:big", "SUMMARY:x", "DESCRIPTION:"+strings.Repeat("x", 1<<20)), "", "max-resource-size"},
	} {
		opts := []func(*http.Request){}
		if tc.ct != "" {
			opts = append(opts, header("Content-Type", tc.ct))
		}
		wantStatus(t, name, c.put(col+"new-"+strings.ReplaceAll(name, " ", "-")+".ics", tc.body, opts...), http.StatusForbidden, tc.cond)
	}

	// Mapping: line breaks, priority, due, status and description.
	rec = c.put(col+"m.ics", vtodo("UID:m", `SUMMARY:Call\nplumber`, "PRIORITY:7", "DUE;TZID=Europe/Vienna:20261224T180000",
		`DESCRIPTION:Ask about the\nboiler`, "X-OC-HIDESUBTASKS:1", "CATEGORIES:Phone",
		"BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT15M", "END:VALARM"))
	wantStatus(t, "mapped todo", rec, http.StatusCreated)
	var m todos.Todo
	for _, td := range decodeJSONBody[map[string][]todos.Todo](t, s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", withCookie(ann)))["todos"] {
		if td.UID == "m" {
			m = td
		}
	}
	if m.Title != "Call plumber" || m.Priority != todos.PriorityLow || m.Due == nil || m.Due.Date != "2026-12-24" ||
		*m.Due.Time != "18:00" || *m.Due.TimeZone != "Europe/Vienna" || m.Description == nil {
		t.Fatalf("mapped todo: %+v", m)
	}
	// An edit on the web keeps what Boardly doesn't map.
	s.patchTodo(t, ann, m.ID, map[string]any{"title": "Call the plumber"})
	data, _ = c.get(t, col+"m.ics")
	for _, want := range []string{"SUMMARY:Call the plumber", "PRIORITY:7", "DUE;TZID=Europe/Vienna:20261224T180000",
		"BEGIN:VTIMEZONE", "TZID:Europe/Vienna", "X-OC-HIDESUBTASKS:1", "CATEGORIES:Phone", "BEGIN:VALARM", "TRIGGER:-PT15M",
		`DESCRIPTION:Ask about the\nboiler`} {
		if !strings.Contains(data, want) {
			t.Errorf("after a web edit, GET lacks %q:\n%s", want, data)
		}
	}
	s.patchTodo(t, ann, m.ID, map[string]any{"priority": "urgent", "description": map[string]any{"v": 1, "blocks": []any{
		map[string]any{"type": "list", "style": "bullet", "items": []any{
			map[string]any{"content": []any{map[string]any{"type": "text", "text": "kitchen"}}},
			map[string]any{"content": []any{map[string]any{"type": "text", "text": "bathroom"}}},
		}},
	}}})
	data, _ = c.get(t, col+"m.ics")
	if !strings.Contains(data, "PRIORITY:1") || !strings.Contains(data, `DESCRIPTION:- kitchen\n- bathroom`) {
		t.Errorf("after priority and description on the web:\n%s", data)
	}

	// Windows zone with its VTIMEZONE: converted to UTC.
	win := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTIMEZONE\r\nTZID:W. Europe Standard Time\r\n" +
		"BEGIN:STANDARD\r\nDTSTART:16010101T030000\r\nTZOFFSETFROM:+0200\r\nTZOFFSETTO:+0100\r\nRRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10\r\nEND:STANDARD\r\n" +
		"BEGIN:DAYLIGHT\r\nDTSTART:16010101T020000\r\nTZOFFSETFROM:+0100\r\nTZOFFSETTO:+0200\r\nRRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3\r\nEND:DAYLIGHT\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VTODO\r\nUID:win\r\nSUMMARY:Gifts\r\nDUE;TZID=W. Europe Standard Time:20261224T180000\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	wantStatus(t, "windows zone", c.put(col+"win.ics", win), http.StatusCreated)
	if data, _ = c.get(t, col+"win.ics"); !strings.Contains(data, "DUE:20261224T170000Z") {
		t.Errorf("windows zone due:\n%s", data)
	}

	// Completed and cancelled in a client, reopened on the web.
	mow := s.webTodo(t, ann, map[string]any{"projectId": home.ID, "title": "Mow lawn"})
	fuel := s.webTodo(t, ann, map[string]any{"projectId": home.ID, "title": "Buy fuel", "parentId": mow.ID})
	mowPath := col + mow.ID + ".ics"
	_, tag = c.get(t, mowPath)
	since := syncTokenOf(t, c, col)
	wantStatus(t, "complete", c.put(mowPath, vtodo("UID:"+mow.ID, "SUMMARY:Mow lawn", "STATUS:COMPLETED", "COMPLETED:20261210T080000Z"), header("If-Match", tag)), http.StatusNoContent)
	got := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+fuel.ID, "", withCookie(ann)))
	if !got.Done || got.CompletedAt == nil || !got.CompletedAt.Equal(time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("subtask after completing in a client: %+v", got)
	}
	if body := syncReport(t, c, col, since); !strings.Contains(body, fuel.ID+".ics") || !strings.Contains(body, mow.ID+".ics") {
		t.Errorf("sync after completing lacks the todos: %s", body)
	}
	wantStatus(t, "cancel", c.put(mowPath, vtodo("UID:"+mow.ID, "SUMMARY:Mow lawn", "STATUS:CANCELLED")), http.StatusNoContent)
	if data, _ = c.get(t, mowPath); !strings.Contains(data, "STATUS:CANCELLED") {
		t.Errorf("cancelled todo:\n%s", data)
	}
	s.patchTodo(t, ann, mow.ID, map[string]any{"done": false})
	if data, _ = c.get(t, mowPath); !strings.Contains(data, "STATUS:NEEDS-ACTION") || strings.Contains(data, "COMPLETED:") {
		t.Errorf("reopened todo:\n%s", data)
	}

	// Section on the board, and a subtask from jtx Board.
	sec := decodeJSONBody[todos.Section](t, s.req("POST", "/api/todo-sections", `{"projectId":"`+home.ID+`","title":"Garden"}`, withCookie(ann)))
	s.patchTodo(t, ann, mow.ID, map[string]any{"sectionId": sec.ID})
	if data, _ = c.get(t, mowPath); !strings.Contains(data, "X-BOARDLY-SECTION:"+sec.ID) {
		t.Errorf("section:\n%s", data)
	}
	wantStatus(t, "subtask", c.put(col+"sharpen.ics", vtodo("UID:sharpen", "SUMMARY:Sharpen blade", "RELATED-TO;RELTYPE=PARENT:"+mow.ID)), http.StatusCreated)
	if data, _ = c.get(t, col+"sharpen.ics"); !strings.Contains(data, "RELATED-TO;RELTYPE=PARENT:"+mow.ID) || !strings.Contains(data, "X-BOARDLY-SECTION:"+sec.ID) {
		t.Errorf("subtask:\n%s", data)
	}
	other := s.webTodo(t, ann, map[string]any{"projectId": work.ID, "title": "Report"})
	wantStatus(t, "parent in another list", c.put(col+"p2.ics", vtodo("UID:p2", "SUMMARY:x", "RELATED-TO:"+other.ID)), http.StatusForbidden, "valid-parent")

	// Recurring: can't be ticked off on the web.
	wantStatus(t, "recurring", c.put(col+"water.ics", vtodo("UID:water", "SUMMARY:Water plants", "RRULE:FREQ=DAILY", "DUE;VALUE=DATE:20261211")), http.StatusCreated)
	var water todos.Todo
	for _, td := range decodeJSONBody[map[string][]todos.Todo](t, s.req("GET", "/api/todo-projects/"+home.ID+"/todos", "", withCookie(ann)))["todos"] {
		if td.UID == "water" {
			water = td
		}
	}
	if !water.Recurring {
		t.Errorf("Water plants isn't recurring: %+v", water)
	}
	if rec := s.patchTodo(t, ann, water.ID, map[string]any{"done": true}); rec.Code != http.StatusConflict || errorCode(t, rec) != "recurring_todo" {
		t.Errorf("tick off recurring: %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, "next occurrence", c.put(col+"water.ics", vtodo("UID:water", "SUMMARY:Water plants", "RRULE:FREQ=DAILY", "DUE;VALUE=DATE:20261212")), http.StatusNoContent)
	if got := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+water.ID, "", withCookie(ann))); got.Done || got.Due.Date != "2026-12-12" {
		t.Errorf("after the client's next occurrence: %+v", got)
	}

	// Move by PUT, then the old resource is gone.
	wcol := c.collection(work.ID)
	wantStatus(t, "move by PUT", c.put(wcol+"plumber.ics", vtodo("UID:"+plumber.ID, "SUMMARY:Call the plumber")), http.StatusCreated)
	if got := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+plumber.ID, "", withCookie(ann))); got.ProjectID != work.ID {
		t.Errorf("after move by PUT: %+v", got)
	}
	wantStatus(t, "DELETE after move", c.do("DELETE", col+plumber.ID+".ics", ""), http.StatusNotFound)

	// WebDAV MOVE with the subtask.
	rec = c.do("MOVE", mowPath, "", header("Destination", "http://example.org"+wcol+"mow.ics"))
	wantStatus(t, "MOVE", rec, http.StatusCreated)
	for _, id := range []string{mow.ID, fuel.ID} {
		if got := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+id, "", withCookie(ann))); got.ProjectID != work.ID {
			t.Errorf("after MOVE %s: %+v", id, got)
		}
	}

	// Delete a parent in a client: the next sync reports both removed.
	since = syncTokenOf(t, c, wcol)
	wantStatus(t, "delete", c.do("DELETE", wcol+"mow.ics", ""), http.StatusNoContent)
	// "Sharpen blade" moved along as a subtask of "Mow lawn".
	if body := syncReport(t, c, wcol, since); strings.Count(body, "404 Not Found") != 3 {
		t.Errorf("sync after delete: %s", body)
	}

	// Deleted on the web.
	since = syncTokenOf(t, c, wcol)
	s.req("DELETE", "/api/todos/"+other.ID, "", withCookie(ann))
	if body := syncReport(t, c, wcol, since); !strings.Contains(body, other.ID+".ics</D:href><D:status>HTTP/1.1 404") {
		t.Errorf("sync after web delete: %s", body)
	}
	wantStatus(t, "old token", c.do("REPORT", wcol, syncBody("https://boardly.app/ns/sync/"+work.ID+"/999999999")), http.StatusForbidden, "valid-sync-token")
	wantStatus(t, "current token", c.do("REPORT", wcol, syncBody(since)), http.StatusMultiStatus)
	wantStatus(t, "token of another collection", c.do("REPORT", col, syncBody(since)), http.StatusForbidden, "valid-sync-token")
}

func syncBody(token string) string {
	return `<D:sync-collection xmlns:D="DAV:"><D:sync-token>` + token + `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
}

var syncTokenRE = regexp.MustCompile(`<D:sync-token>([^<]+)</D:sync-token>`)

func syncTokenOf(t *testing.T, c davClient, col string) string {
	t.Helper()
	m := syncTokenRE.FindStringSubmatch(c.propfind(t, col, "0", "<D:sync-token/>"))
	if m == nil {
		t.Fatal("no sync-token")
	}
	return m[1]
}

func syncReport(t *testing.T, c davClient, col, token string) string {
	t.Helper()
	rec := c.do("REPORT", col, syncBody(token), header("Depth", "0"))
	if rec.Code != http.StatusMultiStatus {
		t.Fatalf("sync: %d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestCalDAVReports(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	home := s.todoProject(t, ann, "Home", "")
	c := s.caldavToken(t, ann, nil)
	col := c.collection(home.ID)
	for _, td := range []string{
		vtodo("UID:open", "SUMMARY:Open one", "DUE:20261215T100000Z"),
		vtodo("UID:done", "SUMMARY:Done one", "STATUS:COMPLETED", "COMPLETED:20261201T100000Z"),
		vtodo("UID:later", "SUMMARY:Later", "DUE:20270115T100000Z"),
	} {
		uid := regexp.MustCompile(`UID:(\w+)`).FindStringSubmatch(td)[1]
		wantStatus(t, "put "+uid, c.put(col+uid+".ics", td), http.StatusCreated)
	}

	// Open todos only, as Thunderbird asks.
	open := `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VTODO"><C:prop-filter name="COMPLETED"><C:is-not-defined/></C:prop-filter><C:prop-filter name="STATUS"><C:text-match negate-condition="yes">CANCELLED</C:text-match></C:prop-filter></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
	rec := c.do("REPORT", col, open, header("Depth", "1"))
	if body := rec.Body.String(); rec.Code != http.StatusMultiStatus || !strings.Contains(body, "open.ics") || !strings.Contains(body, "later.ics") || strings.Contains(body, "done.ics") {
		t.Errorf("open todos: %d %s", rec.Code, body)
	}
	// Due this week.
	week := `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><C:calendar-data><C:comp name="VCALENDAR"><C:comp name="VTODO"><C:prop name="SUMMARY"/></C:comp></C:comp></C:calendar-data></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VTODO"><C:time-range start="20261214T000000Z" end="20261221T000000Z"/></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
	rec = c.do("REPORT", col, week, header("Depth", "1"))
	if body := rec.Body.String(); rec.Code != http.StatusMultiStatus || !strings.Contains(body, "open.ics") || strings.Contains(body, "later.ics") ||
		!strings.Contains(body, "SUMMARY:Open one") || strings.Contains(body, "DUE:") {
		t.Errorf("due this week (partial data): %d %s", rec.Code, body)
	}
	// Unknown collation, events, and multiget.
	wantStatus(t, "collation", c.do("REPORT", col, strings.Replace(open, `negate-condition="yes"`, `collation="i;foo"`, 1)), http.StatusForbidden, "supported-collation")
	events := `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT"/></C:comp-filter></C:filter></C:calendar-query>`
	if body := c.do("REPORT", col, events).Body.String(); strings.Contains(body, "<D:response>") {
		t.Errorf("events query returned resources: %s", body)
	}
	multi := `<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/><C:calendar-data/></D:prop><D:href>` + col + `open.ics</D:href><D:href>` + col + `gone.ics</D:href></C:calendar-multiget>`
	rec = c.do("REPORT", col, multi)
	if body := rec.Body.String(); rec.Code != http.StatusMultiStatus || !strings.Contains(body, "SUMMARY:Open one") || !strings.Contains(body, "gone.ics</D:href><D:status>HTTP/1.1 404") {
		t.Errorf("multiget: %d %s", rec.Code, body)
	}
	wantStatus(t, "free-busy", c.do("REPORT", col, `<C:free-busy-query xmlns:C="urn:ietf:params:xml:ns:caldav"/>`), http.StatusForbidden, "supported-report")
	// A full sync without a token lists every todo.
	if body := syncReport(t, c, col, ""); strings.Count(body, "<D:response>") != 3 {
		t.Errorf("initial sync: %s", body)
	}
}

// TestCalDAVSectionsAsStatus checks a jtx Board kanban move and a sync after
// a section was renamed on the web.
func TestCalDAVSectionsAsStatus(t *testing.T) {
	s := newServer(t)
	ann := s.signIn(t, "ann@example.org")
	home := s.todoProject(t, ann, "Home", "")
	c := s.caldavToken(t, ann, nil)
	col := c.collection(home.ID)
	newSection := func(title string) todos.Section {
		t.Helper()
		return decodeJSONBody[todos.Section](t, s.req("POST", "/api/todo-sections", `{"projectId":"`+home.ID+`","title":"`+title+`"}`, withCookie(ann)))
	}
	garden, later := newSection("Garden"), newSection("Later")
	mow := s.webTodo(t, ann, map[string]any{"projectId": home.ID, "title": "Mow lawn", "sectionId": garden.ID})
	fuel := s.webTodo(t, ann, map[string]any{"projectId": home.ID, "title": "Buy fuel", "parentId": mow.ID})
	mowPath := col + mow.ID + ".ics"

	data, tag := c.get(t, mowPath)
	if !strings.Contains(data, "X-STATUS:Garden\r\n") {
		t.Fatalf("GET lacks X-STATUS:\n%s", data)
	}
	if sub, _ := c.get(t, col+fuel.ID+".ics"); !strings.Contains(sub, "X-STATUS:Garden\r\n") {
		t.Errorf("subtask lacks its parent's X-STATUS:\n%s", sub)
	}

	// jtx Board sends the card back with the new X-STATUS and the old
	// X-BOARDLY-SECTION, which DAVx⁵ kept.
	moved := strings.Replace(data, "X-STATUS:Garden", "X-STATUS:Later", 1)
	wantStatus(t, "kanban move", c.put(mowPath, moved, header("If-Match", tag)), http.StatusNoContent)
	got := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+mow.ID, "", withCookie(ann)))
	if got.SectionID == nil || *got.SectionID != later.ID {
		t.Errorf("after the kanban move: section %v, want Later", got.SectionID)
	}
	if sub := decodeJSONBody[todos.Todo](t, s.req("GET", "/api/todos/"+fuel.ID, "", withCookie(ann))); sub.SectionID == nil || *sub.SectionID != later.ID {
		t.Errorf("subtask after the kanban move: section %v, want Later", sub.SectionID)
	}

	// Renamed on the web: the next sync reports both todos with the new title.
	since := syncTokenOf(t, c, col)
	if rec := s.req("PATCH", "/api/todo-sections/"+later.ID, `{"title":"Yard"}`, withCookie(ann)); rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body)
	}
	body := syncReport(t, c, col, since)
	if !strings.Contains(body, mow.ID+".ics") || !strings.Contains(body, fuel.ID+".ics") {
		t.Errorf("sync after the rename lacks the todos: %s", body)
	}
	if data, _ = c.get(t, mowPath); !strings.Contains(data, "X-STATUS:Yard\r\n") {
		t.Errorf("after the rename:\n%s", data)
	}
}
