package extractor

import (
	"cmp"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// The truth is the function list and lines of bash 5, written by
// calibration/oracles/lang-library/lp2-84. No reserved word of bash is a call.
func TestBashFunctionsAgreeWithBash(t *testing.T) {
	raw, err := os.ReadFile("../../calibration/oracles/lang-library/lp2-84/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	type function struct {
		Name string `json:"name"`
		Line int    `json:"line"`
		End  int    `json:"end"`
	}
	var recorded struct {
		Keywords []string `json:"keywords"`
		Cases    []struct {
			Src       string     `json:"src"`
			Functions []function `json:"functions"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Cases) == 0 || len(recorded.Keywords) == 0 {
		t.Fatal("no recorded cases")
	}
	e, err := NewTSExtractor("bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range recorded.Cases {
		nodes, err := e.Extract("s", "a.sh", []byte(c.Src))
		if err != nil {
			t.Fatal(err)
		}
		var got []function
		for _, n := range nodes {
			// bash lists a nested function only after its parent has run.
			nested := slices.ContainsFunc(nodes, func(o core.SymbolNode) bool {
				return o.Kind == "BashFunction" && o.Line < n.Line && o.EndLine > n.EndLine
			})
			if n.Kind == "BashFunction" && !nested {
				got = append(got, function{n.Name, n.Line, n.EndLine})
			}
			for _, call := range n.Calls {
				if slices.Contains(recorded.Keywords, call) {
					t.Errorf("%q: reserved word %q read as a call", c.Src, call)
				}
			}
		}
		slices.SortFunc(got, func(a, b function) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
		})
		if !slices.Equal(got, c.Functions) {
			t.Errorf("%q: functions %v, bash %v", c.Src, got, c.Functions)
		}
	}
}

// A script the command reader rejects or cannot decide keeps the grammar's
// functions, which may be missing or run into each other. That is said.
func TestBashFunctionsOfAnUnreadScriptAreUnknown(t *testing.T) {
	e, err := NewTSExtractor("bash")
	if err != nil {
		t.Fatal(err)
	}
	for src, reason := range map[string]string{
		"shopt -s extglob\nls !(x)\nb() {\n  x=${r%%]*}\n}\nc() {\n  :\n}\n": "syntax-error",
		"x=${ echo; }\nb() { :; }\n":                                         "function-substitution",
		"a() ( : )\nfi\n":                                                    "syntax-error",
	} {
		nodes, out, why, err := e.ExtractDoor("s", "a.sh", []byte(src), DoorWant{Fingerprints: true})
		if err != nil {
			t.Fatal(err)
		}
		if want := "shell-functions-unknown (" + reason + "), function list and line ranges not proven"; why != want {
			t.Errorf("%q: reason %q, want %q", src, why, want)
		}
		for i, n := range nodes {
			if n.Kind == "BashFunction" && (out.Fingerprints[i].Withheld == "" || out.Fingerprints[i].Node != nil) {
				t.Errorf("%q: %s has a span fingerprint", src, n.Name)
			}
		}
	}
	if _, _, why, err := e.ExtractDoor("s", "a.sh", []byte("b() { :; }\n"), DoorWant{}); err != nil || why != "" {
		t.Errorf("a read script: reason %q, %v", why, err)
	}
}
