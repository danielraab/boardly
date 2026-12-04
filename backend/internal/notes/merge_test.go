package notes

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const testMarker = "MARK"

func para(text string) Block {
	return Block{Type: BlockParagraph, Content: &[]Inline{{Type: InlineText, Text: &text}}}
}

func task(id string, checked bool, text string, children ...Item) Item {
	it := Item{ID: id, Checked: &checked, Content: []Inline{{Type: InlineText, Text: &text}}}
	if len(children) > 0 {
		it.Children = &Block{Type: BlockList, Style: ListTask, Items: &children}
	}
	return it
}

func bullet(text string) Item {
	return Item{Content: []Inline{{Type: InlineText, Text: &text}}}
}

func list(style string, items ...Item) Block {
	return Block{Type: BlockList, Style: style, Items: &items}
}

func doc(blocks ...Block) Doc { return Doc{V: DocVersion, Blocks: blocks} }

// show renders a document compactly: paragraphs as their text, the marker as
// "!", lists as [item; item], task items as "x text" or "- text" with their ID.
func show(d Doc) string {
	var block func(b Block) string
	var inl = func(c []Inline) string {
		var sb strings.Builder
		for _, in := range c {
			if in.Text != nil {
				sb.WriteString(*in.Text)
			}
		}
		return sb.String()
	}
	block = func(b Block) string {
		switch b.Type {
		case BlockParagraph:
			t := inl(*b.Content)
			if t == testMarker {
				return "!"
			}
			return t
		case BlockList:
			parts := []string{}
			for _, it := range *b.Items {
				s := inl(it.Content)
				if b.Style == ListTask {
					mark := "-"
					if it.Checked != nil && *it.Checked {
						mark = "x"
					}
					s = fmt.Sprintf("%s%s:%s", mark, it.ID, s)
				}
				if it.Children != nil {
					s += block(*it.Children)
				}
				parts = append(parts, s)
			}
			return "[" + strings.Join(parts, "; ") + "]"
		}
		return b.Type
	}
	parts := []string{}
	for _, b := range d.Blocks {
		parts = append(parts, block(b))
	}
	return strings.Join(parts, " | ")
}

