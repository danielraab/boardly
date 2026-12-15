// Package caldav serves todo projects as CalDAV calendar collections of
// VTODOs, and note categories as collections of VJOURNALs (RFC 4791 on
// WebDAV, RFC 4918), with sync (RFC 6578). Requests come authenticated: the
// caller puts the Principal into the context.
package caldav

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"boardly/internal/ical"
	"boardly/internal/notes"
	"boardly/internal/todos"
)

// Prefix is the path below which CalDAV is served.
const Prefix = "/dav/"

// WellKnown is the discovery path of RFC 6764.
const WellKnown = "/.well-known/caldav"

// Principal is the authenticated user with their token's scopes.
type Principal struct {
	UserID string
	Email  string
	Name   *string
	Slug   string
	Scope  todos.DavScope
	// Notes is the token's note scope; its Mode is notes.ScopeNone for a
	// token without notes.
	Notes notes.Scope
}

type principalKey struct{}

// WithPrincipal returns ctx with the authenticated principal.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func principalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Handler serves CalDAV.
type Handler struct {
	Todos *todos.Store
	Notes *notes.Store
	// Origin is the start of the attachment URLs in note descriptions.
	Origin string
	Now    func() time.Time
}

// kind is the kind of resource a path names.
type kind int

const (
	kindNone kind = iota
	kindRoot
	kindPrincipal
	kindHome
	kindCollection
	kindResource
)

// target is a parsed request path.
type target struct {
	kind       kind
	userID     string
	collection string // collection ID, or the new name for MKCALENDAR
	name       string // resource name
}

// parsePath reads a path below Prefix. It doesn't check existence.
func parsePath(p string) target {
	if !strings.HasPrefix(p, Prefix) {
		if p+"/" == Prefix {
			return target{kind: kindRoot}
		}
		return target{}
	}
	rest := strings.TrimPrefix(p, Prefix)
	trailing := strings.HasSuffix(rest, "/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if rest == "" || (len(parts) == 1 && parts[0] == "") {
		return target{kind: kindRoot}
	}
	for _, s := range parts {
		if s == "" || s == "." || s == ".." {
			return target{}
		}
	}
	switch {
	case parts[0] == "principals" && len(parts) == 2:
		return target{kind: kindPrincipal, userID: parts[1]}
	case parts[0] == "calendars" && len(parts) == 2:
		return target{kind: kindHome, userID: parts[1]}
	case parts[0] == "calendars" && len(parts) == 3:
		return target{kind: kindCollection, userID: parts[1], collection: parts[2]}
	case parts[0] == "calendars" && len(parts) == 4 && !trailing:
		return target{kind: kindResource, userID: parts[1], collection: parts[2], name: parts[3]}
	}
	return target{}
}

func principalHref(userID string) string {
	return Prefix + "principals/" + url.PathEscape(userID) + "/"
}
func homeHref(userID string) string { return Prefix + "calendars/" + url.PathEscape(userID) + "/" }
func collectionHref(userID, collectionID string) string {
	return homeHref(userID) + url.PathEscape(collectionID) + "/"
}
func resourceHref(userID, collectionID, name string) string {
	return collectionHref(userID, collectionID) + url.PathEscape(name)
}

// etag is a todo's strong ETag.
func etag(t todos.Todo) string { return `"` + strconv.FormatInt(t.DavRevision, 10) + `"` }

// noteETag is a note's strong ETag for the viewer.
func noteETag(n notes.DavNote) string { return `"` + strconv.FormatInt(n.Revision, 10) + `"` }

// collection is a calendar collection: a todo project or a note collection.
type collection struct {
	id          string
	displayName string
	color       *string
	order       int
	ctag        int64
	pruned      int64
	// journal is true for note collections.
	journal bool
	// canEdit is whether the viewer may write into the collection.
	canEdit bool
	// bind is whether the viewer may add resources (false for "Shared
	// notes").
	bind bool
	todo todos.DavCollection
	note notes.DavCollection
}

