package caldav

import (
	"errors"
	"net/url"
	"strings"

	"boardly/internal/ical"
	"boardly/internal/todos"
)

// report answers REPORT on a collection: calendar-multiget, calendar-query
// and sync-collection.
func (q *request) report() error {
	res, err := q.resolve()
	if err != nil {
		return err
	}
	body, err := parseXML(q.r.Body)
	if err != nil {
		return errBadRequest
	}
	if q.t.kind != kindCollection {
		return errSupportedReport
	}
	c := res.collection
	sel := selection{all: true}
	if body.child(nsDAV, "allprop") == nil {
		if p := body.child(nsDAV, "prop"); p != nil {
			sel = selection{props: elementNames(p), propNode: p}
		} else if body.child(nsDAV, "propname") != nil {
			sel = selection{names: true}
		}
	}
	switch {
	case body.is(nsCalDAV, "calendar-multiget"):
		return q.multiget(c, body, sel)
	case body.is(nsCalDAV, "calendar-query"):
		return q.query(c, body, sel)
	case body.is(nsDAV, "sync-collection"):
		return q.syncCollection(c, body, sel)
	}
	return errSupportedReport
}

func (q *request) multiget(c todos.DavCollection, body *node, sel selection) error {
	var out []response
	base := collectionHref(q.p.UserID, c.ID)
	for _, h := range body.children(nsDAV, "href") {
		raw := strings.TrimSpace(h.Text)
		u, err := url.Parse(raw)
		if err != nil {
			out = append(out, response{href: raw, status: 404})
			continue
		}
		t := parsePath(u.Path)
		if t.kind != kindTodo || t.userID != q.p.UserID || t.project != c.ID {
			out = append(out, response{href: raw, status: 404})
			continue
		}
		todo, err := q.h.Todos.DavTodo(q.ctx, c.ID, t.name)
		if errors.Is(err, todos.ErrNotFound) {
			out = append(out, response{href: base + url.PathEscape(t.name), status: 404})
			continue
		}
		if err != nil {
			return err
		}
		out = append(out, q.answer(todoHref(q.p.UserID, c.ID, todo.DavName), q.todoProps(todo, c), sel))
	}
	writeMultistatus(q.w, out, "")
	return nil
}

func (q *request) query(c todos.DavCollection, body *node, sel selection) error {
	filter := body.child(nsCalDAV, "filter")
	if filter == nil {
		return errValidFilter
	}
	if top := filter.child(nsCalDAV, "comp-filter"); top == nil || !strings.EqualFold(top.Attrs["name"], "VCALENDAR") {
		return errValidFilter
	}
	if err := checkFilter(filter); err != nil {
		return err
	}
	list, err := q.h.Todos.DavTodos(q.ctx, c.ID)
	if err != nil {
		return err
	}
	out := []response{}
	for _, t := range list {
		comps, err := ical.Decode(renderTodo(t))
		if err != nil || len(comps) != 1 {
			continue
		}
		if matchFilter(filter, comps[0]) {
			out = append(out, q.answer(todoHref(q.p.UserID, c.ID, t.DavName), q.todoProps(t, c), sel))
		}
	}
	writeMultistatus(q.w, out, "")
	return nil
}

// syncCollection answers sync-collection (RFC 6578) with sync-level 1.
func (q *request) syncCollection(c todos.DavCollection, body *node, sel selection) error {
	if lvl := body.child(nsDAV, "sync-level"); lvl != nil && strings.TrimSpace(lvl.Text) != "1" {
		return errBadRequest
	}
	token := ""
	if t := body.child(nsDAV, "sync-token"); t != nil {
		token = strings.TrimSpace(t.Text)
	}
	out := []response{}
	if token == "" {
		list, err := q.h.Todos.DavTodos(q.ctx, c.ID)
		if err != nil {
			return err
		}
		for _, t := range list {
			out = append(out, q.answer(todoHref(q.p.UserID, c.ID, t.DavName), q.todoProps(t, c), sel))
		}
		writeMultistatus(q.w, out, syncToken(c.ID, c.CTag))
		return nil
	}
	since, ok := parseSyncToken(token, c.ID)
	if !ok || since > c.CTag || since < c.Pruned {
		return errValidSyncToken
	}
	changed, removed, err := q.h.Todos.DavChanges(q.ctx, c.ID, since)
	if err != nil {
		return err
	}
	for _, t := range changed {
		out = append(out, q.answer(todoHref(q.p.UserID, c.ID, t.DavName), q.todoProps(t, c), sel))
	}
	for _, name := range removed {
		out = append(out, response{href: todoHref(q.p.UserID, c.ID, name), status: 404})
	}
	writeMultistatus(q.w, out, syncToken(c.ID, max(c.CTag, since)))
	return nil
}

// colorHex are the colours collections show in clients: vivid versions of
// the project colours, which read better as list colours than the pastel
// note backgrounds.
var colorHex = map[string]string{
	"red": "#EF4444", "orange": "#F97316", "yellow": "#EAB308", "green": "#22C55E", "teal": "#14B8A6",
	"blue": "#3B82F6", "purple": "#A855F7", "pink": "#EC4899", "grey": "#71717A",
}

// closestColor returns the project colour nearest to a calendar-color such
// as #3B82F6 or #3B82F6FF.
func closestColor(hex string) (string, bool) {
	r, g, b, ok := parseHex(hex)
	if !ok {
		return "", false
	}
	best, bestDist := "", -1
	for name, h := range colorHex {
		cr, cg, cb, _ := parseHex(h)
		d := (r-cr)*(r-cr) + (g-cg)*(g-cg) + (b-cb)*(b-cb)
		if bestDist < 0 || d < bestDist || (d == bestDist && name < best) {
			best, bestDist = name, d
		}
	}
	return best, true
}

func parseHex(s string) (int, int, int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 && len(s) != 8 {
		return 0, 0, 0, false
	}
	var v [3]int
	for i := range v {
		var n int
		for _, ch := range s[i*2 : i*2+2] {
			n *= 16
			switch {
			case ch >= '0' && ch <= '9':
				n += int(ch - '0')
			case ch >= 'a' && ch <= 'f':
				n += int(ch-'a') + 10
			case ch >= 'A' && ch <= 'F':
				n += int(ch-'A') + 10
			default:
				return 0, 0, 0, false
			}
		}
		v[i] = n
	}
	return v[0], v[1], v[2], true
}
