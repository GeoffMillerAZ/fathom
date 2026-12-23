package change_test

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const hazardRecords = "../../../calibration/oracles/lang-library/lp2-50c/records.jsonl"

type nativeJob struct{ Job, Via string }

type nativePin struct {
	Job     string
	OldLine int `json:"old_line"`
	NewLine int `json:"new_line"`
}

// hazardPair is one changed file with the verdicts of the native parsers
// (record.py writes it). A reversed pair is read from New to Old.
type hazardPair struct {
	Project, Commit, Path string
	Old, New              string // git blob ids
	Reverse               bool
	Widened               []nativeJob
	Weakened              []nativePin
	// Changes that are no hazard, counted for the bar.
	Narrowed, Kept int
}

// fetchHazardBlobs fetches each project's pinned blobs from github.com into a
// temporary repository. Git checks the bytes against the id. The files are
// public and are never committed here.
func fetchHazardBlobs(t *testing.T, pairs []hazardPair) map[string][]byte {
	t.Helper()
	wants := map[string][]string{}
	for _, pair := range pairs {
		wants[pair.Project] = append(wants[pair.Project], pair.Old, pair.New)
	}
	blobs := map[string][]byte{}
	for project, ids := range wants {
		dir := t.TempDir()
		git := func(args ...string) []byte {
			out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
			if err != nil {
				t.Fatalf("%s: git %s: %v (the pinned files are fetched over the network)", project, args[0], err)
			}
			return out
		}
		git("init", "--quiet", "--bare")
		git("remote", "add", "origin", "https://github.com/"+project+".git")
		git(append([]string{"fetch", "--quiet", "--no-tags", "--filter=blob:none", "origin"}, ids...)...)
		for _, id := range ids {
			blobs[id] = git("cat-file", "blob", id)
		}
	}
	return blobs
}

// tally counts one kind of native verdict, and how much of it was reversed.
type tally struct{ all, reversed int }

func (c *tally) add(n int, reverse bool) {
	c.all += n
	if reverse {
		c.reversed += n
	}
}

func TestReadHazardsAgreesWithNativeGrants(t *testing.T) {
	file, err := os.Open(hazardRecords)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var pairs []hazardPair
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var pair hazardPair
		if err := json.Unmarshal(lines.Bytes(), &pair); err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, pair)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	blobs := fetchHazardBlobs(t, pairs)
	reader := hazardReader(t)

	var widened, workflow, narrowed, weakened, kept tally
	projects := map[string]bool{}
	type score struct{ native, found, unknown, rows, right int }
	scores := map[change.HazardClass]*score{change.PermissionWidened: {}, change.PinWeakened: {}}
	for _, pair := range pairs {
		name := pair.Project + " " + pair.Commit + " " + pair.Path
		old, new := blobs[pair.Old], blobs[pair.New]
		if pair.Reverse {
			old, new = new, old
		}
		got := change.ReadHazards(view.ReviewInput{Delta: view.DeltaResult{Complete: true},
			Files: []view.ReviewFile{{Path: pair.Path,
				Old: hazardRead(t, reader, pair.Path, old), New: hazardRead(t, reader, pair.Path, new)}}})
		projects[pair.Project] = true
		widened.add(len(pair.Widened), pair.Reverse)
		narrowed.add(pair.Narrowed, pair.Reverse)
		weakened.add(len(pair.Weakened), pair.Reverse)
		kept.add(pair.Kept, pair.Reverse)
		for _, w := range pair.Widened {
			if w.Via == "workflow" {
				workflow.add(1, pair.Reverse)
			}
		}

		// A permission verdict is one per job. A pin verdict is one per site.
		native := map[change.Hazard]int{}
		for _, w := range pair.Widened {
			native[change.Hazard{Class: change.PermissionWidened, Path: pair.Path, Job: w.Job}]++
		}
		for _, w := range pair.Weakened {
			native[change.Hazard{Class: change.PinWeakened, Path: pair.Path, Job: w.Job, OldLine: w.OldLine, NewLine: w.NewLine}]++
		}
		for h, n := range native {
			scores[h.Class].native += n
		}
		for _, f := range got.Findings {
			if f.Class == change.PermissionWidened {
				f.OldLine, f.NewLine = 0, 0
			}
			s := scores[f.Class]
			s.rows++
			if native[f] == 0 {
				t.Errorf("%s reverse=%v: no native verdict for %+v", name, pair.Reverse, f)
				continue
			}
			native[f]--
			s.right++
			s.found++
		}
		for h, n := range native {
			if n == 0 {
				continue
			}
			stated := false
			for _, u := range got.Unknown {
				stated = stated || u.Class == h.Class && (u.Job == h.Job || u.Job == "")
			}
			if !stated {
				t.Errorf("%s reverse=%v: missed and not unknown: %+v", name, pair.Reverse, h)
			}
			scores[h.Class].unknown += n
		}
	}

	for class, s := range scores {
		t.Logf("%s: native %d found %d unknown %d, rows %d right %d", class, s.native, s.found, s.unknown, s.rows, s.right)
		if s.rows != s.right {
			t.Errorf("%s: precision %d/%d, want 1.000", class, s.right, s.rows)
		}
		if s.native == 0 || float64(s.found)/float64(s.native) < 0.95 {
			t.Errorf("%s: recall %d/%d, want 0.95", class, s.found, s.native)
		}
	}
	for _, c := range []struct {
		name string
		got  tally
		want int
	}{{"widened", widened, 60}, {"widened through the workflow block", workflow, 15},
		{"changed and not widened", narrowed, 60}, {"weakened", weakened, 60}, {"changed and not weakened", kept, 60}} {
		t.Logf("%s: %d, reversed %d", c.name, c.got.all, c.got.reversed)
		if c.got.all < c.want || 2*c.got.reversed > c.got.all {
			t.Errorf("%s: %d with %d reversed, want %d and at most half reversed", c.name, c.got.all, c.got.reversed, c.want)
		}
	}
	t.Logf("projects %d, files %d", len(projects), len(pairs))
	if len(projects) < 3 {
		t.Errorf("%d projects, want 3", len(projects))
	}
}
