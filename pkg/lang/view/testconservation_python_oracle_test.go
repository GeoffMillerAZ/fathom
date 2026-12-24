package view

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type pytestTruth struct {
	Removed, Moved, Skipped, Weakened [][2]string
}

type pytestRecord struct {
	Project, Old, New string
	Failed            []string
	// Crashed is a commit where pytest stopped before it collected.
	Crashed          bool
	Forward, Reverse pytestTruth
}

// pytestScore counts, per class, the agreements, the extra findings and the
// missed ones.
type pytestScore map[string]*[3]int

func (s pytestScore) add(t *testing.T, at string, truth pytestTruth, failed []string, got TestConservation) {
	t.Helper()
	key := func(p TestPosition) [2]string { return [2]string{p.Path, p.Name} }
	found := map[string][][2]string{}
	for _, p := range got.Removed {
		found["removed"] = append(found["removed"], key(p))
		if slices.Contains(truth.Moved, key(p)) {
			t.Errorf("%s: moved test reads removed: %v", at, key(p))
		}
	}
	for _, m := range got.Renamed {
		found["moved"] = append(found["moved"], key(m.Old))
	}
	for _, p := range got.Skipped {
		found["skipped"] = append(found["skipped"], key(p))
	}
	for _, w := range got.Weakened {
		found["weakened"] = append(found["weakened"], key(w.TestPosition))
	}
	for class, want := range map[string][][2]string{"removed": truth.Removed, "moved": truth.Moved, "skipped": truth.Skipped, "weakened": truth.Weakened} {
		if s[class] == nil {
			s[class] = &[3]int{}
		}
		for _, k := range found[class] {
			switch {
			case slices.Contains(failed, k[0]):
			case slices.Contains(want, k):
				s[class][0]++
			default:
				s[class][1]++
				t.Logf("%s: extra %s %v", at, class, k)
			}
		}
		for _, k := range want {
			if !slices.Contains(found[class], k) {
				s[class][2]++
				t.Logf("%s: missed %s %v (unknown %v)", at, class, k, got.Unknown)
			}
		}
	}
}

func (s pytestScore) check(t *testing.T, label string) {
	t.Helper()
	for class, n := range s {
		precision, recall := 1.0, 1.0
		if n[0]+n[1] > 0 {
			precision = float64(n[0]) / float64(n[0]+n[1])
		}
		if n[0]+n[2] > 0 {
			recall = float64(n[0]) / float64(n[0]+n[2])
		}
		t.Logf("%s %s: agree %d, extra %d, missed %d, precision %.3f, recall %.3f", label, class, n[0], n[1], n[2], precision, recall)
		if n[1] != 0 || recall < 0.95 {
			t.Errorf("%s %s: below the bar", label, class)
		}
	}
}

