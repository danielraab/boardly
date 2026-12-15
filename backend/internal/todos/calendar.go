package todos

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"boardly/internal/ical"
)

// A todo's stored calendar data (ical_extra) is one VCALENDAR with the
// master VTODO's properties and sub-components that Boardly doesn't map, the
// override VTODOs, the VTIMEZONEs the client sent and any other component of
// the calendar. Boardly never changes it, apart from the properties that
// would contradict a field changed in Boardly (see extraChange).

// MasterTodo returns the master VTODO of stored calendar data: the VTODO
// without RECURRENCE-ID. It returns nil when there is none.
func MasterTodo(cal *ical.Component) *ical.Component {
	for _, c := range cal.Children {
		if c.Name == "VTODO" && c.Get("RECURRENCE-ID") == nil {
			return c
		}
	}
	return nil
}

// ParseExtra decodes stored calendar data. It returns nil for nil or broken
// data, which a write then replaces.
func ParseExtra(extra *string) *ical.Component {
	if extra == nil {
		return nil
	}
	comps, err := ical.Decode([]byte(*extra))
	if err != nil || len(comps) != 1 || comps[0].Name != "VCALENDAR" {
		return nil
	}
	return comps[0]
}

// IsRecurring reports whether stored calendar data has an RRULE or RDATE on
// its master VTODO.
func IsRecurring(cal *ical.Component) bool {
	if cal == nil {
		return false
	}
	m := MasterTodo(cal)
	return m != nil && (m.Get("RRULE") != nil || m.Get("RDATE") != nil)
}

// extraChange lists which fields of a todo were changed in Boardly.
type extraChange struct {
	description bool
	dueSet      bool
	// done is the new done state when it changed, else nil.
	done *bool
}

func (c extraChange) any() bool { return c.description || c.dueSet || c.done != nil }

// adjustExtra drops the stored properties that contradict a change made in
// Boardly: other forms of the description once it changed, DURATION once a
// due date is set, and STATUS and a contradicting PERCENT-COMPLETE once the
// done state changed. It returns extra unchanged when nothing had to go.
func adjustExtra(extra *string, c extraChange) *string {
	cal := ParseExtra(extra)
	if cal == nil || !c.any() {
		return extra
	}
	m := MasterTodo(cal)
	if m == nil {
		return extra
	}
	changed := false
	if c.description {
		changed = m.Del("X-ALT-DESC") || changed
		changed = m.Del("STYLED-DESCRIPTION") || changed
	}
	if c.dueSet {
		changed = m.Del("DURATION") || changed
	}
	if c.done != nil {
		changed = m.Del("STATUS") || changed
		if p := m.Get("PERCENT-COMPLETE"); p != nil {
			pc, _ := strconv.Atoi(strings.TrimSpace(p.Value))
			if (*c.done && pc < 100) || (!*c.done && pc >= 100) {
				changed = m.Del("PERCENT-COMPLETE") || changed
			}
		}
	}
	if !changed {
		return extra
	}
	s := string(ical.Encode(cal))
	return &s
}

// adjustDoneExtra applies adjustExtra for a done change to the stored data
// of the todos ids, which a cascade set done or open.
func adjustDoneExtra(ctx context.Context, tx *sql.Tx, ids []string, done bool) error {
	for _, id := range ids {
		var extra *string
		if err := tx.QueryRowContext(ctx, `SELECT ical_extra FROM todos WHERE id = ?`, id).Scan(&extra); err != nil {
			return err
		}
		if extra == nil {
			continue
		}
		next := adjustExtra(extra, extraChange{done: &done})
		if next == extra {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE todos SET ical_extra = ? WHERE id = ?`, next, id); err != nil {
			return err
		}
	}
	return nil
}
