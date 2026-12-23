package change

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// The record holds, per seeded failure, the frame lines the runtime printed and
// the frames it reports itself; calibration/oracles/lang-library/lp2-58c makes it.
func TestTraceAnchorsAgreeWithRuntimeFrames(t *testing.T) {
	file, err := os.Open("testdata/trace-anchors.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []struct {
		Subject, Language string
		Modules           []string
		Files             map[string]int
		Failures          []struct {
			File   string
			Line   int
			Trace  string
			Native [][2]any
		}
	}
	if err := json.NewDecoder(unzipped).Decode(&subjects); err != nil {
		t.Fatal(err)
	}
	type tally struct{ projects, native, inTree, found, ambiguous int }
	tallies := map[string]*tally{}
	for _, s := range subjects {
		tree := fstest.MapFS{}
		for name, lines := range s.Files {
			tree[name] = &fstest.MapFile{Data: []byte(strings.Repeat("\n", lines))}
		}
		for i, m := range s.Modules {
			tree[strings.Repeat("m/", i+1)+"go.mod"] = &fstest.MapFile{Data: []byte("module " + m + "\n")}
		}
		sum := tallies[s.Language]
		if sum == nil {
			sum = &tally{}
			tallies[s.Language] = sum
		}
		sum.projects++
		for _, failure := range s.Failures {
			got, err := ReadTraceAnchors(context.Background(), tree, []byte(failure.Trace))
			if err != nil {
				t.Fatalf("%s %s:%d: %v", s.Subject, failure.File, failure.Line, err)
			}
			type at struct {
				path string
				line int
			}
			native, reported, ambiguous := map[at]bool{}, map[at]bool{}, map[at]bool{}
			sum.native += len(failure.Native)
			for _, f := range failure.Native {
				name, ok := strings.CutPrefix(f[0].(string), "/w/"+s.Subject+"/")
				if ok && !strings.Contains(name, "node_modules/") {
					native[at{name, int(f[1].(float64))}] = true
				}
			}
			for _, f := range got.Frames {
				reported[at{f.Path, f.Line}] = true
				if !native[at{f.Path, f.Line}] {
					t.Errorf("%s %s:%d: reported %s:%d, which the runtime does not", s.Subject, failure.File, failure.Line, f.Path, f.Line)
				}
			}
			for _, g := range got.Gaps {
				if g.Reason == "ambiguous" {
					ambiguous[at{g.Path, g.Line}] = true
				}
			}
			for f := range native {
				sum.inTree++
				switch {
				case reported[f]:
					sum.found++
				case ambiguous[f]:
					sum.ambiguous++
				default:
					t.Errorf("%s %s:%d: %s:%d is neither found nor ambiguous", s.Subject, failure.File, failure.Line, f.path, f.line)
				}
			}
		}
	}
	for _, language := range []string{TraceGo, TracePython, TraceNode} {
		sum := tallies[language]
		if sum == nil {
			t.Fatalf("%s: no record", language)
		}
		t.Logf("%s: %+v", language, *sum)
		if sum.projects < 3 || sum.native < 300 || sum.inTree < 100 || float64(sum.found) < 0.98*float64(sum.inTree) {
			t.Errorf("%s under the bar: %+v", language, *sum)
		}
	}
}