// The truth of testdata/pytests is recorded by
// calibration/oracles/lang-library/lp2-50a/record.py from pytest and ast.
// FATHOM_LP250A_CORPUS names that script's clones and scores its records too.
func TestPythonTestConservationAgreesWithPytest(t *testing.T) {
	raw, err := os.ReadFile("testdata/pytests/truth.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture pytestRecord
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	files := func(side string) map[string][]byte {
		out := map[string][]byte{}
		entries, err := os.ReadDir(filepath.Join("testdata/pytests", side))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if out[e.Name()], err = os.ReadFile(filepath.Join("testdata/pytests", side, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	old, now := files("old"), files("new")
	score := pytestScore{}
	for _, c := range []struct {
		old, new map[string][]byte
		truth    pytestTruth
	}{{old, now, fixture.Forward}, {now, old, fixture.Reverse}} {
		var sources []TestSource
		for name, src := range c.old {
			sources = append(sources, TestSource{Path: name, Old: src, New: c.new[name]})
		}
		for name, src := range c.new {
			if c.old[name] == nil {
				sources = append(sources, TestSource{Path: name, New: src})
			}
		}
		score.add(t, "fixture", c.truth, fixture.Failed, readPythonTestConservation(context.Background(), sources, nil))
	}
	score.check(t, "fixture")

	root := os.Getenv("FATHOM_LP250A_CORPUS")
	if root == "" {
		return
	}
	scorePytestCorpus(t, root)
}

// pytestDigest is record.py's digest of the lists, without the failed files,
// and adds each list's length to counts.
func pytestDigest(got TestConservation, failed []string, counts map[string]int) string {
	var lines []string
	add := func(class string, p TestPosition) {
		if !slices.Contains(failed, p.Path) {
			lines = append(lines, class+"\t"+p.Path+"\t"+p.Name+"\n")
			counts[class]++
		}
	}
	for _, p := range got.Removed {
		add("removed", p)
	}
	for _, m := range got.Renamed {
		add("moved", m.Old)
	}
	for _, p := range got.Skipped {
		add("skipped", p)
	}
	for _, w := range got.Weakened {
		add("weakened", w.TestPosition)
	}
	if len(lines) == 0 {
		return "-"
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return hex.EncodeToString(sum[:])[:16]
}

// scorePytestCorpus requires every list of every recorded commit, in both
// directions, to be exactly pytest's, and enough of each class.
func scorePytestCorpus(t *testing.T, root string) {
	t.Helper()
	truth, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-50a/truth.tsv")
	if err != nil {
		t.Fatal(err)
	}
	projects := map[string][][]string{}
	for line := range strings.Lines(string(truth)) {
		row := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(row) != 6 {
			t.Fatalf("truth.tsv: %d fields", len(row))
		}
		projects[row[0]] = append(projects[row[0]], row)
	}
	forward, reverse := map[string]int{}, map[string]int{}
	var mu sync.Mutex
	unread := 0
	// The group ends when its parallel projects have.
	t.Run("corpus", func(t *testing.T) {
		for project, rows := range projects {
			t.Run(project, func(t *testing.T) {
				t.Parallel()
				repo := filepath.Join(root, project)
				blob := gitBlobs(t, repo)
				for _, row := range rows {
					old, now, failed := row[1], row[2], strings.Split(row[5], ",")
					for _, c := range []struct {
						old, new, want string
						counts         map[string]int
					}{{old, now, row[3], forward}, {now, old, row[4], reverse}} {
						sources, unchanged := pytestSources(t, repo, c.old, c.new, blob)
						got := readPythonTestConservation(context.Background(), sources, unchanged)
						mu.Lock()
						if d := pytestDigest(got, failed, c.counts); d != c.want {
							t.Errorf("%s..%s: lists differ from pytest's: %+v", c.old, c.new, got)
						}
						if slices.ContainsFunc(got.Unknown, func(u ReviewSectionUnknown) bool { return u.Reason == TestsSkipUnread }) {
							unread++
						}
						mu.Unlock()
					}
				}
			})
		}
	})
	t.Logf("%s: %d readings", TestsSkipUnread, unread)
	for class, bar := range map[string]int{"removed": 60, "skipped": 30, "weakened": 60, "moved": 60} {
		// The reverse reading is at most half of a count.
		n := forward[class] + min(forward[class], reverse[class])
		t.Logf("%s: forward %d, reverse %d, counted %d", class, forward[class], reverse[class], n)
		if n < bar {
			t.Errorf("%s: %d tests, the bar is %d", class, n, bar)
		}
	}
}

// pytestSources is what review gives the reader for two commits.
func pytestSources(t *testing.T, repo, old, now string, blob func(string) []byte) (sources, unchanged []TestSource) {
	t.Helper()
	git := func(args ...string) []string {
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %s: %v", args[0], err)
		}
		return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	}
	changed := map[string]bool{}
	for _, name := range git("diff", "--name-only", "--no-renames", old, now) {
		changed[name] = true
		if strings.HasSuffix(name, ".py") || PytestConfigFile(name) {
			sources = append(sources, TestSource{Path: name, Old: blob(old + ":" + name), New: blob(now + ":" + name)})
		}
	}
	for _, name := range git("ls-tree", "-r", "--name-only", now) {
		if !changed[name] && (PythonTestFile(name) || PytestConfigFile(name)) {
			unchanged = append(unchanged, TestSource{Path: name, New: blob(now + ":" + name)})
		}
	}
	return sources, unchanged
}

// gitBlobs reads REV:PATH objects of repo, nil for a path the tree lacks.
func gitBlobs(t *testing.T, repo string) func(string) []byte {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "cat-file", "--batch")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Wait()
	})
	out := bufio.NewReader(pipe)
	return func(object string) []byte {
		if _, err := fmt.Fprintln(in, object); err != nil {
			t.Fatal(err)
		}
		header, err := out.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 {
			return nil
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil {
			t.Fatal(err)
		}
		body := make([]byte, size+1)
		if _, err := io.ReadFull(out, body); err != nil {
			t.Fatal(err)
		}
		return body[:size]
	}
}
