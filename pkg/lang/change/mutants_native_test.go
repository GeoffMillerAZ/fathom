package change_test

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const mutantRecords = "../../../calibration/oracles/lang-library/lp2-61a/records.jsonl"

// mutantRecord is one file as the native parsers read it (record.py writes it).
// Passed is a digest of its mutants, in listed order, in which they saw exactly
// the named node change.
type mutantRecord struct {
	Project, Path, Blob, Passed string
	// Sites is the lines of the native sites of each operator.
	Sites map[string][]int
}

func readMutantRecords(t *testing.T) []mutantRecord {
	t.Helper()
	file, err := os.Open(mutantRecords)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var out []mutantRecord
	var project string
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		if lines.Bytes()[0] == '{' {
			var header struct{ Project string }
			if err := json.Unmarshal(lines.Bytes(), &header); err != nil {
				t.Fatal(err)
			}
			project = header.Project
			continue
		}
		record := mutantRecord{Project: project, Sites: map[string][]int{}}
		var pins, grants, digests []int
		row := []any{&record.Path, &record.Blob, &record.Passed, &pins, &grants, &digests}
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		record.Sites[change.MutantPinToBranch] = pins
		record.Sites[change.MutantRaiseGrant] = grants
		record.Sites[change.MutantDropDigest] = digests
		out = append(out, record)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMutantsChangeOneNativeNode(t *testing.T) {
	records := readMutantRecords(t)
	var pairs []hazardPair
	for _, r := range records {
		pairs = append(pairs, hazardPair{Project: r.Project, Old: r.Blob, New: r.Blob})
	}
	blobs := fetchHazardBlobs(t, pairs)
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(path string, src []byte) []view.FileResult {
		result, err := reader.Extract(context.Background(), lang.File{Path: path, Src: src})
		if err != nil {
			t.Fatal(err)
		}
		return []view.FileResult{{Path: path, Result: result}}
	}

	type score struct{ native, edited, refused, unnative int }
	scores := map[string]*score{change.MutantPinToBranch: {}, change.MutantRaiseGrant: {}, change.MutantDropDigest: {}}
	projects := map[string]bool{}
	for _, record := range records {
		name := record.Project + " " + record.Path
		src := blobs[record.Blob]
		listed, err := change.ListMutants(context.Background(), reader, lang.File{Path: record.Path, Src: src})
		if err != nil {
			t.Fatal(err)
		}
		projects[record.Project] = true
		type site struct {
			operator string
			line     int
		}
		native := map[site]int{}
		for operator, lines := range record.Sites {
			for _, line := range lines {
				native[site{operator, line}]++
				scores[operator].native++
			}
		}
		var digests strings.Builder
		before := read(record.Path, src)
		for _, m := range listed.Mutants {
			s, at := scores[m.Operator], site{m.Operator, m.Line}
			isNative := native[at] > 0
			if isNative {
				native[at]--
			}
			if m.Edit == nil {
				if isNative {
					s.refused++
					t.Logf("%s:%d: %s refused: %s", name, m.Line, m.Operator, m.Refused)
				}
				continue
			}
			s.edited++
			if !isNative {
				s.unnative++
				t.Errorf("%s:%d: %s edits no native site", name, m.Line, m.Operator)
			}
			mutant := slices.Concat(src[:m.Edit.Start], []byte(m.Edit.Replacement), src[m.Edit.End:])
			sum := sha256.Sum256(mutant)
			digests.WriteString(hex.EncodeToString(sum[:]))
			var got []change.MutantChange
			for _, c := range view.DiffFacts(before, read(record.Path, mutant)).Changes {
				if c.NewLine != m.Line {
					t.Errorf("%s:%d: %s: a fact changed on line %d", name, m.Line, m.Operator, c.NewLine)
				}
				got = append(got, change.MutantChange{Template: c.Template, Change: c.Change})
			}
			slices.SortFunc(got, func(a, b change.MutantChange) int { return cmp.Compare(a.Template, b.Template) })
			if !slices.Equal(got, m.Expect) {
				t.Errorf("%s:%d: %s: DiffFacts reads %v, want %v", name, m.Line, m.Operator, got, m.Expect)
			}
		}
		passed := sha256.Sum256([]byte(digests.String()))
		if hex.EncodeToString(passed[:])[:16] != record.Passed {
			t.Errorf("%s: these are not the mutants in which the native parsers saw exactly the named node change", name)
		}
		for at, n := range native {
			if n > 0 {
				t.Errorf("%s:%d: %d native %s sites neither listed nor refused (unknown %v)", name, at.line, n, at.operator, listed.Unknown)
			}
		}
	}

	for operator, s := range scores {
		t.Logf("%s: native %d, edited %d, refused %d", operator, s.native, s.edited, s.refused)
		if s.native < 100 {
			t.Errorf("%s: %d native sites, want 100", operator, s.native)
		}
		if s.native > 0 && float64(s.refused)/float64(s.native) > 0.05 {
			t.Errorf("%s: refused %d of %d, want at most 0.05", operator, s.refused, s.native)
		}
	}
	t.Logf("projects %d, files %d", len(projects), len(records))
	if len(projects) < 3 {
		t.Errorf("%d projects, want 3", len(projects))
	}
}
