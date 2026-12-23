package extractor

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaskDeclaredName(t *testing.T) {
	toks := []goToken{{"func", "func"}, {"IDENT", "F"}, {"(", ""}, {"IDENT", "F"}, {"IDENT", "F"}, {")", ""}}
	base := maskDeclaredName(toks, 1, goLiteral)
	if base == "" || base == encodeTokens(toks) {
		t.Fatalf("shape %q", base)
	}
	for i := range toks {
		changed := append([]goToken(nil), toks...)
		changed[i].text += "x"
		if got := maskDeclaredName(changed, 1, goLiteral); (got == base) != (i == 1) {
			t.Errorf("changing token %d: equal %v", i, got == base)
		}
	}
	if maskDeclaredName(toks, 3, goLiteral) == base {
		t.Error("the mark does not record which token was masked")
	}
	for _, at := range []int{-1, len(toks)} {
		if got := maskDeclaredName(toks, at, goLiteral); got != "" {
			t.Errorf("index %d: %q", at, got)
		}
	}
	for _, kind := range []string{"INT", "FLOAT", "IMAG", "CHAR", "STRING"} {
		if got := maskDeclaredName(append(toks[:6:6], goToken{kind, "1"}), 1, goLiteral); got != "" {
			t.Errorf("%s literal: %q", kind, got)
		}
	}
	for text, want := range map[string]bool{"1": true, ".5": true, "0x1f": true, `"s"`: true, "rb's'": true, "x1": false, "...": false, ".": false} {
		if got := pythonLiteral(goToken{"token", text}); got != want {
			t.Errorf("pythonLiteral(%q) = %v", text, got)
		}
	}
}

// shapeCase is one declaration alone in a file: the byte offset of its name,
// the other identifiers of its signature and whether that holds a literal.
type shapeCase struct {
	Src     string   `json:"src"`
	Name    int      `json:"name"`
	Others  [][2]int `json:"others"`
	Literal bool     `json:"literal"`
}

// checkShape renames the declaration, then each other identifier, one at a time.
func checkShape(t *testing.T, c shapeCase, read func(string) (NodeFingerprint, bool)) bool {
	t.Helper()
	base, ok := read(c.Src)
	if !ok || base.Signature == "" {
		return false
	}
	if c.Literal {
		if base.SignatureShape != "" {
			t.Errorf("literal signature has a shape:\n%s", c.Src)
		}
		return false
	}
	replace := func(at [2]int) NodeFingerprint {
		got, ok := read(c.Src[:at[0]] + "Zz9renamed" + c.Src[at[0]+at[1]:])
		if !ok {
			t.Fatalf("mutant does not extract:\n%s", c.Src)
		}
		return got
	}
	end := c.Name
	for end < len(c.Src) && !strings.ContainsRune(" ([:=\t\r\n\\", rune(c.Src[end])) {
		end++
	}
	renamed := replace([2]int{c.Name, end - c.Name})
	if base.SignatureShape == "" || renamed.SignatureShape != base.SignatureShape || renamed.Signature == base.Signature {
		t.Fatalf("rename: shape %q then %q\n%s", base.SignatureShape, renamed.SignatureShape, c.Src)
	}
	for _, other := range c.Others {
		if replace(other).SignatureShape == base.SignatureShape {
			t.Fatalf("changing %q kept the shape:\n%s", c.Src[other[0]:other[0]+other[1]], c.Src)
		}
	}
	return true
}

// goShapeCases takes the functions, methods and types of one file, each alone,
// with token positions from go/scanner.
func goShapeCases(src []byte) []shapeCase {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, 0)
	if err != nil {
		return nil
	}
	text := func(from, to token.Pos) string {
		return string(src[fset.Position(from).Offset:fset.Position(to).Offset])
	}
	var snippets []string
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			snippets = append(snippets, "package p\n\n"+text(d.Pos(), d.Type.End())+" {\n}\n")
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok {
					snippets = append(snippets, "package p\n\ntype "+text(ts.Pos(), ts.End())+"\n")
				}
			}
		}
	}
	var out []shapeCase
	for _, snippet := range snippets {
		set := token.NewFileSet()
		one, err := parser.ParseFile(set, "a.go", snippet, 0)
		if err != nil || len(one.Decls) != 1 {
			continue
		}
		var from, to, name token.Pos
		switch d := one.Decls[0].(type) {
		case *ast.FuncDecl:
			from, to, name = d.Pos(), d.Type.End(), d.Name.Pos()
		case *ast.GenDecl:
			ts := d.Specs[0].(*ast.TypeSpec)
			from, to, name = ts.Pos(), ts.Name.End(), ts.Name.Pos()
			if ts.TypeParams != nil {
				to = ts.TypeParams.End()
			}
		}
		file := set.File(from)
		c := shapeCase{Src: snippet, Name: file.Offset(name)}
		var s scanner.Scanner
		scanned := token.NewFileSet().AddFile("", -1, len(snippet))
		s.Init(scanned, []byte(snippet), nil, 0)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			at := scanned.Offset(pos)
			if at < file.Offset(from) || at >= file.Offset(to) {
				continue
			}
			switch {
			case tok == token.IDENT && at != c.Name:
				c.Others = append(c.Others, [2]int{at, len(lit)})
			case tok.IsLiteral() && tok != token.IDENT:
				c.Literal = true
			}
		}
		out = append(out, c)
	}
	return out
}

