package cue_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

// TestCUECheckAgreesWithCue replays calibration/oracles/lang-library/lp2-146.
// The hand-written cases are read again here. The corpus rows hold recorded
// answers only, so the bar is counted over them.
func TestCUECheckAgreesWithCue(t *testing.T) {
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-146/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Cases []struct {
			Src    string `json:"src"`
			Clean  bool   `json:"clean"`
			Labels []struct {
				Line  int    `json:"line"`
				Label string `json:"label"`
			} `json:"labels"`
		} `json:"cases"`
		Corpus map[string]struct {
			Valid         int            `json:"valid"` // a file the library skips is not read, and not counted here
			ValidNotClean []string       `json:"valid_not_clean"`
			Seeds         map[string]int `json:"seeds"`
			SeedsClean    []string       `json:"seeds_clean"`
			Equal         int            `json:"equal"`
			Differ        []string       `json:"differ"`
		} `json:"corpus"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}

	r := newReader(t, cue.Option())
	signed := 0
	for _, c := range recorded.Cases {
		res, err := r.Extract(context.Background(), lang.File{Path: "case.cue", Src: []byte(c.Src)})
		if err != nil {
			t.Fatal(err)
		}
		if res.SyntaxErrors == nil {
			t.Errorf("%q: syntax not checked", c.Src)
			continue
		}
		if clean := res.SyntaxErrorCount == 0 && !res.Incomplete; clean != c.Clean {
			t.Errorf("%q: clean=%v, cue says %v", c.Src, clean, c.Clean)
		}
		if !c.Clean {
			continue // cue gives no labels for a file it cannot parse
		}
		got := map[string]bool{}
		for _, s := range res.Symbols {
			if s.Signature != "" {
				got[fmt.Sprintf("%d %s", s.Line, s.Signature)] = true
			}
		}
		want := map[string]bool{}
		for _, l := range c.Labels {
			want[fmt.Sprintf("%d %s", l.Line, l.Label)] = true
		}
		signed += len(want)
		if !maps.Equal(got, want) {
			t.Errorf("%q: line and signature %v, the parser gives %v", c.Src, got, want)
		}
	}
	if signed == 0 {
		t.Error("no signature compared")
	}

	valid, broken, clean, equal := 0, 0, 0, 0
	for repo, c := range recorded.Corpus {
		if len(c.ValidNotClean) != 0 {
			t.Errorf("%s: valid, read not clean: %v", repo, c.ValidNotClean)
		}
		if len(c.Differ) != 0 {
			t.Errorf("%s: signatures differ at %v", repo, c.Differ)
		}
		valid += c.Valid
		equal += c.Equal
		for _, n := range c.Seeds {
			broken += n
		}
		clean += len(c.SeedsClean)
	}
	if valid == 0 || equal == 0 || broken < 300 || (broken-clean)*100 < broken*95 {
		t.Errorf("valid=%d signatures=%d broken=%d read clean=%d", valid, equal, broken, clean)
	}
}
