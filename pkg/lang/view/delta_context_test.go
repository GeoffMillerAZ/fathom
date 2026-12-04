package view_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestDeltaContextSameIdentity(t *testing.T) {
	cases := []struct {
		label, before, after, name string
	}{
		{"implicit repeat", "package p\nconst (\n A int = iota\n B\n)\n",
			"package p\nconst (\n A int64 = iota\n B\n)\n", "B"},
		{"implicit repeat with a logical line directive",
			"package p\nconst (\n A = iota\n//line generated.go:500\n B\n)\n",
			"package p\nconst (\n A = 1 + iota\n//line other.go:100\n B\n)\n", "B"},
		{"explicit grouped iota", "package p\nconst (\n A = iota\n)\n",
			"package p\nconst (\n Z = 0\n A = iota\n)\n", "A"},
		{"embed operand", "package p\nimport _ \"embed\"\n//go:embed a.txt\nvar X string\n",
			"package p\nimport _ \"embed\"\n//go:embed b.txt\nvar X string\n", "X"},
		{"linkname target", "package p\nimport _ \"unsafe\"\n//go:linkname X other.a\nfunc X() {}\n",
			"package p\nimport _ \"unsafe\"\n//go:linkname X other.b\nfunc X() {}\n", "X"},
		{"file build constraint", "//go:build linux\n\npackage p\nfunc X() {}\n",
			"//go:build darwin\n\npackage p\nfunc X() {}\n", "X"},
		{"cgo preamble", "package p\n/* int n; */\nimport \"C\"\nfunc X() {}\n",
			"package p\n/* long n; */\nimport \"C\"\nfunc X() {}\n", "X"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			doc := readGoDelta(t, tc.before, tc.after)
			for _, e := range doc.Entries {
				if e.Identity.Name != tc.name {
					continue
				}
				if e.Kind != "changed" || e.Before == nil || e.After == nil ||
					e.Before.ContextFingerprint == "" || e.After.ContextFingerprint == "" ||
					e.Before.ContextFingerprint == e.After.ContextFingerprint ||
					e.Before.BodyFingerprint != e.After.BodyFingerprint ||
					e.Before.SignatureFingerprint != e.After.SignatureFingerprint {
					t.Fatalf("wrong context-only change for %s: %+v", tc.name, e)
				}
				return
			}
			t.Fatalf("lost context-only change for %s: %+v", tc.name, doc)
		})
	}
}

func TestDeltaContextKindBoundary(t *testing.T) {
	doc := readGoDelta(t, "package p\nvar F = 1\n", "package p\nconst F = 1\n")
	if len(doc.Entries) != 2 {
		t.Fatalf("expected two exact occurrence records: %+v", doc)
	}
	for _, entry := range doc.Entries {
		switch entry.Identity.Kind {
		case "GoVar":
			if entry.Kind != "removed" || entry.Before == nil || entry.After != nil || entry.Identity.Occurrence != 1 {
				t.Fatalf("variable identity was paired across a kind change: %+v", entry)
			}
		case "GoConst":
			if entry.Kind != "added" || entry.Before != nil || entry.After == nil || entry.Identity.Occurrence != 1 {
				t.Fatalf("constant identity was paired across a kind change: %+v", entry)
			}
		default:
			t.Fatalf("unexpected identity: %+v", entry)
		}
	}
}

func TestDeltaContextOneSidedAndOrdinals(t *testing.T) {
	const plain = "package p\nconst (A = 3; B)\n"
	const shifted = "package p\n// ordinary\nconst (A = 3; B)\n"
	if doc := readGoDelta(t, plain, shifted); len(doc.Entries) != 0 || len(doc.Residuals) != 0 {
		t.Fatalf("position change created a change or residual: %+v", doc)
	}
	doc := readGoDeltaEvidence(t, "package p\nvar X = 1\n", "package p\nvar X = 2\n", true, false)
	if len(doc.Entries) != 0 || !slices.ContainsFunc(doc.Residuals, func(r view.DeltaDocResidual) bool {
		return r.Reason == "context-unavailable" && r.Before == 1 && r.After == 1
	}) {
		t.Fatalf("one-sided context was promoted to a definite change: %+v", doc)
	}
	const repeated = "package p\nconst (A = 3; B; C = 4; B)\n"
	doc = readGoDelta(t, repeated, repeated)
	if len(doc.Entries) != 0 || !slices.ContainsFunc(doc.Residuals, func(r view.DeltaDocResidual) bool {
		return r.Reason == "unknown-occurrence" && r.Before == 2 && r.After == 2
	}) {
		t.Fatalf("ambiguous repeats gained a definite occurrence: %+v", doc)
	}
}
