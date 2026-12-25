package extractor

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// TestSQLRoutinesAgreeWithPostgresParser compares the reader with the stored
// record of libpg_query for PostgreSQL 17 (LP2-136). The hand-written fixture
// is always read. The public projects are read when LP2136_CORPUS names the
// folder of their checkouts.
func TestSQLRoutinesAgreeWithPostgresParser(t *testing.T) {
	type subject struct {
		Name  string
		Files []struct {
			Path     string
			SHA256   string `json:"sha256_16"`
			Routines []string
		}
	}
	records, err := filepath.Glob("../../calibration/oracles/lang-library/lp2-136/record/*.json")
	if err != nil || len(records) == 0 {
		t.Fatalf("no oracle record: %v", err)
	}
	var subjects []subject
	for _, record := range records {
		b, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		var s subject
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		subjects = append(subjects, s)
	}
	e, err := NewTSExtractor("sql")
	if err != nil {
		t.Fatal(err)
	}
	corpus := os.Getenv("LP2136_CORPUS")
	for _, s := range subjects {
		t.Run(s.Name, func(t *testing.T) {
			root := filepath.Join(corpus, s.Name)
			if s.Name == "fixtures" {
				root = "testdata/sqlroutines"
			} else if corpus == "" {
				t.Skip("LP2136_CORPUS is not set: the project is not read")
			}
			native, printed, found, unknown := 0, 0, 0, 0
			for _, f := range s.Files {
				src, err := os.ReadFile(filepath.Join(root, f.Path))
				if err != nil {
					t.Fatal(err)
				}
				if fmt.Sprintf("%x", sha256.Sum256(src))[:16] != f.SHA256 {
					t.Fatalf("%s: not the recorded bytes", f.Path)
				}
				want := map[string]int{}
				for _, r := range f.Routines {
					want[r]++
				}
				native += len(f.Routines)
				nodes, why, err := e.ExtractReport("svc", f.Path, src)
				if err != nil {
					why = "not read"
				}
				hit := 0
				for _, n := range nodes {
					if n.Kind != "SQLColumn" && slices.Contains([]string{"void", "bool", "boolean", "integer", "bigint", "setof"}, strings.ToLower(n.Name)) {
						t.Errorf("%s:%d: a type name is printed as a %s", f.Path, n.Line, n.Kind)
					}
					if n.Kind != core.KindSQLFunction {
						continue
					}
					printed++
					key := fmt.Sprintf("%s:%d", postgresName(n.Name), n.Line)
					if want[key] == 0 {
						t.Errorf("%s:%d: a printed routine is not native", f.Path, n.Line)
						continue
					}
					want[key]--
					hit++
				}
				found += hit
				if missed := len(f.Routines) - hit; missed > 0 {
					unknown += missed
					if why == "" {
						t.Errorf("%s: %d native routines are absent and the file reads complete", f.Path, missed)
					}
				}
			}
			t.Logf("files %d, native %d, printed %d, found %d, unknown %d", len(s.Files), native, printed, found, unknown)
			if float64(found) < 0.95*float64(native) {
				t.Errorf("found %d of %d native routines, under 0.95", found, native)
			}
		})
	}
}

// postgresName is a printed name as PostgreSQL stores it: unquoted names fold
// to lower case, quoted ones lose their quotes, and both end at 63 bytes.
func postgresName(s string) string {
	if len(s) > 1 && s[0] == '"' {
		s = strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
	} else {
		s = strings.ToLower(s)
	}
	return s[:min(len(s), 63)]
}
