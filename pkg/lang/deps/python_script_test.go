package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestPythonScriptNeedsSyntax(t *testing.T) {
	t.Parallel()
	const imp = "import typing as t\n"
	sibling := []string{"src/flask/typing.py"}
	for _, tc := range []struct {
		name, file, src string
		want            []string
	}{
		{"comment", "app.py", imp + "# if __name__ == \"__main__\":\n", nil},
		{"one line string", "app.py", imp + "HINT = 'if __name__ == \"__main__\":'\n", nil},
		{"triple quoted string", "app.py", imp + "HINT = \"\"\"\nif __name__ == \"__main__\":\n    main()\n\"\"\"\n", nil},
		{"docstring", "app.py", "\"\"\"Run it.\n\nif __name__ == '__main__':\n    app.run()\n\"\"\"\n" + imp, nil},
		{"written test", "app.py", imp + "if __name__ == \"__main__\":\n    pass\n", sibling},
		{"reversed operands", "app.py", imp + "if (\"__main__\" == __name__) and t:\n    pass\n", sibling},
		{"shebang", "app.py", "#!/usr/bin/env python\n" + imp, sibling},
		{"main module", "__main__.py", imp, sibling},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			name := "src/flask/" + tc.file
			view := fstest.MapFS{
				"src/flask/__init__.py": {},
				"src/flask/typing.py":   {},
				name:                    {Data: []byte(tc.src)},
			}
			got := pythonRootArcs(pythonRootRead(t, view, name, tc.src), "typing")
			if !slices.Equal(got, tc.want) {
				t.Errorf("file edges %v, want %v", got, tc.want)
			}
		})
	}
}