func TestMergeDoc(t *testing.T) {
	groceries := list(ListTask, task("e", false, "eggs"), task("m", false, "milk"))
	tests := []struct {
		name              string
		base, theirs, min Doc
		want              string
		conflicts         bool
	}{
		{
			name: "different paragraphs",
			base: doc(para("eggs"), para("milk")), theirs: doc(para("eggs"), para("oat milk")), min: doc(para("6 eggs"), para("milk")),
			want: "6 eggs | oat milk",
		},
		{
			name: "added on each side",
			base: doc(para("eggs")), theirs: doc(para("eggs"), para("bread")), min: doc(para("Monday"), para("eggs")),
			want: "Monday | eggs | bread",
		},
		{
			name: "same change on both sides",
			base: doc(para("milk")), theirs: doc(para("oat milk")), min: doc(para("oat milk")),
			want: "oat milk",
		},
		{
			name: "removed on one side, changed on the other",
			base: doc(para("a"), para("call plumber"), para("z")), theirs: doc(para("a"), para("z")), min: doc(para("a"), para("call plumber at 9"), para("z")),
			want: "a | call plumber at 9 | z",
		},
		{
			name: "changed on one side, removed on the other",
			base: doc(para("a"), para("call plumber"), para("z")), theirs: doc(para("a"), para("call plumber at 9"), para("z")), min: doc(para("a"), para("z")),
			want: "a | call plumber at 9 | z",
		},
		{
			name: "removed on one side only",
			base: doc(para("a"), para("b")), theirs: doc(para("a"), para("b")), min: doc(para("a")),
			want: "a",
		},
		{
			name: "added at the same place",
			base: doc(para("eggs"), para("z")), theirs: doc(para("eggs"), para("theirs"), para("z")), min: doc(para("eggs"), para("mine"), para("z")),
			want: "eggs | theirs | mine | z",
		},
		{
			name: "paragraph changed on both sides",
			base: doc(para("Meet at 8")), theirs: doc(para("Meet at 9")), min: doc(para("Meet at 8:30")),
			want: "Meet at 9 | ! | Meet at 8:30", conflicts: true,
		},
		{
			name: "ticked and edited",
			base: doc(groceries), theirs: doc(list(ListTask, task("e", false, "eggs"), task("m", true, "milk"))),
			min:  doc(list(ListTask, task("e", false, "eggs"), task("m", false, "oat milk"))),
			want: "[-e:eggs; xm:oat milk]",
		},
		{
			name: "different items of one list",
			base: doc(groceries), theirs: doc(list(ListTask, task("e", true, "eggs"), task("m", false, "milk"))),
			min:  doc(list(ListTask, task("e", false, "eggs"), task("m", false, "milk"), task("b", false, "bread"))),
			want: "[xe:eggs; -m:milk; -b:bread]",
		},
		{
			name: "same item changed differently",
			base: doc(groceries), theirs: doc(list(ListTask, task("e", false, "eggs"), task("m", false, "1 l milk"))),
			min:  doc(list(ListTask, task("e", false, "eggs"), task("m", false, "oat milk"))),
			want: "[-e:eggs; -m:1 l milk; -m:oat milk]", conflicts: true,
		},
		{
			name: "ticked on both sides",
			base: doc(groceries), theirs: doc(list(ListTask, task("e", false, "eggs"), task("m", true, "milk"))),
			min:  doc(list(ListTask, task("e", false, "eggs"), task("m", true, "milk"))),
			want: "[-e:eggs; xm:milk]",
		},
		{
			name: "ticked and removed",
			base: doc(groceries), theirs: doc(list(ListTask, task("e", false, "eggs"), task("m", true, "milk"))),
			min:  doc(list(ListTask, task("e", false, "eggs"))),
			want: "[-e:eggs; xm:milk]",
		},
		{
			name:   "nested lists",
			base:   doc(list(ListTask, task("p", false, "party", task("c", false, "cake"), task("d", false, "drinks")))),
			theirs: doc(list(ListTask, task("p", false, "party", task("c", true, "cake"), task("d", false, "drinks")))),
			min:    doc(list(ListTask, task("p", false, "party!", task("c", false, "cake"), task("d", false, "drinks"), task("g", false, "games")))),
			want:   "[-p:party![xc:cake; -d:drinks; -g:games]]",
		},
		{
			name:   "nested lists changed on both sides",
			base:   doc(list(ListTask, task("p", false, "party", task("c", false, "cake"), task("d", false, "drinks")))),
			theirs: doc(list(ListTask, task("p", false, "party", task("c", true, "cake"), task("d", false, "drinks")))),
			min:    doc(list(ListTask, task("p", false, "party", task("c", false, "cake"), task("d", false, "drinks"), task("g", false, "games")))),
			want:   "[-p:party[xc:cake; -d:drinks; -g:games]]",
		},
		{
			name:   "bullet items",
			base:   doc(list(ListBullet, bullet("a"), bullet("b"), bullet("c"))),
			theirs: doc(list(ListBullet, bullet("a"), bullet("B"), bullet("c"))),
			min:    doc(list(ListBullet, bullet("a"), bullet("b"), bullet("c"), bullet("d"))),
			want:   "[a; B; c; d]",
		},
		{
			name: "list against paragraph",
			base: doc(groceries), theirs: doc(para("bought everything")),
			min:  doc(list(ListTask, task("e", true, "eggs"), task("m", false, "milk"))),
			want: "bought everything | ! | [xe:eggs; -m:milk]", conflicts: true,
		},
		{
			name: "empty documents",
			base: doc(), theirs: doc(para("theirs")), min: doc(),
			want: "theirs",
		},
		{
			name: "mine already contains theirs",
			base: doc(para("a"), para("b")), theirs: doc(para("A"), para("b")), min: doc(para("A"), para("B")),
			want: "A | B",
		},
		{
			name:   "attachment and location blocks",
			base:   doc(para("garden")),
			theirs: doc(para("garden"), Block{Type: BlockAttachment, ID: "roses"}),
			min:    doc(para("garden plan")),
			want:   "garden plan | attachment",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, conflicts := MergeDoc(tt.base, tt.theirs, tt.min, testMarker)
			if show(got) != tt.want || conflicts != tt.conflicts {
				t.Errorf("merged = %q, conflicts %v; want %q, %v", show(got), conflicts, tt.want, tt.conflicts)
			}
			// The result is a valid document, and duplicated task IDs are
			// renewed when it is parsed.
			raw, _ := json.Marshal(got)
			parsed, err := ParseDoc(raw)
			if err != nil {
				t.Fatalf("merged document invalid: %v", err)
			}
			ids := taskIDs(parsed)
			seen := map[string]bool{}
			for _, id := range ids {
				if seen[id] {
					t.Errorf("duplicate task ID %q in %q", id, ids)
				}
				seen[id] = true
			}
		})
	}
}

func TestMergeMarkerIsItalic(t *testing.T) {
	got, _ := MergeDoc(doc(para("a")), doc(para("b")), doc(para("c")), MergeMarkerGerman)
	m := got.Blocks[1]
	if m.Type != BlockParagraph || len(*m.Content) != 1 || *(*m.Content)[0].Text != MergeMarkerGerman ||
		len((*m.Content)[0].Marks) != 1 || (*m.Content)[0].Marks[0] != "italic" {
		t.Errorf("marker = %+v", m)
	}
}

func TestLCSLargeDocuments(t *testing.T) {
	var a, b []string
	for i := range 3000 {
		a = append(a, fmt.Sprint(i))
		if i%7 != 0 {
			b = append(b, fmt.Sprint(i))
		}
	}
	match := lcs(a, b)
	n := 0
	for _, j := range match {
		if j >= 0 {
			n++
		}
	}
	if n != len(b) {
		t.Errorf("matched %d, want %d", n, len(b))
	}
}
