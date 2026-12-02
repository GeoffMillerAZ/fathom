package extractor

import "testing"

// dockerValueClass reads one Dockerfile and returns the value_class fact for
// key plus every unknown recorded against that key.
func dockerValueClass(t *testing.T, src, key string) (string, []DocUnresolved) {
	t.Helper()
	var doc DocResult
	readDockerfileFacts("svc", "Dockerfile", []byte(src), &doc)
	class := ""
	for _, f := range doc.Facts {
		if f.Key == key+".value_class" {
			class = f.Value
		}
	}
	var unknowns []DocUnresolved
	for _, u := range doc.Unresolved {
		if u.Edge == key {
			unknowns = append(unknowns, u)
		}
	}
	return class, unknowns
}

// B22: a $ inside single quotes, or escaped, is literal under the BuildKit
// shell lexer, so the value is known.
func TestDockerfileQuotedDollarIsLiteral(t *testing.T) {
	for _, tc := range []struct{ src, key, class string }{
		{"FROM scratch\nENV PATTERN='^v[0-9]+$'\n", "docker.env.PATTERN", "literal"},
		{"FROM scratch\nARG X='\\.tar\\.gz$'\n", "docker.arg.X", "defaulted"},
		{"FROM scratch\nENV PRICE=\\$5\n", "docker.env.PRICE", "literal"},
	} {
		class, unknowns := dockerValueClass(t, tc.src, tc.key)
		if class != tc.class || len(unknowns) != 0 {
			t.Errorf("%q: class %q unknowns %+v, want %q and none", tc.src, class, unknowns, tc.class)
		}
	}
	// A live $ is still an expression the reader does not resolve.
	if class, unknowns := dockerValueClass(t, "FROM scratch\nENV P=\"$HOME\"\n", "docker.env.P"); class != "expression" || len(unknowns) != 1 {
		t.Errorf("double-quoted $HOME: class %q unknowns %+v", class, unknowns)
	}
}
