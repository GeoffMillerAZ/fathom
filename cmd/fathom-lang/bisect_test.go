package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

var _ = registerVerbTest(verbTest{
	Name:   "bisect",
	Recipe: "bisect",
	Cases: map[string]recipeCase{"bisect": {0, "bisect", "jsonl", func(t *testing.T, out, _ string) {
		for _, want := range []string{
			`"path":".github/workflows/ci.yml","entity":"ci.web","name":"actions/checkout","occurrence":1,"last_known":"no","flips":[],"unknown":[]}`,
			`"row":"summary","predicate":"pinned","steps":[".","."],`,
			`"files_read":3,"files_reused":3}`,
		} {
			if !strings.Contains(out, want) {
				t.Errorf("bisect output lacks %s:\n%s", want, out)
			}
		}
	}}},
	Schemas: map[string][]verbShape{"bisect": {
		{"Site", append(jsonTags(bisectSiteRow{}), jsonTags(change.Site{})...)},
		{"Flip", jsonTags(change.Flip{})},
		{"GitSite", append(jsonTags(bisectSiteRow{}), jsonTags(change.Site{})...)},
		{"GitFlip", append(jsonTags(bisectFlip{}), jsonTags(change.Flip{})...)},
		{"Span", jsonTags(change.UnknownSpan{})},
		{"Gap", append(jsonTags(bisectGapRow{}), jsonTags(change.Gap{})...)},
		{"Summary", jsonTags(bisectSummaryRow{})},
		{"Refused", jsonTags(bisectRefusedRow{})},
	}},
})