func todoCollection(c todos.DavCollection) collection {
	return collection{id: c.ID, displayName: c.DisplayName, color: c.Color, order: c.Order, ctag: c.CTag, pruned: c.Pruned,
		canEdit: c.Level.CanEdit(), bind: c.Level.CanEdit(), todo: c}
}

func noteCollection(c notes.DavCollection, offset int) collection {
	shared := c.ID == notes.DavSharedNotesID
	return collection{id: c.ID, displayName: c.DisplayName, color: c.Color, order: offset + c.Order, ctag: c.CTag, pruned: c.Pruned,
		journal: true, canEdit: shared || c.Level.CanEdit(), bind: !shared && c.Level.CanEdit(), note: c}
}

func (c collection) component() string {
	if c.journal {
		return "VJOURNAL"
	}
	return "VTODO"
}

// resource is a todo or note of a collection.
type resource struct {
	name    string
	tag     string
	updated time.Time
	canEdit bool
	cal     func() *ical.Component
}

func (q *request) todoResource(t todos.Todo, c collection) resource {
	return resource{name: t.DavName, tag: etag(t), updated: t.UpdatedAt, canEdit: c.canEdit,
		cal: func() *ical.Component { return todoCalendar(t) }}
}

func (q *request) noteResource(n notes.DavNote) resource {
	return resource{name: n.Name, tag: noteETag(n), updated: n.UpdatedAt, canEdit: n.Level.CanEdit(),
		cal: func() *ical.Component { return journalCalendar(n, q.h.Origin) }}
}

// collections returns the principal's collections: the projects, then the
// note collections.
func (q *request) collections() ([]collection, error) {
	projects, err := q.h.Todos.DavCollections(q.ctx, q.p.UserID, q.p.Scope)
	if err != nil {
		return nil, err
	}
	out := make([]collection, 0, len(projects))
	for _, c := range projects {
		out = append(out, todoCollection(c))
	}
	if q.h.Notes == nil {
		return out, nil
	}
	list, err := q.h.Notes.DavCollections(q.ctx, q.noteScope())
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		out = append(out, noteCollection(c, len(projects)))
	}
	return out, nil
}

func (q *request) noteScope() notes.Scope {
	sc := q.p.Notes
	sc.UserID = q.p.UserID
	return sc
}

// collection returns the principal's collection id, or errNotFound.
func (q *request) collection(id string) (collection, error) {
	all, err := q.collections()
	if err != nil {
		return collection{}, err
	}
	for _, c := range all {
		if c.id == id {
			return c, nil
		}
	}
	return collection{}, errNotFound
}

// resources returns the resources of a collection.
func (q *request) resources(c collection) ([]resource, error) {
	var out []resource
	if c.journal {
		list, err := q.h.Notes.DavNotes(q.ctx, q.p.UserID, c.note)
		if err != nil {
			return nil, err
		}
		for _, n := range list {
			out = append(out, q.noteResource(n))
		}
		return out, nil
	}
	list, err := q.h.Todos.DavTodos(q.ctx, c.id)
	if err != nil {
		return nil, err
	}
	for _, t := range list {
		out = append(out, q.todoResource(t, c))
	}
	return out, nil
}

// resource returns the resource of a collection with the name, or
// errNotFound.
func (q *request) resource(c collection, name string) (resource, error) {
	if c.journal {
		n, err := q.h.Notes.DavNote(q.ctx, q.p.UserID, c.note, name)
		if errors.Is(err, notes.ErrNotFound) {
			return resource{}, errNotFound
		}
		if err != nil {
			return resource{}, err
		}
		return q.noteResource(n), nil
	}
	t, err := q.h.Todos.DavTodo(q.ctx, c.id, name)
	if errors.Is(err, todos.ErrNotFound) {
		return resource{}, errNotFound
	}
	if err != nil {
		return resource{}, err
	}
	return q.todoResource(t, c), nil
}

