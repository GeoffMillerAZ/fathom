package pathrules_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
)

func ownersTree(files map[string]string) fstest.MapFS {
	tree := fstest.MapFS{}
	for name, body := range files {
		tree[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return tree
}

// brief spells an answer as "status line owner..." or "unknown reason line".
func brief(a pathrules.Answer) string {
	s := a.Status
	if a.Reason != "" {
		s += " " + a.Reason
	}
	if a.Line != 0 {
		s += " " + string(rune('0'+a.Line/10)) + string(rune('0'+a.Line%10))
	}
	for _, o := range a.Owners {
		s += " " + o.Kind + o.Handle
	}
	return s
}

func checkOwners(t *testing.T, file string, want map[string]string) {
	t.Helper()
	tree := ownersTree(map[string]string{"CODEOWNERS": file})
	for path, expect := range want {
		got := pathrules.MatchOwners(tree, path).Paths
		if len(got) != 1 || brief(got[0]) != expect {
			t.Errorf("%q: got %v, want %q", path, got, expect)
		}
	}
}

// A pattern ending in "**/" names directories, as in git, so a file directly
// in the directory before it is not owned.
func TestMatchOwnersTrailingDoubleStarSlash(t *testing.T) {
	checkOwners(t, "/foo/**/ @a\n", map[string]string{"foo/x": "no-rule", "foo/sub/y": "owned 01 handle@a", "foo/s/t/y": "owned 01 handle@a"})
	checkOwners(t, "/**/ @a\n", map[string]string{"x": "no-rule", "d/x": "owned 01 handle@a"})
}

// Every pattern of GitHub's CODEOWNERS documentation, with owners and paths of our own.
func TestMatchOwnersDocumentationExamples(t *testing.T) {
	checkOwners(t, "*       @a @b\n", map[string]string{"x/y.c": "owned 01 handle@a handle@b"})
	checkOwners(t, "*  @a\n*.js    @js #inline comment\n", map[string]string{
		"a.js": "owned 02 handle@js", "a/b/c.js": "owned 02 handle@js", "a.go": "owned 01 handle@a"})
	checkOwners(t, "*.go docs@example.com\n", map[string]string{"a/b.go": "owned 01 email"})
	checkOwners(t, "*.txt @octo-org/octocats\n", map[string]string{"a/b.txt": "owned 01 handle@octo-org/octocats"})
	checkOwners(t, "/build/logs/ @d\n", map[string]string{
		"build/logs/a": "owned 01 handle@d", "build/logs/x/a": "owned 01 handle@d", "x/build/logs/a": "no-rule"})
	checkOwners(t, "docs/*  docs@example.com\n", map[string]string{
		"docs/getting-started.md": "owned 01 email", "docs/build-app/troubleshooting.md": "no-rule"})
	checkOwners(t, "apps/ @o\n", map[string]string{"apps/a": "owned 01 handle@o", "x/apps/y/a": "owned 01 handle@o"})
	checkOwners(t, "/docs/ @d\n", map[string]string{"docs/a/b": "owned 01 handle@d", "x/docs/a": "no-rule"})
	checkOwners(t, "/scripts/ @d @o\n", map[string]string{"scripts/a": "owned 01 handle@d handle@o"})
	checkOwners(t, "**/logs @o\n", map[string]string{
		"logs/a": "owned 01 handle@o", "build/logs/a": "owned 01 handle@o", "a/b/logs/c/d": "owned 01 handle@o"})
	checkOwners(t, "/apps/ @o\n/apps/github\n", map[string]string{
		"apps/a": "owned 01 handle@o", "apps/github/a": "rule-without-owner 02"})
	checkOwners(t, "/apps/ @o\n/apps/github @d\n", map[string]string{"apps/github/a": "owned 02 handle@d"})
	checkOwners(t, "/.github/ @o\n/.github/CODEOWNERS @d\n", map[string]string{
		".github/CODEOWNERS": "owned 02 handle@d", ".github/x": "owned 01 handle@o"})
}

// A line that is not evaluated hides every earlier answer and no later one.
func TestMatchOwnersUnevaluatedLines(t *testing.T) {
	for _, line := range []string{"!x @a", "a[0-9] @a", `a\ b @a`, "[Section]", "/ @a", "a//b @a", "a/*** @a", "a#b @a"} {
		checkOwners(t, "/f @a\n"+line+"\n/g @a\n", map[string]string{
			"g": "owned 03 handle@a", "f": "unknown unsupported-line 02", "z": "unknown unsupported-line 02"})
	}
	// An owner that is not read hides only what its pattern matches.
	checkOwners(t, "* @a\n/f nobody\n", map[string]string{"f": "unknown owner-syntax 02", "g": "owned 01 handle@a"})
	// Whether a partial wildcard owns a matched directory is not documented.
	checkOwners(t, "* @a\n/src/x* @b\n", map[string]string{
		"src/xy": "owned 02 handle@b", "src/xy/f": "unknown directory-under-wildcard 02", "src/f": "owned 01 handle@a"})
	// A tab also starts an inline comment.
	checkOwners(t, "f @a\t# @b\r\n", map[string]string{"f": "owned 01 handle@a"})
}

func TestMatchOwnersFileChoiceAndGaps(t *testing.T) {
	tree := ownersTree(map[string]string{".github/CODEOWNERS": "* @a\n", "CODEOWNERS": "* @b\n", "docs/CODEOWNERS": "* @c\n", "d/f": ""})
	report := pathrules.MatchOwners(tree, "./z", "a", "z", "d", "../x")
	if report.File != ".github/CODEOWNERS" || !reflect.DeepEqual(report.Ignored, []string{"CODEOWNERS", "docs/CODEOWNERS"}) {
		t.Errorf("file %q, ignored %v", report.File, report.Ignored)
	}
	var got []string
	for _, a := range report.Paths {
		got = append(got, a.Path+" "+brief(a))
	}
	want := []string{"../x unknown invalid-path", "a owned 01 handle@a", "d unknown is-a-directory", "z owned 01 handle@a"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if r := pathrules.MatchOwners(ownersTree(nil), "a"); r.File != "" || brief(r.Paths[0]) != "no-rule" {
		t.Errorf("no file: %+v", r)
	}
	big := ownersTree(map[string]string{"CODEOWNERS": "* @a\n" + strings.Repeat("#", 3<<20)})
	if r := pathrules.MatchOwners(big, "a"); r.Reason != "too-large" || brief(r.Paths[0]) != "unknown too-large" {
		t.Errorf("large file: %+v", r)
	}
}

// ownerTotals excludes the full rule count. The record keeps only sampled rules per project.
type ownerTotals struct {
	Paths        int `json:"paths"`
	Overridden   int `json:"overridden"`
	NoRule       int `json:"no_rule"`
	Unknown      int `json:"unknown"`
	Disagreement int `json:"disagreements"`
}

// ownersRecord is what calibration/oracles/lang-library/lp2-57a writes: rule
// lines without owners, the reference matcher's line for probe paths made from
// those rules, and counts and digests for the tracked files of each project.
type ownersRecord struct {
	Subjects []struct {
		ownerTotals
		Repository string `json:"repository"`
		Rules      []struct {
			Line    int    `json:"line"`
			Pattern string `json:"pattern"`
			Owned   bool   `json:"owned"`
		} `json:"rules"`
		Probes []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
			// Unknown is the reason this probe is expected to read unknown.
			Unknown string `json:"unknown"`
		} `json:"probes"`
	} `json:"subjects"`
	Rules int `json:"rules"`
	ownerTotals
}

func TestOwnersAgreeWithReferenceMatcher(t *testing.T) {
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-57a/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var record ownersRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if len(record.Subjects) < 5 || record.Rules < 300 || record.Paths < 20000 || record.Overridden < 1000 ||
		record.NoRule < 200 || record.Unknown*20 > record.Paths || record.Disagreement != 0 {
		t.Errorf("the record misses the bar: %d subjects, %d rules, %d paths, %d overridden, %d without rule, %d unknown, %d disagree",
			len(record.Subjects), record.Rules, record.Paths, record.Overridden, record.NoRule, record.Unknown, record.Disagreement)
	}
	var sum ownerTotals
	for _, s := range record.Subjects {
		sum.Paths += s.Paths
		sum.Overridden += s.Overridden
		sum.NoRule += s.NoRule
		sum.Unknown += s.Unknown
		sum.Disagreement += s.Disagreement
		var lines []string
		status := map[int]string{0: pathrules.StatusNoRule}
		for _, r := range s.Rules {
			for len(lines) < r.Line-1 {
				lines = append(lines, "")
			}
			line := r.Pattern
			status[r.Line] = pathrules.StatusWithoutOwner
			if r.Owned {
				status[r.Line] = pathrules.StatusOwned
				line += " @o"
			}
			lines = append(lines, line)
		}
		var paths []string
		want, unsure := map[string]int{}, map[string]string{}
		for _, p := range s.Probes {
			paths = append(paths, p.Path)
			want[p.Path] = p.Line
			// The only gap these rule lines have: a file under a wildcard match.
			if p.Unknown != "" && p.Unknown != "directory-under-wildcard" {
				t.Errorf("%s: %s: unexpected pinned reason %s", s.Repository, p.Path, p.Unknown)
			}
			unsure[p.Path] = p.Unknown
		}
		definite := 0
		for _, a := range pathrules.MatchOwners(ownersTree(map[string]string{"CODEOWNERS": strings.Join(lines, "\n")}), paths...).Paths {
			if a.Reason != unsure[a.Path] {
				t.Errorf("%s: %s: unknown reason %q, pinned %q", s.Repository, a.Path, a.Reason, unsure[a.Path])
			}
			if unsure[a.Path] != "" {
				if a.Status != pathrules.StatusUnknown {
					t.Errorf("%s: %s: got %s, expected unknown", s.Repository, a.Path, a.Status)
				}
				continue
			}
			definite++
			if line := want[a.Path]; a.Line != line || a.Status != status[line] {
				t.Errorf("%s: %s: got %s at %d, reference %s at %d", s.Repository, a.Path, a.Status, a.Line, status[line], line)
			}
		}
		if definite == 0 {
			t.Errorf("%s: no definite probe", s.Repository)
		}
	}
	if sum != record.ownerTotals {
		t.Errorf("sum of project counts %+v differs from totals %+v", sum, record.ownerTotals)
	}
}

func TestMatchOwnersLinkedParent(t *testing.T) {
	for _, dir := range []string{".github", "docs"} {
		t.Run(dir, func(t *testing.T) {
			tree := ownersTree(map[string]string{"target/CODEOWNERS": "* @linked\n"})
			tree[dir] = &fstest.MapFile{Mode: os.ModeSymlink, Data: []byte("target")}
			if dir == ".github" {
				tree["CODEOWNERS"] = &fstest.MapFile{Data: []byte("* @fallback\n")}
			}
			report := pathrules.MatchOwners(tree, "a.go")
			if report.File != dir+"/CODEOWNERS" || report.Reason != "unreadable" ||
				len(report.Paths) != 1 || brief(report.Paths[0]) != "unknown unreadable" {
				t.Errorf("linked rule directory: %+v", report)
			}
			if dir == "docs" {
				tree["CODEOWNERS"] = &fstest.MapFile{Data: []byte("* @root\n")}
				if got := pathrules.MatchOwners(tree, "a.go"); got.File != "CODEOWNERS" || brief(got.Paths[0]) != "owned 01 handle@root" || len(got.Ignored) != 0 {
					t.Errorf("lower priority link: %+v", got)
				}
			}
		})
	}
}
