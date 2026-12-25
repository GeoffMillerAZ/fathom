package extractor

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// symbolRanges lists "name line-end" for every symbol but the module.
func symbolRanges(t *testing.T, dialect, path, src string) []string {
	t.Helper()
	e, err := NewTSExtractor(dialect)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := e.Extract("s", path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range nodes {
		if n.Name != "<module>" {
			out = append(out, n.Name+" "+strconv.Itoa(n.Line)+"-"+strconv.Itoa(n.EndLine))
		}
	}
	slices.Sort(out)
	return out
}

// runTypeScript runs a script against the TypeScript compiler installed at
// FATHOM_TYPESCRIPT, a node module folder outside this repository.
func runTypeScript(t *testing.T, script, name, src string) []string {
	t.Helper()
	module := os.Getenv("FATHOM_TYPESCRIPT")
	if module == "" {
		t.Skip("FATHOM_TYPESCRIPT is not set")
	}
	cmd := exec.Command("node", "-e", script, module, name)
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	if err := json.Unmarshal(out, &rows); err != nil {
		t.Fatal(err)
	}
	slices.Sort(rows)
	return rows
}

const scriptObjects = `export const api = {
  get(x) { return x; },
  put: function (x) { return x; },
  del: (x) => x,
  n: 1,
  "quoted"() {},
  [computed]() {},
};
module.exports = { run() {} };
export default { boot() {} };
Foo.prototype = { draw() {} };
function f() { const local = { hidden() {} }; }
call({ argument() {} });
`

// The methods the compiler finds in an object literal bound at module scope,
// named by their binding.
const typeScriptObjects = `
const ts = require(process.argv[1]), src = require("fs").readFileSync(0, "utf8");
const file = ts.createSourceFile(process.argv[2], src, ts.ScriptTarget.Latest, true);
const out = [], line = p => file.getLineAndCharacterOfPosition(p).line + 1;
function members(object, owner) {
  if (!ts.isObjectLiteralExpression(object)) return;
  for (const m of object.properties) {
    const fn = ts.isMethodDeclaration(m) || ts.isPropertyAssignment(m) &&
      (ts.isArrowFunction(m.initializer) || ts.isFunctionExpression(m.initializer));
    if (fn && ts.isIdentifier(m.name)) out.push(owner + m.name.text + " " + line(m.getStart()) + "-" + line(m.end));
  }
}
for (const s of file.statements) {
  if (ts.isVariableStatement(s)) for (const d of s.declarationList.declarations) d.initializer && members(d.initializer, d.name.text + ".");
  if (ts.isExportAssignment(s)) members(s.expression, "default.");
  if (ts.isExpressionStatement(s) && ts.isBinaryExpression(s.expression)) {
    let left = s.expression.left;
    if (ts.isPropertyAccessExpression(left) && left.name.text === "prototype") left = left.expression;
    const name = ts.isIdentifier(left) ? left.text : ts.isPropertyAccessExpression(left) ? left.name.text : null;
    if (name !== null) members(s.expression.right, /^(module\.)?exports$/.test(left.getText()) ? "" : name + ".");
  }
}
console.log(JSON.stringify(out));
`

var scriptObjectWant = []string{
	"Foo.draw 11-11", "api.del 4-4", "api.get 2-2", "api.put 3-3", "default.boot 10-10", "run 9-9",
}

func TestScriptObjectLiteralMethods(t *testing.T) {
	for dialect, path := range map[string]string{"javascript": "a.js", "typescript": "a.ts"} {
		got := slices.DeleteFunc(symbolRanges(t, dialect, path, scriptObjects), func(s string) bool {
			return s == "api 1-8" || s == "f 12-12"
		})
		if !slices.Equal(got, scriptObjectWant) {
			t.Errorf("%s: %q, want %q", dialect, got, scriptObjectWant)
		}
	}
}

func TestTypeScriptAgreesOnObjectLiteralMethods(t *testing.T) {
	if got := runTypeScript(t, typeScriptObjects, "a.ts", scriptObjects); !slices.Equal(got, scriptObjectWant) {
		t.Fatalf("compiler: %q, want %q", got, scriptObjectWant)
	}
}

const scriptDecorators = `@Component({
  a: 1,
})
export class C {
  @Input()
  // between
  name: string;

  @log
  run() {}
}
export @sealed class D {}
@one
@two
class E {}
`

const typeScriptDecorators = `
const ts = require(process.argv[1]), src = require("fs").readFileSync(0, "utf8");
const file = ts.createSourceFile(process.argv[2], src, ts.ScriptTarget.Latest, true);
const out = [], line = p => file.getLineAndCharacterOfPosition(p).line + 1;
(function walk(n, owner) {
  if (ts.canHaveDecorators(n) && ts.getDecorators(n)) out.push(owner + n.name.getText() + " " + line(n.getStart()) + "-" + line(n.end));
  ts.forEachChild(n, c => walk(c, ts.isClassDeclaration(n) ? n.name.text + "." : owner));
})(file, "");
console.log(JSON.stringify(out));
`

var scriptDecorated = []string{"C 1-11", "C.name 5-7", "C.run 9-10", "D 12-12", "E 13-15"}

func TestScriptDecoratorInsideSymbolRange(t *testing.T) {
	got := symbolRanges(t, "typescript", "a.ts", scriptDecorators)
	for _, want := range scriptDecorated {
		// A field is not always a symbol. When it is one, its range holds.
		if name, _, _ := strings.Cut(want, " "); !slices.Contains(got, want) &&
			(name != "C.name" || slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, name+" ") })) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestTypeScriptAgreesOnDecoratorRanges(t *testing.T) {
	if got := runTypeScript(t, typeScriptDecorators, "a.ts", scriptDecorators); !slices.Equal(got, scriptDecorated) {
		t.Fatalf("compiler: %q, want %q", got, scriptDecorated)
	}
}

// A decorated symbol's node starts where its range does.
func TestDecoratedNodeStartsAtDecorator(t *testing.T) {
	for _, c := range []struct{ dialect, path, src string }{
		{"python", "m.py", "x = 1\n@dec\ndef g():\n    pass\n"},
		{"javascript", "a.js", "var x\n@dec\nexport class g { m() { return 1 } }\n"},
		{"typescript", "a.ts", "var x\n@dec\nexport class g {}\n"},
	} {
		e, err := NewTSExtractor(c.dialect)
		if err != nil {
			t.Fatal(err)
		}
		_, out, _, err := e.ExtractDoor("s", c.path, []byte(c.src), DoorWant{Fingerprints: true})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, fp := range out.Fingerprints {
			if n := fp.Node; n != nil && n.Line == 2 && n.Col == 1 && n.StartByte == strings.IndexByte(c.src, '@') {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no node starts at the decorator: %+v", c.path, out.Fingerprints)
		}
	}
}

// A subscript target names no owner: its source text holds string content.
func TestScriptObjectMethodsTakeNoOwnerFromASubscript(t *testing.T) {
	const src = `reg["zz secret. value"] = { run() {} };
reg["k"] = { go() {} };
reg["k"].prototype = { draw() {} };
reg[/* note. here */ 0] = { x() {} };
reg["k"].ok = { hit() {} };
a./* note. here */b.prototype = { y() {} };
`
	want := []string{"b.y 6-6", "ok.hit 5-5"}
	for dialect, path := range map[string]string{"javascript": "a.js", "typescript": "a.ts"} {
		if got := symbolRanges(t, dialect, path, src); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", dialect, got, want)
		}
	}
}
