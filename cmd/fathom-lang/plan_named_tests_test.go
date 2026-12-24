package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	closedPlanRow = regexp.MustCompile(`^- \[x\] (?:\(op\) )?(\S+) `)
	namedMainTest = regexp.MustCompile("Main test: ((?:`Test[A-Za-z0-9_]+`(?:, )?)+)")
)

// planTestNames lists the tests each closed row of a plan names as its main test, keyed by row id.
func planTestNames(plan string) map[string][]string {
	out := map[string][]string{}
	for _, line := range strings.Split(plan, "\n") {
		row := closedPlanRow.FindStringSubmatch(line)
		named := namedMainTest.FindStringSubmatch(line)
		if row == nil || named == nil {
			continue
		}
		for _, name := range strings.Split(named[1], ", ") {
			out[row[1]] = append(out[row[1]], strings.Trim(name, "`"))
		}
	}
	return out
}

// TestLibraryPlanNamesTestsThatExist holds LP2-94: the index proves that a test reaches a closed row's symbol, and
// this proves that the main test the row names is still there. The gate runs that test on the same commit.
func TestLibraryPlanNamesTestsThatExist(t *testing.T) {
	root := filepath.Join("..", "..")
	plan, err := os.ReadFile(filepath.Join(root, "docs", "plans", "library-platform.md"))
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, dir := range []string{"cmd", "examples", "internal", "pkg"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
					have[fn.Name.Name] = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	named := planTestNames(string(plan))
	if len(named) == 0 {
		t.Fatal("no closed row names a main test, so this test checks nothing")
	}
	for row, tests := range named {
		for _, name := range tests {
			if !have[name] {
				t.Errorf("%s is closed and names %s, which no test file declares", row, name)
			}
		}
	}
}

func TestPlanTestNamesReadsClosedRowsOnly(t *testing.T) {
	got := planTestNames("- [x] A-1 Text. Main test: `TestOne`, `TestTwo`. {id: A-1}\n- [ ] A-2 Text. Main test: `TestThree`. {id: A-2}\n")
	if len(got) != 1 || len(got["A-1"]) != 2 || got["A-1"][1] != "TestTwo" {
		t.Fatalf("got %v", got)
	}
}
