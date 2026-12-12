// Package caldav serves todo projects as CalDAV calendar collections of
// VTODOs (RFC 4791 on WebDAV, RFC 4918), with sync (RFC 6578). Requests come
// authenticated: the caller puts the Principal into the context.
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
	"boardly/internal/todos"
)

// Prefix is the path below which CalDAV is served.
const Prefix = "/dav/"

// WellKnown is the discovery path of RFC 6764.
const WellKnown = "/.well-known/caldav"

// Principal is the authenticated user with their token's scope.
type Principal struct {
	UserID string
	Email  string
	Name   *string
	Slug   string
	Scope  todos.DavScope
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
	Now   func() time.Time
}

// kind is the kind of resource a path names.
type kind int

const (
	kindNone kind = iota
	kindRoot
	kindPrincipal
	kindHome
	kindCollection
	kindTodo
)

// target is a parsed request path.
type target struct {
	kind    kind
	userID  string
	project string // collection ID, or the new name for MKCALENDAR
	name    string // resource name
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
		return target{kind: kindCollection, userID: parts[1], project: parts[2]}
	case parts[0] == "calendars" && len(parts) == 4 && !trailing:
		return target{kind: kindTodo, userID: parts[1], project: parts[2], name: parts[3]}
	}
	return target{}
}

func principalHref(userID string) string {
	return Prefix + "principals/" + url.PathEscape(userID) + "/"
}
func homeHref(userID string) string { return Prefix + "calendars/" + url.PathEscape(userID) + "/" }
func collectionHref(userID, projectID string) string {
	return homeHref(userID) + url.PathEscape(projectID) + "/"
}
func todoHref(userID, projectID, name string) string {
	return collectionHref(userID, projectID) + url.PathEscape(name)
}

// etag is a todo's strong ETag.
func etag(t todos.Todo) string { return `"` + strconv.FormatInt(t.DavRevision, 10) + `"` }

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
	collection todos.DavCollection
	todo       todos.Todo
}

