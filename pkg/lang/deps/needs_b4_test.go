package deps_test

import (
	"fmt"
	"go/build/constraint"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// B4: the union constraint rule equals the toolchain's. One generated
// dependency module behind a local replace, one file per expression with a
// unique import, then go mod vendor offline: the set of vendored imports
// equals the set the view admits. Both syntaxes, negation, ignore in every
// position, placement before and after the package clause and in a doc
// comment, file-name suffixes. Opt-in (FATHOM_LX67_COUNT=1); the toolchain is
// FATHOM_LX67_B4_GO, else go on PATH.
func TestLX67B4ConstraintRule(t *testing.T) {
	if os.Getenv("FATHOM_LX67_COUNT") != "1" {
		t.Skip("opt-in LX-67 bars: set FATHOM_LX67_COUNT=1")
	}
	gobin := os.Getenv("FATHOM_LX67_B4_GO")
	if gobin == "" {
		gobin = "go"
	}
	const seed = 674
	rng := rand.New(rand.NewPCG(seed, seed))
	tags := []string{"linux", "darwin", "windows", "amd64", "arm64", "cgo", "unix", "plan9", "js", "wasm", "go1.21", "custom_tag", "ignore", "ignore", "ignore"}
	var gen func(depth int) constraint.Expr
	gen = func(depth int) constraint.Expr {
		if depth == 0 || rng.IntN(3) == 0 {
			var x constraint.Expr = &constraint.TagExpr{Tag: tags[rng.IntN(len(tags))]}
			if rng.IntN(3) == 0 {
				x = &constraint.NotExpr{X: x}
			}
			return x
		}
		switch rng.IntN(3) {
		case 0:
			return &constraint.AndExpr{X: gen(depth - 1), Y: gen(depth - 1)}
		case 1:
			return &constraint.OrExpr{X: gen(depth - 1), Y: gen(depth - 1)}
		}
		return &constraint.NotExpr{X: gen(depth - 1)}
	}
	seen := map[string]bool{}
	var exprs []constraint.Expr
	for len(exprs) < 130 {
		x := gen(3)
		if _, err := constraint.Parse("//go:build " + x.String()); err != nil {
			continue // a form the toolchain refuses, such as a double negation
		}
		if s := x.String(); !seen[s] {
			seen[s] = true
			exprs = append(exprs, x)
		}
	}
	work := t.TempDir()
	dep, mainDir := filepath.Join(work, "dep"), filepath.Join(work, "main")
	write := func(name, body string) {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dep, "go.mod"), "module example.com/dep\n\ngo 1.22\n")
	type item struct{ file, imp, form, expr string }
	var items []item
	n := 0
	add := func(form, expr, header, trailer, name string) {
		n++
		q := fmt.Sprintf("q%04d", n)
		if name == "" {
			name = fmt.Sprintf("f%04d.go", n)
		}
		write(filepath.Join(dep, "q", q, q+".go"), "package "+q+"\n")
		imp := "example.com/dep/q/" + q
		write(filepath.Join(dep, "p", name), header+"package p\n\nimport _ \""+imp+"\"\n"+trailer)
		items = append(items, item{"p/" + name, imp, form, expr})
	}
	for _, x := range exprs {
		s := x.String()
		add("go:build before", s, "//go:build "+s+"\n\n", "", "")
		if lines, err := constraint.PlusBuildLines(x); err == nil {
			add("+build before", s, strings.Join(lines, "\n")+"\n\n", "", "")
			add("+build in doc comment", s, strings.Join(lines, "\n")+"\n", "", "")
		}
		add("go:build in doc comment", s, "// Package p.\n//go:build "+s+"\n", "", "")
		add("go:build after package", s, "", "\n//go:build "+s+"\n", "")
	}
	for _, suffix := range []string{"linux", "windows_amd64", "plan9", "js_wasm", "darwin_arm64", "aix_ppc64", "ios", "wasip1_wasm"} {
		add("file-name suffix", suffix, "", "", fmt.Sprintf("s%04d_%s.go", n+1, suffix))
	}
	add("ignored name", "_", "", "", fmt.Sprintf("_u%04d.go", n+1))
	add("ignored name", ".", "", "", fmt.Sprintf(".d%04d.go", n+1))
	write(filepath.Join(dep, "p", "p.go"), "package p\n")
	write(filepath.Join(mainDir, "go.mod"), "module example.com/main\n\ngo 1.22\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ../dep\n")
	write(filepath.Join(mainDir, "main.go"), "package main\n\nimport _ \"example.com/dep/p\"\n\nfunc main() {}\n")
	cmd := exec.Command(gobin, "mod", "vendor")
	cmd.Dir = mainDir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go mod vendor: %v\n%s", err, out)
	}
	modules, err := os.ReadFile(filepath.Join(mainDir, "vendor", "modules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	vendored := map[string]bool{}
	for _, l := range strings.Split(string(modules), "\n") {
		if strings.HasPrefix(l, "example.com/dep/q/") {
			vendored[l] = true
		}
	}
	depFS := os.DirFS(dep)
	var diffs []string
	forms := map[string]int{}
	for _, it := range items {
		forms[it.form]++
		base := filepath.Base(it.file)
		admitted := !strings.HasPrefix(base, "_") && !strings.HasPrefix(base, ".") && lx67Admitted(t, depFS, it.file)
		if admitted != vendored[it.imp] {
			diffs = append(diffs, fmt.Sprintf("%s [%s] %s: view %v, go mod vendor %v", it.file, it.form, it.expr, admitted, vendored[it.imp]))
		}
	}
	slices.Sort(diffs)
	lx67Write(t, "b4.json", map[string]any{"seed": seed, "expressions": len(items), "distinct_constraints": len(exprs),
		"by_form": forms, "vendored": len(vendored), "differences": diffs})
	t.Logf("B4: %d expressions (%d distinct constraints), %d vendored, %d differences", len(items), len(exprs), len(vendored), len(diffs))
	if len(items) < 500 {
		t.Errorf("B4 minimum is 500 expressions, generated %d", len(items))
	}
	for _, d := range diffs {
		t.Error(d)
	}
}

func lx67Admitted(t *testing.T, fsys fs.FS, name string) bool {
	admitted, _ := deps.NeedsUnionFile(t.Context(), fsys, name)
	return admitted
}
