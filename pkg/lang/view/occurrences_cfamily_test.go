package view

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

var (
	// A token right after a line splice starts at the splice, and the dump
	// quotes its raw spelling as UnClean.
	clangToken = regexp.MustCompile(`(?m)^raw_identifier '([^'\n]*)'[ \t]*(?:\[[A-Za-z]+\][ \t]*)*(?:\[UnClean='((?:\\[ \t\r]*\n)*)[^']*'\][ \t]*)?Loc=<[^\n]*:(\d+):(\d+)>$`)
	// The raw lexer reads no directives, so it cuts a header name into words.
	clangHeader = regexp.MustCompile(`(?m)(?:^[ \t]*#[ \t]*(?:include|include_next|import)|__has_include(?:_next)?[ \t]*\()[ \t]*(<[^>\n]*>)`)
)

// clangNames returns the raw_identifier spans of Clang's raw token dump,
// without those inside a header name.
func clangNames(t *testing.T, file, dialect string) [][2]int {
	t.Helper()
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	std := map[string]string{"c": "-std=c2x", "c++": "-std=c++20"}[dialect]
	cmd := exec.CommandContext(t.Context(), "clang", "-cc1", "-x", dialect, std, "-dump-raw-tokens", file)
	var dump bytes.Buffer
	cmd.Stderr = &dump
	if err := cmd.Run(); err != nil {
		t.Fatalf("clang: %v", err)
	}
	lines := []int{0}
	for i, c := range src {
		if c == '\n' || c == '\r' && (i+1 == len(src) || src[i+1] != '\n') {
			lines = append(lines, i+1)
		}
	}
	headers := clangHeader.FindAllSubmatchIndex(src, -1)
	var names [][2]int
	for _, m := range clangToken.FindAllSubmatch(dump.Bytes(), -1) {
		line, _ := strconv.Atoi(string(m[3]))
		column, _ := strconv.Atoi(string(m[4]))
		start := lines[line-1] + column - 1
		// Clang counts no column for a byte order mark.
		if line == 1 && bytes.HasPrefix(src, []byte("\ufeff")) {
			start += 3
		}
		start += len(m[2])
		if !slices.ContainsFunc(headers, func(h []int) bool { return h[2] <= start && start < h[3] }) {
			names = append(names, [2]int{start, start + len(m[1])})
		}
	}
	return names
}

// TestCFamilyOccurrencesAgreeWithClang compares every name range of each file
// with Clang's raw token dump. FATHOM_LP2200_CORPUS holds the folders c and
// cpp, each with its projects. In c every file is read as C, in cpp as C++.
func TestCFamilyOccurrencesAgreeWithClang(t *testing.T) {
	root := os.Getenv("FATHOM_LP2200_CORPUS")
	if root == "" {
		t.Skip("set FATHOM_LP2200_CORPUS to the pinned projects")
	}
	for _, group := range []struct{ folder, dialect string }{{"c", "c"}, {"cpp", "c++"}} {
		var files, read, exact, ranges int
		skips := map[string]int{}
		err := filepath.WalkDir(filepath.Join(root, group.folder), func(file string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() {
				return err
			}
			if d := occurrenceDialect(file); d != "c" && d != "cpp" {
				return nil
			}
			src, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			files++
			got, reason := extractor.ScanCFamilyLexical(t.Context(), src)
			if reason != "" {
				skips[reason]++
				return nil
			}
			read++
			want := clangNames(t, file, group.dialect)
			if slices.Equal(got.Names, want) {
				exact++
				ranges += len(want)
				return nil
			}
			relative, _ := filepath.Rel(root, file)
			t.Errorf("%s: missing %v, extra %v", relative, spanTexts(src, want, got.Names), spanTexts(src, got.Names, want))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: files %d, read %d, exact %d, ranges %d, skips %v", group.folder, files, read, exact, ranges, skips)
		if files < 1000 || float64(read) < 0.95*float64(files) || exact != read {
			t.Errorf("%s below the bar: files %d, read %d, exact %d", group.folder, files, read, exact)
		}
	}
}

func TestCFamilyOccurrencesForms(t *testing.T) {
	for _, tc := range []struct {
		source, name string
		ranges       int
		skip         string
	}{
		{"#define x(a) \\\n  x(a)\n#if 0\nx\n#endif\n", "x", 3, ""},
		{"int x; // x \\\n x\n/* x */ char *s = \"x\"; char c = 'x';\n", "x", 1, ""},
		{"f(L'x', u8\"x\", U\"x\", u'x', LR\"(x)\");\n", "x", 0, ""},
		{"auto s = R\"d(x )\" x)d\"; int x;\n", "x", 1, ""},
		{"int n = 1'000 + 0x1'fp+x + 1e+x + .5e-x; x;\n", "x", 1, ""},
		{"#include <x/x.h>\n# include \"x.h\"\n#if __has_include(<x>)\n#endif\n", "x", 0, ""},
		{"int a$b, été, x\\u00e9;\n", "été", 1, ""},
		{"auto a = \"\"_x + \"\"sv; f(\"%\"PRI);\n", "PRI", 1, ""},
		{"if (x) return;\n", "return", 1, ""},
		{"int ab\\\ncd;\n", "abcd", 0, extractor.CFamilySplice},
		{"char *s = \"a\\\nb\";\n", "a", 0, extractor.CFamilySplice},
		{"int x; // ??=\n", "x", 0, extractor.CFamilyTrigraph},
		{"#error can't\n", "x", 0, extractor.CFamilyUnterminated},
		{"/* x\n", "x", 0, extractor.CFamilyUnterminated},
	} {
		for _, file := range []string{"a.c", "a.h", "a.cc", "a.cpp", "a.cxx", "a.hpp"} {
			got := ReadOccurrences(t.Context(), fstest.MapFS{file: {Data: []byte(tc.source)}}, tc.name, TreeOptions{})
			if tc.skip != "" {
				if len(got.Skipped) != 1 || got.Skipped[0].Reason != tc.skip {
					t.Errorf("%q: skipped %+v, want %s", tc.source, got.Skipped, tc.skip)
				}
				continue
			}
			if len(got.Files) != 1 || len(got.Files[0].Ranges) != tc.ranges {
				t.Errorf("%s %q %s: %+v skipped %+v, want %d", file, tc.source, tc.name, got.Files, got.Skipped, tc.ranges)
			}
		}
	}
}
