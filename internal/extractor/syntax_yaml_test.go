package extractor

import "testing"

func TestYAMLSyntaxFalseAlarmsAreGone(t *testing.T) {
	for _, dialect := range []string{"openapi", "ansible", "gitlab-ci"} {
		x, err := NewDocDialectExtractor(dialect)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			src   string
			clean bool
		}{
			{"a: \"\\/\"\n", true},
			{"a: \"x\\\\\\/y\"\n", true},
			{"a: [a?b]\n", true},
			{"a: {b: c?d, e: [f ?g]}\n", true},
			{"a: [b,\n  c?d]\nk: \"\\/\"\n", true},
			{"- s: |\n    it's\n  t: \"\\/\"\n", true},
			{"# don't\na: it's [x\nb: \"\\/\"\n---\nc: [d?]\n", true},
			{"a: \"\\q\\/\"\n", false},
			{"a: [a?b\n", false},
			{"a: [a?b]\nb: ]\n", false},
			{"a: \"\\/\nb: 1\n", false},
		} {
			got := ReadNativeSyntax(x, dialect, "a.yml", []byte(tc.src), nil)
			if got.Positions == nil || (got.Count == 0) != tc.clean {
				t.Errorf("%s %q: %+v, want clean %t", dialect, tc.src, got, tc.clean)
			}
			// The reader still cannot read a repaired file, so it says so.
			doc, err := x.ExtractDoc("s", "a.yml", []byte(tc.src))
			if err != nil || (tc.clean && (doc.Incomplete == "" || len(doc.Roots) != 0)) {
				t.Errorf("%s %q: read %+v, %v, want incomplete", dialect, tc.src, doc, err)
			}
		}
	}
}

func TestYAMLSyntaxOpenAPIJSONIsReadAsJSON(t *testing.T) {
	x, err := NewDocDialectExtractor("openapi")
	if err != nil {
		t.Fatal(err)
	}
	for src, clean := range map[string]bool{
		`{"openapi":"3.0.0","a":"\/\ud83d\ude00"}`: true,
		`{"openapi":"3.0.0","a":[1,]}`:             false,
	} {
		got := ReadNativeSyntax(x, "openapi", "api.json", []byte(src), nil)
		if got.Positions == nil || (got.Count == 0) != clean {
			t.Errorf("%q: %+v, want clean %t", src, got, clean)
		}
	}
}
