package view_test

import (
	"bufio"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func pythonParameters(t *testing.T, before, after string) view.PythonParameterDoc {
	t.Helper()
	r := lang.Result{Dialect: "python"}
	return view.DiffPythonParameters(t.Context(), r, r, view.Sources{Before: []byte(before), After: []byte(after)})
}

// changeList writes each change as function:parameter:change, with a suffix
// for a change that breaks no earlier call.
func changeList(doc view.PythonParameterDoc) []string {
	var out []string
	for _, f := range doc.Functions {
		for _, c := range f.Changes {
			row := f.Name + ":" + c.Name + ":" + c.Change
			if c.Compatible || c.AbsorbedBy != "" || c.Change == "added" && !c.Required {
				row += ":ok"
			}
			out = append(out, row)
		}
	}
	return out
}

func TestDiffPythonParameters(t *testing.T) {
	for name, c := range map[string]struct {
		before, after string
		want          []string
	}{
		"removed and added": {"def f(a, b): pass\n", "def f(a, c, d=1): pass\n",
			[]string{"f:b:removed", "f:c:added", "f:d:added:ok"}},
		"moved and required": {"def f(a, b=1): pass\n", "def f(b, a): pass\n",
			[]string{"f:a:moved", "f:b:made_required", "f:b:moved"}},
		"optional": {"def f(a): pass\n", "def f(a=None): pass\n", []string{"f:a:made_optional"}},
		"kinds": {"def f(a, /, b, *, c): pass\n", "def f(a, b, c): pass\n",
			[]string{"f:a:kind_changed:ok", "f:c:kind_changed:ok"}},
		"variadic to named": {"def f(*a, **k): pass\n", "def f(a=1, *, k=1): pass\n",
			[]string{"f:a:kind_changed", "f:k:kind_changed"}},
		"narrowed": {"def f(a, b): pass\n", "def f(a, *, b): pass\n", []string{"f:b:kind_changed"}},
		"absorbed": {"def f(a, *, k=1): pass\n", "def f(*args, **kwargs): pass\n",
			[]string{"f:a:removed:ok", "f:args:added:ok", "f:k:removed:ok", "f:kwargs:added:ok"}},
		"one item tuple": {"def f(a=(1)): pass\n", "def f(a=(1,)): pass\n", []string{"f:a:default_changed"}},
		"default and annotation": {"async def f(a: int = 1): pass\n", "async def f(a: str = 2): pass\n",
			[]string{"f:a:annotation_changed", "f:a:default_changed"}},
		"same after rewriting": {"def f(a='x', b=[1, 2], c=u'y', d=(1, 2)): pass\n",
			"def f(\n    a=\"x\",  # note\n    b=[\n        1,\n        2,\n    ],\n    c='y',\n    d=(\n        1,\n        2,\n    ),\n): pass\n", nil},
		"methods": {"class C:\n    def m(self, a): pass\n    @classmethod\n    def n(cls, a): pass\n",
			"class C:\n    def m(self): pass\n    @classmethod\n    def n(cls): pass\n",
			[]string{"C.m:a:removed", "C.n:a:removed"}},
		"type checking": {"if TYPE_CHECKING:\n    def f(a): pass\n", "if TYPE_CHECKING:\n    def f(): pass\n",
			[]string{"f:a:removed"}},
		"not a rebinding": {"from other import *\ndef f(a, b): pass\nclass D:\n    def f(self, a): self.f = a\nsetattr(o, \"f\", w)\n",
			"from other import *\ndef f(a): pass\nclass D:\n    def f(self): self.f = 1\nsetattr(o, \"f\", w)\n",
			[]string{"D.f:a:removed", "f:b:removed"}},
		"nested and one side": {"def f():\n    def g(a): pass\ndef h(a): pass\n", "def f():\n    def g(): pass\n", nil},
	} {
		doc := pythonParameters(t, c.before, c.after)
		if got := changeList(doc); !slices.Equal(got, c.want) || len(doc.Unknown) != 0 {
			t.Errorf("%s: changes %q unknown %v, want %q", name, got, doc.Unknown, c.want)
		}
	}
}

func TestDiffPythonParametersUnknown(t *testing.T) {
	const two = "def f(a, b): pass\n"
	for name, c := range map[string]struct{ source, function, reason string }{
		"overload":          {"@overload\ndef f(a): ...\ndef f(a): pass\n", "f", "overload"},
		"bound twice":       {"def f(a): pass\nf = wrap(f)\n", "f", "rebound"},
		"deleted global":    {"def f(a): pass\ndel globals()[\"f\"]\n", "f", "rebound"},
		"deleted":           {"def f(a): pass\ndel f\n", "f", "rebound"},
		"deleted in list":   {"def f(a): pass\ndel z, f\n", "f", "rebound"},
		"deleted in parens": {"def f(a): pass\ndel (z, f)\n", "f", "rebound"},
		"deleted member":    {"class D:\n    def m(self): pass\ndel D.m\n", "D.m", "rebound"},
		"deleted members":   {"class D:\n    def m(self): pass\ndel z, D.m\n", "D.m", "rebound"},
		"deleted in class":  {"class D:\n    def m(self): pass\n    del m\n", "D.m", "rebound"},
		"two branches":      {"if TYPE_CHECKING:\n    def f(a): pass\nelse:\n    def f(a): pass\n", "f", "rebound"},
		"list pattern":      {"def f(a): pass\n[f, z] = w()\n", "f", "rebound"},
		"starred":           {"def f(a): pass\nz, *f = w()\n", "f", "rebound"},
		"nested pattern":    {"def f(a): pass\n(x, [y, (z, f)]) = w()\n", "f", "rebound"},
		"for pattern":       {"def f(a): pass\nfor [x, *f] in w():\n    pass\n", "f", "rebound"},
		"with pattern":      {"def f(a): pass\nwith w() as [x, (y, *f)]:\n    pass\n", "f", "rebound"},
		"global":            {"def f(a): pass\ndef g():\n    global f\n    f = w()\n", "f", "rebound"},
		"global def":        {"def f(a): pass\ndef g():\n    global f\n    def f(): pass\n", "f", "rebound"},
		"import":            {"from x import f\ndef f(a): pass\n", "f", "rebound"},
		"attribute":         {"class D:\n    def f(self, a): pass\nD.f = other\n", "D.f", "rebound"},
		"nested attr":       {"class D:\n    class E:\n        def f(self, a): pass\nD.E.f, z = w()\n", "D.E.f", "rebound"},
		"star after":        {"def f(a): pass\nfrom other import *\n", "f", "rebound"},
		"star after class":  {"class C:\n    def f(a): pass\nfrom other import *\n", "C.f", "rebound"},
		"setattr":           {"def f(a): pass\nsetattr(sys.modules[__name__], \"f\", w)\n", "f", "rebound"},
		"decorator":         {"@wraps(g)\ndef f(a): pass\n", "f", "decorator"},
		"changed binding":   {"@staticmethod\ndef f(a): pass\n", "f", "decorator-changed"},
		"class twice":       {"class C:\n    def f(a): pass\nclass C:\n    pass\n", "C.f", "rebound"},
		"dataclass":         {"@dataclass(frozen=True)\nclass C:\n    a: int\n", "C.__init__", "generated-init"},
	} {
		before := c.source
		if c.reason != "generated-init" && c.function == "f" {
			before = two
		} else if c.function == "C.f" {
			before = "class C:\n    def f(a, b): pass\n"
		} else if c.function == "D.f" {
			before = "class D:\n    def f(self, a, b): pass\n"
		} else if c.function == "D.E.f" {
			before = "class D:\n    class E:\n        def f(self, a, b): pass\n"
		}
		doc := pythonParameters(t, before, c.source)
		if len(doc.Functions) != 0 || len(doc.Unknown) != 1 || doc.Unknown[0].Name != c.function || doc.Unknown[0].Reason != c.reason {
			t.Errorf("%s: %+v", name, doc)
		}
	}
	for reason, doc := range map[string]view.PythonParameterDoc{
		"syntax-error":   pythonParameters(t, two, "def f(:\n"),
		"not-python":     view.DiffPythonParameters(t.Context(), lang.Result{Dialect: "go"}, lang.Result{Dialect: "python"}, view.Sources{Before: []byte("x"), After: []byte("x")}),
		"partial-input":  view.DiffPythonParameters(t.Context(), lang.Result{Incomplete: true}, lang.Result{}, view.Sources{}),
		"missing-source": view.DiffPythonParameters(t.Context(), lang.Result{}, lang.Result{}, view.Sources{}),
	} {
		if doc.Functions != nil || len(doc.Unknown) != 1 || doc.Unknown[0].Reason != reason {
			t.Errorf("%s: %+v", reason, doc)
		}
	}
	first := pythonParameters(t, two, "def f(b, a): pass\n")
	for range 3 {
		if again := pythonParameters(t, two, "def f(b, a): pass\n"); !reflect.DeepEqual(first, again) {
			t.Fatalf("reruns differ: %+v %+v", first, again)
		}
	}
}

// TestPythonParameterChangesAgreeWithGriffe compares the changes with the
// parameter breakages griffe recorded for pinned release pairs (see
// calibration/oracles/lang-library/lp2-67c). Only files at one path in both
// releases are compared.
func TestPythonParameterChangesAgreeWithGriffe(t *testing.T) {
	input, corpus := os.Getenv("FATHOM_LP267C_INPUT"), os.Getenv("FATHOM_LP267C_CORPUS")
	if input == "" || corpus == "" {
		t.Skip("set FATHOM_LP267C_INPUT and FATHOM_LP267C_CORPUS")
	}
	file, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<26)
	native, found, unknown, apart := map[string]int{}, map[string]int{}, 0, 0
	reported, private, releases, projects := 0, map[string]bool{}, 0, map[string]bool{}
	reasons, why := map[[2]string]string{}, map[string]int{}
	for lines.Scan() {
		var row struct {
			Project, Module, Old, New string
			Pairs                     [][3]string
			Breakages                 [][6]string
		}
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		releases++
		projects[row.Project] = true
		compared := map[[2]string]bool{}
		for _, p := range row.Pairs {
			if p[0] == p[1] {
				compared[[2]string{p[0], p[2]}] = true
			}
		}
		ours, unread, files := map[[4]string]bool{}, map[[2]string]bool{}, map[string]bool{}
		root := filepath.Join(corpus, row.Old, row.Module)
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".py" {
				return err
			}
			name, err := filepath.Rel(filepath.Join(corpus, row.Old), path)
			if err != nil {
				return err
			}
			after, err := os.ReadFile(filepath.Join(corpus, row.New, name))
			if os.IsNotExist(err) {
				return nil
			} else if err != nil {
				return err
			}
			before, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			name = filepath.ToSlash(name)
			doc := pythonParameters(t, string(before), string(after))
			files[name] = doc.Functions != nil
			for _, u := range doc.Unknown {
				unread[[2]string{name, u.Name}] = true
				reasons[[2]string{name, u.Name}] = u.Reason
			}
			for _, f := range doc.Functions {
				for _, c := range f.Changes {
					kind := c.Change
					switch {
					case c.Compatible || c.AbsorbedBy != "":
						continue
					case kind == "added" && c.Required:
						kind = "added_required"
					case kind == "added" || kind == "made_optional" || kind == "annotation_changed":
						continue
					}
					ours[[4]string{name, f.Name, kind, c.Name}] = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		theirs := map[[4]string]bool{}
		for _, b := range row.Breakages {
			native[b[4]]++
			if b[0] != b[1] || b[2] != b[3] {
				apart++
				continue
			}
			key := [4]string{b[0], b[2], b[4], b[5]}
			theirs[key] = true
			switch {
			case ours[key]:
				found[b[4]]++
			case unread[[2]string{b[0], b[2]}] || unread[[2]string{b[0], ""}]:
				unknown++
				why[cmp.Or(reasons[[2]string{b[0], b[2]}], reasons[[2]string{b[0], ""}])]++
			default:
				t.Errorf("%s to %s: missed and not unknown: %s", row.Old, row.New, strings.Join(key[:], " "))
			}
		}
		for key := range ours {
			switch {
			case !compared[[2]string{key[0], key[1]}]:
				private[key[0]+" "+key[1]] = true
			case !theirs[key]:
				t.Errorf("%s to %s: griffe does not report %s", row.Old, row.New, strings.Join(key[:], " "))
			default:
				reported++
			}
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	total, hit := 0, 0
	for kind, n := range native {
		total += n
		hit += found[kind]
	}
	required := native["made_required"] + native["added_required"]
	t.Logf("projects %d, release pairs %d, native %d %v, found %d %v, unknown %d, across files or names %d, reported %d",
		len(projects), releases, total, native, hit, found, unknown, apart, reported)
	t.Logf("unknown by reason: %v", why)
	names := make([]string, 0, len(private))
	for name := range private {
		names = append(names, name)
	}
	slices.Sort(names)
	t.Logf("changed functions griffe did not compare: %d\n%s", len(names), strings.Join(names, "\n"))
	if len(projects) < 7 || total < 300 || native["removed"] < 40 || required < 40 || native["moved"] < 40 {
		t.Errorf("population below the bar")
	}
	// A miss the overload or decorator rule forces to unknown is counted
	// apart. The bar holds over the rest.
	forced := why[extractor.PythonParametersOverload] + why[extractor.PythonParametersDecorator]
	t.Logf("forced %d of %d native", forced, total)
	if total == 0 || hit*100 < (total-forced)*95 {
		t.Errorf("found %d of %d unforced, below the bar of 0.95", hit, total-forced)
	}
}

func TestDiffPythonParametersDynamicRebinding(t *testing.T) {
	const f, g = "def f(a, b): pass\n", "def f(a): pass\n"
	const d, e = "class D:\n    def m(self, a, b): pass\n", "class D:\n    def m(self, a): pass\n"
	for name, c := range map[string]struct{ before, after, rebind string }{
		"globals literal":     {f, g, "globals()[\"f\"] = wrap\n"},
		"globals name":        {f, g, "globals()[name] = wrap\n"},
		"globals method":      {f, g, "globals().update(extra)\n"},
		"globals alias":       {f, g, "space = globals()\n"},
		"globals passed":      {f, g, "export(globals())\n"},
		"setattr module name": {f, g, "setattr(sys.modules[__name__], name, wrap)\n"},
		"setattr class":       {d, e, "setattr(D, \"m\", other)\n"},
		"setattr class name":  {d, e, "setattr(D, name, other)\n"},
		"setattr cls":         {d, e + "    @classmethod\n    def patch(cls, n):\n        setattr(cls, n, None)\n", ""},
	} {
		doc := pythonParameters(t, c.before, c.after+c.rebind)
		unknown := false
		for _, row := range doc.Unknown {
			unknown = unknown || row.Reason == "rebound"
		}
		if got := changeList(doc); len(got) != 0 || !unknown {
			t.Errorf("%s: changes %v unknown %+v", name, got, doc.Unknown)
		}
	}
	for name, rebind := range map[string]string{
		"instance":     "def g(self, k):\n    setattr(self, k, 1)\n",
		"read":         "x = globals()[\"f\"]\ny = globals().get(name)\n",
		"deleted item": "del f[0], x[f], f.cache[f], x[0].f\n",
		"other name":   "globals()[\"other\"] = 1\n",
		"other class":  "class D: pass\nsetattr(D, name, 1)\n",
	} {
		if got := changeList(pythonParameters(t, f, g+rebind)); len(got) != 1 {
			t.Errorf("%s: changes %v", name, got)
		}
	}
}
