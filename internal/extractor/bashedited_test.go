package extractor

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The counts are written by calibration/oracles/lang-library/lp2-151: project,
// edit kind, what bash "declare -f" said, what the fingerprints said and the
// number of edited pairs. The pairs beside them are written by hand, one per
// edit kind, and recorded by
// calibration/oracles/lang-library/bash-fingerprint/record.py with bash 5.3.
func TestBashFingerprintOnEditedScripts(t *testing.T) {
	t.Run("hand pairs", TestBashFingerprintAgreesWithBash)
	edited := replayBashPairs(t, filepath.Join("testdata", "lp2-151", "pairs.json"))
	data, err := os.ReadFile(filepath.Join("testdata", "lp2-151", "counts.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	layout := map[string]bool{
		"reindent": true, "spaces": true, "blank-line": true, "join": true, "split": true,
		"continuation": true, "comment-line": true, "comment-tail": true, "comment-remove": true,
	}
	projects := map[string]bool{}
	pairs, falseEqual, read, kept := 0, 0, 0, 0
	for line := range strings.Lines(string(data)) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != 5 {
			t.Fatalf("bad count %q", line)
		}
		kind, bash, print := f[1], f[2], f[3]
		if !slices.Contains(edited, kind) {
			t.Fatalf("no hand pair for edit kind %q", kind)
		}
		n, err := strconv.Atoi(f[4])
		if err != nil {
			t.Fatalf("bad count %q", line)
		}
		projects[f[0]] = true
		pairs += n
		if bash == "differ" && print == "equal" {
			falseEqual += n
		}
		// An unread original has no fingerprint to keep.
		if layout[kind] && bash == "equal" && print != "unread" {
			read += n
			if print == "equal" {
				kept += n
			}
		}
	}
	if pairs < 2000 || len(projects) < 3 || read == 0 {
		t.Fatalf("pairs %d, projects %d, layout %d", pairs, len(projects), read)
	}
	if falseEqual != 0 {
		t.Errorf("%d pairs bash prints differently share a fingerprint", falseEqual)
	}
	if kept*100 < read*99 {
		t.Errorf("layout edits keeping the fingerprint: %d of %d", kept, read)
	}
}
