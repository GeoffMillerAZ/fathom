package deps_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// pythonInitializerOracle imports the parent package in a fresh interpreter and
// says whether its modules can now come from somewhere else.
const pythonInitializerOracle = `import os, sys
root = os.path.realpath(sys.argv[1])
sys.path[:0] = [root, os.path.join(root, "extra")]
sys.dont_write_bytecode = True
import importlib.util, pkg
home = os.path.join(root, "pkg")
spec = importlib.util.find_spec("pkg.child")
same = [os.path.realpath(p) for p in pkg.__path__] == [home] and spec is not None and os.path.realpath(spec.origin) == os.path.join(home, "child.py")
print("same" if same else "moved")
`

// Each entry moves the modules of pkg. V is the other folder.
var pythonMovingInitializers = []string{
	`__path__.insert(0, V)`,
	`__path__[:0] = [V]`,
	`__path__ = [V]`,
	`__spec__.submodule_search_locations.insert(0, V)`,
	"s = __spec__\ns.submodule_search_locations.insert(0, V)",
	"from pkgutil import extend_path\n__path__ = extend_path(__path__, __name__)",
	"import sys\nsys.modules[__name__].__path__.insert(0, V)",
	"import sys as s\ns.modules[__name__].__path__.insert(0, V)",
	"from sys import modules\nmodules[__name__].__path__.insert(0, V)",
	"from sys import (\n    version,  # a comment\n    modules as m,\n)\nm[__name__].__path__.insert(0, V)",
	"from sys import *\nimport sys\nsys.modules[__name__].__path__.insert(0, V)",
	"import sys\nx = sys\nx.modules[__name__].__path__.insert(0, V)",
	"import sys\n(lambda m: m.modules[__name__].__path__.insert(0, V))(sys)",
	"import os\nos.sys.modules[__name__].__path__.insert(0, V)",
	"import sys\nsys.__dict__['mod' + 'ules'][__name__].__path__.insert(0, V)",
	"import sys\ngetattr(sys, 'mod' + 'ules')[__name__].__path__.insert(0, V)",
	"globals()['__path__'].insert(0, V)",
	"vars()['__path__'].insert(0, V)",
	"locals()['__path__'].insert(0, V)",
	`exec("__path__.insert(0, V)")`,
	`eval("__path__.insert(0, V)")`,
	"import sys\nsetattr(sys.modules[__name__], '__path__', [V])",
	"import importlib\nimportlib.import_module(__name__).__path__.insert(0, V)",
	"__import__(__name__).__path__.insert(0, V)",
	`x = f"{__path__.insert(0, V)}"`,
	`x = rf"\d {__path__.insert(0, V)!r:>10}"`,
	"__ｐａｔｈ__.insert(0, V)",
	"import sys\nfrom importlib.util import spec_from_file_location as at\nclass F:\n    def find_spec(self, name, path=None, target=None):\n        if name == 'pkg.child':\n            return at(name, V + '/child.py')\nsys.meta_path.insert(0, F())",
	"import sys\nfrom importlib.machinery import FileFinder, SourceFileLoader\ndef hook(p):\n    if p == __path__[0]:\n        return FileFinder(V, (SourceFileLoader, ['.py']))\n    raise ImportError\nsys.path_hooks.insert(0, hook)\nsys.path_importer_cache.clear()",
	// Through import_module, reload, metadata and resources. These cancel the
	// rule that would let those members pass.
	"from importlib import import_module\nm = import_module(__name__)\nm.__path__ = [V]",
	"import importlib\nimportlib.reload(importlib.import_module(__name__)).__path__.insert(0, V)",
	"import importlib.metadata\nimportlib.metadata.sys.modules[__name__].__path__.insert(0, V)",
	"from importlib import import_module\nat = import_module('importlib.util').spec_from_file_location\nclass F:\n    def find_spec(self, name, path=None, target=None):\n        if name == 'pkg.child':\n            return at(name, V + '/child.py')\nimport_module('sys').meta_path.insert(0, F())",
	"import os\nfrom importlib import import_module\nm = import_module('importlib.machinery')\nimport_module('sys').path_importer_cache[os.path.dirname(__file__)] = m.FileFinder(V, (m.SourceFileLoader, ['.py']))",
	// Through setattr with a first argument that is a plain name. These cancel
	// the rule that would judge setattr by that argument.
	"import pkg as me\nsetattr(me, '__path__', [V])",
	"import pkg as me\nsetattr(me, '__pa' + 'th__', [V])",
	"import pkg\nsetattr(pkg, '__path__', [V])",
	"from importlib import import_module\nm = import_module(__name__)\nsetattr(m, '__path__', [V])",
	"from importlib import import_module\nm = import_module(__name__)\ngetattr(m, '__path__').insert(0, V)",
	"from importlib import import_module\nimport_module('.mover', __name__)",
	// Beside globals as a module name.
	"globals()['__path__'].insert(0, V)\nfrom .globals import x",
	"globals()['__path__'].insert(0, V)\nimport pkg.globals",
	"from builtins import globals as g\ng()['__path__'].insert(0, V)",
	"import builtins\nbuiltins.globals()['__path__'].insert(0, V)",
}

