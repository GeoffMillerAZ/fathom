package view_test

import (
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The labels are test functions that a commit of this repository's history
// removed: a "-func Test" line of a _test.go diff whose name no _test.go file
// of that commit declares. They were collected from diff and grep text, not
// from the detector. The file pins the commits with at most three of them.
func TestReadTestConservationFindsLabelledRemovals(t *testing.T) {
	data, err := os.ReadFile("testdata/conservation/removals.tsv")
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", "../../.."}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v (the labels need full history): %v", args, err)
		}
		return out
	}
	labels := map[string][][2]string{}
	total := 0
	for line := range strings.Lines(string(data)) {
		f := strings.Split(strings.TrimSpace(line), "\t")
		labels[f[0]] = append(labels[f[0]], [2]string{f[1], f[2]})
		total++
	}
	if total < 100 {
		t.Fatalf("%d labels, want at least 100", total)
	}
	for commit, want := range labels {
		var sources []view.TestSource
		for status := range strings.Lines(string(git("diff", "--no-renames", "--name-status", commit+"^", commit, "--", "*_test.go"))) {
			kind, path, _ := strings.Cut(strings.TrimSuffix(status, "\n"), "\t")
			s := view.TestSource{Path: path}
			if kind != "A" {
				s.Old = git("show", commit+"^:"+path)
			}
			if kind != "D" {
				s.New = git("show", commit+":"+path)
			}
			sources = append(sources, s)
		}
		got := view.ReadTestConservation(sources)
		var found [][2]string
		for _, r := range got.Removed {
			found = append(found, [2]string{r.Path, r.Name})
		}
		for _, r := range got.Renamed {
			found = append(found, [2]string{r.Old.Path, r.Old.Name})
		}
		for _, label := range want {
			if !slices.Contains(found, label) {
				t.Errorf("%s: %s %s was removed and is not reported", commit, label[0], label[1])
			}
		}
	}
}

func TestReadTestConservationClasses(t *testing.T) {
	old := `package p

func TestGone(t *testing.T)    { one(1) }
func TestRenamed(t *testing.T) { one(2) }
func TestWeak(t *testing.T)    { t.Error(1); t.Fatal(2) }
func TestSkip(t *testing.T)    { one(3) }
`
	new := `package p

func TestNew(t *testing.T)  { one(2) }
func TestWeak(t *testing.T) { t.Error(1) }
func TestSkip(t *testing.T) { t.Skip(); one(3) }
`
	got := view.ReadTestConservation([]view.TestSource{{Path: "a_test.go", Old: []byte(old), New: []byte(new)}})
	want := view.TestConservation{
		Removed: []view.TestPosition{{Path: "a_test.go", Line: 3, Name: "TestGone"}},
		Renamed: []view.TestMove{{Old: view.TestPosition{Path: "a_test.go", Line: 4, Name: "TestRenamed"},
			New: view.TestPosition{Path: "a_test.go", Line: 3, Name: "TestNew"}}},
		Skipped:  []view.TestPosition{{Path: "a_test.go", Line: 5, Name: "TestSkip"}},
		Weakened: []view.TestAssertions{{TestPosition: view.TestPosition{Path: "a_test.go", Line: 4, Name: "TestWeak"}, Before: 2, After: 1}},
		Unknown:  []view.ReviewSectionUnknown{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestReadTestConservationUnreadIsUnknown(t *testing.T) {
	src := []byte("package p\n\nfunc TestA(t *testing.T) { one(1) }\n")
	for name, c := range map[string]struct {
		sources []view.TestSource
		unknown []view.ReviewSectionUnknown
	}{
		"unread new side": {
			[]view.TestSource{{Path: "a_test.go", Old: src, NewUnread: "oversize"}},
			[]view.ReviewSectionUnknown{{Path: "a_test.go", Side: "new", Reason: "oversize"}},
		},
		"unparsed new side": {
			[]view.TestSource{{Path: "a_test.go", Old: src, New: []byte("package")}},
			[]view.ReviewSectionUnknown{{Path: "a_test.go", Side: "new", Reason: view.TestsUnparsed}},
		},
		"possible move target unread": {
			[]view.TestSource{{Path: "a_test.go", Old: src}, {Path: "b_test.go", NewUnread: "oversize"}},
			[]view.ReviewSectionUnknown{{Path: "a_test.go", Side: "old", Reason: view.TestsMoveUnread},
				{Path: "b_test.go", Side: "new", Reason: "oversize"}},
		},
	} {
		got := view.ReadTestConservation(c.sources)
		if len(got.Removed) != 0 || !slices.Equal(got.Unknown, c.unknown) {
			t.Errorf("%s: removed %v, unknown %v, want %v", name, got.Removed, got.Unknown, c.unknown)
		}
	}
}

// A _test.go path the delta did not decide is unread, and a refused tree
// names the root.
func TestReadTestConservationReviewResiduals(t *testing.T) {
	got := view.Review(view.ReviewInput{Delta: view.DeltaResult{
		Old: view.DeltaRoot{Residuals: []view.TreeSkip{{Path: "a_test.go", Reason: view.ResidualOversize}}},
		New: view.DeltaRoot{Refused: "file-limit"},
	}}).Tests.Unknown
	want := []view.ReviewSectionUnknown{{Path: ".", Side: "new", Reason: "file-limit"},
		{Path: "a_test.go", Side: "old", Reason: view.ResidualOversize}}
	if !slices.Equal(got, want) {
		t.Errorf("unknown %v, want %v", got, want)
	}
}
