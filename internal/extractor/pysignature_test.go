package extractor

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// pythonHeaderTokens prints, for every def and class of each file that ast reads, its
// name, its lines and, for a def, its header's tokens without comments. A
// class has no signature.
const pythonHeaderTokens = `
import ast, io, json, sys, tokenize, warnings
warnings.simplefilter("ignore")
out = {}
for path in json.load(sys.stdin):
    try:
        source = open(path, "rb").read()
        tree = ast.parse(source)
        tokens = list(tokenize.tokenize(io.BytesIO(source).readline))
    except (SyntaxError, ValueError):
        continue
    starts = {t.start: i for i, t in enumerate(tokens)}
    lines = source.splitlines()
    rows = out[path] = []
    for node in ast.walk(tree):
        if not isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
            continue
        header, depth = [], 0
        column = len(lines[node.lineno - 1][:node.col_offset].decode())
        for t in tokens[starts[node.lineno, column]:]:
            if t.type in (tokenize.COMMENT, tokenize.NL):
                continue
            header.append(t.string)
            if t.type == tokenize.OP:
                depth += (t.string in "([{") - (t.string in ")]}")
                if t.string == ":" and depth == 0:
                    break
        start = min([d.lineno for d in node.decorator_list] + [node.lineno])
        rows.append({"name": node.name, "start": start, "line": node.lineno, "end": node.end_lineno, "header": "" if isinstance(node, ast.ClassDef) else "".join(header)})
json.dump(out, sys.stdout)
`

type pythonHeaderRow struct {
	Name   string `json:"name"`
	Start  int    `json:"start"`
	Line   int    `json:"line"`
	End    int    `json:"end"`
	Header string `json:"header"`
}

// checkPythonSignatures holds the signature of every def and class of the files to the
// header tokens Python reads, so a signature with comment text fails. It gives
// the files Python read, the signatures checked and the definitions with no symbol.
func checkPythonSignatures(t *testing.T, paths []string) (read, checked, missing int) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	input, err := json.Marshal(paths)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "-I", "-c", pythonHeaderTokens)
	cmd.Stdin = bytes.NewReader(input)
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var files map[string][]pythonHeaderRow
	if err := json.Unmarshal(raw, &files); err != nil {
		t.Fatal(err)
	}
	// Spacing and continuation marks are not tokens.
	bare := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || r == '\\' {
				return -1
			}
			return r
		}, s)
	}
	extractor, err := NewTSExtractor("python")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		nodes, out, _, err := extractor.ExtractDoor("s", filepath.Base(path), src, DoorWant{Fingerprints: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range files[path] {
			found := false
			for i, n := range nodes {
				if n.Name[strings.LastIndexByte(n.Name, '.')+1:] != d.Name || n.Line < d.Start || n.Line > d.Line || n.EndLine != d.End {
					continue
				}
				found = true
				if n.Line != d.Start {
					t.Errorf("%s:%d %s starts at %d, ast says %d", path, n.Line, n.Name, n.Line, d.Start)
				}
				if at := out.Fingerprints[i].Node; at != nil && int(at.Line) != d.Start {
					t.Errorf("%s:%d %s: the node starts at %d, ast says %d", path, n.Line, n.Name, at.Line, d.Start)
				}
				got, cut := strings.CutSuffix(n.Signature, "…")
				if want := bare(d.Header); bare(got) != want && !(cut && strings.HasPrefix(want, bare(got))) {
					t.Errorf("%s:%d %s: the signature is not the header's tokens", path, n.Line, n.Name)
				}
			}
			if found {
				checked++
			} else {
				missing++
			}
		}
	}
	return len(files), checked, missing
}

const pythonHeaders = `import x


@dec(  # ZZ
    1)
# ZZ
def a(x,  # ZZ
      y="#kept",  # ZZ (
):  # ZZ
    return 1


class C(
    Base,  # ZZ "
):
    @property
    def p(self) -> int:  # ZZ
        return 1

    async def q(
        self,  # ZZ :
    ) -> "#no":
        # ZZ
        return 1


def e(a): \
    # ZZ
    return 1


def one(a): return a  # ZZ
`

// The files are a hand-written one and, when FATHOM_LP291_PY_DIR names a
// folder of pinned subjects, every .py file under it.
func TestPythonSignaturesHoldNoComment(t *testing.T) {
	fixture := filepath.Join(t.TempDir(), "m.py")
	if err := os.WriteFile(fixture, []byte(pythonHeaders), 0o600); err != nil {
		t.Fatal(err)
	}
	if read, checked, missing := checkPythonSignatures(t, []string{fixture}); read != 1 || checked != 6 || missing != 0 {
		t.Fatalf("read %d files, checked %d signatures, %d missing", read, checked, missing)
	}
	root := os.Getenv("FATHOM_LP291_PY_DIR")
	if root == "" {
		return
	}
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.HasSuffix(path, ".py") {
			paths = append(paths, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	read, checked, missing := checkPythonSignatures(t, paths)
	if checked == 0 {
		t.Fatal("no signature was checked")
	}
	t.Logf("%d of %d files read by ast, %d signatures checked, %d definitions with no symbol", read, len(paths), checked, missing)
}
