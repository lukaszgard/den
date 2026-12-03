package secrets

import (
	"slices"
	"strconv"
	"strings"
)

// Change is how a field of one version of a secret differs from the base
// version: another git branch's file against the base branch's.
type Change int

const (
	Same    Change = iota // in both, with the same value
	Added                 // only in the version shown
	Changed               // in both, with another value
	Removed               // only in the base; its value is the base's
)

// Mark is how one field of Diff's result differs from the base. Was is the
// base's value of a Changed field, so old and new can be shown side by
// side; it is as secret as the field's own value.
type Mark struct {
	Change Change
	Was    string
}

// Diff lays branch out against base: every field of branch in its own
// order, marked, and each field only base has inserted where it stood, so
// a tree view keeps it under its parent keys. Fields are matched by their
// path, never by value, and nothing here logs a value.
func Diff(base, branch []Field) ([]Field, []Mark) {
	inBase := make(map[string]int, len(base))
	for i, f := range base {
		inBase[pathID(f)] = i
	}
	inBranch := make(map[string]int, len(branch))
	for i, f := range branch {
		inBranch[pathID(f)] = i
	}

	// Each removed field goes after the field it followed in base (kept or
	// removed itself), or before the one it preceded when it was the first
	// of its parent; that keeps it among its siblings.
	afterKept := map[int][]int{}
	beforeKept := map[int][]int{}
	afterRemoved := map[int][]int{}
	var atStart []int
	for j, f := range base {
		if _, kept := inBranch[pathID(f)]; kept {
			continue
		}
		parent := f.Segments()[:len(f.Segments())-1]
		s, found := diffSpot{}, false
		for k := j - 1; k >= 0 && !found; k-- {
			if under(base[k], parent) {
				s, found = spotAfter(base[k], k, inBranch), true
			}
		}
		for k := j + 1; k < len(base) && !found; k++ {
			if under(base[k], parent) {
				if b, kept := inBranch[pathID(base[k])]; kept {
					s, found = diffSpot{before: true, at: b}, true
				}
			}
		}
		if !found && j > 0 {
			s, found = spotAfter(base[j-1], j-1, inBranch), true
		}
		switch {
		case !found:
			atStart = append(atStart, j)
		case s.removed:
			afterRemoved[s.at] = append(afterRemoved[s.at], j)
		case !s.before:
			// Past the rest of the anchor's own subtree, so a sibling group
			// the branch added to stays in one piece.
			at := s.at
			for at+1 < len(branch) && sharesChild(branch[s.at], branch[at+1], len(parent)) {
				at++
			}
			afterKept[at] = append(afterKept[at], j)
		default:
			beforeKept[s.at] = append(beforeKept[s.at], j)
		}
	}

	out := make([]Field, 0, len(branch)+len(base))
	marks := make([]Mark, 0, cap(out))
	var emitRemoved func(j int)
	emitRemoved = func(j int) {
		out, marks = append(out, base[j]), append(marks, Mark{Change: Removed})
		for _, k := range afterRemoved[j] {
			emitRemoved(k)
		}
	}
	for _, j := range atStart {
		emitRemoved(j)
	}
	for i, f := range branch {
		for _, j := range beforeKept[i] {
			emitRemoved(j)
		}
		mk := Mark{Change: Added}
		if j, ok := inBase[pathID(f)]; ok {
			mk.Change = Same
			if base[j].Value != f.Value {
				mk = Mark{Change: Changed, Was: base[j].Value}
			}
		}
		out, marks = append(out, f), append(marks, mk)
		for _, j := range afterKept[i] {
			emitRemoved(j)
		}
	}
	return out, marks
}

// diffSpot is where Diff puts a removed field: after (or before) the
// branch's field at, or after the removed base field at.
type diffSpot struct {
	removed bool // at is a base index of a removed field; else a branch index
	before  bool
	at      int
}

// spotAfter is the spot after base field f (base index k): after f itself
// when the branch kept it, else after f among the removed.
func spotAfter(f Field, k int, inBranch map[string]int) diffSpot {
	if b, kept := inBranch[pathID(f)]; kept {
		return diffSpot{at: b}
	}
	return diffSpot{removed: true, at: k}
}

// under reports whether f sits inside the subtree at parent.
func under(f Field, parent []PathSeg) bool {
	segs := f.Segments()
	return len(segs) > len(parent) && slices.Equal(segs[:len(parent)], parent)
}

// sharesChild reports whether a and b sit in the same child subtree of a
// parent depth segments deep.
func sharesChild(a, b Field, depth int) bool {
	sa, sb := a.Segments(), b.Segments()
	return len(sa) > depth+1 && len(sb) > depth+1 && slices.Equal(sa[:depth+1], sb[:depth+1])
}

// pathID identifies a field by its path: a key "a.b" and a → b differ.
func pathID(f Field) string {
	var b strings.Builder
	for _, s := range f.Segments() {
		if s.IsIndex {
			b.WriteString("\x00[" + strconv.Itoa(s.Index))
		} else {
			b.WriteString("\x00." + s.Key)
		}
	}
	return b.String()
}
