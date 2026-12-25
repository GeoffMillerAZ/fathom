package deps

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var recordShell = flag.Bool("record-shell", false, "run the seeded scripts in bash and store what each sourced")

const shellRecording = "testdata/shell-bash.json"

// shellMarker is the first command of every seeded file, so a trace line with
// it says the file was entered.
const shellMarker = ": body\n"

// shellForms are ways to write a source command. LIB stands for the case's
// library under lib/ and UP for the path from the script's directory to root.
var shellForms = []string{
	`. "$(dirname "$0")/UPlib/LIB"`,
	`source "$(dirname "${BASH_SOURCE[0]}")/UPlib/LIB"`,
	"here=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\n. \"$here/UPlib/LIB\"",
	"DIR=$(cd -P -- \"$(dirname -- \"${BASH_SOURCE[0]}\")\" >/dev/null 2>&1 && pwd -P)\nsource \"$DIR/UPlib/LIB\"",
	`. "${BASH_SOURCE%/*}/UPlib/LIB"`,
	`source lib/LIB`,
	`. UPlib/LIB`,
	"x=lib/LIB\n. \"$x\"",
	`eval ". lib/LIB"`,
	`command source "$(dirname "${BASH_SOURCE[0]}")/UPlib/LIB"`,
	`builtin . "$(dirname "$BASH_SOURCE")/UPlib/LIB"`,
	`command -p source lib/LIB`,
	"shopt -s expand_aliases\nalias inc=source\ninc lib/LIB",
	"shopt -s expand_aliases\nalias dot='.'\ndot lib/LIB",
	`bash -c 'source lib/LIB'`,
	`"source" lib/LIB`,
	`s\ource lib/LIB`,
	`'.' lib/LIB`,
	"s=source\n$s lib/LIB",
	`time . lib/LIB`,
	`trap '. lib/LIB' EXIT`,
	"load() { source \"$1\"; }\nload lib/LIB",
	"cd lib\n. ./LIB",
	`for f in "$(dirname "$0")"/UPlib/LIB; do . "$f"; done`,
	`source -- lib/LIB`,
	"bash <<'EOF'\n. lib/LIB\nEOF",
	"echo '. lib/LIB' | bash",
	"BASE=$(dirname \"$0\")/UP.\n. \"$BASE/lib/LIB\"",
	"D=$(dirname \"${BASH_SOURCE[0]}\")\n. \"$D/UPlib/sets.sh\"\n. \"$D/UPlib/LIB\"",
}

func shellTree() map[string]string {
	tree := map[string]string{"lib/sets.sh": shellMarker + "D=$(cd \"$(dirname \"${BASH_SOURCE[0]}\")/../other/deeper\" && pwd)\n"}
	for i, form := range shellForms {
		lib := fmt.Sprintf("l%02d.sh", i)
		tree["lib/"+lib] = shellMarker
		if strings.Contains(form, "sets.sh") {
			tree["other/lib/"+lib] = shellMarker
			tree["other/deeper/.keep"] = ""
		}
		for name, up := range map[string]string{fmt.Sprintf("bin/s%02d.sh", i): "../", fmt.Sprintf("s%02d.sh", i): ""} {
			tree[name] = shellMarker + strings.NewReplacer("LIB", lib, "UP", up).Replace(form) + "\n"
		}
	}
	// A chain, and a library that reads $0.
	tree["lib/chain.sh"] = shellMarker + ". \"${BASH_SOURCE%/*}/l00.sh\"\n"
	tree["lib/zero.sh"] = shellMarker + ". \"$(dirname \"$0\")/l01.sh\"\n"
	tree["chain.sh"] = shellMarker + ". \"$(dirname \"$0\")/lib/chain.sh\"\n. \"$(dirname \"$0\")/lib/zero.sh\"\n"
	return tree
}

type shellAnswers struct {
	Tree  string      `json:"tree"`
	Pairs [][2]string `json:"pairs"`
}

