package view

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

type reviewSeed struct {
	name, before, after string
}

// reviewSeeds edits each of six units in five ways, then adds and removes the
// whole file. unit writes unit n under a name with a parameter and a body.
func reviewSeeds(unit func(name, param, body string) string) []reviewSeed {
	const n = 6
	units := make([]string, n)
	for i := range units {
		units[i] = unit(fmt.Sprintf("u%d", i), "a", "one")
	}
	base := strings.Join(units, "\n")
	edit := func(i int, with ...string) string {
		return strings.Join(slices.Concat(units[:i], with, units[i+1:]), "\n")
	}
	var seeds []reviewSeed
	for i := range n {
		name := fmt.Sprintf("u%d", i)
		for kind, after := range map[string]string{
			"body":   edit(i, unit(name, "a", "two")),
			"param":  edit(i, unit(name, "b", "one")),
			"rename": edit(i, unit(name+"x", "a", "one")),
			"remove": edit(i),
			"add":    edit(i, units[i], unit(name+"y", "a", "one")),
		} {
			seeds = append(seeds, reviewSeed{kind + " " + name, base, after})
		}
	}
	slices.SortFunc(seeds, func(a, b reviewSeed) int { return strings.Compare(a.name, b.name) })
	return append(seeds, reviewSeed{"file added", "", base}, reviewSeed{"file removed", base, ""})
}

func reviewEntryKeys(entries []DeltaDocEntry) []string {
	keys := []string{}
	for _, e := range entries {
		keys = append(keys, fmt.Sprintf("%s %+v", e.Kind, e.Identity))
	}
	return keys
}

func TestReviewListsComparedDialects(t *testing.T) {
	for _, tc := range []struct {
		dialect, path string
		unit          func(name, param, body string) string
	}{
		{"javascript", "a.js", func(name, param, body string) string {
			return fmt.Sprintf("export function %s(%s = 'seed') {\n  return '%s';\n}\n", name, param, body)
		}},
		{"bash", "a.sh", func(name, param, body string) string {
			return fmt.Sprintf("%s() {\n  echo \"$%s\" %s\n}\n", name, param, body)
		}},
		{"markdown", "a.md", func(name, param, body string) string {
			return fmt.Sprintf("## %s\n\n%s %s\n", name, param, body)
		}},
	} {
		t.Run(tc.dialect, func(t *testing.T) {
			seeds := reviewSeeds(tc.unit)
			if len(seeds) < 30 {
				t.Fatalf("%d seeds", len(seeds))
			}
			listed := 0
			for _, seed := range seeds {
				var oldRead, newRead *ReviewRead
				status, counts := DeltaChanged, DeltaCounts{Changed: 1}
				if seed.before != "" {
					oldRead = reviewTestRead(t, tc.path, seed.before)
				}
				if seed.after != "" {
					newRead = reviewTestRead(t, tc.path, seed.after)
				}
				in := reviewChangedInput(tc.path, oldRead, newRead)
				switch {
				case oldRead == nil:
					status, counts = DeltaAdded, DeltaCounts{Added: 1}
					in.Delta.Entries[0].Old = nil
				case newRead == nil:
					status, counts = DeltaRemoved, DeltaCounts{Removed: 1}
					in.Delta.Entries[0].New = nil
				}
				in.Delta.Entries[0].Status, in.Delta.Counts = status, counts
				before, after := reviewSnapshot(oldRead), reviewSnapshot(newRead)
				want := reviewEntryKeys(Delta(tc.path, before.Result, after.Result,
					Sources{Before: before.Source, After: after.Source}).Entries)

				doc := Review(in)
				got := []string{}
				for _, f := range doc.Symbols.Files {
					got = append(got, reviewEntryKeys(f.Entries)...)
					for _, e := range f.Entries {
						if tc.dialect == "javascript" && (e.Before != nil && e.Before.Signature != "" || e.After != nil && e.After.Signature != "") {
							t.Errorf("%s: an entry carries signature text", seed.name)
						}
					}
				}
				listed += len(got)
				if !slices.Equal(got, want) {
					t.Errorf("%s: review %v, delta %v", seed.name, got, want)
				}
				unknown := []ReviewUnknownFile{{tc.path, ReviewAbsenceUnmeasured}}
				if !slices.Equal(doc.Symbols.Unknown, unknown) {
					t.Errorf("%s: unknown files %v", seed.name, doc.Symbols.Unknown)
				}
				p := doc.Properties
				if p.SymbolSet == ReviewYes || p.SignatureText == ReviewYes {
					t.Errorf("%s: symbol_set %s, signature_text %s", seed.name, p.SymbolSet, p.SignatureText)
				}
				if tc.dialect == "markdown" && (p.SymbolSet != ReviewUnknown || p.SignatureText != ReviewUnknown) {
					t.Errorf("%s: a Markdown entry turned symbol_set %s, signature_text %s", seed.name, p.SymbolSet, p.SignatureText)
				}
			}
			if listed < 30 {
				t.Errorf("only %d entries over %d seeds", listed, len(seeds))
			}
		})
	}
}
