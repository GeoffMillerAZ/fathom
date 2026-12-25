package view

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The records are Checkov 3.2.500's own calls, written by
// calibration/oracles/lang-library/lp2-68a/record.py on the tree build.py makes.
// The tree is not committed: FATHOM_CHECKOV_CORPUS names it.
func TestCheckovLinksAgreeWithCheckovRuns(t *testing.T) {
	root := os.Getenv("FATHOM_CHECKOV_CORPUS")
	if root == "" {
		t.Skip("FATHOM_CHECKOV_CORPUS is not set: calibration/oracles/lang-library/lp2-68a/build.py fetches the corpus")
	}
	// A check is its file and its id: one id names checks of several files.
	type check struct{ source, id string }
	// Checkov's pairs of a check are held as their count and digest.
	type pairs struct {
		count  int
		digest string
	}
	digest := func(lines []string) pairs {
		slices.Sort(lines)
		sum := sha256.Sum256([]byte(strings.Join(lines, "")))
		return pairs{len(lines), hex.EncodeToString(sum[:])}
	}
	native := map[check]pairs{}
	recorded, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-68a/records.tsv")
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for line := range strings.Lines(string(recorded)) {
		r := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(r) != 4 {
			t.Fatalf("record has %d fields", len(r))
		}
		count, err := strconv.Atoi(r[2])
		if err != nil {
			t.Fatal(err)
		}
		native[check{r[1], r[0]}] = pairs{count, r[3]}
		total += count
	}

	tree := os.DirFS(root)
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var files []FileResult
	err = fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(tree, p)
		if err != nil {
			return err
		}
		result, err := reader.Extract(context.Background(), lang.File{Path: p, Src: src})
		file := FileResult{Path: p, Result: result}
		if NeedsSource(p) {
			file.Src = src
		}
		files = append(files, file)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	id := func(key string) string { return key[strings.LastIndex(key, ".")+1:] }
	checks, unknown, yaml := map[check]bool{}, map[check]bool{}, map[check]bool{}
	for _, f := range files {
		for _, s := range f.Result.Symbols {
			if s.Kind == "CheckovCheck" || s.Kind == "CheckovGraphCheck" {
				checks[check{f.Path, s.Name}] = true
				yaml[check{f.Path, s.Name}] = s.Kind == "CheckovGraphCheck"
			}
		}
	}
	linked := map[check]map[string]bool{}
	links := 0
	reasons := map[string]int{}
	noCheck := map[string]bool{}
	for _, l := range Links(files) {
		if l.Family != checkovResourceFamily {
			continue
		}
		if l.From.Key == "" {
			noCheck[l.From.Path] = true
			continue
		}
		from := check{l.From.Path, id(l.From.Key)}
		if l.Status == "unknown" {
			unknown[from] = true
			reasons[l.Reason]++
			continue
		}
		if l.To != nil {
			if linked[from] == nil {
				linked[from] = map[string]bool{}
			}
			linked[from][l.To.Path+"\t"+l.To.Key[strings.Index(l.To.Key, ".")+1:]+"\n"] = true
		}
	}

	matched := map[check]bool{}
	for c := range native {
		// A file that read as no check is unknown for each check Checkov
		// ran from it.
		if !checks[c] && noCheck[c.source] {
			checks[c], unknown[c] = true, true
		}
		if !checks[c] {
			t.Errorf("Checkov ran a check that was not read: %v", c)
			continue
		}
		matched[c] = true
	}
	// A check's links are exactly Checkov's pairs, so none is extra and none is
	// absent. A check that reads unknown may have no link at all.
	var wrong []string
	for c := range checks {
		got := slices.Collect(maps.Keys(linked[c]))
		links += len(got)
		if unknown[c] && len(got) == 0 {
			continue
		}
		want, ran := native[c]
		if !ran {
			want = digest(nil)
		}
		if digest(got) != want {
			wrong = append(wrong, fmt.Sprintf("%s %s: %d links, %d native pairs", c.source, c.id, len(got), want.count))
		}
	}
	slices.Sort(wrong)
	if len(wrong) > 0 {
		t.Errorf("%d checks disagree with Checkov:\n%s", len(wrong), strings.Join(wrong[:min(len(wrong), 12)], "\n"))
	}
	graph := 0
	for c := range matched {
		if yaml[c] {
			graph++
		}
	}
	t.Logf("checks=%d matched=%d python=%d yaml=%d native=%d links=%d unknown=%d reasons=%v",
		len(checks), len(matched), len(matched)-graph, graph, total, links, len(unknown), reasons)
	if len(matched) < 40 || len(matched)-graph < 15 || graph < 15 || total < 500 {
		t.Error("the sample is below the bar")
	}
	// The regression floor, not the bar. The bar allows 0.10 unknown and the
	// reading lp2-68a-checkov-match.md records that it was missed.
	const floorRead, floorChecks = 361, 401
	if read := len(checks) - len(unknown); read*floorChecks < floorRead*len(checks) {
		t.Errorf("%d of %d checks are read, under the regression floor of %d of %d", read, len(checks), floorRead, floorChecks)
	}
}
