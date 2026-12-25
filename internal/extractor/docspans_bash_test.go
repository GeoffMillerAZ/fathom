package extractor

import (
	"maps"
	"testing"
)

func TestShellDocSpans(t *testing.T) {
	e, err := NewTSExtractor("bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, src string
		want      map[string][2]int
	}{
		{"block", "# one\n# two\nf() {\n  :\n}\n", map[string][2]int{"f": {1, 2}}},
		{"blank cuts", "# one\n\n# two\nf() { :; }\n# three\n\ng() { :; }\n", map[string][2]int{"f": {3, 3}, "g": {}}},
		{"shebang", "#!/bin/sh\nf() { :; }\n", map[string][2]int{"f": {}}},
		{"shebang above block", "#!/bin/sh\n# one\nf() { :; }\n", map[string][2]int{"f": {2, 2}}},
		{"directive is in the block", "# one\n# shellcheck disable=SC2086\nf() { :; }\n", map[string][2]int{"f": {1, 2}}},
		{"comment after code", "x=1 # one\nf() { :; }\n# two\ny=2 # three\ng() { :; }\n", map[string][2]int{"f": {}, "g": {}}},
		{"subshell and keyword forms", "  # one\n  f() (\n    :\n  )\n# two\nfunction g {\n  :\n}\n# three\nfunction h ()\n{ :; }\n",
			map[string][2]int{"f": {1, 1}, "g": {5, 5}, "h": {9, 9}}},
		{"code before on the line", "# one\nf() { :\n# two\n}; g() { :; }\n# three\ntrue && h() { :; }\n",
			map[string][2]int{"f": {1, 1}, "g": {}, "h": {}}},
		{"heredoc line", "cat <<E\n# one\nE\nf() { :; }\ncat <<E\n# two\nE\n# three\ng() { :; }\n", map[string][2]int{"f": {}, "g": {8, 8}}},
		{"continued line", "echo a \\\n# one\nf() { :; }\n", map[string][2]int{"f": {}}},
		{"after an expansion the grammar misreads", "a() {\n  x=${r%%]*}\n}\n# one\n# two\nb() {\n  :\n}\n", map[string][2]int{"b": {4, 5}}},
		{"nested", "f() {\n  # one\n  g() { :; }\n}\n", map[string][2]int{"f": {}, "g": {2, 2}}},
		{"unproven functions", "# one\nf() { :; }\nif\n", map[string][2]int{"f": {}}},
	} {
		nodes, out, _, err := e.ExtractDoor("s", "a.sh", []byte(c.src), DoorWant{DocSpans: true})
		if err != nil {
			t.Fatal(c.name, err)
		}
		if !out.Want.DocSpans || len(out.DocSpans) != len(nodes) {
			t.Fatalf("%s: doc spans %v %d for %d nodes", c.name, out.Want.DocSpans, len(out.DocSpans), len(nodes))
		}
		got := map[string][2]int{}
		for i, n := range nodes {
			if _, ok := c.want[n.Name]; ok {
				got[n.Name] = [2]int{out.DocSpans[i].Line, out.DocSpans[i].EndLine}
			}
		}
		if !maps.Equal(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