// resolve checks that the target exists for the principal. Paths of other
// users, unknown paths, and projects outside the scope are errNotFound.
func (q *request) resolve() (resolved, error) {
	switch q.t.kind {
	case kindRoot:
		return resolved{}, nil
	case kindPrincipal, kindHome:
		if q.t.userID != q.p.UserID {
			return resolved{}, errNotFound
		}
		return resolved{}, nil
	case kindCollection, kindTodo:
		if q.t.userID != q.p.UserID {
			return resolved{}, errNotFound
		}
		c, err := q.h.Todos.DavCollection(q.ctx, q.p.UserID, q.p.Scope, q.t.project)
		if errors.Is(err, todos.ErrNotFound) {
			return resolved{}, errNotFound
		}
		if err != nil {
			return resolved{}, err
		}
		out := resolved{collection: c}
		if q.t.kind == kindTodo {
			t, err := q.h.Todos.DavTodo(q.ctx, c.ID, q.t.name)
			if errors.Is(err, todos.ErrNotFound) {
				return out, errNotFound
			}
			if err != nil {
				return out, err
			}
			out.todo = t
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
	case kindTodo:
		return "OPTIONS, GET, HEAD, PUT, DELETE, PROPFIND, PROPPATCH, MOVE"
	}
	return "OPTIONS"
}

func (q *request) options() error {
	if _, err := q.resolve(); err != nil {
		if !(errors.Is(err, errNotFound) && (q.t.kind == kindTodo || q.t.kind == kindCollection)) {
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
			list, err := q.h.Todos.DavCollections(q.ctx, q.p.UserID, q.p.Scope)
			if err != nil {
				return err
			}
			for _, c := range list {
				out = append(out, q.answer(collectionHref(q.p.UserID, c.ID), q.collectionProps(c), sel))
			}
		}
	case kindCollection:
		out = append(out, q.answer(collectionHref(q.p.UserID, res.collection.ID), q.collectionProps(res.collection), sel))
		if depth == "1" {
			list, err := q.h.Todos.DavTodos(q.ctx, res.collection.ID)
			if err != nil {
				return err
			}
			for _, t := range list {
				out = append(out, q.answer(todoHref(q.p.UserID, t.ProjectID, t.DavName), q.todoProps(t, res.collection), sel))
			}
		}
	case kindTodo:
		out = append(out, q.answer(todoHref(q.p.UserID, res.todo.ProjectID, res.todo.DavName), q.todoProps(res.todo, res.collection), sel))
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

func writePrivileges() string {
	var b strings.Builder
	for _, p := range []string{"read", "write", "write-content", "write-properties", "bind", "unbind"} {
		b.WriteString("<D:privilege><D:" + p + "/></D:privilege>")
	}
	return b.String()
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
func syncToken(projectID string, rev int64) string {
	return nsBoardly + "sync/" + url.PathEscape(projectID) + "/" + strconv.FormatInt(rev, 10)
}

// parseSyncToken returns the revision of a token issued for the project.
func parseSyncToken(token, projectID string) (int64, bool) {
	prefix := nsBoardly + "sync/" + url.PathEscape(projectID) + "/"
	if !strings.HasPrefix(token, prefix) {
		return 0, false
	}
	rev, err := strconv.ParseInt(strings.TrimPrefix(token, prefix), 10, 64)
	return rev, err == nil && rev >= 0
}

func (q *request) collectionProps(c todos.DavCollection) []prop {
	privileges := readPrivileges()
	if c.Level.CanEdit() {
		privileges = writePrivileges()
	}
	ctag := strconv.FormatInt(c.CTag, 10)
	props := append(q.commonProps(),
		static(davName("resourcetype"), "<D:collection/><C:calendar/>"),
		static(davName("displayname"), esc(c.DisplayName)),
		static(davName("owner"), hrefXML(principalHref(q.p.UserID))),
		static(calName("supported-calendar-component-set"), `<C:comp name="VTODO"/>`),
		static(calName("supported-calendar-data"), `<C:calendar-data content-type="text/calendar" version="2.0"/>`),
		static(calName("max-resource-size"), strconv.Itoa(MaxResourceSize)),
		static(davName("supported-report-set"), reportSet("<C:calendar-query/>", "<C:calendar-multiget/>", "<D:sync-collection/>")),
		static(davName("current-user-privilege-set"), privileges),
		static(davName("sync-token"), esc(syncToken(c.ID, c.CTag))),
		static(csName("getctag"), ctag),
		static(davName("getetag"), `"`+ctag+`"`),
		static(icalName("calendar-order"), strconv.Itoa(c.Order)),
	)
	if c.Color != nil {
		if hex, ok := colorHex[*c.Color]; ok {
			props = append(props, static(icalName("calendar-color"), hex))
		}
	}
	return props
}

func (q *request) todoProps(t todos.Todo, c todos.DavCollection) []prop {
	data := renderTodo(t)
	privileges := readPrivileges()
	if c.Level.CanEdit() {
		privileges = writePrivileges()
	}
	return []prop{
		static(davName("resourcetype"), ""),
		static(davName("getetag"), esc(etag(t))),
		static(davName("getcontenttype"), "text/calendar; charset=utf-8; component=VTODO"),
		static(davName("getcontentlength"), strconv.Itoa(len(data))),
		static(davName("getlastmodified"), t.UpdatedAt.UTC().Format(http.TimeFormat)),
		static(davName("current-user-privilege-set"), privileges),
		{name: calName("calendar-data"), noAll: true, value: func(req *node) string {
			if req == nil {
				return esc(string(data))
			}
			return esc(string(ical.Encode(pruneCalendar(req, todoCalendar(t)))))
		}},
	}
}

// proppatch answers 207 with 403 for every property: collections and todos
// can't be changed through properties.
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
	if q.t.kind != kindTodo {
		if _, err := q.resolve(); err != nil {
			return err
		}
		return errMethodNotAllowed
	}
	res, err := q.resolve()
	if err != nil {
		return err
	}
	tag := etag(res.todo)
	if v := q.r.Header.Get("If-None-Match"); v != "" && etagListMatches(v, tag) {
		q.w.Header().Set("ETag", tag)
		q.w.WriteHeader(http.StatusNotModified)
		return nil
	}
	data := renderTodo(res.todo)
	h := q.w.Header()
	h.Set("Content-Type", "text/calendar; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("ETag", tag)
	h.Set("Last-Modified", res.todo.UpdatedAt.UTC().Format(http.TimeFormat))
	q.w.WriteHeader(http.StatusOK)
	if q.r.Method != http.MethodHead {
		_, _ = q.w.Write(data)
	}
	return nil
}

// collectionOf resolves the collection of a todo path for a write: a
// missing collection is a conflict (RFC 4918 9.7.1).
func (q *request) collectionOf() (todos.DavCollection, error) {
	if q.t.userID != q.p.UserID {
		return todos.DavCollection{}, errNotFound
	}
	c, err := q.h.Todos.DavCollection(q.ctx, q.p.UserID, q.p.Scope, q.t.project)
	if errors.Is(err, todos.ErrNotFound) {
		return c, errConflict
	}
	return c, err
}

func (q *request) inScope(projectID string) bool {
	_, err := q.h.Todos.DavCollection(q.ctx, q.p.UserID, q.p.Scope, projectID)
	return err == nil
}

func (q *request) put() error {
	if q.t.kind != kindTodo {
		if _, err := q.resolve(); err != nil {
			return err
		}
		return errMethodNotAllowed
	}
	c, err := q.collectionOf()
	if err != nil {
		return err
	}
	href := todoHref(q.p.UserID, c.ID, q.t.name)
	if !c.Level.CanEdit() {
		return needPrivileges(href, "write-content")
	}
	if ct := q.r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || !strings.EqualFold(mt, "text/calendar") {
			return errSupportedData
		}
	}
	body, err := io.ReadAll(io.LimitReader(q.r.Body, MaxResourceSize+1))
	if err != nil {
		return err
	}
	if len(body) > MaxResourceSize {
		return errMaxResourceSize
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
	_, created, err := q.h.Todos.DavPut(q.ctx, q.p.UserID, c.ID, q.t.name, parsed.DavInput, q.inScope, check)
	var conflict *todos.UIDConflictError
	switch {
	case errors.As(err, &conflict):
		other := ""
		if conflict.ProjectID != "" {
			other = todoHref(q.p.UserID, conflict.ProjectID, conflict.DavName)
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
	// Boardly always normalises what it stores, so the response carries no
	// ETag and clients fetch the todo again.
	if created {
		q.w.Header().Set("Location", href)
		q.w.WriteHeader(http.StatusCreated)
	} else {
		q.w.WriteHeader(http.StatusNoContent)
	}
	return nil
}

func (q *request) delete() error {
	switch q.t.kind {
	case kindTodo:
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
	href := todoHref(q.p.UserID, res.collection.ID, res.todo.DavName)
	if !res.collection.Level.CanEdit() {
		return needPrivileges(href, "unbind")
	}
	err = q.h.Todos.DavDelete(q.ctx, q.p.UserID, res.collection.ID, q.t.name, func(current *todos.Todo) error {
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
	if q.t.kind != kindTodo {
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
	if to.kind != kindTodo || to.userID != q.p.UserID {
		return errForbidden
	}
	src := todoHref(q.p.UserID, res.collection.ID, res.todo.DavName)
	if !res.collection.Level.CanEdit() {
		return needPrivileges(src, "unbind")
	}
	target, err := q.h.Todos.DavCollection(q.ctx, q.p.UserID, q.p.Scope, to.project)
	if errors.Is(err, todos.ErrNotFound) {
		return errConflict
	}
	if err != nil {
		return err
	}
	if !target.Level.CanEdit() {
		return needPrivileges(todoHref(q.p.UserID, target.ID, to.name), "bind")
	}
	overwrite := !strings.EqualFold(strings.TrimSpace(q.r.Header.Get("Overwrite")), "F")
	created, err := q.h.Todos.DavMove(q.ctx, q.p.UserID, res.collection.ID, q.t.name, target.ID, to.name, overwrite,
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
	if created {
		q.w.Header().Set("Location", todoHref(q.p.UserID, target.ID, to.name))
		q.w.WriteHeader(http.StatusCreated)
	} else {
		q.w.WriteHeader(http.StatusNoContent)
	}
	return nil
}

// mkcalendar creates a project: at the top level, or as the last subproject
// of the token's root project.
func (q *request) mkcalendar() error {
	if q.t.kind != kindCollection || q.t.userID != q.p.UserID {
		if q.t.kind == kindTodo {
			return errCalendarLocationOK
		}
		return errForbidden
	}
	if _, err := q.h.Todos.DavCollection(q.ctx, q.p.UserID, q.p.Scope, q.t.project); err == nil {
		return errResourceMustBeNull
	} else if !errors.Is(err, todos.ErrNotFound) {
		return err
	}
	title := q.t.project
	var color *string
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
				vtodo := false
				for _, comp := range n.children(nsCalDAV, "comp") {
					if strings.EqualFold(comp.Attrs["name"], "VTODO") {
						vtodo = true
					}
				}
				if !vtodo {
					return errSupportedComponent
				}
			}
		}
	}
	p, err := q.h.Todos.CreateProject(q.ctx, q.p.UserID, todos.NewProject{Title: title, Color: color, ParentID: q.p.Scope.RootProjectID})
	if errors.Is(err, todos.ErrInvalidProject) {
		return errValidCalendarData
	}
	if err != nil {
		return err
	}
	q.w.Header().Set("Location", collectionHref(q.p.UserID, p.ID))
	q.w.Header().Set("Cache-Control", "no-cache")
	q.w.WriteHeader(http.StatusCreated)
	return nil
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}