// changes returns the resources of a collection changed after since, and
// the names of those removed after it.
func (q *request) changes(c collection, since int64) ([]resource, []string, error) {
	var out []resource
	if c.journal {
		changed, removed, err := q.h.Notes.DavChanges(q.ctx, q.p.UserID, c.note, since)
		if err != nil {
			return nil, nil, err
		}
		for _, n := range changed {
			out = append(out, q.noteResource(n))
		}
		return out, removed, nil
	}
	changed, removed, err := q.h.Todos.DavChanges(q.ctx, c.id, since)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range changed {
		out = append(out, q.todoResource(t, c))
	}
	return out, removed, nil
}

// request bundles what a method needs.
type request struct {
	h   *Handler
	w   http.ResponseWriter
	r   *http.Request
	ctx context.Context
	p   Principal
	t   target
}

// ServeHTTP answers a CalDAV request of an authenticated principal.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if r.URL.Path == WellKnown || r.URL.Path == WellKnown+"/" {
		http.Redirect(w, r, Prefix, http.StatusMovedPermanently)
		return
	}
	req := &request{h: h, w: w, r: r, ctx: r.Context(), p: p, t: parsePath(r.URL.Path)}
	w.Header().Set("DAV", "1, 3, calendar-access")
	var err error
	switch r.Method {
	case http.MethodOptions:
		err = req.options()
	case "PROPFIND":
		err = req.propfind()
	case "PROPPATCH":
		err = req.proppatch()
	case "REPORT":
		err = req.report()
	case http.MethodGet, http.MethodHead:
		err = req.get()
	case http.MethodPut:
		err = req.put()
	case http.MethodDelete:
		err = req.delete()
	case "MOVE":
		err = req.move()
	case "MKCALENDAR":
		err = req.mkcalendar()
	case "COPY", "MKCOL", "LOCK", "UNLOCK":
		if _, e := req.resolve(); e != nil {
			err = e
		} else {
			err = errForbidden
		}
	default:
		err = errMethodNotAllowed
	}
	if err == nil {
		return
	}
	var de *davError
	if errors.As(err, &de) {
		if de.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", req.allow())
		}
		de.write(w)
		return
	}
	slog.ErrorContext(r.Context(), "caldav request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// resolved is the resource a path names, after checking it exists in the
// principal's scope.
type resolved struct {
	collection collection
	resource   resource
}

// resolve checks that the target exists for the principal. Paths of other
// users, unknown paths, and collections outside the scope are errNotFound.
func (q *request) resolve() (resolved, error) {
	switch q.t.kind {
	case kindRoot:
		return resolved{}, nil
	case kindPrincipal, kindHome:
		if q.t.userID != q.p.UserID {
			return resolved{}, errNotFound
		}
		return resolved{}, nil
	case kindCollection, kindResource:
		if q.t.userID != q.p.UserID {
			return resolved{}, errNotFound
		}
		c, err := q.collection(q.t.collection)
		if err != nil {
			return resolved{}, err
		}
		out := resolved{collection: c}
		if q.t.kind == kindResource {
			if out.resource, err = q.resource(c, q.t.name); err != nil {
				return out, err
			}
		}
		return out, nil
	}
	return resolved{}, errNotFound
}

// allow lists the methods of the target's kind.
func (q *request) allow() string {
	switch q.t.kind {
	case kindRoot, kindPrincipal:
		return "OPTIONS, PROPFIND, PROPPATCH"
	case kindHome:
		return "OPTIONS, PROPFIND, PROPPATCH, MKCALENDAR"
	case kindCollection:
		return "OPTIONS, PROPFIND, PROPPATCH, REPORT, DELETE, MKCALENDAR"
	case kindResource:
		return "OPTIONS, GET, HEAD, PUT, DELETE, PROPFIND, PROPPATCH, MOVE"
	}
	return "OPTIONS"
}

func (q *request) options() error {
	if _, err := q.resolve(); err != nil {
		if !(errors.Is(err, errNotFound) && (q.t.kind == kindResource || q.t.kind == kindCollection)) {
			return err
		}
	}
	q.w.Header().Set("Allow", q.allow())
	q.w.Header().Set("Content-Length", "0")
	q.w.WriteHeader(http.StatusOK)
	return nil
}

// propfind answers PROPFIND with Depth 0 or 1.
func (q *request) propfind() error {
	depth := q.r.Header.Get("Depth")
	if strings.EqualFold(depth, "infinity") {
		return errFiniteDepth
	}
	if depth != "" && depth != "0" && depth != "1" {
		return errBadRequest
	}
	res, err := q.resolve()
	if err != nil {
		return err
	}
	body, err := parseXML(q.r.Body)
	sel := selection{all: true}
	switch {
	case errors.Is(err, errEmptyBody):
	case err != nil:
		return err
	case !body.is(nsDAV, "propfind"):
		return errBadRequest
	case body.child(nsDAV, "propname") != nil:
		sel = selection{names: true}
	case body.child(nsDAV, "prop") != nil:
		sel = selection{props: propNamesOf(body), propNode: body.child(nsDAV, "prop")}
	}
	var out []response
	switch q.t.kind {
	case kindRoot:
		out = append(out, q.answer(Prefix, q.rootProps(), sel))
	case kindPrincipal:
		out = append(out, q.answer(principalHref(q.p.UserID), q.principalProps(), sel))
	case kindHome:
		out = append(out, q.answer(homeHref(q.p.UserID), q.homeProps(), sel))
		if depth == "1" {
			list, err := q.collections()
			if err != nil {
				return err
			}
			for _, c := range list {
				out = append(out, q.answer(collectionHref(q.p.UserID, c.id), q.collectionProps(c), sel))
			}
		}
	case kindCollection:
		c := res.collection
		out = append(out, q.answer(collectionHref(q.p.UserID, c.id), q.collectionProps(c), sel))
		if depth == "1" {
			list, err := q.resources(c)
			if err != nil {
				return err
			}
			for _, r := range list {
				out = append(out, q.answer(resourceHref(q.p.UserID, c.id, r.name), q.resourceProps(r, c), sel))
			}
		}
	case kindResource:
		c := res.collection
		out = append(out, q.answer(resourceHref(q.p.UserID, c.id, res.resource.name), q.resourceProps(res.resource, c), sel))
	}
	writeMultistatus(q.w, out, "")
	return nil
}

// selection is what a PROPFIND or report asks for.
type selection struct {
	all      bool
	names    bool
	props    []xml.Name
	propNode *node
}

// prop is a property of a resource. value gets the request's element of the
// property (for calendar-data's comp and prop) and returns the inner XML.
type prop struct {
	name  xml.Name
	value func(req *node) string
	// noAll leaves the property out of allprop.
	noAll bool
}

func static(name xml.Name, inner string) prop {
	return prop{name: name, value: func(*node) string { return inner }}
}

// answer builds a response from a resource's properties and a selection.
func (q *request) answer(href string, props []prop, sel selection) response {
	r := response{href: href}
	switch {
	case sel.names:
		for _, p := range props {
			r.found = append(r.found, propValue{name: p.name})
		}
	case sel.all:
		for _, p := range props {
			if !p.noAll {
				r.found = append(r.found, propValue{name: p.name, inner: p.value(nil)})
			}
		}
	default:
		for _, want := range sel.props {
			found := false
			for _, p := range props {
				if sameName(p.name, want) {
					var reqNode *node
					if sel.propNode != nil {
						reqNode = sel.propNode.child(want.Space, want.Local)
					}
					r.found = append(r.found, propValue{name: p.name, inner: p.value(reqNode)})
					found = true
					break
				}
			}
			if !found {
				r.missing = append(r.missing, want)
			}
		}
	}
	return r
}

func (q *request) displayName() string {
	if q.p.Name != nil && strings.TrimSpace(*q.p.Name) != "" {
		return *q.p.Name
	}
	return q.p.Slug
}

func (q *request) commonProps() []prop {
	return []prop{
		static(davName("current-user-principal"), hrefXML(principalHref(q.p.UserID))),
		static(davName("principal-collection-set"), hrefXML(Prefix+"principals/")),
	}
}

func readPrivileges() string {
	return "<D:privilege><D:read/></D:privilege>"
}

func privilegeList(names ...string) string {
	var b strings.Builder
	for _, p := range names {
		b.WriteString("<D:privilege><D:" + p + "/></D:privilege>")
	}
	return b.String()
}

func writePrivileges() string {
	return privilegeList("read", "write", "write-content", "write-properties", "bind", "unbind")
}

// collectionPrivileges is the privilege set of a collection: read only,
// writing its resources without adding or removing any ("Shared notes"), or
// everything.
func collectionPrivileges(c collection) string {
	switch {
	case c.bind:
		return writePrivileges()
	case c.canEdit:
		return privilegeList("read", "write", "write-content", "write-properties")
	}
	return readPrivileges()
}

func (q *request) rootProps() []prop {
	return append(q.commonProps(),
		static(davName("resourcetype"), "<D:collection/>"),
		static(davName("displayname"), "Boardly"),
		static(davName("current-user-privilege-set"), readPrivileges()),
	)
}

func (q *request) principalProps() []prop {
	home := hrefXML(homeHref(q.p.UserID))
	return append(q.commonProps(),
		static(davName("resourcetype"), "<D:collection/><D:principal/>"),
		static(davName("displayname"), esc(q.displayName())),
		static(davName("principal-URL"), hrefXML(principalHref(q.p.UserID))),
		static(calName("calendar-home-set"), home),
		static(calName("calendar-user-address-set"), hrefXML("mailto:"+q.p.Email)+hrefXML(principalHref(q.p.UserID))),
		static(davName("current-user-privilege-set"), readPrivileges()),
		static(davName("supported-report-set"), ""),
	)
}

func (q *request) homeProps() []prop {
	return append(q.commonProps(),
		static(davName("resourcetype"), "<D:collection/>"),
		static(davName("displayname"), esc(q.displayName())),
		static(davName("owner"), hrefXML(principalHref(q.p.UserID))),
		static(davName("current-user-privilege-set"), readPrivileges()+"<D:privilege><D:bind/></D:privilege>"),
		static(davName("supported-report-set"), ""),
	)
}

func reportSet(names ...string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString("<D:supported-report><D:report>" + n + "</D:report></D:supported-report>")
	}
	return b.String()
}

