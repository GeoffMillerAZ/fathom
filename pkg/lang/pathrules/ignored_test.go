package pathrules_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
)

// ignoreAnswers renders each answer as "path status file:line reason".
func ignoreAnswers(tree fs.FS, paths ...string) []string {
	var out []string
	for _, a := range pathrules.MatchIgnored(tree, paths...).Paths {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s:%d %s", a.Path, a.Status, a.File, a.Line, a.Reason)))
	}
	return out
}

type deniedFS struct {
	fstest.MapFS
	name string
}

func (d deniedFS) Open(name string) (fs.File, error) {
	if name == d.name {
		return nil, fs.ErrPermission
	}
	return d.MapFS.Open(name)
}

func TestMatchIgnored(t *testing.T) {
	file := func(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }
	tree := fstest.MapFS{
		".gitignore":        file("\xef\xbb\xbf*.log\r\nbuild/\n!keep.log\n/only\ndoc/*.txt\n\\#x\nsp\\ \ntail   \n[!a]z\n"),
		"sub/.gitignore":    file("!*.log\nlater\n!later\n"),
		"build/keep.log":    file(""),
		"build.d/a":         file(""),
		"other/build":       file(""),
		"sub/x.log":         file(""),
		"sub/deep/only":     file(""),
		"link":              {Mode: fs.ModeSymlink},
		"nested/.git":       file("gitdir: x"),
		"nested/a.log":      file(""),
		"linked/real":       file(""),
		"linked/.gitignore": {Mode: fs.ModeSymlink, Data: []byte("real")},
	}
	got := ignoreAnswers(tree, "./a.log", "keep.log", "build", "build/keep.log", "other/build", "sub/x.log", "sub/later",
		"only", "sub/deep/only", "doc/a.txt", "x/doc/a.txt", "#x", "sp ", "tail", "bz", "az", "gone", "gone/", "link/a",
		"nested/a.log", "linked/real", "../up", ".git/config", "a.log")
	want := []string{
		"#x ignored .gitignore:6",
		"../up unknown :0 invalid-path",
		".git/config unknown :0 git-directory",
		"a.log ignored .gitignore:1",
		"az not-ignored :0",
		"build ignored .gitignore:2",
		"build/keep.log ignored .gitignore:2",
		"bz ignored .gitignore:9",
		"doc/a.txt ignored .gitignore:5",
		"gone unknown :0 kind-unknown", // no line of the files reads "gone" alone
		"gone/ not-ignored :0",
		"keep.log not-ignored .gitignore:3",
		"link/a unknown :0 beyond-a-link",
		"linked/real not-ignored :0",
		"nested/a.log unknown :0 nested-repository",
		"only ignored .gitignore:4",
		"other/build not-ignored :0",
		"sp  ignored .gitignore:7",
		"sub/deep/only not-ignored :0",
		"sub/later not-ignored sub/.gitignore:3",
		"sub/x.log not-ignored sub/.gitignore:1",
		"tail ignored .gitignore:8",
		"x/doc/a.txt not-ignored :0",
	}
	// A path no directory-only pattern names answers the same as either kind.
	want[9] = "gone not-ignored :0"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := ignoreAnswers(tree, "new/build"); got[0] != "new/build unknown :0 kind-unknown" {
		t.Errorf("a missing path a directory pattern names: %v", got)
	}
}