// pythonShapeScript cuts each def and class header into its own file, with
// byte offsets from tokenize.
const pythonShapeScript = `
import io, json, keyword, pathlib, sys, token, tokenize

def tokens(text):
    try:
        return list(tokenize.generate_tokens(io.StringIO(text).readline))
    except (tokenize.TokenError, SyntaxError):
        return []

for path in sorted(pathlib.Path(sys.argv[1]).rglob("*.py")):
    try:
        lines = path.read_text(encoding="utf-8").splitlines(True)
    except UnicodeDecodeError:
        continue
    found = tokens("".join(lines))
    for i, t in enumerate(found):
        if t.string not in ("def", "class") or t.type != token.NAME:
            continue
        depth, end = 0, None
        for u in found[i:]:
            if u.string in ("(", "[", "{"):
                depth += 1
            elif u.string in (")", "]", "}"):
                depth -= 1
            elif u.string == ":" and depth == 0:
                end = u.end
                break
        if end is None:
            continue
        cut = lines[t.start[0] - 1:end[0]]
        cut[-1] = cut[-1][:end[1]]
        cut[0] = cut[0][t.start[1]:]
        src = "".join(cut) + "\n    pass\n"
        starts = [0]
        for line in src.splitlines(True):
            starts.append(starts[-1] + len(line.encode()))
        case = {"src": src, "name": None, "others": [], "literal": False}
        header = True
        for u in tokens(src):
            at = starts[u.start[0] - 1] + len(u.line[:u.start[1]].encode()) if u.string else 0
            if u.string == "pass" and u.type == token.NAME:
                break
            if u.type in (token.STRING, token.NUMBER) or token.tok_name[u.type].startswith("FSTRING"):
                case["literal"] = True
            if u.type == token.NAME and not keyword.iskeyword(u.string):
                if case["name"] is None:
                    case["name"] = at
                else:
                    case["others"].append([at, len(u.string.encode())])
        if case["name"] is not None:
            print(json.dumps(case))
`

const shapeCases = 700

func TestSignatureShapeIgnoresOnlyTheDeclaredName(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		// The subject is pinned by go.mod.
		dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/tools").Output()
		if err != nil || strings.TrimSpace(string(dir)) == "" {
			t.Skipf("the pinned subject is not in the module cache: %v", err)
		}
		read := func(src string) (NodeFingerprint, bool) {
			_, _, facts, _, err := NewGoExtractor().ExtractFingerprints("svc", "a.go", []byte(src))
			if err != nil || len(facts) == 0 {
				return NodeFingerprint{}, false
			}
			return facts[0], true
		}
		checked := 0
		err = filepath.WalkDir(filepath.Join(strings.TrimSpace(string(dir)), "go"), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			src, err := os.ReadFile(path)
			for _, c := range goShapeCases(src) {
				if checked < shapeCases && checkShape(t, c, read) {
					checked++
				}
			}
			return err
		})
		if err != nil || checked < 500 {
			t.Fatalf("checked %d declarations: %v", checked, err)
		}
	})
	t.Run("python", func(t *testing.T) {
		if testing.Short() {
			t.Skip("fetches the pinned subject")
		}
		dir := t.TempDir()
		for _, args := range [][]string{
			{"init", "-q"},
			{"fetch", "-q", "--depth", "1", "https://github.com/django/django", "373cb3037fe4e67adbac9ac43340391e859aa957"},
			{"checkout", "-q", "FETCH_HEAD", "--", "django/db", "django/core", "django/utils"},
		} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Skipf("the pinned subject could not be fetched: %v: %s", err, out)
			}
		}
		out, err := exec.Command("python3", "-I", "-c", pythonShapeScript, filepath.Join(dir, "django")).Output()
		if err != nil {
			t.Skipf("CPython tokenize is unavailable: %v", err)
		}
		e, err := NewTSExtractor("python")
		if err != nil {
			t.Fatal(err)
		}
		read := func(src string) (NodeFingerprint, bool) {
			nodes, got, _, err := e.ExtractDoor("svc", "a.py", []byte(src), DoorWant{Fingerprints: true})
			for i, n := range nodes {
				if err == nil && (n.Kind == "PythonFunc" || n.Kind == "PythonClass") {
					return got.Fingerprints[i], true
				}
			}
			return NodeFingerprint{}, false
		}
		checked := 0
		for decoder := json.NewDecoder(strings.NewReader(string(out))); decoder.More() && checked < shapeCases; {
			var c shapeCase
			if err := decoder.Decode(&c); err != nil {
				t.Fatal(err)
			}
			if checkShape(t, c, read) {
				checked++
			}
		}
		if checked < 500 {
			t.Fatalf("checked %d declarations", checked)
		}
	})
}
