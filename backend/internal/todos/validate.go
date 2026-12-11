package todos

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"boardly/internal/notes"
)

// Priorities of a todo.
const (
	PriorityUrgent = "urgent"
	PriorityHigh   = "high"
	PriorityNormal = "normal"
	PriorityLow    = "low"
)

var priorities = map[string]bool{PriorityUrgent: true, PriorityHigh: true, PriorityNormal: true, PriorityLow: true}

// ValidPriority reports whether p is one of the priorities.
func ValidPriority(p string) bool {
	return priorities[p]
}

// Due is a todo's due date: a calendar date, optionally with a wall-clock
// time, optionally in an IANA time zone. A time without a zone is floating.
type Due struct {
	Date     string  `json:"date"`
	Time     *string `json:"time"`
	TimeZone *string `json:"timeZone"`
}

var clockRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// CheckDue returns ErrInvalidTodo unless d is a valid due date. A nil d is
// no due date.
func CheckDue(d *Due) error {
	if d == nil {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, d.Date); err != nil || len(d.Date) != len(time.DateOnly) {
		return ErrInvalidTodo
	}
	if d.Time != nil && !clockRe.MatchString(*d.Time) {
		return ErrInvalidTodo
	}
	if d.TimeZone != nil {
		if d.Time == nil || !validZone(*d.TimeZone) {
			return ErrInvalidTodo
		}
	}
	return nil
}

// validZone reports whether name is an IANA time zone name the server knows.
func validZone(name string) bool {
	if name == "" || name == "Local" || strings.Contains(name, "..") {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}

// ParseDescription validates a description. JSON null, and a document
// without text, are no description; an invalid one returns
// notes.ErrInvalidDocument.
func ParseDescription(raw json.RawMessage) (*notes.Doc, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	return notes.ParseDescription(raw)
}

func normalizeTodoTitle(title string) (string, error) {
	return normalizeTitle(title, MaxTodoTitle, true, ErrInvalidTodo)
}