// "**" after a literal is definite only where both readings of it agree.
func TestMatchIgnoredCutStars(t *testing.T) {
	tree := fstest.MapFS{".gitignore": {Data: []byte("a**/x\n")}, "a/x": {}, "a/b/x": {}, "ab/x": {}, "b": {}}
	want := []string{
		"a/b/x unknown .gitignore:1 unsupported-pattern",
		"a/x ignored .gitignore:1",
		"ab/x ignored .gitignore:1",
		"b not-ignored :0",
	}
	if got := ignoreAnswers(tree, "a/x", "a/b/x", "ab/x", "b"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestMatchIgnoredGaps(t *testing.T) {
	file := func(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }
	tree := fstest.MapFS{
		".gitignore":     file("kept\nq[\nz[[:nope:]]\nw\\\n"),
		"d/.gitignore":   file("*.o\n"),
		"d/a.o":          file(""),
		"d/a.c":          file(""),
		"big/.gitignore": file(strings.Repeat("#", 1<<20+1)),
		"big/a":          file(""),
	}
	report := pathrules.MatchIgnored(deniedFS{tree, "d/.gitignore"}, "d/a.o", "d/a.c", "big/a", "qa", "za", "wa", "kept", "other")
	var got []string
	for _, a := range report.Paths {
		got = append(got, fmt.Sprintf("%s %s %d %s", a.Path, a.Status, a.Line, a.Reason))
	}
	want := []string{
		"big/a unknown 0 too-large", "d/a.c unknown 0 unreadable", "d/a.o unknown 0 unreadable", "kept ignored 1 ",
		"other not-ignored 0 ", "qa unknown 2 unsupported-pattern", "wa unknown 4 unsupported-pattern", "za unknown 3 unsupported-pattern",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	gaps, _ := json.Marshal(report.Unsupported)
	if string(gaps) != `[{"file":".gitignore","line":2,"reason":"unclosed class"},{"file":".gitignore","line":3,"reason":"unknown class name"},`+
		`{"file":".gitignore","line":4,"reason":"trailing backslash"},{"file":"big/.gitignore","reason":"too-large"},{"file":"d/.gitignore","reason":"unreadable"}]` {
		t.Errorf("gaps: %s", gaps)
	}
}

// ignoreSeed fixes the generated cases.
const ignoreSeed = 0x57b

type ignoreCase struct {
	ignore string // the .gitignore of the case's own directory
	path   string
	dir    bool // the path is a directory
}

// generateIgnoreCases makes count cases of one kind. The pattern is a rewrite
// of the path, so most of them are close to matching it.
func generateIgnoreCases(r *rand.Rand, kind string, count int) []ignoreCase {
	const letters = "abAB01._-"
	const special = " !#*?[]\\:"
	pick := func(s string) string { return string(s[r.IntN(len(s))]) }
	segment := func() string {
		for {
			s := ""
			for range 1 + r.IntN(4) {
				if kind == "escape" && r.IntN(3) == 0 || r.IntN(40) == 0 {
					s += pick(special)
				} else {
					s += pick(letters)
				}
			}
			if s != "." && s != ".." && !strings.EqualFold(s, ".git") && !strings.EqualFold(s, ".gitignore") {
				return s
			}
		}
	}
	class := func(c byte) string {
		if c == '\\' || c == ']' || c == '[' || c == '-' || c == '^' || c == '!' || c == ':' {
			return "?"
		}
		member := string(c)
		switch r.IntN(8) {
		case 0:
			return "[" + pick("abAB01") + member + "]"
		case 1:
			return "[!" + pick("abAB01") + "]"
		case 2:
			return "[^" + member + "]"
		case 3:
			return "[" + []string{"a-z", "A-Z", "0-9", "!a-z", "--0"}[r.IntN(5)] + "]"
		case 4:
			return "[[:" + []string{"alnum", "alpha", "blank", "cntrl", "digit", "graph", "lower", "print", "punct", "space", "upper", "xdigit"}[r.IntN(12)] + ":]]"
		case 5:
			return "[]" + member + "]"
		case 6:
			return "[" + member + []string{"", "-", "[", "[:", "\\]"}[r.IntN(5)] + "]"
		}
		return "[" + member + "]"
	}
	rewrite := func(seg string) string {
		out := ""
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			literal := string(c)
			if strings.ContainsRune(`*?[\`, rune(c)) || (c == '!' || c == '#') && i == 0 || c == ' ' && i == len(seg)-1 {
				literal = `\` + literal
			}
			switch roll := r.IntN(20); {
			case kind == "class" && roll < 8:
				out += class(c)
			case kind == "escape" && roll < 6:
				out += `\` + string(c)
			case roll == 8:
				out += "?"
			case roll == 9:
				out += "*"
			case roll == 10:
				out += "**"
			case roll == 11:
				out += pick(letters)
			case roll == 12:
				out += class(c)
			case roll == 13:
				out += literal + "*"
			default:
				out += literal
			}
		}
		return out
	}
	pattern := func(parts []string) string {
		var segs []string
		for _, s := range parts {
			switch roll := r.IntN(16); {
			case kind == "doublestar" && roll < 6:
				segs = append(segs, []string{"**", "**", "a**", "**b", "***"}[r.IntN(5)])
				if r.IntN(2) == 0 {
					segs = append(segs, rewrite(s))
				}
			case roll == 6:
				segs = append(segs, "*")
			case roll == 7:
				segs = append(segs, "**")
			default:
				segs = append(segs, rewrite(s))
			}
		}
		if r.IntN(4) == 0 {
			segs = segs[r.IntN(len(segs)):]
		}
		if r.IntN(3) == 0 && len(segs) > 1 {
			segs = segs[:1+r.IntN(len(segs)-1)]
		}
		p := strings.Join(segs, "/")
		if kind == "doublestar" && r.IntN(2) == 0 {
			p = []string{"**/" + p, p + "/**", "**" + p, p + "**", p + "/**/"}[r.IntN(5)]
		} else if r.IntN(8) == 0 {
			p = "**/" + p
		}
		if r.IntN(5) == 0 {
			p = "/" + p
		}
		if kind == "slash" || r.IntN(10) == 0 {
			p += "/"
		}
		if r.IntN(12) == 0 {
			p += []string{" ", "  ", `\ `, "\t", "\r"}[r.IntN(5)]
		}
		return p
	}
	out := make([]ignoreCase, count)
	for i := range out {
		parts := make([]string, 1+r.IntN(4))
		for j := range parts {
			parts[j] = segment()
		}
		body := pattern(parts) + "\n"
		switch {
		case kind == "negation":
			first := pattern(parts)
			second := pattern(parts)
			if r.IntN(2) == 0 {
				second = first
			}
			body = first + "\n!" + second + "\n"
		case r.IntN(6) == 0:
			body += []string{"", "!", "#"}[r.IntN(3)] + pattern(parts) + "\n"
		}
		out[i] = ignoreCase{ignore: body, path: strings.Join(parts, "/"), dir: r.IntN(3) == 0}
	}
	return out
}

// checkIgnore is git's answer for each path of root, with every other source of
// patterns turned off: ignored or not, and the file and line that decided.
func checkIgnore(t *testing.T, root string, paths []string) []string {
	t.Helper()
	empty := filepath.Join(t.TempDir(), "excludes")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	git := func(stdin string, args ...string) []byte {
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "core.excludesFile=" + empty,
			"-c", "core.ignorecase=false", "-c", "core.precomposeunicode=false"}, args...)...)
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "GIT_") {
				cmd.Env = append(cmd.Env, kv)
			}
		}
		cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	git("", "init", "-q")
	if err := os.RemoveAll(filepath.Join(root, ".git", "info", "exclude")); err != nil {
		t.Fatal(err)
	}
	fields := strings.Split(string(git(strings.Join(paths, "\x00")+"\x00", "check-ignore", "-z", "--stdin", "-v", "-n", "--no-index")), "\x00")
	if len(fields) != 4*len(paths)+1 {
		t.Fatalf("git answered %d fields for %d paths", len(fields), len(paths))
	}
	out := make([]string, len(paths))
	for i := range paths {
		source, line, pattern := fields[4*i], fields[4*i+1], fields[4*i+2]
		status := pathrules.StatusIgnored
		if source == "" || strings.HasPrefix(pattern, "!") {
			status = pathrules.StatusNotIgnored
		}
		n, _ := strconv.Atoi(line)
		out[i] = fmt.Sprintf("%s %s:%d", status, source, n)
	}
	return out
}

func TestIgnoredAgreesWithGitCheckIgnore(t *testing.T) {
	const perKind = 2000
	kinds := []string{"negation", "class", "doublestar", "slash", "escape"}
	r := rand.New(rand.NewPCG(ignoreSeed, ignoreSeed))
	root := t.TempDir()
	var cases []ignoreCase
	var paths []string
	for _, kind := range kinds {
		for _, c := range generateIgnoreCases(r, kind, perKind) {
			dir := fmt.Sprintf("c%05d", len(cases))
			full := filepath.Join(root, dir, filepath.FromSlash(c.path))
			parent := full
			if !c.dir {
				parent = filepath.Dir(full)
			}
			if err := os.MkdirAll(parent, 0o755); err != nil {
				t.Fatal(err)
			}
			if !c.dir {
				if err := os.WriteFile(full, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, dir, ".gitignore"), []byte(c.ignore), 0o644); err != nil {
				t.Fatal(err)
			}
			cases = append(cases, c)
			paths = append(paths, path.Join(dir, c.path))
		}
	}
	want := checkIgnore(t, root, paths)
	got := map[string]pathrules.IgnoreAnswer{}
	for _, a := range pathrules.MatchIgnored(os.DirFS(root), paths...).Paths {
		got[a.Path] = a
	}
	unknown, bad := map[string]int{}, 0
	seen := map[string]int{}
	for i, p := range paths {
		a, kind := got[p], kinds[i/perKind]
		if a.Status == pathrules.StatusUnknown {
			unknown[a.Reason]++
			continue
		}
		seen[fmt.Sprintf("%s %s", kind, a.Status)]++
		if answer := fmt.Sprintf("%s %s:%d", a.Status, a.File, a.Line); answer != want[i] {
			if bad++; bad <= 10 {
				t.Errorf("case %d %q path %q dir %v: got %s, git %s", i, cases[i].ignore, cases[i].path, cases[i].dir, answer, want[i])
			}
		}
	}
	total := 0
	for _, n := range unknown {
		total += n
	}
	t.Logf("%d pairs, unknown %v, answers %v, %d disagree", len(cases), unknown, seen, bad)
	if bad > 0 || total*100 > len(cases) {
		t.Errorf("%d of %d disagree, %d unknown", bad, len(cases), total)
	}
	for _, kind := range kinds {
		if seen[kind+" ignored"] < 100 || seen[kind+" not-ignored"] < 100 {
			t.Errorf("%s does not reach both answers: %v", kind, seen)
		}
	}
	corpusRecordMeetsBar(t)
}

// corpusRecordMeetsBar reads the run over pinned public projects. The oracle
// beside the record makes it again.
func corpusRecordMeetsBar(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-57b/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Paths         int `json:"paths"`
		Deciding      int `json:"deciding_patterns"`
		Nested        int `json:"nested_ignore_files"`
		Unknown       int `json:"unknown"`
		Disagreements int `json:"disagreements"`
		Subjects      []struct {
			Revision string `json:"revision"`
		} `json:"subjects"`
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if len(record.Subjects) < 5 || record.Paths < 50000 || record.Deciding < 200 || record.Nested < 20 ||
		record.Unknown*100 > record.Paths || record.Disagreements != 0 {
		t.Errorf("the record misses the bar: %+v", record)
	}
}

type unlistedParent struct {
	fstest.MapFS
	err   error
	below bool
}

func (d *unlistedParent) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == "parent" {
		return nil, d.err
	}
	if strings.HasPrefix(name, "parent/") {
		d.below = true
	}
	return d.MapFS.ReadDir(name)
}

func TestMatchIgnoredUnlistedParent(t *testing.T) {
	for _, err := range []error{fs.ErrPermission, fs.ErrNotExist} {
		tree := &unlistedParent{MapFS: fstest.MapFS{
			"parent/link":       {Mode: fs.ModeSymlink, Data: []byte("../target")},
			"target/.gitignore": {Data: []byte("*.log\n")},
		}, err: err}
		got := pathrules.MatchIgnored(tree, "parent/link/run.log")
		if len(got.Paths) != 1 || got.Paths[0].Status != pathrules.StatusUnknown || got.Paths[0].Reason != "unreadable" || tree.below {
			t.Errorf("ReadDir error %v: %+v, read below=%t", err, got, tree.below)
		}
	}
}

func TestCheckIgnoreIsolatesHookEnvironment(t *testing.T) {
	root, foreign := t.TempDir(), t.TempDir()
	t.Setenv("GIT_DIR", filepath.Join(foreign, ".git"))
	t.Setenv("GIT_WORK_TREE", foreign)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := checkIgnore(t, root, []string{"a.log"})
	if !reflect.DeepEqual(got, []string{"ignored .gitignore:1"}) {
		t.Errorf("git used the wrong worktree: %v", got)
	}
	if _, err := os.Stat(filepath.Join(foreign, ".git")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("git wrote outside the fixture: %v", err)
	}
}
