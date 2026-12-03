package repofacts

// The generated git conformance set (LX-44 round 2 item 2): every ordered
// pair of lines from a fixed list of line forms, as a root .gitattributes
// over a.go, with git check-attr's answer for linguist-generated and
// linguist-vendored checked in under testdata. The reader is compared with
// those answers on every run; FATHOM_FILECLASS_GIT=1 compares the checked-in
// answers with the git on PATH, and FATHOM_FILECLASS_GIT_WRITE=1 rewrites
// them from it.
//
// Closed admission: on each case the reader either states git's answer or
// reads unknown with a reason. A stated answer git does not give is a
// divergence and fails the test.

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const gitConfGolden = "testdata/fileclass_gitconf.golden"

// gitConfForm is one line form; the line names attr through %[1]s.
type gitConfForm struct{ id, line string }

// gitConfForms is the fixed form list: each token form and each pattern
// form, for both linguist attributes, plus a line naming both and the use
// of the macro the macro form defines.
func gitConfForms() []gitConfForm {
	per := []gitConfForm{
		{"set", "*.go %[1]s"},
		{"unset", "*.go -%[1]s"},
		{"unspec", "*.go !%[1]s"},
		{"true", "*.go %[1]s=true"},
		{"false", "*.go %[1]s=false"},
		{"valx", "*.go %[1]s=x"},
		{"unsetx", "*.go -%[1]s=x"},
		{"unspecx", "*.go !%[1]s=x"},
		{"invalid", "*.go %[1]s foo@bar"},
		{"builtin", "*.go %[1]s builtin_x"},
		{"second", "*.go %[1]s text"},
		{"comment", "*.go %[1]s # c"},
		{"dashdash", "*.go --%[1]s"},
		{"bare", "*.go %[1]s -"},
		{"quoted", `"*.go" %[1]s`},
		{"negpat", "!*.go %[1]s"},
		{"dirpat", "*.go/ %[1]s"},
		{"literal", "a.go %[1]s"},
		{"macro", "[attr]m %[1]s"},
	}
	var out []gitConfForm
	for _, a := range []struct{ tag, attr string }{{"g", "linguist-generated"}, {"v", "linguist-vendored"}} {
		for _, f := range per {
			out = append(out, gitConfForm{a.tag + "-" + f.id, fmt.Sprintf(f.line, a.attr)})
		}
	}
	return append(out,
		gitConfForm{"both", "*.go linguist-generated -linguist-vendored"},
		gitConfForm{"use", "*.go m"},
	)
}

type gitConfCase struct {
	key   string // "<form> <form>"
	attrs string // the .gitattributes body
}

func gitConfCases() []gitConfCase {
	forms := gitConfForms()
	var cs []gitConfCase
	for _, a := range forms {
		for _, b := range forms {
			cs = append(cs, gitConfCase{a.id + " " + b.id, a.line + "\n" + b.line + "\n"})
		}
	}
	return cs
}

var gitConfAttrs = []string{"linguist-generated", "linguist-vendored"}

// readerAnswer renders the reader's answer for attr the way git check-attr
// prints it, or "" when the reader reads unknown.
func readerAnswer(c *FileClasser, attr string) string {
	if c.macro {
		return ""
	}
	state, value, why := c.attribute("a.go", attr)
	if why != "" {
		return ""
	}
	if state == attrValue {
		return value
	}
	return state
}

func loadGitConf(t *testing.T) (version string, answers map[string][2]string) {
	data, err := os.ReadFile(gitConfGolden)
	if err != nil {
		t.Fatalf("read %s: %v", gitConfGolden, err)
	}
	answers = map[string][2]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "# oracle: "); ok {
			version = v
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			t.Fatalf("%s: bad line %q", gitConfGolden, line)
		}
		answers[f[0]] = [2]string{f[1], f[2]}
	}
	return version, answers
}

