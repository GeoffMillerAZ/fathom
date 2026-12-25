package change_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const suppressionRecords = "../../../calibration/oracles/lang-library/lp2-50d/records.jsonl"

// suppressionCommit is the files of one commit that hold a marker, with what
// the native scanners and git say it did (record.py writes it). A reversed one
// is read from the commit to its parent. Added is path, line, tool, rule and
// widened. Moved is path, line, tool and rule. A file is its path and two blob
// ids, and a marker names its file by its place there.
type suppressionCommit struct {
	Language, Project, Commit string
	Reverse                   bool
	Files                     [][3]string // path, old, new
	Added                     [][]any
	Moved                     [][]any
}

func suppressionSiteKey(path string, line any, tool, rule any) string {
	return fmt.Sprintf("%s:%v %v %v", path, line, tool, rule)
}

func TestAddedSuppressionsAgreeWithNativeComments(t *testing.T) {
	file, err := os.Open(suppressionRecords)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var commits []suppressionCommit
	var wants []hazardPair
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<22)
	for lines.Scan() {
		var c suppressionCommit
		if err := json.Unmarshal(lines.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		commits = append(commits, c)
		for _, f := range c.Files {
			// An absent side asks for the other one.
			old, new := f[1], f[2]
			if old == "" {
				old = new
			}
			if new == "" {
				new = old
			}
			wants = append(wants, hazardPair{Project: c.Project, Old: old, New: new})
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	blobs := fetchHazardBlobs(t, wants)
	reader := hazardReader(t)

	type score struct {
		projects                      map[string]bool
		added, moved, widened         tally
		found, right, movedRead, miss int
		unknown                       int
	}
	scores := map[string]*score{}
	for _, c := range commits {
		s := scores[c.Language]
		if s == nil {
			s = &score{projects: map[string]bool{}}
			scores[c.Language] = s
		}
		s.projects[c.Project] = true
		in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}}
		for _, f := range c.Files {
			path, old, new := f[0], f[1], f[2]
			if c.Reverse {
				old, new = new, old
			}
			read := func(id string) *view.ReviewRead {
				if id == "" {
					return nil
				}
				return hazardRead(t, reader, path, blobs[id])
			}
			in.Files = append(in.Files, view.ReviewFile{Path: path, Old: read(old), New: read(new)})
		}
		got := change.ReadHazards(in)
		pathOf := func(at any) string { return c.Files[int(at.(float64))][0] }

		truth, moved := map[string]bool{}, map[string]bool{}
		widened := 0
		for _, a := range c.Added {
			isWidened := a[4].(bool)
			truth[suppressionSiteKey(pathOf(a[0]), a[1], a[2], a[3])] = isWidened
			if isWidened {
				widened++
			}
		}
		for _, m := range c.Moved {
			moved[suppressionSiteKey(pathOf(m[0]), m[1], m[2], m[3])] = true
		}
		s.added.add(len(c.Added), c.Reverse)
		s.moved.add(len(c.Moved), c.Reverse)
		s.widened.add(widened, c.Reverse)

		name := c.Project + " " + c.Commit
		if c.Reverse {
			name += " reversed"
		}
		found := map[string]bool{}
		for _, f := range got.Findings {
			if f.Class != change.SuppressionAdded {
				continue
			}
			key := suppressionSiteKey(f.Path, f.NewLine, f.Tool, f.Rule)
			s.found++
			if moved[key] {
				s.movedRead++
				t.Errorf("%s: moved marker %s read added", name, key)
			}
			isWidened, ok := truth[key]
			if !ok || found[key] {
				t.Logf("%s %s: %s read added", c.Language, name, key)
				continue
			}
			found[key] = true
			s.right++
			if isWidened != (f.OldLine > 0) {
				t.Errorf("%s: %s widened is %v natively, old line %d", name, key, isWidened, f.OldLine)
			}
		}
		for key := range truth {
			if !found[key] {
				s.miss++
				t.Logf("%s %s: %s missed", c.Language, name, key)
			}
		}
		for _, u := range got.Unknown {
			if u.Class == change.SuppressionAdded {
				s.unknown++
				t.Logf("%s %s: %s unknown %s", c.Language, name, u.Path, u.Reason)
			}
		}
	}

	widened := 0
	for _, language := range []string{"go", "python", "typescript"} {
		s := scores[language]
		if s == nil {
			t.Fatalf("%s: no commit recorded", language)
		}
		precision := float64(s.right) / float64(max(s.found, 1))
		recall := float64(s.added.all-s.miss) / float64(max(s.added.all, 1))
		t.Logf("%s: projects %d added %d (reversed %d) moved %d (%d) widened %d (%d) found %d right %d missed %d unknown %d precision %.3f recall %.3f",
			language, len(s.projects), s.added.all, s.added.reversed, s.moved.all, s.moved.reversed, s.widened.all, s.widened.reversed,
			s.found, s.right, s.miss, s.unknown, precision, recall)
		widened += s.widened.all
		if len(s.projects) < 3 || s.added.all < 40 || s.moved.all < 20 {
			t.Errorf("%s: the record is under its counts", language)
		}
		for _, c := range []tally{s.added, s.moved, s.widened} {
			if 2*c.reversed > c.all {
				t.Errorf("%s: %d of %d read in reverse", language, c.reversed, c.all)
			}
		}
		if precision < 1 || recall < 0.95 {
			t.Errorf("%s: precision %.3f recall %.3f, want 1.000 and 0.95", language, precision, recall)
		}
	}
	if widened < 20 {
		t.Errorf("%d widened markers, want 20", widened)
	}
}
