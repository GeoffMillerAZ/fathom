package extractor

import "github.com/geoffmilleraz/fathom/internal/extractor/tsengine"

// keepPythonAttributeCalls gives the calls of a dropped class attribute to the
// member kept under its name (LP2-239). Only a statement with an annotation and
// a value (@member.annotated) whose nearest scope is a class moves. all holds
// the definitions before the member pass and kept those after it.
func keepPythonAttributeCalls(matches []tsengine.Match, all, kept []*tsDef, attaches []tsCallAttach) {
	annotated := map[[2]uint32]bool{}
	for _, m := range matches {
		for _, c := range m.Captures {
			if c.Name == "member.annotated" {
				annotated[[2]uint32{c.Node.StartByte, c.Node.EndByte}] = true
			}
		}
	}
	scope := func(d *tsDef) *tsDef {
		for p := d.parent; p >= 0; p = all[p].parent {
			if all[p].container || all[p].callable {
				return all[p]
			}
		}
		return nil
	}
	survives := make(map[*tsDef]bool, len(kept))
	for _, d := range kept {
		survives[d] = true
	}
	for _, d := range all {
		if survives[d] || !annotated[[2]uint32{d.start, d.end}] {
			continue
		}
		class := scope(d)
		if class == nil || !class.container {
			continue
		}
		for _, k := range kept {
			// A self attribute's nearest scope is a method of the class.
			owner := scope(k)
			for owner != nil && !owner.container {
				owner = scope(owner)
			}
			if k.name != d.name || owner != class {
				continue
			}
			for i := range attaches {
				if a := &attaches[i]; a.toStart == d.start && a.toEnd == d.end {
					a.toStart, a.toEnd, a.toName = k.start, k.end, k.name
				}
			}
			break
		}
	}
}
