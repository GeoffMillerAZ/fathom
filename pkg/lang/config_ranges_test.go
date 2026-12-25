package lang_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The marks are what libyaml, protoc, the crossplane lexer and make name for
// the fixtures (calibration/oracles/lang-library/lp2-244/record.py). A mark is
// a symbol kind, its first line and its last line. An end of 0 means the parser
// names starts only.
func TestConfigRangesAgreeWithNativeMarks(t *testing.T) {
	b, err := os.ReadFile("testdata/config_ranges/marks.json")
	if err != nil {
		t.Fatal(err)
	}
	var files []struct {
		File, Dialect string
		Marks         [][3]any
	}
	if err := json.Unmarshal(b, &files); err != nil {
		t.Fatal(err)
	}
	if len(files) != 17 {
		t.Fatalf("formats with marks: %d, want 17", len(files))
	}
	r := newReader(t)
	for _, f := range files {
		t.Run(f.Dialect, func(t *testing.T) {
			src, err := os.ReadFile("testdata/config_ranges/" + f.File)
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.Extract(context.Background(), lang.File{Path: f.File, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			if got.Dialect != f.Dialect || len(got.Symbols) == 0 {
				t.Fatalf("dialect %q with %d symbols, want %s", got.Dialect, len(got.Symbols), f.Dialect)
			}
			for _, s := range got.Symbols {
				found := false
				for _, m := range f.Marks {
					end := int(m[2].(float64))
					found = found || m[0] == string(s.Kind) && int(m[1].(float64)) == s.Line && (end == 0 || end == s.EndLine)
				}
				if !found {
					t.Errorf("%s at %d-%d has no native mark", s.Kind, s.Line, s.EndLine)
				}
			}
		})
	}
}