func TestBisectGolden(t *testing.T) {
	runBisect := func(args ...string) (int, string, string) {
		var out, errw bytes.Buffer
		code := run(context.Background(), append([]string{"bisect"}, args...), strings.NewReader(""), &out, &errw)
		return code, out.String(), errw.String()
	}
	trees := []string{"testdata/bisect/1", "testdata/bisect/2", "testdata/bisect/3"}
	code, out, errw := runBisect(trees...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	checkGolden(t, "bisect.jsonl", []byte(out))
	if _, again, _ := runBisect(trees...); again != out {
		t.Errorf("a second run differs:\n%s", again)
	}
	// A step that cannot be opened is kept, and the run says so.
	code, out, _ = runBisect("testdata/bisect/1", "testdata/bisect/none", "testdata/bisect/2")
	if code != 1 || !strings.Contains(out, `"step":1,"path":".","reason":"tree-unreadable"`) ||
		!strings.Contains(out, `{"from":"no","to":"yes","after":0,"at":2,"line":6}`) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	code, out, errw = runBisect("-predicate", "exported", "testdata/bisect-exported/1", "testdata/bisect-exported/2")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	checkGolden(t, "bisect-exported.jsonl", []byte(out))
	if code, _, _ := runBisect("-predicate", "none", "testdata/bisect/1"); code != 2 {
		t.Errorf("unknown predicate: exit %d, want 2", code)
	}
	if code, _, _ := runBisect(); code != 2 {
		t.Errorf("no directory: exit %d, want 2", code)
	}
}

// gitRepo writes loose objects, as git does, so a test needs no git binary.
type gitRepo struct {
	t   testing.TB
	dir string
}

func (g gitRepo) object(kind string, content []byte) string {
	g.t.Helper()
	full := fmt.Appendf(nil, "%s %d\x00%s", kind, len(content), content)
	id := fmt.Sprintf("%x", sha1.Sum(full))
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	z.Write(full)
	z.Close()
	dir := filepath.Join(g.dir, "objects", id[:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id[2:]), packed.Bytes(), 0o644); err != nil {
		g.t.Fatal(err)
	}
	return id
}

// commit is a commit whose tree holds the one file, or nothing when path is "".
func (g gitRepo) commit(path, text, parent string) string {
	g.t.Helper()
	var tree []byte
	if path != "" {
		mode, parts := "100644", strings.Split(path, "/")
		id := g.object("blob", []byte(text))
		for i := len(parts) - 1; i >= 0; i-- {
			raw, _ := hex.DecodeString(id)
			tree = append(fmt.Appendf(nil, "%s %s\x00", mode, parts[i]), raw...)
			if i > 0 {
				id, mode = g.object("tree", tree), "40000"
			}
		}
	}
	body := "tree " + g.object("tree", tree) + "\n"
	if parent != "" {
		body += "parent " + parent + "\n"
	}
	return g.object("commit", []byte(body+"\nm\n"))
}

var commitFields = regexp.MustCompile(`,"(after|at)_commit":"[0-9a-f]{40}"`)

// TestBisectGitHistoriesEqualDirectories runs the LP2-63a histories twice, as
// commits and as directories, and requires the same sites, flips and gaps.
func TestBisectGitHistoriesEqualDirectories(t *testing.T) {
	f, err := os.Open("../../pkg/lang/change/testdata/flips/histories.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Histories []struct {
			Path  string
			Steps [][2]int
		}
		Texts []string
	}
	if err := json.NewDecoder(z).Decode(&corpus); err != nil {
		t.Fatal(err)
	}
	rows := func(args ...string) (string, int) {
		var out, errw bytes.Buffer
		if code := run(context.Background(), append([]string{"bisect"}, args...), strings.NewReader(""), &out, &errw); code != 0 {
			t.Fatalf("exit %d: %s", code, errw.String())
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		last := lines[len(lines)-1]
		flips := strings.Count(out.String(), `"from":`)
		// The summary differs in what it calls the steps.
		return strings.Join(lines[:len(lines)-1], "\n") + last[strings.Index(last, `"sites":`):], flips
	}
	total := 0
	for n, h := range corpus.Histories {
		repo := gitRepo{t, t.TempDir()}
		root := t.TempDir()
		var dirs, commits []string
		for i, s := range h.Steps {
			dir := filepath.Join(root, fmt.Sprint(i))
			path, text := "", ""
			if s[0] >= 0 {
				path, text = h.Path, corpus.Texts[s[0]]
				writeFile(t, filepath.Join(dir, path), text)
			} else if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			parent := ""
			if i > 0 {
				parent = commits[i-1]
			}
			dirs, commits = append(dirs, dir), append(commits, repo.commit(path, text, parent))
		}
		want, flips := rows(dirs...)
		got, _ := rows("-git", repo.dir, commits[0]+".."+commits[len(commits)-1])
		if got = strings.ReplaceAll(commitFields.ReplaceAllString(got, ""), `"row":"commit-site"`, `"row":"site"`); got != want {
			t.Errorf("history %d:\n git  %s\n dirs %s", n, got, want)
		}
		total += flips
	}
	if total < 40 {
		t.Errorf("only %d flips compared", total)
	}
}

func TestBisectGitRange(t *testing.T) {
	repo := gitRepo{t, t.TempDir()}
	first := repo.commit("Dockerfile", "FROM a:1\n", "")
	second := repo.commit("Dockerfile", "FROM a@sha256:"+strings.Repeat("0", 64)+"\n", first)
	side := repo.commit("", "", first)
	for _, c := range []struct {
		rng  string
		code int
		want string
	}{
		{first + ".." + second, 0, `"after":0,"at":1,"line":1,"after_commit":"` + first + `","at_commit":"` + second + `"`},
		{first + ".." + second, 0, `"steps":["` + first + `","` + second + `"]`},
		{side + ".." + second, 1, `{"schema_version":1,"row":"refused","reason":"old-not-on-chain"}`},
		{"nothing.." + second, 1, `"reason":"not-found"`},
		{first + "..." + second, 2, ""},
		{first, 2, ""},
	} {
		var out, errw bytes.Buffer
		code := run(context.Background(), []string{"bisect", "-git", repo.dir, c.rng}, strings.NewReader(""), &out, &errw)
		if code != c.code || !strings.Contains(out.String(), c.want) {
			t.Errorf("%s: exit %d, want %d\n%s%s", c.rng, code, c.code, out.String(), errw.String())
		}
		if strings.Contains(errw.String(), repo.dir) {
			t.Errorf("%s: the error names the repository's location", c.rng)
		}
	}
}

func writeFile(t testing.TB, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBisectGitSubmoduleIsAGap replaces a directory that holds a pin with a
// submodule. The pin is unread there, never absent, and no flip is made of it.
func TestBisectGitSubmoduleIsAGap(t *testing.T) {
	repo := gitRepo{t, t.TempDir()}
	entry := func(mode, name, id string) []byte {
		raw, _ := hex.DecodeString(id)
		return append(fmt.Appendf(nil, "%s %s\x00", mode, name), raw...)
	}
	commit := func(tree []byte, parent string) string {
		body := "tree " + repo.object("tree", tree) + "\n"
		if parent != "" {
			body += "parent " + parent + "\n"
		}
		return repo.object("commit", []byte(body+"\nm\n"))
	}
	blob := repo.object("blob", []byte("FROM a:1\n"))
	first := commit(entry("40000", "sub", repo.object("tree", entry("100644", "Dockerfile", blob))), "")
	second := commit(entry("160000", "sub", first), first)
	var out, errw bytes.Buffer
	code := run(context.Background(), []string{"bisect", "-git", repo.dir, first + ".." + second}, strings.NewReader(""), &out, &errw)
	for _, want := range []string{
		`"row":"gap","step":1,"path":"sub","reason":"unreadable"`,
		`"unknown":[{"first":1,"last":1,"reason":"unreadable"}]`,
	} {
		if code != 0 || !strings.Contains(out.String(), want) {
			t.Errorf("exit %d, lacks %s:\n%s%s", code, want, out.String(), errw.String())
		}
	}
}
