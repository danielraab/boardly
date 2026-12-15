package caldav

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"boardly/internal/ical"
	"boardly/internal/notes"
	"boardly/internal/todos"
)

// mappedJournal are the VJOURNAL properties Boardly maps to a note's fields
// or generates. They aren't stored as received. LOCATION is mapped only with
// GEO (see parseJournal).
var mappedJournal = map[string]bool{
	"UID": true, "SUMMARY": true, "DESCRIPTION": true, "COLOR": true, "X-BOARDLY-PINNED": true,
	"DTSTART": true, "GEO": true, "DTSTAMP": true, "LAST-MODIFIED": true, "CREATED": true, "SEQUENCE": true,
}

// parseJournal reads a PUT body: one VCALENDAR with VJOURNALs of one UID (one
// master and any overrides), VTIMEZONEs and X- components. Errors are
// *davError preconditions.
func parseJournal(body []byte) (notes.DavNoteInput, error) {
	comps, err := ical.Decode(body)
	if err != nil || len(comps) != 1 || comps[0].Name != "VCALENDAR" {
		return notes.DavNoteInput{}, errValidCalendarData
	}
	cal := comps[0]
	var master *ical.Component
	var overrides, timezones, others []*ical.Component
	uid := ""
	for _, c := range cal.Children {
		switch {
		case c.Name == "VJOURNAL":
			p := c.Get("UID")
			if p == nil || strings.TrimSpace(p.Value) == "" {
				return notes.DavNoteInput{}, errValidObject
			}
			v := ical.UnescapeText(strings.TrimSpace(p.Value))
			if uid != "" && v != uid {
				return notes.DavNoteInput{}, errValidObject
			}
			uid = v
			if c.Get("RECURRENCE-ID") != nil {
				overrides = append(overrides, c)
			} else if master != nil {
				return notes.DavNoteInput{}, errValidObject
			} else {
				master = c
			}
		case c.Name == "VTIMEZONE":
			timezones = append(timezones, c)
		case strings.HasPrefix(c.Name, "X-"):
			others = append(others, c)
		default:
			return notes.DavNoteInput{}, errSupportedComponent
		}
	}
	if master == nil {
		return notes.DavNoteInput{}, errValidObject
	}
	in := notes.DavNoteInput{UID: uid}
	extraMaster := &ical.Component{Name: "VJOURNAL"}
	var label *string
	var locationProp *ical.Prop
	for _, p := range master.Props {
		switch p.Name {
		case "SUMMARY":
			t := strings.Join(strings.Fields(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(p.Text())), " ")
			if utf8.RuneCountInString(t) > notes.MaxNoteTitle {
				return notes.DavNoteInput{}, errValidObject
			}
			if t != "" {
				in.Title = &t
			}
		case "DESCRIPTION":
			d := p.Text()
			in.Description = &d
		case "COLOR":
			if c, ok := noteColor(p.Text()); ok {
				in.Color = &c
			} else {
				in.KeepColor = true
			}
		case "X-BOARDLY-PINNED":
			switch strings.ToUpper(strings.TrimSpace(p.Value)) {
			case "TRUE":
				in.Pinned = new(bool)
				*in.Pinned = true
			case "FALSE":
				in.Pinned = new(bool)
			}
		case "DTSTART":
			due, err := parseDue(p, cal)
			if err != nil {
				return notes.DavNoteInput{}, errValidObject
			}
			in.Journal = journalOf(due)
		case "GEO":
			loc, err := parseGeo(p.Value)
			if err != nil {
				return notes.DavNoteInput{}, errValidObject
			}
			in.Location = loc
		case "LOCATION":
			v := strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(p.Text()))
			label = &v
			pp := p
			locationProp = &pp
		default:
			if !mappedJournal[p.Name] {
				extraMaster.Add(p)
			}
		}
	}
	if in.Location != nil {
		if label != nil && *label != "" {
			l := *label
			if utf8.RuneCountInString(l) > notes.MaxLocationLabel {
				l = strings.TrimSpace(string([]rune(l)[:notes.MaxLocationLabel]))
			}
			in.Location.Label = &l
		}
	} else if locationProp != nil {
		// LOCATION without GEO is kept as received.
		extraMaster.Add(*locationProp)
	}
	extraMaster.Children = master.Children
	extra := &ical.Component{Name: "VCALENDAR"}
	for _, p := range cal.Props {
		if p.Name != "VERSION" && p.Name != "PRODID" {
			extra.Add(p)
		}
	}
	extra.Children = append(extra.Children, extraMaster)
	extra.Children = append(extra.Children, overrides...)
	extra.Children = append(extra.Children, timezones...)
	extra.Children = append(extra.Children, others...)
	if len(extra.Props) > 0 || len(extraMaster.Props) > 0 || len(extra.Children) > 1 || len(extraMaster.Children) > 0 {
		s := string(ical.Encode(extra))
		in.Extra = &s
	}
	return in, nil
}

