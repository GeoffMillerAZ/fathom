package view

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// LP2-178: review lists the entries delta finds in tool documents. Every edit is seeded in a document written here.
func TestReviewToolEntriesEqualDelta(t *testing.T) {
	const units = 6
	for _, f := range []struct {
		name, path, head, unit string
		// outside is a line no block holds, written with its edit number.
		outside string
	}{
		{"compose", "compose.yaml", "services:\n", "  u%[1]d:\n    image: a%[2]d\n", "volumes:\n  v%d: {}\n"},
		{"actions", ".github/workflows/ci.yml", "on: push\njobs:\n", "  u%[1]d:\n    runs-on: a%[2]d\n", "env:\n  X: v%d\n"},
		{"taskfile", "Taskfile.yml", "version: '3'\ntasks:\n", "  u%[1]d:\n    cmds:\n      - echo %[2]d\n", "vars:\n  X: v%d\n"},
		{"kubernetes", "k8s/app.yaml", "", "---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: u%[1]d\ndata:\n  x: \"%[2]d\"\n",
			"---\n# v%d\n"},
		{"terraform", "main.tf", "", "resource \"a\" \"u%[1]d\" {\n  x = %[2]d\n}\n", "# v%d\n"},
	} {
		document := func(ids []int, changed, outside int) string {
			var b strings.Builder
			b.WriteString(f.head)
			for _, id := range ids {
				value := 0
				if id == changed {
					value = 1
				}
				fmt.Fprintf(&b, f.unit, id, value)
			}
			fmt.Fprintf(&b, f.outside, outside)
			return b.String()
		}
		base := make([]int, units)
		for i := range base {
			base[i] = i
		}
		before := document(base, -1, 0)
		seeded := 0
		for i := range units {
			for _, e := range []struct{ kind, after string }{
				{"changed", document(base, i, 0)},
				{"added", document(slices.Insert(slices.Clone(base), i, units), -1, 0)},
				{"removed", document(slices.Delete(slices.Clone(base), i, i+1), -1, 0)},
				{"outside", document(base, -1, i+1)},
			} {
				seeded++
				t.Run(fmt.Sprintf("%s/%s/%d", f.name, e.kind, i), func(t *testing.T) {
					oldRead, newRead := reviewTestRead(t, f.path, before), reviewTestRead(t, f.path, e.after)
					delta := Delta(f.path, oldRead.Result, newRead.Result,
						Sources{Before: []byte(before), After: []byte(e.after)})
					doc := Review(reviewChangedInput(f.path, oldRead, newRead))

					var got []DeltaDocEntry
					for _, file := range doc.Symbols.Files {
						got = append(got, file.Entries...)
					}
					var kinds []string
					for _, entry := range got {
						kinds = append(kinds, entry.Kind)
					}
					want := []string{e.kind}
					if e.kind == "outside" {
						want = nil
					}
					// An added or removed Kubernetes document brings its separator line, which no block holds.
					var residual []ReviewResidual
					for _, r := range delta.Residuals {
						if r.Reason == "outside-blocks" {
							residual = []ReviewResidual{{Reason: r.Reason, Before: r.Before, After: r.After}}
						}
					}
					if e.kind == "outside" && len(residual) == 0 {
						t.Error("no outside-blocks residual")
					}
					if !slices.Equal(kinds, want) || len(got) != 0 && !reflect.DeepEqual(got, delta.Entries) {
						t.Errorf("entries %+v, delta %+v, want %v", got, delta.Entries, want)
					}
					if !slices.Equal(doc.Symbols.Residual, append([]ReviewResidual{}, residual...)) {
						t.Errorf("residual %+v, want %+v", doc.Symbols.Residual, residual)
					}
					unknown := []ReviewUnknownFile{{Path: f.path, Reason: ReviewAbsenceUnmeasured}}
					if !slices.Equal(doc.Symbols.Unknown, unknown) {
						t.Errorf("unknown_files %+v, want %+v", doc.Symbols.Unknown, unknown)
					}
					if p := doc.Properties; p.SymbolSet != ReviewUnknown || p.SignatureText != ReviewUnknown {
						t.Errorf("symbol_set %q signature_text %q, want unknown", p.SymbolSet, p.SignatureText)
					}
				})
			}
		}
		if seeded < 20 {
			t.Fatalf("%s: %d seeded edits", f.name, seeded)
		}
	}
}

// What delta reads unknown keeps its reason in unknown_files.
func TestReviewToolUnknownKeepsItsReason(t *testing.T) {
	for _, c := range []struct{ name, path, before, after, reason string }{
		{"merged", "compose.yaml", "x-a: &a\n  image: q\nservices:\n  one: *a\n", "x-a: &a\n  image: r\nservices:\n  one: *a\n",
			"merged-configuration"},
		{"one line", "compose.yaml", "services: {a: {image: x}}\n", "services: {a: {image: y}}\n", "shared-lines"},
		{"syntax without symbols", "main.tf", "# a\n", "resource {{{\n", "syntax-errors"},
	} {
		t.Run(c.name, func(t *testing.T) {
			oldRead, newRead := reviewTestRead(t, c.path, c.before), reviewTestRead(t, c.path, c.after)
			doc := Review(reviewChangedInput(c.path, oldRead, newRead))
			if !slices.ContainsFunc(doc.Symbols.Unknown, func(u ReviewUnknownFile) bool {
				return u.Reason == c.reason || newRead.Result.Incomplete && u.Reason == ReviewPartialInput
			}) {
				t.Errorf("unknown_files %+v, want %s", doc.Symbols.Unknown, c.reason)
			}
		})
	}
}
