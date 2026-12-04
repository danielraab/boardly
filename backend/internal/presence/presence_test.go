package presence

import (
	"slices"
	"testing"
	"time"
)

func TestRegistry(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	r := New(func() time.Time { return now })

	if got := r.Record("n", "a", "Ann"); len(got) != 0 {
		t.Errorf("alone = %q", got)
	}
	now = now.Add(time.Second)
	r.Record("n", "c", "Carl")
	if got := r.Record("n", "b", "Ann"); !slices.Equal(got, []string{"Ann", "Carl"}) {
		t.Errorf("others of b = %q, want in recording order", got)
	}
	if got := r.Record("other", "x", "Ann"); len(got) != 0 {
		t.Errorf("other note = %q", got)
	}

	// a and b are renewed, c not: 30 s after its record c still counts,
	// after 31 s it doesn't.
	now = now.Add(29 * time.Second)
	r.Record("n", "b", "Ann")
	now = now.Add(time.Second)
	if got := r.Record("n", "a", "Ann"); !slices.Equal(got, []string{"Carl", "Ann"}) {
		t.Errorf("at 30 s = %q", got)
	}
	now = now.Add(time.Second)
	if got := r.Record("n", "a", "Ann"); !slices.Equal(got, []string{"Ann"}) {
		t.Errorf("after 31 s = %q, want only b", got)
	}

	r.Remove("n", "b")
	if got := r.Record("n", "a", "Ann"); len(got) != 0 {
		t.Errorf("after remove = %q", got)
	}
	r.Remove("n", "unknown")
	r.Remove("unknown", "a")
}
