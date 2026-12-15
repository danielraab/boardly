package caldav

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Namespaces.
const (
	nsDAV     = "DAV:"
	nsCalDAV  = "urn:ietf:params:xml:ns:caldav"
	nsCS      = "http://calendarserver.org/ns/"
	nsICal    = "http://apple.com/ns/ical/"
	nsBoardly = "https://boardly.app/ns/"
)

// prefixes are the namespace prefixes of the responses.
var prefixes = map[string]string{nsDAV: "D", nsCalDAV: "C", nsCS: "CS", nsICal: "ICAL", nsBoardly: "B"}

// rootNamespaces declares every prefix on a response's root element.
const rootNamespaces = ` xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CS="http://calendarserver.org/ns/" xmlns:ICAL="http://apple.com/ns/ical/" xmlns:B="https://boardly.app/ns/"`

// maxXMLBody bounds request bodies other than PUT, in bytes.
const maxXMLBody = 1 << 20

// node is an element of a request body.
type node struct {
	Name     xml.Name
	Attrs    map[string]string
	Children []*node
	Text     string
}

// child returns the first child element with the name, or nil.
func (n *node) child(ns, local string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name.Space == ns && c.Name.Local == local {
			return c
		}
	}
	return nil
}

// children returns the child elements with the name.
func (n *node) children(ns, local string) []*node {
	var out []*node
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name.Space == ns && c.Name.Local == local {
			out = append(out, c)
		}
	}
	return out
}

func (n *node) is(ns, local string) bool {
	return n != nil && n.Name.Space == ns && n.Name.Local == local
}

var errEmptyBody = errors.New("empty body")

// parseXML reads a request body into a tree. An empty body returns
// errEmptyBody.
func parseXML(r io.Reader) (*node, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxXMLBody+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxXMLBody {
		return nil, errBadRequest
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errEmptyBody
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []*node
	var root *node
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errBadRequest
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Name: t.Name, Attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.Attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else if root == nil {
				root = n
			}
			if len(stack) > 64 {
				return nil, errBadRequest
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	if root == nil {
		return nil, errBadRequest
	}
	return root, nil
}

// esc escapes text for XML.
func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// qname returns the element name with its prefix and, for an unknown
// namespace, its declaration.
func qname(n xml.Name) (name, decl string) {
	if p, ok := prefixes[n.Space]; ok {
		return p + ":" + n.Local, ""
	}
	if n.Space == "" {
		return n.Local, ""
	}
	return "X:" + n.Local, ` xmlns:X="` + esc(n.Space) + `"`
}

// element writes an element with inner XML.
func element(n xml.Name, inner string) string {
	name, decl := qname(n)
	if inner == "" {
		return "<" + name + decl + "/>"
	}
	return "<" + name + decl + ">" + inner + "</" + name + ">"
}

func davName(local string) xml.Name  { return xml.Name{Space: nsDAV, Local: local} }
func calName(local string) xml.Name  { return xml.Name{Space: nsCalDAV, Local: local} }
func csName(local string) xml.Name   { return xml.Name{Space: nsCS, Local: local} }
func icalName(local string) xml.Name { return xml.Name{Space: nsICal, Local: local} }
func hrefXML(href string) string     { return "<D:href>" + esc(href) + "</D:href>" }
func statusLine(code int) string     { return fmt.Sprintf("HTTP/1.1 %d %s", code, http.StatusText(code)) }
func statusXML(code int) string      { return "<D:status>" + statusLine(code) + "</D:status>" }
func sameName(a, b xml.Name) bool    { return a.Space == b.Space && a.Local == b.Local }
func propNamesOf(n *node) []xml.Name { return elementNames(n.child(nsDAV, "prop")) }
func elementNames(n *node) []xml.Name {
	var out []xml.Name
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		out = append(out, c.Name)
	}
	return out
}

// propValue is a property of a resource: its inner XML.
type propValue struct {
	name  xml.Name
	inner string
}

// response is one response of a multistatus.
type response struct {
	href string
	// status, when not 0, answers the whole response (such as 404 for a
	// removed resource in a sync report).
	status  int
	found   []propValue
	missing []xml.Name
	// forbidden are properties answered with 403 (PROPPATCH).
	forbidden []xml.Name
}

func (r response) xml() string {
	var b strings.Builder
	b.WriteString("<D:response>")
	b.WriteString(hrefXML(r.href))
	if r.status != 0 {
		b.WriteString(statusXML(r.status))
		b.WriteString("</D:response>")
		return b.String()
	}
	propstat := func(code int, props string) {
		b.WriteString("<D:propstat><D:prop>")
		b.WriteString(props)
		b.WriteString("</D:prop>")
		b.WriteString(statusXML(code))
		b.WriteString("</D:propstat>")
	}
	if len(r.found) > 0 || (len(r.missing) == 0 && len(r.forbidden) == 0) {
		var props strings.Builder
		for _, p := range r.found {
			props.WriteString(element(p.name, p.inner))
		}
		propstat(http.StatusOK, props.String())
	}
	for _, set := range []struct {
		code  int
		names []xml.Name
	}{{http.StatusForbidden, r.forbidden}, {http.StatusNotFound, r.missing}} {
		if len(set.names) == 0 {
			continue
		}
		var props strings.Builder
		for _, n := range set.names {
			props.WriteString(element(n, ""))
		}
		propstat(set.code, props.String())
	}
	b.WriteString("</D:response>")
	return b.String()
}

// writeMultistatus writes a 207 response with the responses and, when not
// empty, a sync-token.
func writeMultistatus(w http.ResponseWriter, responses []response, syncToken string) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	b.WriteString("<D:multistatus" + rootNamespaces + ">")
	for _, r := range responses {
		b.WriteString(r.xml())
	}
	if syncToken != "" {
		b.WriteString("<D:sync-token>" + esc(syncToken) + "</D:sync-token>")
	}
	b.WriteString("</D:multistatus>")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, b.String())
}