// Each entry moves the modules of pkg and is still read as certain: getattr with
// a plain name that holds the package, and a module that the initializer imports.
var pythonMissedInitializers = []string{
	"import pkg as me\ngetattr(me, '__path__').insert(0, V)",
	"from . import mover",
}

// Each entry holds a watched name that moves nothing.
var pythonStayingInitializers = []string{
	"system = executor = evaluate = None",
	"import sys\nif sys.version_info >= (3, 0):\n    pass",
	"import sys\nx = (sys.argv, sys.platform, sys.__stdout__)",
	"from sys import version_info, platform",
	"# sys.path.append, exec, eval, __path__\nx = 1",
	`"""Uses importlib and "sys.modules" through __path__."""`,
	"x = 'extend_path'\ny = b\"exec\"\nz = rb'eval \\d'\nw = f'globals {1} setattr'",
	"x = '''\nsys.path\n\"\"\" __import__\n'''",
	"x = getattr(str, 'upper')",
	"x = __spec__.name\ny = __spec__.parent",
	"if __spec__ is None:\n    pass",
	"x = __package__ + '.child'\ny = f'{__package__}.child'\nz = __package__.split('.')",
	"if __package__ and True:\n    pass",
	"# -*- coding: utf-8 -*-\n",
	"\ufeffsystem = 1\r\n",
	// sys.path only finds top-level names.
	"import sys\nsys.path.insert(0, V)",
	"import sys\nsys.path[:0] = [V]",
	"import sys\nsys.path = [V] + sys.path",
	"from sys import path\npath.insert(0, V)",
	// globals as a module name.
	"from .globals import x",
	"import pkg.globals",
	"import pkg.globals as g",
	"from pkg.globals import x",
}

func TestPythonInitializerNamesAgreeWithFindSpec(t *testing.T) {
	python, lookErr := exec.LookPath("python3")
	otherFolder := regexp.MustCompile(`\bV\b`)
	run := func(t *testing.T, src, want string, stopped bool) {
		t.Helper()
		root := t.TempDir()
		// Entries name the other folder V.
		if otherFolder.MatchString(src) {
			src = "V = __file__[:-len('pkg/__init__.py')] + 'vendor'\n" + src
		}
		for name, data := range map[string]string{"pkg/__init__.py": src, "pkg/child.py": "", "pkg/globals.py": "x = 1\n",
			"pkg/mover.py":    "import os, pkg\npkg.__path__.insert(0, os.path.dirname(__file__) + '/../vendor')\n",
			"vendor/child.py": "", "vendor/pkg/child.py": "", "extra/pkg/more.py": ""} {
			file := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := (&deps.Reader{}).ReadFile(t.Context(), os.DirFS(root), deps.Input{Path: "main.py"}, []byte("import pkg.child\n"))
		if err != nil {
			t.Fatal(err)
		}
		if has := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownMissingConfig }); has != stopped {
			t.Errorf("stopped = %v, want %v for %q", has, stopped, src)
		}
		if lookErr != nil {
			return
		}
		out, err := exec.Command(python, "-I", "-c", pythonInitializerOracle, root).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Errorf("find_spec says %q (%v), want %q for %q", out, err, want, src)
		}
	}
	moved := 0
	for _, src := range pythonMovingInitializers {
		for _, form := range []string{src, "if True:\n    " + strings.ReplaceAll(src, "\n", "\n    ")} {
			moved++
			run(t, form, "moved", true)
		}
	}
	if moved < 40 {
		t.Fatalf("%d moving initializers, want at least 40", moved)
	}
	for _, src := range pythonStayingInitializers {
		run(t, src, "same", false)
	}
	for _, src := range pythonMissedInitializers {
		run(t, src, "moved", false)
	}
	if lookErr != nil {
		t.Skip("no python3: find_spec not asked")
	}
}

func TestPythonInitializerUnclassifiedCounts(t *testing.T) {
	for _, src := range []string{
		"def (:\n",
		"x = (",
		"exec 'x = 1'",
		"# a\r__path__ = []",
		"x = 1\x00",
		"# coding: utf-7\n",
		"# coding: latin-1\n",
		"x = t'{exec}'",
		"getattr(sys, 'a')",
		"getattr(importlib, 'a')",
		"getattr(pkg, 'a')",
		"getattr(a.b, 'a')",
		"getattr(*a)",
		"g = getattr",
		"f(__spec__)",
		"x = __package__",
		"x = __package__ or 'a'",
		"__package__ = 'a'",
		"__spec__.submodule_search_locations.append('a')",
		"import sys\nf(sys)",
		"import sys\nx = sys",
		"from sys import path_importer_cache",
		"from os import sys as s",
		"import importlib.util",
		"from importlib import util",
		"from importlib import *",
		"from importlib.machinery import FileFinder",
		"import importlib as il",
		"import importlib\nf(importlib)",
		"from builtins import globals",
		"setattr(str, 'a', 1)",
		"pkg_resources.declare_namespace(__name__)",
	} {
		repo := fstest.MapFS{"pkg/__init__.py": {Data: []byte(src)}, "pkg/child.py": {}}
		got, err := (&deps.Reader{}).ReadFile(t.Context(), repo, deps.Input{Path: "main.py"}, []byte("import pkg.child\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownMissingConfig }) {
			t.Errorf("%q: not stopped: %+v", src, got.Unknowns)
		}
	}
}
