package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// pySites lists each site as row, class, key and the source text of its span.
func pySites(t *testing.T, src string) []string {
	t.Helper()
	got := readEnv(t, fstest.MapFS{"m.py": {Data: []byte(src)}})
	if len(got.Skipped) != 0 {
		t.Fatalf("skipped %+v", got.Skipped)
	}
	out := []string{}
	for _, s := range got.Sites {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s", strings.TrimPrefix(s.Row, "py-os-"), s.Class, s.Key))+
			" | "+src[s.Range.StartByte:s.Range.EndByte])
	}
	return out
}

func TestReadPythonCallSites(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"classes", "import os\nos.getenv('A', 'secret-default')\nos.environ.get(key=\"B\")\nos.environ['C' 'D']\n" +
			"os.getenv(f'E')\nos.getenv(b'F')\nos.getenv(name)\nos.getenv('not a name')\ndict(os.environ)\n" +
			"g = os.getenv\nos.environ.pop('G')\n", []string{
			"getenv literal A | os.getenv('A', 'secret-default')",
			"environ-get literal B | os.environ.get(key=\"B\")",
			"environ-item literal CD | os.environ['C' 'D']",
			"getenv computed | os.getenv(f'E')",
			"getenv computed | os.getenv(b'F')",
			"getenv computed | os.getenv(name)",
			"getenv withheld | os.getenv('not a name')",
			"environ whole | os.environ",
			"getenv computed | os.getenv",
			"environ whole | os.environ",
		}},
		{"writes are not reads", "import os\nos.environ['A'] = '1'\ndel os.environ['B']\nos.environ['C'], x = y\n" +
			"os.environ = {}\nos.environ['D'] += 'x'\nos.environ[os.getenv('E')] = 1\n", []string{
			"environ-item literal D | os.environ['D']",
			"getenv literal E | os.getenv('E')",
		}},
		{"imports bind", "import os as o, os.path\nfrom os import environ, getenv as ge\nimport os.path as p\n" +
			"o.getenv('A')\nos.getenv('B')\nenviron['C']\nge('D')\np.getenv('no')\n", []string{
			"getenv literal A | o.getenv('A')",
			"getenv literal B | os.getenv('B')",
			"environ-item literal C | environ['C']",
			"getenv literal D | ge('D')",
		}},
		{"a function import binds its scope only", "def f():\n    import os\n    os.getenv('A')\n\ndef g():\n    os.getenv('B')\n", []string{
			"getenv literal A | os.getenv('A')",
			"getenv unresolved | os.getenv('B')",
		}},
		{"shadowed names are other things", "from os import environ\ndef app(environ, start):\n    environ.get('PATH_INFO')\n" +
			"f = lambda environ: environ['A']\n[environ for environ in x]\nclass C:\n    environ = {}\n    def m(self):\n        environ['B']\n", []string{
			"environ-item literal B | environ['B']",
		}},
		{"loop rebinds", "import os\nfor os in x:\n    pass\nos.getenv('A')\n", []string{"getenv unresolved | os.getenv('A')"}},
		{"walrus rebinds", "import os\nif (os := f()):\n    os.environ['A']\n", []string{"environ-item unresolved | os.environ['A']"}},
		{"try import", "try:\n    from os import getenv\nexcept ImportError:\n    from compat import getenv\ngetenv('A')\n", []string{
			"getenv unresolved | getenv('A')",
		}},
		{"global", "def f():\n    global os\n    import os\ndef g():\n    os.getenv('A')\n", []string{"getenv literal A | os.getenv('A')"}},
		{"star", "from os import *\ngetenv('A')\nenviron['B']\n", []string{
			"getenv unresolved | getenv('A')",
			"environ-item unresolved | environ['B']",
		}},
		{"star after import", "import os\nfrom helpers import *\nos.getenv('A')\n", []string{"getenv unresolved | os.getenv('A')"}},
		{"a case capture rebinds", "import os\nmatch x:\n    case os:\n        pass\nos.getenv('A')\n", []string{"getenv unresolved | os.getenv('A')"}},
		{"case captures are not reads", "from os import environ, getenv\nmatch x:\n    case [environ, *getenv]:\n        pass\n" +
			"getenv('A')\nenviron['B']\n", []string{"getenv unresolved | getenv('A')", "environ-item unresolved | environ['B']"}},
		{"other capture forms", "import os\nfrom os import environ\nmatch x:\n    case {**os}:\n        pass\n    case P(k=1) as environ:\n        pass\n" +
			"os.getenv('A')\nenviron['B']\n", []string{"getenv unresolved | os.getenv('A')", "environ-item unresolved | environ['B']"}},
		{"value patterns bind nothing", "import os\nfrom os import environ\nmatch x:\n    case os.sep:\n        pass\n    case P(environ=1):\n        pass\n" +
			"    case c.environ:\n        pass\nos.getenv('A')\nenviron['B']\n", []string{"getenv literal A | os.getenv('A')", "environ-item literal B | environ['B']"}},
		{"a dotted value pattern reads", "import os\nmatch x:\n    case os.environ:\n        pass\n", []string{"environ whole | os.environ"}},
		{"star before import", "from helpers import *\nimport os\nos.getenv('A')\n", []string{"getenv literal A | os.getenv('A')"}},
		{"other module", "import compat as os\nfrom . import environ\nos.getenv('A')\nenviron['B']\n", []string{}},
	} {
		if got := pySites(t, tc.src); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestReadPythonCallSitesKeepsAPartialFile(t *testing.T) {
	got := readEnv(t, fstest.MapFS{"bad.py": {Data: []byte("import os\nos.getenv('A')\ndef (:\n")}})
	want := []view.TreeSkip{{Path: "bad.py", Reason: "syntax-error"}}
	if !reflect.DeepEqual(got.Skipped, want) || len(got.Sites) != 1 || got.FilesRead != 1 {
		t.Fatalf("got %+v", got)
	}
}

type pyNativeSite struct {
	Path  string `json:"path"`
	Row   string `json:"row"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Class string `json:"class"`
	Key   string `json:"key,omitempty"`
}

// The native record is what scip-python and CPython ast say of the fixtures. It is written by
// calibration/oracles/lang-library/lp2-54b/oracle.py.
func TestPythonCallKeysAgreeWithNativeRecord(t *testing.T) {
	paths, err := filepath.Glob("testdata/callkeys/python/*.py")
	if err != nil || len(paths) == 0 {
		t.Fatal("no fixtures", err)
	}
	tree := fstest.MapFS{}
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tree[filepath.Base(p)] = &fstest.MapFile{Data: src}
	}
	raw, err := os.ReadFile("testdata/callkeys/python/native.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []pyNativeSite
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	result, err := view.ReadCallKeys(context.Background(), tree, "env", view.TreeOptions{})
	if err != nil || len(result.Skipped) != 0 {
		t.Fatal(err, result.Skipped)
	}
	var got []pyNativeSite
	for _, s := range result.Sites {
		class := s.Class
		// The record has no notion of a name that is safe to print.
		if class == view.CallKeyWithheld {
			class = view.CallKeyLiteral
		}
		got = append(got, pyNativeSite{s.Path, s.Row, s.Range.StartByte, s.Range.EndByte, class, s.Key})
	}
	if len(want) < 20 || !slices.Equal(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}