// davError is an error response: a status and, for a precondition, the
// element in a DAV:error body.
type davError struct {
	status int
	cond   xml.Name
	// inner is the condition element's content.
	inner string
}

func (e *davError) Error() string {
	if e.cond.Local == "" {
		return http.StatusText(e.status)
	}
	return e.cond.Local
}

func (e *davError) write(w http.ResponseWriter) {
	if e.cond.Local == "" {
		http.Error(w, http.StatusText(e.status), e.status)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(e.status)
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>`+"\n"+
		"<D:error"+rootNamespaces+">"+element(e.cond, e.inner)+"</D:error>")
}

func precondition(status int, name xml.Name) *davError { return &davError{status: status, cond: name} }

// Errors with preconditions of RFC 4918, 4791 and 6578, and Boardly's own.
var (
	errBadRequest         = &davError{status: http.StatusBadRequest}
	errNotFound           = &davError{status: http.StatusNotFound}
	errForbidden          = &davError{status: http.StatusForbidden}
	errConflict           = &davError{status: http.StatusConflict}
	errMethodNotAllowed   = &davError{status: http.StatusMethodNotAllowed}
	errPreconditionFailed = &davError{status: http.StatusPreconditionFailed}
	errFiniteDepth        = precondition(http.StatusForbidden, davName("propfind-finite-depth"))
	errValidSyncToken     = precondition(http.StatusForbidden, davName("valid-sync-token"))
	errSupportedReport    = precondition(http.StatusForbidden, davName("supported-report"))
	errValidCalendarData  = precondition(http.StatusForbidden, calName("valid-calendar-data"))
	errValidObject        = precondition(http.StatusForbidden, calName("valid-calendar-object-resource"))
	errSupportedComponent = precondition(http.StatusForbidden, calName("supported-calendar-component"))
	errSupportedData      = precondition(http.StatusForbidden, calName("supported-calendar-data"))
	errMaxResourceSize    = precondition(http.StatusForbidden, calName("max-resource-size"))
	errSupportedCollation = precondition(http.StatusForbidden, calName("supported-collation"))
	errValidFilter        = precondition(http.StatusForbidden, calName("valid-filter"))
	errValidParent        = precondition(http.StatusForbidden, xml.Name{Space: nsBoardly, Local: "valid-parent"})
	errResourceMustBeNull = precondition(http.StatusMethodNotAllowed, davName("resource-must-be-null"))
	errCalendarLocationOK = precondition(http.StatusForbidden, calName("calendar-collection-location-ok"))
)

// needPrivileges is the 403 for a write without the privilege.
func needPrivileges(href, privilege string) *davError {
	return &davError{status: http.StatusForbidden, cond: davName("need-privileges"),
		inner: "<D:resource>" + hrefXML(href) + "<D:privilege><D:" + privilege + "/></D:privilege></D:resource>"}
}

// noUIDConflict is the 403 for a UID that another resource has; href may be
// empty.
func noUIDConflict(href string) *davError {
	inner := ""
	if href != "" {
		inner = hrefXML(href)
	}
	return &davError{status: http.StatusForbidden, cond: calName("no-uid-conflict"), inner: inner}
}