// parseGeo reads GEO as "<lat>;<lng>", rounded to 6 decimals.
func parseGeo(v string) (*notes.Block, error) {
	latS, lngS, ok := strings.Cut(strings.TrimSpace(v), ";")
	if !ok {
		return nil, errValidObject
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(latS), 64)
	lng, err2 := strconv.ParseFloat(strings.TrimSpace(lngS), 64)
	if err1 != nil || err2 != nil || !notes.ValidLatLng(lat, lng) {
		return nil, errValidObject
	}
	lat, lng = notes.RoundCoordinate(lat), notes.RoundCoordinate(lng)
	return &notes.Block{Type: notes.BlockLocation, Lat: &lat, Lng: &lng}, nil
}

func journalOf(d *todos.Due) *notes.JournalStart {
	if d == nil {
		return nil
	}
	return &notes.JournalStart{Date: d.Date, Time: d.Time, TimeZone: d.TimeZone}
}

// noteColor reads a COLOR: a note colour's name, any other CSS colour name,
// or a hex value, as the closest note colour.
func noteColor(v string) (string, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "gray" {
		v = "grey"
	}
	if _, ok := colorHex[v]; ok {
		return v, true
	}
	if hex, ok := cssColors[v]; ok {
		v = hex
	}
	return closestColor(v)
}

// renderJournal writes a note as one VCALENDAR for the viewer: its mapped
// properties merged into the stored master VJOURNAL, the stored overrides, a
// VTIMEZONE for every TZID used, and the stored components.
func renderJournal(n notes.DavNote, origin string) []byte {
	return ical.Encode(journalCalendar(n, origin))
}

func journalCalendar(n notes.DavNote, origin string) *ical.Component {
	stored := todos.ParseExtra(n.ICalExtra)
	cal := &ical.Component{Name: "VCALENDAR"}
	cal.Add(ical.Prop{Name: "VERSION", Value: "2.0"})
	cal.Add(ical.Prop{Name: "PRODID", Value: ical.EscapeText(ProdID)})
	var storedMaster *ical.Component
	var rest []*ical.Component
	if stored != nil {
		for _, p := range stored.Props {
			cal.Add(p)
		}
		for _, c := range stored.Children {
			if c.Name == "VJOURNAL" && c.Get("RECURRENCE-ID") == nil && storedMaster == nil {
				storedMaster = c
				continue
			}
			if c.Name != "VTIMEZONE" {
				rest = append(rest, c)
			}
		}
	}

	m := &ical.Component{Name: "VJOURNAL"}
	stamp := n.UpdatedAt.UTC().Format(utcFormat)
	m.Add(ical.Prop{Name: "UID", Value: ical.EscapeText(n.UID)})
	m.Add(ical.Prop{Name: "DTSTAMP", Value: stamp})
	m.Add(ical.Prop{Name: "CREATED", Value: n.CreatedAt.UTC().Format(utcFormat)})
	m.Add(ical.Prop{Name: "LAST-MODIFIED", Value: stamp})
	m.Add(ical.Prop{Name: "SEQUENCE", Value: strconv.Itoa(max(n.Version-1, 0))})
	if n.Title != nil {
		m.SetText("SUMMARY", *n.Title)
	}
	desc, loc := notes.DavDescription(n.Note, origin)
	if desc != "" {
		m.SetText("DESCRIPTION", desc)
	}
	if n.Color != nil {
		m.Add(ical.Prop{Name: "COLOR", Value: *n.Color})
	}
	pinned := "FALSE"
	if n.Pinned {
		pinned = "TRUE"
	}
	m.Add(ical.Prop{Name: "X-BOARDLY-PINNED", Value: pinned})
	zones := map[string]int{}
	if j := n.Journal; j != nil {
		p := dueProp(todos.Due{Date: j.Date, Time: j.Time, TimeZone: j.TimeZone}, zones)
		p.Name = "DTSTART"
		m.Add(p)
	}
	if loc != nil && loc.Lat != nil && loc.Lng != nil {
		m.Add(ical.Prop{Name: "GEO", Value: notes.FormatCoordinate(*loc.Lat) + ";" + notes.FormatCoordinate(*loc.Lng)})
		if loc.Label != nil {
			m.SetText("LOCATION", *loc.Label)
		}
	}
	if storedMaster != nil {
		for _, p := range storedMaster.Props {
			if mappedJournal[p.Name] || (p.Name == "LOCATION" && loc != nil) {
				continue
			}
			m.Add(p)
		}
		m.Children = storedMaster.Children
	}
	addTimezones(cal, stored, m, rest, zones)
	cal.Children = append(cal.Children, m)
	cal.Children = append(cal.Children, rest...)
	return cal
}

