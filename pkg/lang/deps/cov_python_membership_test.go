package deps_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// These controls need no frozen corpus: they feed the COV evidence comparison a
// synthetic baseline and a synthetic current read.

func covMembershipUnknown() deps.Unknown {
	return deps.Unknown{From: "src/p/sub/m.py", Code: deps.UnknownMissingConfig,
		DecidableBy: []deps.DecidableBy{deps.DecideConfigFile, deps.DecideDeclaration, deps.DecideToolchain}}
}

func covMembershipFile(complete bool, edges []deps.Edge, unknowns ...deps.Unknown) deps.FileDeps {
	return deps.FileDeps{Path: "src/p/sub/m.py", Measured: true, Complete: complete, Edges: edges, Unknowns: unknowns}
}

var covMembershipConfirmed = map[string]bool{"src/p/sub/m.py": true}

func TestCOVPythonMembershipCountedOnIncompleteFile(t *testing.T) {
	written := []deps.Edge{{From: "src/p/sub/m.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "src/p/a.py", Raw: "p.a", Line: 1}}
	dynamic := deps.Unknown{From: "src/p/sub/m.py", Code: deps.UnknownDynamicImport, Raw: "*", Line: 2}
	baseline := []deps.FileDeps{covMembershipFile(false, written, dynamic)}
	current := []deps.FileDeps{covMembershipFile(false, slices.Clone(written), dynamic, covMembershipUnknown())}
	counted, altered := covPythonEvidenceChanges(baseline, current, covMembershipConfirmed)
	if !slices.Equal(counted, []string{"src/p/sub/m.py"}) || len(altered) != 0 {
		t.Fatalf("counted %v altered %v", counted, altered)
	}
	// An undecided root emits no implied edge: the unknown beside an implied
	// edge on the same file is altered evidence, not the counted transition.
	implied := deps.Edge{From: "src/p/sub/m.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "src/p/__init__.py", Provenance: deps.ProvenanceBuiltin, Implied: true}
	both := []deps.FileDeps{covMembershipFile(false, append(slices.Clone(written), implied), dynamic, covMembershipUnknown())}
	if counted, altered := covPythonEvidenceChanges(baseline, both, covMembershipConfirmed); len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
		t.Fatalf("unknown plus implied: counted %v altered %v", counted, altered)
	}
	// The same unknown already in the baseline, beside a stripped implied edge,
	// is altered evidence too: a re-frozen baseline must not hide the edge.
	base2 := []deps.FileDeps{covMembershipFile(false, slices.Clone(written), dynamic, covMembershipUnknown())}
	if counted, altered := covPythonEvidenceChanges(base2, both, covMembershipConfirmed); len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
		t.Fatalf("baseline unknown plus implied: counted %v altered %v", counted, altered)
	}
	if counted, altered := covPythonEvidenceChanges(baseline, current, nil); len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
		t.Fatalf("unconfirmed file counted %v altered %v", counted, altered)
	}
}

func TestCOVPythonMembershipOnCompleteFileFails(t *testing.T) {
	baseline := []deps.FileDeps{covMembershipFile(true, nil)}
	current := []deps.FileDeps{covMembershipFile(false, nil, covMembershipUnknown())}
	counted, altered := covPythonEvidenceChanges(baseline, current, covMembershipConfirmed)
	if len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
		t.Fatalf("formerly complete file: counted %v altered %v", counted, altered)
	}
}

func TestCOVPythonWrittenEdgeChangeFails(t *testing.T) {
	old := deps.Edge{From: "src/p/sub/m.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "src/p/a.py", Raw: "p.a", Line: 1}
	dynamic := deps.Unknown{From: "src/p/sub/m.py", Code: deps.UnknownDynamicImport, Raw: "*", Line: 2}
	baseline := []deps.FileDeps{covMembershipFile(false, []deps.Edge{old}, dynamic)}
	for name, edges := range map[string][]deps.Edge{
		"dropped":  nil,
		"retarget": {{From: old.From, Kind: old.Kind, Resolution: old.Resolution, To: "src/p/b.py", Raw: old.Raw, Line: old.Line}},
		"added":    {old, {From: old.From, Kind: old.Kind, Resolution: old.Resolution, To: "src/p/c.py", Raw: "p.c", Line: 3}},
	} {
		// With and without the allowed transition beside the change.
		for _, withMembership := range []bool{false, true} {
			unknowns := []deps.Unknown{dynamic}
			if withMembership {
				unknowns = append(unknowns, covMembershipUnknown())
			}
			counted, altered := covPythonEvidenceChanges(baseline, []deps.FileDeps{covMembershipFile(false, edges, unknowns...)}, covMembershipConfirmed)
			if len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
				t.Errorf("%s (membership=%t): counted %v altered %v", name, withMembership, counted, altered)
			}
		}
	}
}

func TestCOVPythonOtherNewUnknownFails(t *testing.T) {
	baseline := []deps.FileDeps{covMembershipFile(false, nil)}
	other := deps.Unknown{From: "src/p/sub/m.py", Code: deps.UnknownMissingConfig, Raw: "p.x", Line: 4}
	counted, altered := covPythonEvidenceChanges(baseline, []deps.FileDeps{covMembershipFile(false, nil, other)}, covMembershipConfirmed)
	if len(counted) != 0 || len(altered) != 1 {
		t.Fatalf("counted %v altered %v", counted, altered)
	}
}

