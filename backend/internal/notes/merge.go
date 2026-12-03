package notes

import (
	"encoding/json"
	"slices"
)

// MergeDoc merges two documents that were both changed from base: theirs is
// the current content, mine the content of a save made from base (see the
// note-merge spec). Top-level blocks are compared as a whole, and changes of
// different blocks merge; a list changed on both sides is merged by its
// items. Blocks both sides changed differently
// are kept twice: theirs, a paragraph with marker in italics, then mine.
// conflicts reports whether anything was kept twice. Task IDs that end up
// duplicated are renewed when the result is parsed (see normalizeTaskIDs).
func MergeDoc(base, theirs, mine Doc, marker string) (merged Doc, conflicts bool) {
	m := merger{marker: marker}
	blocks := mergeSeq(base.Blocks, mine.Blocks, theirs.Blocks, canonical[Block], m.blocks)
	return Doc{V: DocVersion, Blocks: blocks}, m.conflicts
}

type merger struct {
	marker    string
	conflicts bool
}

// canonical is the JSON form of v, which is deterministic for the document
// types, and serves to compare blocks and items.
func canonical[T any](v T) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // the document types always marshal
	}
	return string(b)
}

func sameSeq[T any](a, b []T) bool {
	return len(a) == len(b) && canonical(a) == canonical(b)
}

// resolve3 picks the result of a part both sides may have changed: the side
// that changed it, or ok false when both changed it differently.
func resolve3[T any](o, m, t T) (T, bool) {
	co, cm, ct := canonical(o), canonical(m), canonical(t)
	switch {
	case cm == co:
		return t, true
	case ct == co, cm == ct:
		return m, true
	}
	var zero T
	return zero, false
}

// chunkMerge resolves one stretch of a sequence that differs between base
// (o), mine (m) and theirs (t).
type chunkMerge[T any] func(o, m, t []T) []T

// hunk is a stretch of base, [s, e), that a side replaced with its elements
// [ss, se). An empty stretch is an insertion before base element s.
type hunk struct {
	s, e, ss, se int
	mine         bool
}

// hunks lists where side differs from base: unmatched stretches, and single
// elements matched by key whose content changed.
func hunks[T any](base, side []T, match []int, mine bool) []hunk {
	var hs []hunk
	i, j := 0, 0
	for {
		k := i
		for k < len(base) && match[k] < 0 {
			k++
		}
		end := len(side)
		if k < len(base) {
			end = match[k]
		}
		if k > i || end > j {
			hs = append(hs, hunk{s: i, e: k, ss: j, se: end, mine: mine})
		}
		if k == len(base) {
			return hs
		}
		if canonical(base[k]) != canonical(side[end]) {
			hs = append(hs, hunk{s: k, e: k + 1, ss: end, se: end + 1, mine: mine})
		}
		i, j = k+1, end+1
	}
}

// overlaps reports whether two changes of base touch the same elements, or
// insert at the same place.
func overlaps(s1, e1, s2, e2 int) bool {
	switch {
	case s1 == e1 && s2 == e2:
		return s1 == s2
	case s1 == e1:
		return s2 < s1 && s1 < e2
	case s2 == e2:
		return s1 < s2 && s2 < e1
	}
	return s1 < e2 && s2 < e1
}

// mergeSeq merges the sequences mine and theirs, both changed from base.
// Elements are matched by key. Changes of one side that don't overlap a
// change of the other are applied; overlapping changes are passed to
// resolve as the stretch of base they cover and what each side made of it.
func mergeSeq[T any](base, mine, theirs []T, key func(T) string, resolve chunkMerge[T]) []T {
	keys := func(s []T) []string {
		out := make([]string, len(s))
		for i, v := range s {
			out[i] = key(v)
		}
		return out
	}
	kb := keys(base)
	all := append(hunks(base, theirs, lcs(kb, keys(theirs)), false), hunks(base, mine, lcs(kb, keys(mine)), true)...)
	// By position; insertions before replacements at the same place, and
	// theirs before mine.
	slices.SortStableFunc(all, func(a, b hunk) int {
		switch {
		case a.s != b.s:
			return a.s - b.s
		case (a.e == a.s) != (b.e == b.s):
			if a.e == a.s {
				return -1
			}
			return 1
		case a.mine != b.mine:
			if b.mine {
				return -1
			}
			return 1
		}
		return 0
	})

	// segment is what side made of base[s:e], given its hunks there.
	segment := func(side []T, hs []hunk, s, e int) []T {
		out, p := []T{}, s
		for _, h := range hs {
			out = append(out, base[p:h.s]...)
			out = append(out, side[h.ss:h.se]...)
			p = h.e
		}
		return append(out, base[p:e]...)
	}

	out, pos := []T{}, 0
	for g := 0; g < len(all); {
		s, e := all[g].s, all[g].e
		end := g + 1
		for end < len(all) && overlaps(s, e, all[end].s, all[end].e) {
			s, e = min(s, all[end].s), max(e, all[end].e)
			end++
		}
		var mh, th []hunk
		for _, h := range all[g:end] {
			if h.mine {
				mh = append(mh, h)
			} else {
				th = append(th, h)
			}
		}
		out = append(out, base[pos:s]...)
		out = append(out, resolve(base[s:e], segment(mine, mh, s, e), segment(theirs, th, s, e))...)
		pos, g = e, end
	}
	return append(out, base[pos:]...)
}

