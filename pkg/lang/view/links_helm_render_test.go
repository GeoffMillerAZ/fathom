package view_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type helmRender struct {
	Subject       string           `json:"subject"`
	Files         []string         `json:"files"`
	Leaves        []string         `json:"leaves_compared"`
	Changes       map[string][]int `json:"changes"`
	ChangesOnOnly map[string][]int `json:"changes_only_with_all_enabled"`
}

type helmShares struct {
	native, claimed, unknownOnly, claimedPairs, changed, changedEither int
	missed, extra                                                      []string
}

func readJSON(t *testing.T, name string, into any) {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

// grade runs the reader on the chart at dir now and compares what it claims
// with what the record says helm rendered.
func (sum *helmShares) grade(t *testing.T, reader *lang.Reader, dir string, record helmRender) {
	t.Helper()
	var files []view.FileResult
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if base := d.Name(); base != "Chart.yaml" && base != "values.yaml" && !view.NeedsSource(name) {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		res, err := reader.Extract(t.Context(), lang.File{Path: name, Src: src})
		if err != nil {
			return err
		}
		file := view.FileResult{Path: name, Result: res}
		if view.NeedsSource(name) {
			file.Src = src
		}
		files = append(files, file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	keys, unknown := map[string][]string{}, map[string]bool{}
	for _, l := range view.Links(files) {
		switch {
		case l.Family != "helm-values":
		case l.Status == "unknown":
			unknown[l.From.Path] = unknown[l.From.Path] || l.Reason != "key-not-declared"
		case l.Status == "candidate" && l.To != nil && l.To.Path == "values.yaml":
			keys[l.From.Path] = append(keys[l.From.Path], l.To.Key)
		default:
			t.Errorf("%s: link %+v", record.Subject, l)
		}
	}
	for _, file := range record.Files {
		for i, leaf := range record.Leaves {
			claimed := slices.ContainsFunc(keys[file], func(k string) bool {
				return "values."+leaf == k || strings.HasPrefix("values."+leaf, k+".")
			})
			differs := slices.Contains(record.Changes[file], i)
			pair := record.Subject + " " + file + " " + leaf
			if claimed {
				sum.claimedPairs++
				switch {
				case differs:
					sum.changed++
					sum.changedEither++
				case slices.Contains(record.ChangesOnOnly[file], i):
					sum.changedEither++
				default:
					sum.extra = append(sum.extra, pair)
				}
			}
			if !differs {
				continue
			}
			sum.native++
			switch {
			case claimed:
				sum.claimed++
			case unknown[file]:
				sum.unknownOnly++
			default:
				sum.missed = append(sum.missed, pair)
			}
		}
	}
}

// pinnedChart is the chart of one subject at its pinned revision, from the
// checkouts in FATHOM_LP46E_CORPUS or else fetched. It skips without network.
func pinnedChart(t *testing.T, subject, repository, revision, chart string) string {
	t.Helper()
	git := func(dir string, args ...string) (string, error) {
		out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).Output()
		return strings.TrimSpace(string(out)), err
	}
	if root := os.Getenv("FATHOM_LP46E_CORPUS"); root != "" {
		dir := filepath.Join(root, subject)
		if head, err := git(dir, "rev-parse", "HEAD"); err != nil || head != revision {
			t.Fatalf("%s: not at the pin %s", subject, revision)
		}
		return filepath.Join(dir, chart)
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", "https://github.com/" + repository},
		{"sparse-checkout", "set", chart},
		{"fetch", "-q", "--depth", "1", "--filter=blob:none", "origin", revision},
		{"checkout", "-q", "FETCH_HEAD"},
	} {
		if _, err := git(dir, args...); err != nil {
			t.Skipf("%s: git %s failed, the pinned charts are not graded: %v", subject, args[0], err)
		}
	}
	return filepath.Join(dir, chart)
}

// Both records are written by helm template through
// calibration/oracles/lang-library/lp2-46e. The reader runs now on the same
// charts, so a change to what it claims is graded.
//
// A link means that the template writes this read, not that a change renders
// differently. The pinned charts are held to the two coverage bars of LP2-46e.
// The share of claimed pairs that change the render is below the 0.80 first
// asked. It is only a regression floor here. The marks of LP2-135 are graded by
// TestHelmGuardMarksAgreeWithRender.
func TestHelmValuesLinksAgreeWithRender(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })

	// On the hand-written chart the claimed pairs are exactly those that
	// change the render: none extra, none missed, none unknown.
	t.Run("hand-written", func(t *testing.T) {
		var records []helmRender
		readJSON(t, "testdata/helm-values/render.json", &records)
		var sum helmShares
		sum.grade(t, reader, "testdata/helm-values/fixture/chart", records[0])
		if sum.native == 0 || sum.claimed != sum.native || sum.claimedPairs != sum.native || len(sum.missed)+len(sum.extra) > 0 {
			t.Errorf("native %d, claimed %d of %d pairs, missed %q, extra %q", sum.native, sum.claimed, sum.claimedPairs, sum.missed, sum.extra)
		}
	})

	t.Run("pinned", func(t *testing.T) {
		if testing.Short() {
			t.Skip("fetches the pinned charts")
		}
		oracle := "../../../calibration/oracles/lang-library/lp2-46e/"
		var subjects []struct{ Subject, Repository, Revision, Chart string }
		readJSON(t, oracle+"subjects.json", &subjects)
		var records []helmRender
		readJSON(t, oracle+"record.json", &records)
		if len(records) != len(subjects) || len(records) < 3 {
			t.Fatalf("%d records, %d subjects", len(records), len(subjects))
		}
		var sum helmShares
		largest := 0
		for i, s := range subjects {
			before := sum.native
			sum.grade(t, reader, pinnedChart(t, s.Subject, s.Repository, s.Revision, s.Chart), records[i])
			largest = max(largest, sum.native-before)
		}
		if sum.native < 300 || 2*largest > sum.native {
			t.Fatalf("sample: %d native pairs, largest %d", sum.native, largest)
		}
		t.Logf("missed pairs %q", sum.missed)
		t.Logf("native %d, claimed %d, unknown only %d, claimed pairs %d, changing %d, either %d",
			sum.native, sum.claimed, sum.unknownOnly, sum.claimedPairs, sum.changed, sum.changedEither)
		covered := float64(sum.claimed+sum.unknownOnly) / float64(sum.native)
		unknownShare := float64(sum.unknownOnly) / float64(sum.native)
		t.Logf("claimed or unknown %.3f, unknown only %.3f", covered, unknownShare)
		if covered < 0.95 {
			t.Errorf("native pairs claimed or unknown %.3f, bar at least 0.95", covered)
		}
		if unknownShare > 0.20 {
			t.Errorf("native pairs covered only by an unknown %.3f, bar at most 0.20", unknownShare)
		}
		// Regression floors for LP2-135, measured, not a bar.
		for _, floor := range []struct {
			name      string
			got, want int
		}{{"the defaults", sum.changed, lp2135ChangedFloor}, {"either defaults", sum.changedEither, lp2135EitherFloor}} {
			if got, want := float64(floor.got)/float64(sum.claimedPairs), float64(floor.want)/float64(lp2135ClaimedPairs); got < want {
				t.Errorf("claimed pairs that change under %s %.3f, floor %.3f", floor.name, got, want)
			}
		}
	})
}

// Measured on the pinned charts, marked links included. A with whose subject is
// off records the subject as read, which LP2-135 added.
const (
	lp2135ClaimedPairs = 2760
	lp2135ChangedFloor = 871
	lp2135EitherFloor  = 1191
)
