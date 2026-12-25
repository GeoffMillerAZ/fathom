package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func callFitTree(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, text := range files {
		out[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return out
}

func readCallFit(t *testing.T, old, new map[string]string) view.CallMisfitReport {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	imports := func(ctx context.Context, repo fs.FS, name string) ([]view.CallImport, error) {
		read, err := reader.ReadFiles(ctx, repo, []deps.Input{{Path: name, Dialect: "python"}})
		if err != nil {
			return nil, err
		}
		var out []view.CallImport
		for _, edge := range read[0].Edges {
			out = append(out, view.CallImport{Raw: edge.Raw, To: edge.To})
		}
		return out, nil
	}
	return view.ReadCallMisfits(t.Context(), callFitTree(old), callFitTree(new), view.TreeOptions{}, imports)
}

// The table is made by calibration/oracles/lang-library/lp2-125/oracle.py from
// inspect.signature(f).bind.
func TestCallFitAgreesWithInspect(t *testing.T) {
	data, err := os.ReadFile("testdata/callfit/oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Old, New, Call string
		OldRaises      bool `json:"old_raises"`
		NewRaises      bool `json:"new_raises"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 300 {
		t.Fatalf("%d cases, want at least 300", len(cases))
	}
	old, new := map[string]string{}, map[string]string{}
	want := []view.CallMisfit{}
	for i, c := range cases {
		module := fmt.Sprintf("m%04d", i)
		caller := fmt.Sprintf("use%04d.py", i)
		var source string
		// Each form of a resolved call, and a call in the defining module.
		switch i % 5 {
		case 0:
			caller, source = module+".py", "f("+c.Call+")\n"
		case 1:
			source = "from " + module + " import f\nf(" + c.Call + ")\n"
		case 2:
			source = "from " + module + " import f as g\ndef run():\n    g(" + c.Call + ")\n"
		case 3:
			source = "import " + module + "\n" + module + ".f(" + c.Call + ")\n"
		case 4:
			source = "import " + module + " as k\nk.f(" + c.Call + ")\n"
		}
		old[module+".py"] = "def f(" + c.Old + "):\n    pass\n"
		new[module+".py"] = "def f(" + c.New + "):\n    pass\n"
		line := map[int]int{0: 3, 1: 2, 2: 3, 3: 2, 4: 2}[i%5]
		if caller == module+".py" {
			new[caller] += source
		} else {
			new[caller] = source
		}
		if c.NewRaises {
			want = append(want, view.CallMisfit{Path: caller, Line: line, Function: module + ".py#f", FittedOld: !c.OldRaises})
		}
	}
	got := readCallFit(t, old, new)
	if !got.Complete || len(got.Unknown) != 0 {
		t.Fatalf("complete %v, unknown %v", got.Complete, got.Unknown)
	}
	for i := range got.Rows {
		got.Rows[i].Reason = ""
	}
	slices.SortFunc(want, func(a, b view.CallMisfit) int {
		if a.Path < b.Path {
			return -1
		}
		return 1
	})
	for _, row := range want {
		if !slices.Contains(got.Rows, row) {
			t.Errorf("not reported: %+v", row)
		}
	}
	for _, row := range got.Rows {
		if !slices.Contains(want, row) {
			t.Errorf("reported and binds: %+v", row)
		}
	}
}

// A changed function passed on under another name is never dropped.
func TestCallFitOtherNames(t *testing.T) {
	old := map[string]string{"m.py": "def f(a):\n    pass\n"}
	new := map[string]string{
		"m.py":     "def f(a, b):\n    pass\n",
		"api.py":   "from m import f as g\n",
		"far.py":   "from api import g as h\n",
		"set.py":   "from m import f\ns = f\n",
		"all.py":   "from m import *\n",
		"loop.py":  "from loop import *\nfrom loop import f\nf(1)\n",
		"use.py":   "from api import g\ng(1, 2, 3)\n",
		"use2.py":  "from far import h\nh(1)\n",
		"use3.py":  "from set import s\ns(1)\n",
		"use4.py":  "import api\napi.g(1)\n",
		"use5.py":  "from all import f\nf(1)\n",
		"use6.py":  "import m\nk = m.f\nk(1)\ndef run():\n    j = k\n    j(1)\n",
		"use7.py":  "from all import *\nf(1)\n",
		"quiet.py": "def g(a):\n    pass\ng(1)\n",
	}
	got := readCallFit(t, old, new)
	unknown := []string{}
	for _, row := range got.Unknown {
		unknown = append(unknown, fmt.Sprintf("%s:%d %s %s", row.Path, row.Line, row.Function, row.Reason))
	}
	want := []string{
		"use.py:2 m.py#f re-exported",
		"use2.py:2 m.py#f re-exported",
		"use3.py:2 m.py#f rebound",
		"use4.py:2 m.py#f re-exported",
		"use5.py:2 m.py#f star-import",
		"use6.py:3 m.py#f rebound",
		"use6.py:6 m.py#f rebound",
		"use7.py:2 f star-import",
	}
	if !reflect.DeepEqual(unknown, want) || len(got.Rows) != 0 || !got.Complete {
		t.Errorf("unknown:\n%q\nwant\n%q\nrows %v, complete %v", unknown, want, got.Rows, got.Complete)
	}
}

func TestCallFitReasonsAndUnknowns(t *testing.T) {
	old := map[string]string{
		"m.py":     "def f(a, b=1):\n    pass\n\ndef d(a):\n    pass\n\ndef r(a):\n    pass\n\ndef gone(a):\n    pass\n\nclass C:\n    def __init__(self, a):\n        pass\n    def run(self, a):\n        pass\n",
		"pkg/n.py": "def f(a):\n    pass\n",
	}
	new := map[string]string{
		"m.py":            "def f(a, c):\n    pass\n\n@wrap\ndef d(a, b):\n    pass\n\ndef r(a, b):\n    pass\n\nr = wrap(r)\ngone = wrap(1)\n\nclass C:\n    def __init__(self):\n        pass\n    def run(self):\n        pass\n",
		"pkg/__init__.py": "from .n import f\n",
		"pkg/n.py":        "def f(a, b):\n    pass\n",
		"pkg/u.py": "from . import n\nfrom .n import f\n" + // 1, 2
			"n.f(1)\n" + // 3 row
			"f(1)\n", // 4 row
		"reasons.py": "from m import f\n" + // 1
			"f(1, 2, 3)\n" + // 2
			"f(1, b=2)\n" + // 3
			"f(1)\n" + // 4
			"f(1, a=2, c=3)\n" + // 5
			"f(1, 2)\n", // 6 fits
		"unknown.py": "import os\nimport m\nfrom m import f, d, r, gone\nfrom pkg import f as p\n" + // 1-4
			"f(*x)\n" + // 5
			"f(**x)\n" + // 6
			"d(1)\n" + // 7
			"r(1)\n" + // 8
			"gone(1)\n" + // 9
			"p(1)\n" + // 10
			"thing.f(1)\n" + // 11
			"def g(f):\n    f(1)\n" + // 13
			"os.f(1)\n" + // 14 silent
			"m.C(1)\n", // 15 silent
		"twice.py": "from m import f\nfrom other import f\nf(1)\n",
		"star.py":  "from m import *\nf(1)\n",
		"bad.py":   "def (:\n",
	}
	got := readCallFit(t, old, new)
	rows := []string{}
	for _, row := range got.Rows {
		rows = append(rows, fmt.Sprintf("%s:%d %s %s %v", row.Path, row.Line, row.Function, row.Reason, row.FittedOld))
	}
	wantRows := []string{
		"pkg/u.py:3 pkg/n.py#f missing-argument true",
		"pkg/u.py:4 pkg/n.py#f missing-argument true",
		"reasons.py:2 m.py#f too-many-positional false",
		"reasons.py:3 m.py#f unknown-keyword true",
		"reasons.py:4 m.py#f missing-argument true",
		"reasons.py:5 m.py#f multiple-values false",
	}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Errorf("rows:\n%q\nwant\n%q", rows, wantRows)
	}
	unknown := []string{}
	for _, row := range got.Unknown {
		unknown = append(unknown, fmt.Sprintf("%s:%d %s %s", row.Path, row.Line, row.Function, row.Reason))
	}
	wantUnknown := []string{
		"star.py:2 f star-import",
		"twice.py:3 m.py#f bound-twice",
		"unknown.py:5 m.py#f star-args",
		"unknown.py:6 m.py#f star-kwargs",
		"unknown.py:7 m.py#d decorated",
		"unknown.py:8 m.py#r rebound",
		"unknown.py:9 m.py#gone rebound",
		"unknown.py:10 f re-exported",
		"unknown.py:11 f receiver",
		"unknown.py:13 m.py#f local-rebinding",
	}
	if !reflect.DeepEqual(unknown, wantUnknown) {
		t.Errorf("unknown:\n%q\nwant\n%q", unknown, wantUnknown)
	}
	if got.NotJudged != (view.CallNotJudged{Methods: 1, Constructors: 1}) {
		t.Errorf("not judged %+v", got.NotJudged)
	}
	if got.Complete || len(got.Skipped) != 1 || got.Skipped[0].Path != "bad.py" || got.Skipped[0].Tree != "new" {
		t.Errorf("complete %v, skipped %+v", got.Complete, got.Skipped)
	}
	if again := readCallFit(t, old, new); !reflect.DeepEqual(again, got) {
		t.Error("differs on rerun")
	}
}