// cssColors are the CSS named colours, for COLOR values that aren't note
// colours.
var cssColors = map[string]string{
	"aliceblue": "#f0f8ff", "antiquewhite": "#faebd7", "aqua": "#00ffff", "aquamarine": "#7fffd4", "azure": "#f0ffff",
	"beige": "#f5f5dc", "bisque": "#ffe4c4", "black": "#000000", "blanchedalmond": "#ffebcd", "blue": "#0000ff",
	"blueviolet": "#8a2be2", "brown": "#a52a2a", "burlywood": "#deb887", "cadetblue": "#5f9ea0", "chartreuse": "#7fff00",
	"chocolate": "#d2691e", "coral": "#ff7f50", "cornflowerblue": "#6495ed", "cornsilk": "#fff8dc", "crimson": "#dc143c",
	"cyan": "#00ffff", "darkblue": "#00008b", "darkcyan": "#008b8b", "darkgoldenrod": "#b8860b", "darkgray": "#a9a9a9",
	"darkgreen": "#006400", "darkgrey": "#a9a9a9", "darkkhaki": "#bdb76b", "darkmagenta": "#8b008b", "darkolivegreen": "#556b2f",
	"darkorange": "#ff8c00", "darkorchid": "#9932cc", "darkred": "#8b0000", "darksalmon": "#e9967a", "darkseagreen": "#8fbc8f",
	"darkslateblue": "#483d8b", "darkslategray": "#2f4f4f", "darkslategrey": "#2f4f4f", "darkturquoise": "#00ced1", "darkviolet": "#9400d3",
	"deeppink": "#ff1493", "deepskyblue": "#00bfff", "dimgray": "#696969", "dimgrey": "#696969", "dodgerblue": "#1e90ff",
	"firebrick": "#b22222", "floralwhite": "#fffaf0", "forestgreen": "#228b22", "fuchsia": "#ff00ff", "gainsboro": "#dcdcdc",
	"ghostwhite": "#f8f8ff", "gold": "#ffd700", "goldenrod": "#daa520", "gray": "#808080", "green": "#008000",
	"greenyellow": "#adff2f", "grey": "#808080", "honeydew": "#f0fff0", "hotpink": "#ff69b4", "indianred": "#cd5c5c",
	"indigo": "#4b0082", "ivory": "#fffff0", "khaki": "#f0e68c", "lavender": "#e6e6fa", "lavenderblush": "#fff0f5",
	"lawngreen": "#7cfc00", "lemonchiffon": "#fffacd", "lightblue": "#add8e6", "lightcoral": "#f08080", "lightcyan": "#e0ffff",
	"lightgoldenrodyellow": "#fafad2", "lightgray": "#d3d3d3", "lightgreen": "#90ee90", "lightgrey": "#d3d3d3", "lightpink": "#ffb6c1",
	"lightsalmon": "#ffa07a", "lightseagreen": "#20b2aa", "lightskyblue": "#87cefa", "lightslategray": "#778899", "lightslategrey": "#778899",
	"lightsteelblue": "#b0c4de", "lightyellow": "#ffffe0", "lime": "#00ff00", "limegreen": "#32cd32", "linen": "#faf0e6",
	"magenta": "#ff00ff", "maroon": "#800000", "mediumaquamarine": "#66cdaa", "mediumblue": "#0000cd", "mediumorchid": "#ba55d3",
	"mediumpurple": "#9370db", "mediumseagreen": "#3cb371", "mediumslateblue": "#7b68ee", "mediumspringgreen": "#00fa9a", "mediumturquoise": "#48d1cc",
	"mediumvioletred": "#c71585", "midnightblue": "#191970", "mintcream": "#f5fffa", "mistyrose": "#ffe4e1", "moccasin": "#ffe4b5",
	"navajowhite": "#ffdead", "navy": "#000080", "oldlace": "#fdf5e6", "olive": "#808000", "olivedrab": "#6b8e23",
	"orange": "#ffa500", "orangered": "#ff4500", "orchid": "#da70d6", "palegoldenrod": "#eee8aa", "palegreen": "#98fb98",
	"paleturquoise": "#afeeee", "palevioletred": "#db7093", "papayawhip": "#ffefd5", "peachpuff": "#ffdab9", "peru": "#cd853f",
	"pink": "#ffc0cb", "plum": "#dda0dd", "powderblue": "#b0e0e6", "purple": "#800080", "rebeccapurple": "#663399",
	"red": "#ff0000", "rosybrown": "#bc8f8f", "royalblue": "#4169e1", "saddlebrown": "#8b4513", "salmon": "#fa8072",
	"sandybrown": "#f4a460", "seagreen": "#2e8b57", "seashell": "#fff5ee", "sienna": "#a0522d", "silver": "#c0c0c0",
	"skyblue": "#87ceeb", "slateblue": "#6a5acd", "slategray": "#708090", "slategrey": "#708090", "snow": "#fffafa",
	"springgreen": "#00ff7f", "steelblue": "#4682b4", "tan": "#d2b48c", "teal": "#008080", "thistle": "#d8bfd8",
	"tomato": "#ff6347", "turquoise": "#40e0d0", "violet": "#ee82ee", "wheat": "#f5deb3", "white": "#ffffff",
	"whitesmoke": "#f5f5f5", "yellow": "#ffff00", "yellowgreen": "#9acd32",
}
