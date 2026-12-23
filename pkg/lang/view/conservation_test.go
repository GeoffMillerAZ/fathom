package view_test

import (
	"fmt"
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

// A method that only shares its name with a testing method returns something, so its call is neither an assertion
// nor a skip.
func TestReadGoTestsCountsOnlyTestingCalls(t *testing.T) {
	const src = `package a

func TestLookalikes(t *testing.T) {
	_ = fmt.Errorf("x")
	t.Log(err.Error())
	_ = dec.Skip()
	if err := dec.Skip(); err != nil || t.Failed() {
		return status.Errorf(1, "x")
	}
}

func TestReal(t *testing.T) {
	t.Error()
	h.t.Errorf("x")
	defer t.Fail()
	s.T().Skip()
}

func TestWrappedSkip(t *testing.T) {
	c.Skip("why")
}

func TestHelpers(t *testing.T) {
	if !assert.Error(t, err) {
		return
	}
	a := require.New(t)
	ok := a.Error(err)
}
`
	file, ok := view.ReadGoTests("a_test.go", []byte(src))
	if !ok || len(file.Tests) != 4 {
		t.Fatalf("read %v %+v", ok, file.Tests)
	}
	for i, want := range []struct {
		assertions int
		skips      bool
	}{{0, false}, {3, true}, {0, true}, {4, false}} {
		if got := file.Tests[i]; got.Assertions != want.assertions || got.Skips != want.skips {
			t.Errorf("%s: assertions %d skips %v, want %d %v", got.Name, got.Assertions, got.Skips, want.assertions, want.skips)
		}
	}
}

func TestReadTestConservationReadsFuzzExamplesAndSuiteMethods(t *testing.T) {
	const old = `package p

func FuzzParse(f *testing.F) { f.Fuzz(func(t *testing.T, s string) { one(1) }) }
func ExampleRun() {
	Run()
	// Output: ok
}
func ExampleQuiet() {
	Run()
	// unordered output:
	// ok
}
func ExampleCompiled() { two(2) }

func (s *Suite) TestGone() { one(3) }
func (s *Suite[T]) TestWeak() {
	s.Equal(1, 1)
	s.Require().NoError(nil)
	s.Assert().Truef(true, "x")
}
func (s *checks) TestSkip(c *check.C) { one(4) }
func (*checks) TestLess(c *C) { c.Assert(1, Equals, 1); c.Check(2, Equals, 2) }

func (m *mock) TestConnection() error { return nil }
func (m *mock) Retest()               { one(5) }
func (m *mock) TestWith(n int)        { one(6) }
func Fuzzy(f *testing.F)              { one(7) }
func () TestNoReceiver()              { one(8) }
func ExampleUpper() {
	Run()
	// Output: GO
}
func (s *Suite) TestDeny() {
	s.EqualError(nil, "x")
	s.Require().NotErrorIs(nil, nil)
	s.HTTPError(nil, "GET", "/", nil)
	s.Assert().NotErrorAs(nil, nil)
}
`
	const now = `package p

func ExampleLower() {
	Run()
	// Output: go
}
func (s *Suite) TestDeny() {}

func ExampleRun() {
	Run()
	// no longer checked
}
func (s *Suite[T]) TestWeak() {
	s.Equal(1, 1)
}
func (s *checks) TestSkip(c *check.C) { c.Skip("later"); one(4) }
func (*checks) TestLess(c *C) { c.Assert(1, Equals, 1) }
`
	got := view.ReadTestConservation([]view.TestSource{{Path: "a_test.go", Old: []byte(old), New: []byte(now)}})
	names := func(list []view.TestPosition) (out []string) {
		for _, p := range list {
			out = append(out, p.Name)
		}
		return out
	}
	if want := []string{"FuzzParse", "ExampleQuiet", "Suite.TestGone", "ExampleUpper"}; !slices.Equal(names(got.Removed), want) {
		t.Errorf("removed %q", names(got.Removed))
	}
	if want := []string{"ExampleRun", "checks.TestSkip"}; !slices.Equal(names(got.Skipped), want) {
		t.Errorf("skipped %q", names(got.Skipped))
	}
	var weakened []string
	for _, w := range got.Weakened {
		weakened = append(weakened, fmt.Sprintf("%s %d %d", w.Name, w.Before, w.After))
	}
	slices.Sort(weakened)
	if want := []string{"Suite.TestDeny 4 0", "Suite.TestWeak 3 1", "checks.TestLess 2 1"}; !slices.Equal(weakened, want) {
		t.Errorf("weakened %q", weakened)
	}
	if len(got.Renamed) != 0 || len(got.Unknown) != 0 {
		t.Errorf("renamed %+v unknown %+v", got.Renamed, got.Unknown)
	}
}
