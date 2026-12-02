package deps

import (
	"slices"
	"testing"
)

// LX-64: the result contract accepts outside-tree on a site, keeps its code,
// raw operand and decidable-by sources, and a file carrying it never reads
// complete, whatever its admission or trust.
func TestOutsideTreeUnknownContract(t *testing.T) {
	for _, c := range []struct {
		name  string
		state admission
		trust bool
	}{
		{"measured", measured, false},
		{"trusted", unmeasured, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newResult("src/App.java", "java")
			f.addUnknown(Unknown{Code: UnknownOutsideTree, Raw: "com.example.gen.Api", Line: 3,
				DecidableBy: []DecidableBy{DecideToolchain, DecideLockfile}})
			f.finish(c.state, true, c.trust)
			if f.Complete {
				t.Fatalf("outside-tree file reads complete: %+v", f.FileDeps)
			}
			want := Unknown{From: "src/App.java", Code: UnknownOutsideTree, Raw: "com.example.gen.Api", Line: 3,
				DecidableBy: []DecidableBy{DecideLockfile, DecideToolchain}}
			if !slices.ContainsFunc(f.Unknowns, func(u Unknown) bool { return compareUnknowns(u, want) == 0 && u.From == want.From }) {
				t.Fatalf("outside-tree site lost or rewritten: %+v", f.Unknowns)
			}
		})
	}
	if !validUnknownCode(UnknownOutsideTree) || UnknownOutsideTree != "outside-tree" {
		t.Fatalf("outside-tree not in the closed list: %q", UnknownOutsideTree)
	}
}
