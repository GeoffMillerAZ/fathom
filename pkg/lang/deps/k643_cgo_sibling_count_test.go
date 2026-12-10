package deps_test

import (
	"bufio"
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// k643Pin is one row of the operator's pin list: name, URL, commit, pool.
type k643Pin struct{ Name, URL, Commit, Pool string }

// k643Subject is the count for one pinned subject. MarkedWithSibling lists the
// marked files whose own directory scan meets a target-named sibling that
// imports "C". The sibling scan classes such a sibling by its name before it
// parses it, so the product reads that emission as membership (K643).
type k643Subject struct {
	Name              string              `json:"name"`
	Commit            string              `json:"commit"`
	Pool              string              `json:"pool"`
	TrackedGo         int                 `json:"tracked_go"`
	Marked            int                 `json:"marked"`
	CgoTargetNamed    []string            `json:"cgo_target_named"`
	CgoTargetSibling  []string            `json:"cgo_target_named_sibling"`
	MarkedWithSibling map[string][]string `json:"marked_with_cgo_target_sibling"`
	BatchError        bool                `json:"batch_error"`
}

// TestK643CgoTargetSiblingCount counts, on each operator-supplied pin, the
// target-named Go files that import "C", the ones another file's sibling scan
// meets, and the files the default measured reader marks with
// complete_kinds ["embed","import"] that have such a sibling (F138-R6).
// Test-only: no product change, the pins and checkouts come from the operator.
func TestK643CgoTargetSiblingCount(t *testing.T) {
	if os.Getenv("FATHOM_K643_COUNT") != "1" {
		t.Skip("opt-in K643 cgo target-named sibling count")
	}
	root := requiredPythonEnv(t, "FATHOM_K643_ROOT")
	pins := k643Pins(t, requiredPythonEnv(t, "FATHOM_K643_PINS"))
	output := requiredPythonEnv(t, "FATHOM_K643_OUTPUT")
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	var out []k643Subject
	marked, withSibling := 0, 0
	for _, pin := range pins {
		tree, goFiles := k643Freeze(t, filepath.Join(root, pin.Name), pin.Commit)
		inputs := make([]deps.Input, len(goFiles))
		for i, name := range goFiles {
			inputs[i] = deps.Input{Path: name, Dialect: "go"}
		}
		files, readErr := reader.ReadFiles(t.Context(), covView(tree), inputs)
		if len(files) != len(goFiles) {
			t.Fatalf("%s: reader returned %d of %d files", pin.Name, len(files), len(goFiles))
		}
		row := k643Count(tree, goFiles, files)
		row.Name, row.Commit, row.Pool, row.BatchError = pin.Name, pin.Commit, pin.Pool, readErr != nil
		if after, _ := k643Freeze(t, filepath.Join(root, pin.Name), pin.Commit); !k643Same(tree, after) {
			t.Fatalf("%s: tracked input changed during the count", pin.Name)
		}
		marked += row.Marked
		withSibling += len(row.MarkedWithSibling)
		t.Logf("%s: tracked Go %d, marked %d, cgo target-named %d, met by a sibling scan %d, marked with such a sibling %d",
			pin.Name, row.TrackedGo, row.Marked, len(row.CgoTargetNamed), len(row.CgoTargetSibling), len(row.MarkedWithSibling))
		out = append(out, row)
	}
	covWrite(t, filepath.Join(output, "k643-count.json"), asJSON(t, out))
	t.Logf("K643: %d subjects, %d marked files, %d marked files with a target-named cgo sibling", len(out), marked, withSibling)
}

// TestK643CountFindsAPositive shows the counter's power on a synthetic tree.
func TestK643CountFindsAPositive(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":         {Data: []byte("module example.org/p\n\ngo 1.26.2\n")},
		"p/p.go":         {Data: []byte("package p\n")},
		"p/q_linux.go":   {Data: []byte("package p\n\nimport \"C\"\n")},
		"o/o.go":         {Data: []byte("package o\n")},
		"o/w_windows.go": {Data: []byte("package o\n")},
		"o/_c_linux.go":  {Data: []byte("package o\n\nimport \"C\"\n")},
	}
	goFiles := []string{"o/_c_linux.go", "o/o.go", "o/w_windows.go", "p/p.go", "p/q_linux.go"}
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]deps.Input, len(goFiles))
	for i, name := range goFiles {
		inputs[i] = deps.Input{Path: name, Dialect: "go"}
	}
	files, _ := reader.ReadFiles(t.Context(), covView(tree), inputs)
	row := k643Count(tree, goFiles, files)
	if !slices.Equal(row.CgoTargetNamed, []string{"p/q_linux.go"}) ||
		!slices.Equal(row.CgoTargetSibling, []string{"p/q_linux.go"}) {
		t.Fatalf("cgo target-named files misread: %+v", row)
	}
	if got := row.MarkedWithSibling["p/p.go"]; !slices.Equal(got, []string{"p/q_linux.go"}) || len(row.MarkedWithSibling) != 1 {
		t.Fatalf("marked files with a cgo target-named sibling = %v", row.MarkedWithSibling)
	}
}

