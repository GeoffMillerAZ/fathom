package depbench

import (
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// GODScore retains the COV-M3 local-edge checks and grades the identity of
// non-local Go imports on complete files.
func GODScore(o Observation, tree map[string][]byte) COVReading {
	score := COVScore(o, nil)
	modules := goModulePaths(tree)
	packages := map[string]bool{}
	for file := range tree {
		base := path.Base(file)
		if !strings.HasPrefix(base, ".") && !strings.HasPrefix(base, "_") &&
			strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go") {
			packages[path.Dir(file)] = true
		}
	}
	truth := make(map[string][]TruthFile)
	for _, file := range o.Truth {
		truth[file.Path] = append(truth[file.Path], file)
	}
	for _, file := range o.Files {
		rows := truth[file.Path]
		if !file.Complete {
			continue
		}
		root := goOwningModule(modules, path.Dir(file.Path))
		for _, edge := range file.Edges {
			if edge.Kind == deps.KindImport && !isRepositoryTarget(edge.Resolution) &&
				goOwnedPackage(modules, packages, root, edge.Raw) {
				score.ExternalAsLocal++
			}
		}
		if len(rows) != 1 {
			continue
		}
		wrong, inconclusive := gradeGoImports(file.Edges, rows[0].Edges)
		score.Wrong += wrong
		score.B2Inconclusive += inconclusive
	}
	score.B1 = score.B1 && score.ExternalAsLocal == 0
	score.B2 = score.B2 && score.Wrong == 0 && score.B2Inconclusive == 0
	return score
}

func goOwningModule(modules map[string]string, dir string) string {
	for {
		if modules[dir] != "" {
			return dir
		}
		if dir == "." || dir == "/" {
			return ""
		}
		dir = path.Dir(dir)
	}
}

// Only directories owned by the importing module can refute an external
// claim. A separate tracked module may be supplied by the module cache.
func goOwnedPackage(modules map[string]string, packages map[string]bool, root, operand string) bool {
	if root == "" {
		return false
	}
	var suffix string
	if name := modules[root]; operand != name {
		var ok bool
		suffix, ok = strings.CutPrefix(operand, name+"/")
		if !ok {
			return false
		}
	}
	target := path.Join(root, suffix)
	return packages[target] && goOwningModule(modules, target) == root
}

func gradeGoImports(observed []deps.Edge, truth []TruthEdge) (wrong, inconclusive int) {
	native := make(map[string][]TruthEdge)
	for _, edge := range truth {
		if edge.Kind == deps.KindImport {
			native[edge.Raw] = append(native[edge.Raw], edge)
		}
	}
	seen := make(map[string]bool)
	for _, edge := range observed {
		if edge.Kind != deps.KindImport {
			continue
		}
		seen[edge.Raw] = true
		if isRepositoryTarget(edge.Resolution) {
			continue
		}
		targets := native[edge.Raw]
		if len(targets) == 0 {
			wrong++
			continue
		}
		want := targets[0]
		if len(targets) != 1 || want.NativeImport == nil {
			inconclusive++
			continue
		}
		if want.Resolution != deps.ResolvedExternal || !sameGoImport(edge, *want.NativeImport) {
			wrong++
		}
	}
	for operand, targets := range native {
		if targets[0].Resolution == deps.ResolvedExternal && !seen[operand] {
			wrong++
		}
	}
	return wrong, inconclusive
}

func sameGoImport(edge deps.Edge, want GoImport) bool {
	if want.Standard {
		return edge.Resolution == deps.ResolvedRuntime && edge.To == "go:"+want.Package && edge.Version == ""
	}
	return edge.Resolution == deps.ResolvedExternal && want.Version != "" &&
		edge.To == "go:"+want.Module+"+"+want.Package && edge.Version == want.Version
}