// lcs matches a and b by a longest common subsequence and returns, for each
// index of a, the matched index of b or -1. A common prefix and suffix are
// matched directly, so typical edits only compare the part in between.
func lcs(a, b []string) []int {
	match := make([]int, len(a))
	for i := range match {
		match[i] = -1
	}
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		match[pre] = pre
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		match[len(a)-1-suf] = len(b) - 1 - suf
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	n, m := len(ma), len(mb)
	if n == 0 || m == 0 {
		return match
	}
	// length[i][j] is the LCS length of ma[i:] and mb[j:].
	length := make([][]int32, n+1)
	for i := range length {
		length[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if ma[i] == mb[j] {
				length[i][j] = length[i+1][j+1] + 1
			} else {
				length[i][j] = max(length[i+1][j], length[i][j+1])
			}
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case ma[i] == mb[j]:
			match[pre+i] = pre + j
			i, j = i+1, j+1
		case length[i+1][j] >= length[i][j+1]:
			i++
		default:
			j++
		}
	}
	return match
}

// resolveCommon handles the cases every stretch shares: one side changed it,
// both changed it the same way, both only added, or one removed what the
// other changed. ok is false when both changed it differently.
func resolveCommon[T any](o, m, t []T) ([]T, bool) {
	switch {
	case sameSeq(m, o):
		return t, true
	case sameSeq(t, o), sameSeq(m, t):
		return m, true
	case len(o) == 0:
		return append(slices.Clone(t), m...), true
	case len(m) == 0:
		return t, true
	case len(t) == 0:
		return m, true
	}
	return nil, false
}

func (mg *merger) blocks(o, m, t []Block) []Block {
	if out, ok := resolveCommon(o, m, t); ok {
		return out
	}
	if len(o) == 1 && len(m) == 1 && len(t) == 1 && sameList(&o[0], &m[0], &t[0]) {
		return []Block{mg.list(o[0], m[0], t[0])}
	}
	if len(o) > 1 && len(m) == len(o) && len(t) == len(o) {
		// The same number of blocks on every side: merge them one by one.
		out := []Block{}
		for i := range o {
			out = append(out, mg.blocks(o[i:i+1], m[i:i+1], t[i:i+1])...)
		}
		return out
	}
	mg.conflicts = true
	text := mg.marker
	markerBlock := Block{Type: BlockParagraph, Content: &[]Inline{{Type: InlineText, Text: &text, Marks: []string{"italic"}}}}
	out := slices.Clone(t)
	out = append(out, markerBlock)
	return append(out, m...)
}

// sameList reports whether the blocks are lists of one style, so that they
// can be merged by items.
func sameList(o, m, t *Block) bool {
	return o.Type == BlockList && m.Type == BlockList && t.Type == BlockList &&
		o.Style == m.Style && o.Style == t.Style && o.Items != nil && m.Items != nil && t.Items != nil
}

// list merges a list both sides changed: task items are matched by their ID,
// other items by being equal.
func (mg *merger) list(o, m, t Block) Block {
	key := canonical[Item]
	if o.Style == ListTask {
		key = func(it Item) string {
			if it.ID == "" {
				return canonical(it)
			}
			return "id:" + it.ID
		}
	}
	items := mergeSeq(*o.Items, *m.Items, *t.Items, key, mg.items)
	out := m
	out.Items = &items
	return out
}

func (mg *merger) items(o, m, t []Item) []Item {
	if out, ok := resolveCommon(o, m, t); ok {
		return out
	}
	if len(o) == 1 && len(m) == 1 && len(t) == 1 {
		if it, ok := mg.item(o[0], m[0], t[0]); ok {
			return []Item{it}
		}
	} else if len(o) > 1 && len(m) == len(o) && len(t) == len(o) {
		out := []Item{}
		for i := range o {
			out = append(out, mg.items(o[i:i+1], m[i:i+1], t[i:i+1])...)
		}
		return out
	}
	// Both changed the same items differently: keep both, theirs first. The
	// copies of mine lose their task IDs when the result is parsed, because
	// theirs come first.
	mg.conflicts = true
	return append(slices.Clone(t), m...)
}

// item merges one item both sides changed, part by part. ok is false when
// both changed its text, or its nested list in a way that can't be merged.
func (mg *merger) item(o, m, t Item) (Item, bool) {
	out := m
	checked, ok := resolve3(o.Checked, m.Checked, t.Checked)
	if !ok {
		checked = m.Checked // both set a state; only true and false exist
	}
	out.Checked = checked
	content, ok := resolve3(o.Content, m.Content, t.Content)
	if !ok {
		return Item{}, false
	}
	out.Content = content
	if children, ok := resolve3(o.Children, m.Children, t.Children); ok {
		out.Children = children
	} else if o.Children != nil && m.Children != nil && t.Children != nil && sameList(o.Children, m.Children, t.Children) {
		merged := mg.list(*o.Children, *m.Children, *t.Children)
		out.Children = &merged
	} else {
		return Item{}, false
	}
	return out, true
}