func TestCOVPythonMislabelledImpliedEdgeFails(t *testing.T) {
	dynamic := deps.Unknown{From: "src/p/sub/m.py", Code: deps.UnknownDynamicImport, Raw: "*", Line: 2}
	baseline := []deps.FileDeps{covMembershipFile(false, nil, dynamic)}
	base := deps.Edge{From: "src/p/sub/m.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, Provenance: deps.ProvenanceBuiltin, Implied: true}
	for name, mutate := range map[string]func(*deps.Edge){
		"raw operand":  func(e *deps.Edge) { e.To = "src/p/__init__.py"; e.Raw = "p.a"; e.Line = 1 },
		"not ancestor": func(e *deps.Edge) { e.To = "src/q/__init__.py" },
		"not init":     func(e *deps.Edge) { e.To = "src/p/a.py" },
		"self edge":    func(e *deps.Edge) { e.From, e.To = "src/p/__init__.py", "src/p/__init__.py" },
		"other kind":   func(e *deps.Edge) { e.To = "src/p/__init__.py"; e.Kind = deps.KindInclude },
		"directory":    func(e *deps.Edge) { e.To = "src/p/__init__.py"; e.Resolution = deps.ResolvedDirectory },
		"extension":    func(e *deps.Edge) { e.To = "src/p/__init__.py"; e.Provenance = deps.ProvenanceExtension },
		"version":      func(e *deps.Edge) { e.To = "src/p/__init__.py"; e.Version = "1" },
		"dot segment":  func(e *deps.Edge) { e.To = "src/p/./__init__.py" },
		"dotdot":       func(e *deps.Edge) { e.To = "src/p/sub/../__init__.py" },
		"double slash": func(e *deps.Edge) { e.To = "src/p//__init__.py" },
	} {
		e := base
		mutate(&e)
		counted, altered := covPythonEvidenceChanges(baseline, []deps.FileDeps{covMembershipFile(false, []deps.Edge{e}, dynamic)}, covMembershipConfirmed)
		if len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
			t.Errorf("%s: counted %v altered %v", name, counted, altered)
		}
	}
	// A well-formed implied edge is still left out.
	e := base
	e.To = "src/p/__init__.py"
	if counted, altered := covPythonEvidenceChanges(baseline, []deps.FileDeps{covMembershipFile(false, []deps.Edge{e}, dynamic)}, covMembershipConfirmed); len(counted)+len(altered) != 0 {
		t.Errorf("well-formed implied edge: counted %v altered %v", counted, altered)
	}
}

func TestCOVPythonMembershipUnknownShapeIsExact(t *testing.T) {
	baseline := []deps.FileDeps{covMembershipFile(false, nil)}
	for name, mutate := range map[string]func(*deps.Unknown){
		"wrong source":    func(u *deps.Unknown) { u.From = "src/p/other.py" },
		"empty sources":   func(u *deps.Unknown) { u.DecidableBy = nil },
		"partial sources": func(u *deps.Unknown) { u.DecidableBy = []deps.DecidableBy{deps.DecideConfigFile} },
		"extra source":    func(u *deps.Unknown) { u.DecidableBy = append(u.DecidableBy, deps.DecideLockfile) },
	} {
		u := covMembershipUnknown()
		mutate(&u)
		counted, altered := covPythonEvidenceChanges(baseline, []deps.FileDeps{covMembershipFile(false, nil, u)}, covMembershipConfirmed)
		if len(counted) != 0 || !slices.Equal(altered, []string{"src/p/sub/m.py"}) {
			t.Errorf("%s: counted %v altered %v", name, counted, altered)
		}
	}
	if counted, altered := covPythonEvidenceChanges(baseline, []deps.FileDeps{covMembershipFile(false, nil, covMembershipUnknown())}, covMembershipConfirmed); len(altered) != 0 || len(counted) != 1 {
		t.Errorf("exact unknown: counted %v altered %v", counted, altered)
	}
}

// TestCOVPythonImpliedSelfEdgeOnInitializerFails: an initializer's implied
// edge to itself is not the emitted shape, so the comparer reports it.
func TestCOVPythonImpliedSelfEdgeOnInitializerFails(t *testing.T) {
	const f = "src/p/__init__.py"
	dynamic := deps.Unknown{From: f, Code: deps.UnknownDynamicImport, Raw: "*", Line: 2}
	file := func(edges []deps.Edge) deps.FileDeps {
		return deps.FileDeps{Path: f, Measured: true, Edges: edges, Unknowns: []deps.Unknown{dynamic}}
	}
	self := deps.Edge{From: f, To: f, Kind: deps.KindImport, Resolution: deps.ResolvedFile, Provenance: deps.ProvenanceBuiltin, Implied: true}
	counted, altered := covPythonEvidenceChanges([]deps.FileDeps{file(nil)}, []deps.FileDeps{file([]deps.Edge{self})}, map[string]bool{f: true})
	if len(counted) != 0 || !slices.Equal(altered, []string{f}) {
		t.Fatalf("counted %v altered %v", counted, altered)
	}
}