func shellDigest(tree map[string]string) string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		fmt.Fprintf(h, "%q %q\n", name, tree[name])
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func recordShellAnswers(t *testing.T, tree map[string]string) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, src := range tree {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	entered := regexp.MustCompile(`(?m)^\++@([^@\n]*)@([^@\n]*)@([^@\n]*)@: body$`)
	seen := map[[2]string]bool{}
	for _, entry := range slices.Sorted(maps.Keys(tree)) {
		if !strings.HasSuffix(entry, ".sh") {
			continue
		}
		for _, dir := range []string{root, filepath.Join(root, path.Dir(entry))} {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			cmd := exec.CommandContext(ctx, bash, "-c", `export SHELLOPTS; set -x; exec "$1" -x "$0"`, filepath.Join(root, entry), bash)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "BASH_ENV=", "CDPATH=", "PATH="+filepath.Dir(bash)+":/usr/bin:/bin", "PS4=+@${PWD}@${BASH_SOURCE[1]-}@${BASH_SOURCE[0]-}@")
			// Bash 3.2 cuts a long PS4, so record with bash 4 or later.
			// A form that does not work from this directory fails, which is an answer.
			trace, _ := cmd.CombinedOutput()
			cancel()
			for _, m := range entered.FindAllStringSubmatch(string(trace), -1) {
				rel := func(name string) string {
					if !filepath.IsAbs(name) {
						name = filepath.Join(m[1], name)
					}
					r, err := filepath.Rel(root, filepath.Clean(name))
					if err != nil {
						t.Fatal(err)
					}
					return filepath.ToSlash(r)
				}
				if m[3] == "" {
					continue
				}
				from, to := entry, rel(m[3])
				if m[2] != "" {
					from = rel(m[2])
				}
				if from != to {
					seen[[2]string{from, to}] = true
				}
			}
		}
	}
	pairs := slices.SortedFunc(maps.Keys(seen), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	data, err := json.MarshalIndent(shellAnswers{shellDigest(tree), pairs}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shellRecording, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestShellDepsAgreeWithBash(t *testing.T) {
	tree := shellTree()
	if *recordShell {
		recordShellAnswers(t, tree)
	}
	data, err := os.ReadFile(shellRecording)
	if err != nil {
		t.Fatal(err)
	}
	var want shellAnswers
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if want.Tree != shellDigest(tree) {
		t.Fatal("the recording is stale: run with -record-shell")
	}
	view := fstest.MapFS{}
	var inputs []Input
	for name, src := range tree {
		view[name] = &fstest.MapFile{Data: []byte(src), Mode: fs.FileMode(0o644)}
		if strings.HasSuffix(name, ".sh") {
			inputs = append(inputs, Input{Path: name})
		}
	}
	if len(inputs) < 40 {
		t.Fatalf("seeded %d scripts, want at least 40", len(inputs))
	}
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	files, err := reader.ReadFiles(t.Context(), view, inputs)
	if err != nil {
		t.Fatal(err)
	}
	read, edges := map[string]FileDeps{}, 0
	for _, f := range files {
		read[f.Path] = f
		for _, e := range f.Edges {
			edges++
			if e.Kind != KindImport || !slices.Contains(want.Pairs, [2]string{f.Path, e.To}) {
				t.Errorf("edge bash did not source: %s -> %s", f.Path, e.To)
			}
		}
	}
	for _, p := range want.Pairs {
		f := read[p[0]]
		if f.Complete && !slices.ContainsFunc(f.Edges, func(e Edge) bool { return e.To == p[1] }) {
			t.Errorf("sourced file missed by a complete read: %s -> %s", p[0], p[1])
		}
	}
	// The forms under the script's directory must read complete.
	for _, i := range []int{1, 3, 4, 9, 10} {
		for _, name := range []string{fmt.Sprintf("s%02d.sh", i), fmt.Sprintf("bin/s%02d.sh", i)} {
			if f := read[name]; !f.Complete || len(f.Edges) != 1 {
				t.Errorf("%s: complete %v, %d edges", name, f.Complete, len(f.Edges))
			}
		}
	}
	if edges < 20 || len(want.Pairs) < 40 {
		t.Errorf("%d edges over %d sourced pairs: the tree proves too little", edges, len(want.Pairs))
	}
}

func TestShellDepsGaps(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		src  string
		code UnknownCode
	}{
		{`. "$(dirname "${BASH_SOURCE[0]}")/absent.sh"`, UnknownMissingConfig},
		{`. "$(dirname "${BASH_SOURCE[0]}")/../out.sh"`, UnknownOutsideTree},
		{`. /etc/profile`, UnknownOutsideTree},
		{`. "$x"`, UnknownComputedPath},
		{`if true; then`, UnknownParseError},
	} {
		f, err := reader.ReadFile(t.Context(), fstest.MapFS{}, Input{Path: "a.sh"}, []byte(c.src+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if f.Complete || !slices.ContainsFunc(f.Unknowns, func(u Unknown) bool { return u.Code == c.code }) {
			t.Errorf("%s: complete %v, unknowns %v, want %s", c.src, f.Complete, f.Unknowns, c.code)
		}
	}
	f, err := reader.ReadFile(t.Context(), fstest.MapFS{}, Input{Path: "a.sh"}, []byte("command -v source\nfind . -name x\nbash other.sh\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !f.Complete {
		t.Errorf("a script that sources nothing: %v", f.Unknowns)
	}
}