// syncToken is the sync-token of a collection at a revision.
func syncToken(collectionID string, rev int64) string {
	return nsBoardly + "sync/" + url.PathEscape(collectionID) + "/" + strconv.FormatInt(rev, 10)
}

// parseSyncToken returns the revision of a token issued for the collection.
func parseSyncToken(token, collectionID string) (int64, bool) {
	prefix := nsBoardly + "sync/" + url.PathEscape(collectionID) + "/"
	if !strings.HasPrefix(token, prefix) {
		return 0, false
	}
	rev, err := strconv.ParseInt(strings.TrimPrefix(token, prefix), 10, 64)
	return rev, err == nil && rev >= 0
}

func (q *request) collectionProps(c collection) []prop {
	ctag := strconv.FormatInt(c.ctag, 10)
	props := append(q.commonProps(),
		static(davName("resourcetype"), "<D:collection/><C:calendar/>"),
		static(davName("displayname"), esc(c.displayName)),
		static(davName("owner"), hrefXML(principalHref(q.p.UserID))),
		static(calName("supported-calendar-component-set"), `<C:comp name="`+c.component()+`"/>`),
		static(calName("supported-calendar-data"), `<C:calendar-data content-type="text/calendar" version="2.0"/>`),
		static(calName("max-resource-size"), strconv.Itoa(MaxResourceSize)),
		static(davName("supported-report-set"), reportSet("<C:calendar-query/>", "<C:calendar-multiget/>", "<D:sync-collection/>")),
		static(davName("current-user-privilege-set"), collectionPrivileges(c)),
		static(davName("sync-token"), esc(syncToken(c.id, c.ctag))),
		static(csName("getctag"), ctag),
		static(davName("getetag"), `"`+ctag+`"`),
		static(icalName("calendar-order"), strconv.Itoa(c.order)),
	)
	if c.color != nil {
		if hex, ok := colorHex[*c.color]; ok {
			props = append(props, static(icalName("calendar-color"), hex))
		}
	}
	return props
}

