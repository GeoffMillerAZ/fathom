package lang_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const earlierReading = "docs/bench/readings/language-bringup/lh-5-earlier.md"

// Compare all native rows to independent expectations, including the
// negative controls and the observed disagreement between Python grammars.
func earlierRows(t *testing.T, file string, expected any) {
	t.Helper()
	var actual, want any
	raw, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(pilotFile(t, "lh-5-earlier/"+file), &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("%s: changed tool, source or outcome. Recheck native answers", file)
	}
}

func earlierHash(src []byte) string { return fmt.Sprintf("%x", sha256.Sum256(src)) }

func checkGoAliases(t *testing.T, r *lang.Reader) {
	t.Helper()
	var versions []any
	var pins string
	for _, tool := range []struct{ version, sha string }{
		{"go1.23.12", "5bfa117e401ae64e7ffb960243c448b535fe007e682a13ff6c7371f4a6f0ccaa"},
		{"go1.24.4", "27973684b515eaf461065054e6b572d9390c05e69ba4a423076c160165336470"},
	} {
		archive := tool.version + ".darwin-arm64.tar.gz"
		pins += tool.sha + "  " + archive + "\n"
		var cases []any
		for _, name := range []string{"generic_type_alias.go", "heldout_alias.go", "plain.go", "invalid.go"} {
			path := "lh-5-earlier/" + name
			if name == "generic_type_alias.go" {
				path = "cohorts/go/" + name
			}
			src := pilotFile(t, path)
			diag := ""
			switch name {
			case "generic_type_alias.go", "heldout_alias.go":
				if tool.version == "go1.23.12" {
					diag = name + ":3:6: generic type alias requires GOEXPERIMENT=aliastypeparams"
				}
			case "invalid.go":
				diag = "invalid.go:3:13: cannot use false (untyped bool constant) as int value in variable declaration"
			}
			cases = append(cases, map[string]string{"file": name, "runtime": tool.version, "diagnostic": diag, "sha256": earlierHash(src)})
		}
		versions = append(versions, map[string]any{"archive": archive, "sha256": tool.sha, "cases": cases})
	}
	if string(pilotFile(t, "lh-5-earlier/release.sha256")) != pins {
		t.Fatal("unexpected Go release pins")
	}
	earlierRows(t, "go.json", versions)
	checkPilotRead(t, r, "go", "heldout_alias.go", pilotFile(t, "lh-5-earlier/heldout_alias.go"), "GoType Lookup")
}

func checkEarlierPython(t *testing.T, r *lang.Reader) {
	t.Helper()
	fixtures := []struct {
		file, node, diagnostic, decl string
		minor, line                  int
	}{
		{"async_await", "Await", "Await expressions", "", 5, 2},
		{"heldout_iteration", "AsyncFor", "Async for loops", "PythonFunc drain", 5, 3},
		{"formatted_string", "FormattedValue", "Format strings", "", 6, 2},
		{"heldout_expression", "FormattedValue", "Format strings", "PythonFunc pad", 6, 2},
		{"variable_annotation", "AnnAssign", "Variable annotation syntax", "", 6, 1},
		{"heldout_annotation", "AnnAssign", "Variable annotation syntax", "PythonVar values", 6, 1},
		{"plain", "Assign", "", "", 4, 0}, {"invalid", "", "", "", 8, 1},
	}
	for _, version := range []string{"3.12.11", "3.9.6"} {
		var cases []any
		for _, tc := range fixtures {
			file := tc.file + ".py"
			var src []byte
			switch tc.file {
			case "plain":
				src = []byte("n = 1\n")
			case "invalid":
				src = []byte("n =\n")
			default:
				if strings.HasPrefix(tc.file, "heldout_") {
					src = pilotFile(t, "lh-5-earlier/"+file)
					if version == "3.12.11" {
						checkPilotRead(t, r, "python", file, src, tc.decl)
					}
				} else {
					src = pilotFile(t, "cohorts/python/"+file)
				}
			}
			for mode := 4; mode <= 7; mode++ {
				row := map[string]any{"file": file, "mode": fmt.Sprintf("3.%d", mode), "sha256": earlierHash(src)}
				if mode >= tc.minor || version == "3.12.11" && tc.node == "FormattedValue" {
					row["node"] = tc.node
				} else {
					row["line"] = tc.line
					if tc.file == "invalid" {
						row["diagnostic"] = "invalid syntax"
					} else {
						row["diagnostic"] = fmt.Sprintf("%s are only supported in Python 3.%d and greater", tc.diagnostic, tc.minor)
						if tc.node == "AnnAssign" {
							row["diagnostic"] = "Variable annotation syntax is only supported in Python 3.6 and greater"
						}
					}
				}
				cases = append(cases, row)
			}
		}
		earlierRows(t, "python-"+version+".json", map[string]any{"version": version, "cases": cases})
	}
}

func earlierBoundary(t *testing.T, r *lang.Reader, c lang.Cohort, baseline bool) (bool, string) {
	t.Helper()
	switch c.ID {
	case "go-1.24":
		if c.From != "1.24" || c.To != "1.25" || !slices.Equal(c.Constructs, []string{"generic_type_alias"}) {
			t.Fatal("Go enrollment changed")
		}
		// Preserve the pilot counterexample on the toolchain which produced it.
		if runtime.Version() == "go1.27.3" && baseline {
			t.Fatal("Go 1.27.3 changed the recorded 1.23 alias result")
		}
		checkGoAliases(t, r)
		return true, earlierReading
	case "python-3.5":
		if c.From != "3.5" || c.To != "3.5" || !slices.Equal(c.Constructs, []string{"async_await"}) {
			t.Fatal("Python enrollment changed")
		}
		checkEarlierPython(t, r)
		return true, earlierReading
	case "python-3.6":
		if !slices.Equal(c.Constructs, []string{"formatted_string", "variable_annotation"}) {
			t.Fatal("Python enrollment changed")
		}
		checkEarlierPython(t, r)
		return false, ""
	}
	return baseline, "docs/bench/readings/language-bringup/lh-2.md"
}
