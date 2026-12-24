package change_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const goMutantRecords = "../../../calibration/oracles/lang-library/lp2-61b/records.jsonl"

// goMutantRecord is one mutant as the Go toolchain saw it (record.go writes
// it). A module's header line has a Module and a Version, and the array lines
// after it are its mutants.
type goMutantRecord struct {
	Module, File, Operator string
	Start                  int
	Closure                bool
	Digest                 string
	Vet, Seen              bool
}

// moduleDir is a pinned module in the module cache. The download reads the
// network only when the cache does not hold it.
func moduleDir(t *testing.T, spec string) fs.FS {
	t.Helper()
	cmd := exec.Command("go", "mod", "download", "-json", spec)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	var got struct{ Dir string }
	if err != nil || json.Unmarshal(out, &got) != nil || got.Dir == "" {
		t.Fatalf("go mod download %s: %v %s", spec, err, out)
	}
	return os.DirFS(got.Dir)
}

// goFailureCalls counts the failure calls made as statements.
func goFailureCalls(t *testing.T, src []byte) (n int) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(node ast.Node) bool {
		var expr ast.Expr
		switch s := node.(type) {
		case *ast.ExprStmt:
			expr = s.X
		case *ast.DeferStmt:
			expr = s.Call
		case *ast.GoStmt:
			expr = s.Call
		}
		if call, ok := expr.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && slices.Contains([]string{"Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow"}, sel.Sel.Name) {
				n++
			}
		}
		return true
	})
	return n
}

func TestGoTestMutantsUnderGoToolchain(t *testing.T) {
	file, err := os.Open(goMutantRecords)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	modules := map[string]fs.FS{}
	listed := map[string]map[int]change.Mutant{}
	sources := map[string][]byte{}
	total, closures := map[string]int{}, map[string]int{}
	lines := bufio.NewScanner(file)
	var module string
	for lines.Scan() {
		if lines.Bytes()[0] == '{' {
			var header struct{ Module, Version string }
			if err := json.Unmarshal(lines.Bytes(), &header); err != nil {
				t.Fatal(err)
			}
			module = header.Module
			modules[module] = moduleDir(t, module+"@"+header.Version)
			continue
		}
		r := goMutantRecord{Module: module}
		row := []any{&r.File, &r.Operator, &r.Start, &r.Closure, &r.Digest, &r.Vet, &r.Seen}
		if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		name := r.Module + "/" + r.File
		src, ok := sources[name]
		if !ok {
			if src, err = fs.ReadFile(modules[r.Module], r.File); err != nil {
				t.Fatal(err)
			}
			got, err := change.ListMutants(context.Background(), reader, lang.File{Path: r.File, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			sources[name], listed[name] = src, map[int]change.Mutant{}
			for _, m := range got.Mutants {
				if m.Edit != nil {
					listed[name][m.Edit.Start] = m
				}
			}
		}
		m, ok := listed[name][r.Start]
		if !ok || m.Operator != r.Operator {
			t.Errorf("%s offset %d: %s is not listed", name, r.Start, r.Operator)
			continue
		}
		edited := slices.Concat(src[:m.Edit.Start], []byte(m.Edit.Replacement), src[m.Edit.End:])
		sum := sha256.Sum256(edited)
		if hex.EncodeToString(sum[:])[:16] != r.Digest {
			t.Errorf("%s:%d: %s is not the mutant the toolchain ran", name, m.Line, m.Operator)
		}
		if !r.Vet || !r.Seen {
			t.Errorf("%s:%d: %s: vet %v, seen %v", name, m.Line, m.Operator, r.Vet, r.Seen)
		}
		class := view.ReadTestConservation([]view.TestSource{{Path: r.File, Old: src, New: edited}})
		switch r.Operator {
		case change.MutantAddSkip:
			if len(class.Skipped) != 1 {
				t.Errorf("%s:%d: test conservation reads %+v, want one skipped test", name, m.Line, class)
			}
		case change.MutantDropAssertion:
			if len(class.Weakened) != 1 || goFailureCalls(t, src)-goFailureCalls(t, edited) != 1 {
				t.Errorf("%s:%d: want one failure call fewer, conservation reads %+v", name, m.Line, class)
			}
		}
		total[r.Operator]++
		if r.Closure {
			closures[r.Operator]++
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	for _, operator := range []string{change.MutantAddSkip, change.MutantDropAssertion} {
		t.Logf("%s: %d mutants, %d in a function literal", operator, total[operator], closures[operator])
		if total[operator] < 100 || closures[operator] < 20 {
			t.Errorf("%s: %d mutants and %d in a function literal, want 100 and 20", operator, total[operator], closures[operator])
		}
	}
	if len(modules) < 3 {
		t.Errorf("%d modules, want 3", len(modules))
	}
}