// TestFileClassGitConformanceSet compares the reader with the checked-in
// git answers on every generated case: zero divergences, and the counts of
// agreeing and unread verdicts logged for the reading.
func TestFileClassGitConformanceSet(t *testing.T) {
	version, answers := loadGitConf(t)
	cases := gitConfCases()
	if len(answers) != len(cases) {
		t.Fatalf("%s holds %d cases, the generator %d: regenerate it", gitConfGolden, len(answers), len(cases))
	}
	agree, unread, diverge := 0, 0, 0
	byGit := map[string][3]int{} // git answer -> agree, unread, diverge
	for _, k := range cases {
		want, ok := answers[k.key]
		if !ok {
			t.Fatalf("%s has no case %q: regenerate it", gitConfGolden, k.key)
		}
		tree := withAttrs(k.attrs, "a.go")
		c := NewFileClasser(tree, tree.paths())
		for i, attr := range gitConfAttrs {
			got := readerAnswer(c, attr)
			n := byGit[want[i]]
			switch got {
			case want[i]:
				agree++
				n[0]++
			case "":
				unread++
				n[1]++
			default:
				diverge++
				n[2]++
				t.Errorf("divergence %q %s: reader %q, git %q", k.attrs, attr, got, want[i])
			}
			byGit[want[i]] = n
		}
	}
	var keys []string
	for k := range byGit {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		n := byGit[k]
		t.Logf("git %-12q agree %4d  unread %4d  diverge %d", k, n[0], n[1], n[2])
	}
	t.Logf("git conformance set (%s): %d cases, %d verdicts: %d agree, %d unread, %d diverge", version, len(cases), 2*len(cases), agree, unread, diverge)
}

// TestFileClassGitConformanceSetOracle checks the checked-in answers
// against the git on PATH (opt-in), or rewrites them.
func TestFileClassGitConformanceSetOracle(t *testing.T) {
	if os.Getenv("FATHOM_FILECLASS_GIT") == "" {
		t.Skip("opt-in: FATHOM_FILECLASS_GIT=1")
	}
	env := isolatedGitEnv(t)
	ver, err := exec.Command("git", "--version").Output()
	if err != nil {
		t.Skip("git unavailable:", err)
	}
	version := strings.TrimSpace(string(ver))
	dir := t.TempDir()
	init := exec.Command("git", "init", "-q", dir)
	init.Env = env
	if out, err := init.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := gitConfCases()
	got := make(map[string][2]string, len(cases))
	for _, k := range cases {
		if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte(k.attrs), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("git", append([]string{"-C", dir, "check-attr", "-z"}, append(gitConfAttrs, "--", "a.go")...)...)
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%q: check-attr: %v", k.attrs, err)
		}
		parts := strings.Split(string(out), "\x00")
		if len(parts) < 6 || parts[1] != gitConfAttrs[0] || parts[4] != gitConfAttrs[1] {
			t.Fatalf("%q: check-attr -z output %q", k.attrs, out)
		}
		got[k.key] = [2]string{parts[2], parts[5]}
	}
	if os.Getenv("FATHOM_FILECLASS_GIT_WRITE") != "" {
		var b strings.Builder
		fmt.Fprintf(&b, "# LX-44 git conformance set: form pairs as a root .gitattributes over a.go,\n")
		fmt.Fprintf(&b, "# git check-attr's answer for linguist-generated and linguist-vendored.\n")
		fmt.Fprintf(&b, "# Regenerate: FATHOM_FILECLASS_GIT=1 FATHOM_FILECLASS_GIT_WRITE=1 go test ./internal/repofacts -run TestFileClassGitConformanceSetOracle\n")
		fmt.Fprintf(&b, "# oracle: %s\n", version)
		for _, k := range cases {
			fmt.Fprintf(&b, "%s\t%s\t%s\n", k.key, got[k.key][0], got[k.key][1])
		}
		if err := os.MkdirAll(filepath.Dir(gitConfGolden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gitConfGolden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %d cases from %s", len(cases), version)
		return
	}
	want, answers := loadGitConf(t)
	if want != version {
		t.Logf("checked-in answers from %s, oracle %s", want, version)
	}
	for _, k := range cases {
		if answers[k.key] != got[k.key] {
			t.Errorf("%q: checked in %q, git %q", k.attrs, answers[k.key], got[k.key])
		}
	}
	t.Logf("oracle %s: %d cases compared", version, len(cases))
}
