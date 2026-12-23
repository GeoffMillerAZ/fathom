package view_test

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const factRecords = "../../../calibration/oracles/lang-library/lp2-72a/records.jsonl"

// nativeChange is one change of a family, as the native parsers read the two
// sides (record.py writes it).
type nativeChange struct {
	Family  string `json:"family"`
	Unit    string `json:"unit"`
	Key     string `json:"key"`
	Change  string `json:"change"`
	OldLine int    `json:"old_line"`
	NewLine int    `json:"new_line"`
}

type factPair struct {
	Project, Commit, Path string
	Old, New              string // git blob ids
	Native                []nativeChange
}

// fetchBlobs fetches each project's pinned blobs from github.com into a
// temporary repository and returns them by id. Git checks the bytes against
// the id. The files are public and are never committed here.
func fetchBlobs(t *testing.T, pairs []factPair) map[string][]byte {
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

// factFamily places a row of the delta in a graded family.
func factFamily(path string, c view.FactChange) (nativeChange, bool) {
	row := nativeChange{Change: c.Change, OldLine: c.OldLine, NewLine: c.NewLine}
	job := c.Entity[strings.LastIndex(c.Entity, ".")+1:]
	switch {
	case c.Template == "gha.uses.reference":
		row.Family, row.Unit = "reference", job
	case strings.Contains(c.Template, ".permissions"):
		row.Family, row.Unit = "permission", job
		if scope, ok := strings.CutSuffix(c.Key, ".grant"); ok {
			row.Key = scope[strings.LastIndex(scope, ".")+1:]
		}
	case !strings.HasPrefix(path, ".github/") && strings.HasPrefix(c.Template, "image.") &&
		c.Template != "image.pin_class" && c.Template != "image.value_class":
		row.Family = "image"
	default:
		return row, false
	}
	return row, true
}

// withheld reports whether an unknown row covers the family of a change.
func withheld(unknown []view.FactUnknown, c nativeChange) bool {
	template := map[string]string{"reference": "gha.uses.reference", "permission": ".permissions", "image": "image."}[c.Family]
	for _, u := range unknown {
		if u.Template == "" || strings.Contains(u.Template, template) {
			return true
		}
	}
	return false
}

func TestDiffFactsAgreesWithNativeParsers(t *testing.T) {
	file, err := os.Open(factRecords)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var pairs []factPair
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var pair factPair
		if err := json.Unmarshal(lines.Bytes(), &pair); err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, pair)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	blobs := fetchBlobs(t, pairs)
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	type score struct{ native, found, unknown, rows, right int }
	scores := map[string]*score{"reference": {}, "permission": {}, "image": {}}
	projects := map[string]bool{}
	equal, equalWithUnknown, unclaimed := 0, 0, 0
	for _, pair := range pairs {
		name := pair.Project + " " + pair.Commit[:12] + " " + pair.Path
		var sides [2][]view.FileResult
		for i, src := range [2][]byte{blobs[pair.Old], blobs[pair.New]} {
			result, err := reader.Extract(context.Background(), lang.File{Path: pair.Path, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			sides[i] = []view.FileResult{{Path: pair.Path, Result: result}}
		}
		got := view.DiffFacts(sides[0], sides[1])
		// The dockerfile dialect claims Dockerfile and *.dockerfile. Another
		// suffixed name is not read, so its changes must read unknown and it
		// stands outside recall.
		if base := path.Base(pair.Path); strings.HasPrefix(base, "Dockerfile.") {
			if len(got.Changes) != 0 || len(got.Unknown) == 0 {
				t.Errorf("%s: an unread file must read unknown: %+v", name, got)
			}
			unclaimed += len(pair.Native)
			continue
		}
		projects[pair.Project] = true

		// A change of one image writes a row per key; they are one change.
		rows := map[nativeChange]bool{}
		for _, c := range got.Changes {
			if row, ok := factFamily(pair.Path, c); ok {
				rows[row] = true
			}
		}
		native := map[nativeChange]bool{}
		for _, c := range pair.Native {
			native[c] = true
			s := scores[c.Family]
			s.native++
			switch {
			case rows[c]:
				s.found++
			case withheld(got.Unknown, c):
				s.unknown++
			default:
				t.Errorf("%s: missed and not unknown: %+v", name, c)
			}
		}
		for row := range rows {
			s := scores[row.Family]
			s.rows++
			if native[row] {
				s.right++
			} else {
				t.Errorf("%s: no native change for %+v", name, row)
			}
		}
		if len(pair.Native) == 0 {
			equal++
			if len(got.Unknown) > 0 {
				equalWithUnknown++
			}
		}
	}

	total := 0
	for _, family := range []string{"reference", "permission", "image"} {
		s := scores[family]
		total += s.native
		t.Logf("%s: native %d found %d unknown %d, rows %d right %d", family, s.native, s.found, s.unknown, s.rows, s.right)
		if s.native < 50 {
			t.Errorf("%s: %d native changes, want 50", family, s.native)
		}
		if s.rows != s.right {
			t.Errorf("%s: precision %d/%d, want 1.000", family, s.right, s.rows)
		}
		if s.native > 0 && float64(s.found)/float64(s.native) < 0.95 {
			t.Errorf("%s: recall %d/%d, want 0.95", family, s.found, s.native)
		}
	}
	t.Logf("projects %d, native changes %d, equal files %d (%d with an unknown row), changes in unclaimed files %d",
		len(projects), total, equal, equalWithUnknown, unclaimed)
	if total < 200 || equal < 100 || len(projects) < 3 {
		t.Errorf("short corpus: changes %d, equal %d, projects %d", total, equal, len(projects))
	}
}