// k643Count applies the sibling scan's own filter: the reading file's
// directory, names that start with neither "." nor "_", and test companions
// only when the reading file is itself a test file.
func k643Count(tree fstest.MapFS, goFiles []string, files []deps.FileDeps) k643Subject {
	row := k643Subject{TrackedGo: len(goFiles), MarkedWithSibling: map[string][]string{}}
	byDir := map[string][]string{}
	for _, name := range goFiles {
		byDir[path.Dir(name)] = append(byDir[path.Dir(name)], name)
	}
	cgo := map[string]bool{}
	for _, name := range goFiles {
		// go/build ignores a file whose name starts with "." or "_", so it is
		// never a target-named file whatever its suffix.
		base := path.Base(name)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			continue
		}
		if deps.GoConditionalName(base) && k643ImportsC(tree[name].Data) {
			cgo[name] = true
			row.CgoTargetNamed = append(row.CgoTargetNamed, name)
		}
	}
	met := map[string]bool{}
	for _, name := range goFiles {
		for _, sibling := range k643Siblings(name, byDir[path.Dir(name)]) {
			if cgo[sibling] {
				met[sibling] = true
			}
		}
	}
	for name := range met {
		row.CgoTargetSibling = append(row.CgoTargetSibling, name)
	}
	slices.Sort(row.CgoTargetSibling)
	for _, f := range files {
		if f.Dialect != "go" || !slices.Contains(f.CompleteKinds, deps.KindImport) || !slices.Contains(f.CompleteKinds, deps.KindEmbed) {
			continue
		}
		row.Marked++
		var hits []string
		for _, sibling := range k643Siblings(f.Path, byDir[path.Dir(f.Path)]) {
			if cgo[sibling] {
				hits = append(hits, sibling)
			}
		}
		if len(hits) > 0 {
			row.MarkedWithSibling[f.Path] = hits
		}
	}
	return row
}

func k643Siblings(current string, dir []string) []string {
	readingTest := strings.HasSuffix(current, "_test.go")
	var out []string
	for _, name := range dir {
		base := path.Base(name)
		if name == current || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") ||
			(!readingTest && strings.HasSuffix(base, "_test.go")) {
			continue
		}
		out = append(out, name)
	}
	return out
}

func k643ImportsC(src []byte) bool {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if err != nil {
		return false
	}
	for _, spec := range f.Imports {
		if raw, _ := strconv.Unquote(spec.Path.Value); raw == "C" {
			return true
		}
	}
	return false
}

func k643Pins(t *testing.T, name string) []k643Pin {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal("K643 pins unavailable")
	}
	var out []k643Pin
	scan := bufio.NewScanner(bytes.NewReader(data))
	for scan.Scan() {
		fields := strings.Split(scan.Text(), "\t")
		if len(fields) != 4 || len(fields[2]) != 40 {
			t.Fatal("K643 pin row malformed")
		}
		out = append(out, k643Pin{fields[0], fields[1], fields[2], fields[3]})
	}
	if len(out) == 0 {
		t.Fatal("K643 pins empty")
	}
	return out
}

// k643Freeze snapshots the tracked tree at the pin. The checkout must sit at
// the commit with no modified, untracked or ignored file.
func k643Freeze(t *testing.T, root, commit string) (fstest.MapFS, []string) {
	t.Helper()
	git := func(args ...string) []byte {
		t.Helper()
		data, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", root}, args...)...).Output()
		if err != nil {
			t.Fatal("K643 checkout inspection failed")
		}
		return data
	}
	if strings.TrimSpace(string(git("rev-parse", "HEAD"))) != commit ||
		len(git("status", "--porcelain", "--untracked-files=all", "--ignored=matching")) != 0 {
		t.Fatal("K643 checkout identity or cleanliness mismatch")
	}
	tree := fstest.MapFS{}
	var goFiles []string
	for _, row := range bytes.Split(git("ls-tree", "-rz", commit), []byte{0}) {
		meta, name, ok := bytes.Cut(row, []byte{'\t'})
		if !ok {
			continue
		}
		regular := bytes.HasPrefix(meta, []byte("100644 ")) || bytes.HasPrefix(meta, []byte("100755 "))
		link := bytes.HasPrefix(meta, []byte("120000 "))
		if !regular && !link {
			continue
		}
		file := string(name)
		mode := fs.FileMode(0o444)
		var data []byte
		var err error
		if regular {
			data, err = os.ReadFile(filepath.Join(root, file))
		} else {
			var target string
			target, err = os.Readlink(filepath.Join(root, file))
			data, mode = []byte(target), mode|fs.ModeSymlink
		}
		if err != nil {
			t.Fatal("K643 tracked input unavailable")
		}
		tree[file] = &fstest.MapFile{Data: data, Mode: mode}
		if regular && strings.HasSuffix(file, ".go") {
			goFiles = append(goFiles, file)
		}
	}
	slices.Sort(goFiles)
	return tree, goFiles
}

func k643Same(a, b fstest.MapFS) bool {
	if len(a) != len(b) {
		return false
	}
	for name, file := range a {
		other, ok := b[name]
		if !ok || other.Mode != file.Mode || !bytes.Equal(other.Data, file.Data) {
			return false
		}
	}
	return true
}