func (q *request) resourceProps(r resource, c collection) []prop {
	data := ical.Encode(r.cal())
	privileges := readPrivileges()
	if r.canEdit {
		privileges = privilegeList("read", "write", "write-content", "write-properties")
		if c.bind {
			privileges = writePrivileges()
		}
	}
	return []prop{
		static(davName("resourcetype"), ""),
		static(davName("getetag"), esc(r.tag)),
		static(davName("getcontenttype"), "text/calendar; charset=utf-8; component="+c.component()),
		static(davName("getcontentlength"), strconv.Itoa(len(data))),
		static(davName("getlastmodified"), r.updated.UTC().Format(http.TimeFormat)),
		static(davName("current-user-privilege-set"), privileges),
		{name: calName("calendar-data"), noAll: true, value: func(req *node) string {
			if req == nil {
				return esc(string(data))
			}
			return esc(string(ical.Encode(pruneCalendar(req, r.cal()))))
		}},
	}
}

// proppatch answers 207 with 403 for every property: collections and
// resources can't be changed through properties.
func (q *request) proppatch() error {
	if _, err := q.resolve(); err != nil {
		return err
	}
	body, err := parseXML(q.r.Body)
	if err != nil || !body.is(nsDAV, "propertyupdate") {
		return errBadRequest
	}
	r := response{href: q.r.URL.EscapedPath()}
	for _, op := range body.Children {
		for _, p := range op.children(nsDAV, "prop") {
			r.forbidden = append(r.forbidden, elementNames(p)...)
		}
	}
	writeMultistatus(q.w, []response{r}, "")
	return nil
}

