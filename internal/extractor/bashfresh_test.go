package extractor_test

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The truth is bash 5, written by calibration/oracles/lang-library/lp2-149:
// its verdict and function lines for hand-written scripts, and its counts over
// three projects the reader was not fitted on.
func TestBashCheckAndSpansOnFreshProjects(t *testing.T) {
	raw, err := os.ReadFile("../../calibration/oracles/lang-library/lp2-149/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	type function struct {
		Name string `json:"name"`
		Line int    `json:"line"`
		End  int    `json:"end"`
	}
	var recorded struct {
		Projects []struct {
			Project string         `json:"project"`
			Counts  map[string]int `json:"counts"`
		} `json:"projects"`
		Cases []struct {
			Src       string     `json:"src"`
			Clean     bool       `json:"clean"`
			Functions []function `json:"functions"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Cases) == 0 {
		t.Fatal("no recorded cases")
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range recorded.Cases {
		res, err := reader.Extract(context.Background(), lang.File{Path: "a.sh", Src: []byte(c.Src)})
		if err != nil {
			t.Fatal(err)
		}
		if res.SyntaxErrors == nil || (len(res.SyntaxErrors) == 0) != c.Clean {
			t.Errorf("%q: syntax %v, bash clean=%v", c.Src, res.SyntaxErrors, c.Clean)
		}
		if !c.Clean {
			continue
		}
		var got []function
		for _, s := range res.Symbols {
			if s.Kind != "BashFunction" {
				continue
			}
			got = append(got, function{s.Name, s.Line, s.EndLine})
			if s.Signature != s.Name+"()" {
				t.Errorf("%q: %s has signature %q", c.Src, s.Name, s.Signature)
			}
		}
		slices.SortFunc(got, func(a, b function) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
		})
		if res.Incomplete || !slices.Equal(got, c.Functions) {
			t.Errorf("%q: incomplete=%v functions %v, bash %v", c.Src, res.Incomplete, got, c.Functions)
		}
	}

	total := map[string]int{}
	for _, p := range recorded.Projects {
		for k, v := range p.Counts {
			total[k] += v
		}
	}
	if len(recorded.Projects) < 3 || total["files"] < 300 || total["bash_functions"] < 1000 {
		t.Errorf("corpus too small: %d projects, %v", len(recorded.Projects), total)
	}
	if total["valid_not_clean"] != 0 || 100*total["seeded_not_clean"] < 95*total["seeded"] {
		t.Errorf("check below the bar: %v", total)
	}
	whole := total["bash_functions"]
	if total["listed"] != whole || total["missed"] != 0 || total["invented"] != 0 ||
		total["range_ok"] != whole || total["signature_ok"] != whole {
		t.Errorf("functions below the bar: %v", total)
	}
}
