package extractor

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The truth is bash -n of bash 5, written by
// calibration/oracles/lang-library/lp2-83. A script bash accepts reads clean,
// one it rejects reads an error, and unknown is never read as clean.
func TestBashCheckAgreesWithBash(t *testing.T) {
	raw, err := os.ReadFile("../../calibration/oracles/lang-library/lp2-83/recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Cases []struct {
			Src   string `json:"src"`
			Clean bool   `json:"clean"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Cases) == 0 {
		t.Fatal("no recorded cases")
	}
	for _, c := range recorded.Cases {
		report, unknown := bashSyntaxVerdict([]byte(c.Src))
		switch {
		case unknown != "":
			t.Errorf("%q: unknown %s, bash clean=%v", c.Src, unknown, c.Clean)
		case c.Clean != (report.Count == 0):
			t.Errorf("%q: %d errors %v, bash clean=%v", c.Src, report.Count, report.Positions, c.Clean)
		}
	}
}

func TestBashSyntaxUndecidedIsNotClean(t *testing.T) {
	for _, src := range []string{"a\x00", strings.Repeat("( ", bashMaxDepth+1), "x=${ echo; }", "x=$((echo a)cho b)"} {
		report, unknown := BashSyntax([]byte(src))
		if unknown == "" || report.Positions != nil {
			t.Errorf("%.12q: unknown=%q positions=%v", src, unknown, report.Positions)
		}
	}
}

func TestBashSyntaxPosition(t *testing.T) {
	report, _ := BashSyntax([]byte("a\n  fi\n"))
	if report.Count != 1 || report.Positions[0].Line != 2 || report.Positions[0].Column != 3 {
		t.Errorf("positions = %+v", report.Positions)
	}
}