// checkConditions evaluates If-Match and If-None-Match against a resource's
// current ETag, "" when it doesn't exist.
func checkConditions(r *http.Request, current string) error {
	if v := r.Header.Get("If-Match"); v != "" {
		if current == "" || !etagListMatches(v, current) {
			return errPreconditionFailed
		}
	}
	if v := r.Header.Get("If-None-Match"); v != "" {
		if current != "" && etagListMatches(v, current) {
			return errPreconditionFailed
		}
	}
	return nil
}

// etagListMatches reports whether a header's list of ETags, or "*", holds
// the strong ETag current.
func etagListMatches(list, current string) bool {
	for _, t := range strings.Split(list, ",") {
		t = strings.TrimSpace(t)
		if t == "*" || t == current {
			return true
		}
	}
	return false
}

func (q *request) get() error {
	if q.t.kind != kindResource {
		if _, err := q.resolve(); err != nil {
			return err
		}
		return errMethodNotAllowed
	}
	res, err := q.resolve()
	if err != nil {
		return err
	}
	tag := res.resource.tag
	if v := q.r.Header.Get("If-None-Match"); v != "" && etagListMatches(v, tag) {
		q.w.Header().Set("ETag", tag)
		q.w.WriteHeader(http.StatusNotModified)
		return nil
	}
	data := ical.Encode(res.resource.cal())
	h := q.w.Header()
	h.Set("Content-Type", "text/calendar; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("ETag", tag)
	h.Set("Last-Modified", res.resource.updated.UTC().Format(http.TimeFormat))
	q.w.WriteHeader(http.StatusOK)
	if q.r.Method != http.MethodHead {
		_, _ = q.w.Write(data)
	}
	return nil
}

// collectionOf resolves the collection of a resource path for a write: a
// missing collection is a conflict (RFC 4918 9.7.1).
func (q *request) collectionOf() (collection, error) {
	if q.t.userID != q.p.UserID {
		return collection{}, errNotFound
	}
	c, err := q.collection(q.t.collection)
	if errors.Is(err, errNotFound) {
		return c, errConflict
	}
	return c, err
}

func (q *request) inScope(projectID string) bool {
	_, err := q.h.Todos.DavCollection(q.ctx, q.p.UserID, q.p.Scope, projectID)
	return err == nil
}

// readBody reads a PUT body of type text/calendar.
func (q *request) readBody() ([]byte, error) {
	if ct := q.r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || !strings.EqualFold(mt, "text/calendar") {
			return nil, errSupportedData
		}
	}
	body, err := io.ReadAll(io.LimitReader(q.r.Body, MaxResourceSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > MaxResourceSize {
		return nil, errMaxResourceSize
	}
	return body, nil
}

func (q *request) put() error {
	if q.t.kind != kindResource {
		if _, err := q.resolve(); err != nil {
			return err
		}
		return errMethodNotAllowed
	}
	c, err := q.collectionOf()
	if err != nil {
		return err
	}
	if c.journal {
		return q.putNote(c)
	}
	href := resourceHref(q.p.UserID, c.id, q.t.name)
	if !c.canEdit {
		return needPrivileges(href, "write-content")
	}
	body, err := q.readBody()
	if err != nil {
		return err
	}
	parsed, err := parseTodo(body, q.h.now())
	if err != nil {
		return err
	}
	check := func(current *todos.Todo) error {
		tag := ""
		if current != nil {
			tag = etag(*current)
		}
		return checkConditions(q.r, tag)
	}
	_, created, err := q.h.Todos.DavPut(q.ctx, q.p.UserID, c.id, q.t.name, parsed.DavInput, q.inScope, check)
	var conflict *todos.UIDConflictError
	switch {
	case errors.As(err, &conflict):
		other := ""
		if conflict.ProjectID != "" {
			other = resourceHref(q.p.UserID, conflict.ProjectID, conflict.DavName)
		}
		return noUIDConflict(other)
	case errors.Is(err, todos.ErrInvalidParent):
		return errValidParent
	case errors.Is(err, todos.ErrInvalidTodo):
		return errValidObject
	case errors.Is(err, todos.ErrReadOnly):
		return needPrivileges(href, "write-content")
	case errors.Is(err, todos.ErrNotFound):
		return errConflict
	case err != nil:
		return err
	}
	q.written(created, href)
	return nil
}

// written answers a successful PUT. Boardly always normalises what it
// stores, so the response carries no ETag and clients fetch the resource
// again.
func (q *request) written(created bool, href string) {
	if created {
		q.w.Header().Set("Location", href)
		q.w.WriteHeader(http.StatusCreated)
	} else {
		q.w.WriteHeader(http.StatusNoContent)
	}
}

func (q *request) delete() error {
	switch q.t.kind {
	case kindResource:
	case kindCollection, kindHome, kindPrincipal, kindRoot:
		if _, err := q.resolve(); err != nil {
			return err
		}
		return errForbidden
	default:
		return errNotFound
	}
	res, err := q.resolve()
	if err != nil {
		return err
	}
	c := res.collection
	if c.journal {
		return q.deleteNote(c, res.resource)
	}
	href := resourceHref(q.p.UserID, c.id, res.resource.name)
	if !c.canEdit {
		return needPrivileges(href, "unbind")
	}
	err = q.h.Todos.DavDelete(q.ctx, q.p.UserID, c.id, q.t.name, func(current *todos.Todo) error {
		return checkConditions(q.r, etag(*current))
	})
	switch {
	case errors.Is(err, todos.ErrNotFound):
		return errNotFound
	case errors.Is(err, todos.ErrReadOnly):
		return needPrivileges(href, "unbind")
	case err != nil:
		return err
	}
	q.w.WriteHeader(http.StatusNoContent)
	return nil
}

func (q *request) move() error {
	if q.t.kind != kindResource {
		if _, err := q.resolve(); err != nil {
			return err
		}
		return errForbidden
	}
	res, err := q.resolve()
	if err != nil {
		return err
	}
	dest := q.r.Header.Get("Destination")
	u, err := url.Parse(dest)
	if dest == "" || err != nil {
		return errBadRequest
	}
	to := parsePath(u.Path)
	if to.kind != kindResource || to.userID != q.p.UserID {
		return errForbidden
	}
	from := res.collection
	src := resourceHref(q.p.UserID, from.id, res.resource.name)
	target, err := q.collection(to.collection)
	if errors.Is(err, errNotFound) {
		return errConflict
	}
	if err != nil {
		return err
	}
	if target.journal != from.journal {
		return errForbidden
	}
	overwrite := !strings.EqualFold(strings.TrimSpace(q.r.Header.Get("Overwrite")), "F")
	if from.journal {
		return q.moveNote(from, target, to.name, overwrite)
	}
	if !from.canEdit {
		return needPrivileges(src, "unbind")
	}
	if !target.canEdit {
		return needPrivileges(resourceHref(q.p.UserID, target.id, to.name), "bind")
	}
	created, err := q.h.Todos.DavMove(q.ctx, q.p.UserID, from.id, q.t.name, target.id, to.name, overwrite,
		func(current *todos.Todo) error { return checkConditions(q.r, etag(*current)) })
	switch {
	case errors.Is(err, todos.ErrDestinationExists):
		return errPreconditionFailed
	case errors.Is(err, todos.ErrForeignOwner):
		return errForbidden
	case errors.Is(err, todos.ErrReadOnly):
		return needPrivileges(src, "unbind")
	case errors.Is(err, todos.ErrInvalidParent), errors.Is(err, todos.ErrInvalidTodo):
		return errConflict
	case errors.Is(err, todos.ErrNotFound):
		return errNotFound
	case err != nil:
		return err
	}
	q.moved(created, resourceHref(q.p.UserID, target.id, to.name))
	return nil
}

func (q *request) moved(created bool, href string) {
	if created {
		q.w.Header().Set("Location", href)
		q.w.WriteHeader(http.StatusCreated)
	} else {
		q.w.WriteHeader(http.StatusNoContent)
	}
}

// mkcalendar creates a project: at the top level, or as the last subproject
// of the token's root project. With a component set of VJOURNAL without
// VTODO, it creates a category instead.
func (q *request) mkcalendar() error {
	if q.t.kind != kindCollection || q.t.userID != q.p.UserID {
		if q.t.kind == kindResource {
			return errCalendarLocationOK
		}
		return errForbidden
	}
	if _, err := q.collection(q.t.collection); err == nil {
		return errResourceMustBeNull
	} else if !errors.Is(err, errNotFound) {
		return err
	}
	title := q.t.collection
	var color *string
	journal := false
	body, err := parseXML(q.r.Body)
	switch {
	case errors.Is(err, errEmptyBody):
	case err != nil:
		return err
	case !body.is(nsCalDAV, "mkcalendar"):
		return errBadRequest
	default:
		for _, set := range body.children(nsDAV, "set") {
			props := set.child(nsDAV, "prop")
			if n := props.child(nsDAV, "displayname"); n != nil && strings.TrimSpace(n.Text) != "" {
				title = strings.TrimSpace(n.Text)
			}
			if n := props.child(nsICal, "calendar-color"); n != nil {
				if c, ok := closestColor(n.Text); ok {
					color = &c
				}
			}
			if n := props.child(nsCalDAV, "supported-calendar-component-set"); n != nil {
				vtodo, vjournal := false, false
				for _, comp := range n.children(nsCalDAV, "comp") {
					switch strings.ToUpper(comp.Attrs["name"]) {
					case "VTODO":
						vtodo = true
					case "VJOURNAL":
						vjournal = true
					}
				}
				if !vtodo && !vjournal {
					return errSupportedComponent
				}
				journal = !vtodo
			}
		}
	}
	if journal {
		return q.mkcategory(title, color)
	}
	p, err := q.h.Todos.CreateProject(q.ctx, q.p.UserID, todos.NewProject{Title: title, Color: color, ParentID: q.p.Scope.RootProjectID})
	if errors.Is(err, todos.ErrInvalidProject) {
		return errValidCalendarData
	}
	if err != nil {
		return err
	}
	q.calendarCreated(p.ID)
	return nil
}

func (q *request) calendarCreated(id string) {
	q.w.Header().Set("Location", collectionHref(q.p.UserID, id))
	q.w.Header().Set("Cache-Control", "no-cache")
	q.w.WriteHeader(http.StatusCreated)
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}
