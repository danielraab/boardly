package notes

import (
	"errors"
	"strings"
	"testing"
)

func TestParseDescription(t *testing.T) {
	valid := `{"v":1,"blocks":[
		{"type":"heading","level":2,"content":[{"type":"text","text":"Notes"}]},
		{"type":"list","style":"bullet","items":[
			{"content":[{"type":"text","text":"kitchen sink"}],"children":{"type":"list","style":"ordered","items":[{"content":[{"type":"text","text":"a"}]}]}},
			{"content":[{"type":"text","text":"bathroom","marks":["bold"]}]}
		]},
		{"type":"quote","content":[{"type":"link","url":"https://example.org","content":[{"type":"text","text":"x"}]}]},
		{"type":"code","text":"go test"},
		{"type":"divider"}
	]}`
	d, err := ParseDescription([]byte(valid))
	if err != nil || d == nil || len(d.Blocks) != 5 {
		t.Fatalf("valid description = %+v, %v", d, err)
	}

	for name, raw := range map[string]string{
		"task list":   `{"v":1,"blocks":[{"type":"list","style":"task","items":[{"content":[{"type":"text","text":"milk"}]}]}]}`,
		"nested task": `{"v":1,"blocks":[{"type":"list","style":"bullet","items":[{"content":[{"type":"text","text":"a"}],"children":{"type":"list","style":"task","items":[{"content":[{"type":"text","text":"b"}]}]}}]}]}`,
		"attachment":  `{"v":1,"blocks":[{"type":"attachment","id":"abc"}]}`,
		"location":    `{"v":1,"blocks":[{"type":"location","lat":48.2,"lng":16.4}]}`,
		"not a doc":   `{"v":1,"blocks":[{"type":"table"}]}`,
		"too large":   `{"v":1,"blocks":[{"type":"code","text":"` + strings.Repeat("x", MaxDescriptionSize) + `"}]}`,
	} {
		if _, err := ParseDescription([]byte(raw)); !errors.Is(err, ErrInvalidDocument) {
			t.Errorf("%s: err = %v, want ErrInvalidDocument", name, err)
		}
	}

	for name, raw := range map[string]string{
		"no blocks":       `{"v":1,"blocks":[]}`,
		"empty paragraph": `{"v":1,"blocks":[{"type":"paragraph","content":[]}]}`,
		"white space":     `{"v":1,"blocks":[{"type":"paragraph","content":[{"type":"text","text":"  "}]},{"type":"divider"}]}`,
	} {
		if d, err := ParseDescription([]byte(raw)); err != nil || d != nil {
			t.Errorf("%s: = %+v, %v, want no description", name, d, err)
		}
	}
}

func TestNoteContentUnchangedByOptions(t *testing.T) {
	// Notes still allow task lists, attachments, locations and up to
	// MaxDocSize.
	for name, raw := range map[string]string{
		"task list":  `{"v":1,"blocks":[{"type":"list","style":"task","items":[{"id":"t1","checked":false,"content":[{"type":"text","text":"milk"}]}]}]}`,
		"attachment": `{"v":1,"blocks":[{"type":"attachment","id":"abc"}]}`,
		"location":   `{"v":1,"blocks":[{"type":"location","lat":48.2,"lng":16.4}]}`,
		"large":      `{"v":1,"blocks":[{"type":"code","text":"` + strings.Repeat("x", MaxDescriptionSize*2) + `"}]}`,
	} {
		if _, err := ParseDoc([]byte(raw)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
