package compose

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// nativeSplit is a hand-written workspace split, one directory per root. Its
// pairs are what the native tools printed for these files: go list under a
// go.work over app, lib and sub (go 1.27.4), and npm ls --workspaces over util
// and web (npm 11.19.0).
var nativeSplit = map[string]map[string]string{
	"app": {
		"go.mod":  "module example.com/app\n\ngo 1.22\n",
		"main.go": "package main\n\nimport (\n\t_ \"example.com/lib\"\n\t_ \"example.com/lib/sub/p\"\n)\n\nfunc main() {}\n",
	},
	"lib": {"go.mod": "module example.com/lib\n\ngo 1.22\n", "lib.go": "package lib\n"},
	"sub": {"go.mod": "module example.com/lib/sub\n\ngo 1.22\n", "p/p.go": "package p\n"},
	"util": {
		"package.json": `{"name":"@acme/util","version":"1.0.0"}`,
		"deep.js":      "export {};\n",
	},
	"web": {
		"package.json": `{"name":"@acme/web","version":"1.0.0","dependencies":{"@acme/util":"1.0.0"}}`,
		"index.js":     "import \"@acme/util/deep.js\";\n",
	},
}

var nativeSplitPairs = []string{"app example.com/lib", "app example.com/lib/sub", "web @acme/util"}

// The record of LP2-49d holds, for each pinned workspace repository split into
// roots, the pairs "importing-directory package" that MatchRootPackages gives
// and the pairs the native tool gives. The test reads that record after it replays nativeSplit through the matcher.
// Go meets its bar on the subjects marked unseen alone.
func TestRootPackagesAgreeWithNativeWorkspaces(t *testing.T) {
	var roots []Root
	for name, files := range nativeSplit {
		roots = append(roots, stitchRoot(t, name, files))
	}
	var pairs []string
	for _, m := range MatchRootPackages(roots) {
		if m.Reason != "" {
			t.Errorf("%s %s: %s", m.Root, m.File, m.Reason)
			continue
		}
		pairs = append(pairs, m.Root+" "+m.Package)
	}
	slices.Sort(pairs)
	if !slices.Equal(pairs, nativeSplitPairs) {
		t.Errorf("replayed split: pairs = %q, want %q", pairs, nativeSplitPairs)
	}

	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-49d/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Subjects []struct {
			Subject, Ecosystem string
			Reader, Native     []string
			Unseen             bool
		}
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	type sum struct{ subjects, native, reader, agree int }
	sums := map[string]sum{}
	for _, s := range rec.Subjects {
		key := s.Ecosystem
		if key == "go" && !s.Unseen {
			key = "go, graded before"
		}
		n := sums[key]
		n.subjects, n.native, n.reader = n.subjects+1, n.native+len(s.Native), n.reader+len(s.Reader)
		for _, pair := range s.Reader {
			if slices.Contains(s.Native, pair) {
				n.agree++
			} else {
				t.Errorf("%s: %q is not a native pair", s.Subject, pair)
			}
		}
		sums[key] = n
	}
	for ecosystem := range admittedEcosystems {
		n := sums[ecosystem]
		if n.subjects < 3 || n.native < 20 || n.agree == 0 {
			t.Errorf("%s: %d subjects, %d native pairs, %d agreed", ecosystem, n.subjects, n.native, n.agree)
			continue
		}
		t.Logf("%s: precision %d/%d, recall %d/%d", ecosystem, n.agree, n.reader, n.agree, n.native)
	}
}
