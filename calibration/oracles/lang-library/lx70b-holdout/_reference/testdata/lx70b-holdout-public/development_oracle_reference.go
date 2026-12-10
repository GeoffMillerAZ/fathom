package fusion

import (
	"encoding/json"
	"go/ast"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

type lx70bOracleJob struct {
	Mirror  string
	Root    string
	GoOS    string
	GoArch  string
	GOROOT  string
	GoFlags string
	Cgo     string
	Pairs   []lx70bOraclePair
	Receipt string
}

type lx70bOraclePair struct {
	File      string
	Import    string
	Directory string
	Class     string
	Names     []string
}

type lx70bOracleResult struct {
	File       string
	Import     string
	Directory  string
	Reason     string
	Equal      bool
	NativeOnly []string
	ReaderOnly []string
	Variants   []string
}

type lx70bOracleReading struct {
	RootPackages      int
	ErroneousPackages int
	Results           []lx70bOracleResult
	ErrorSamples      []string
}

func lx70bRel(root, full string) string {
	relative, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(relative) {
		return ""
	}
	return filepath.ToSlash(relative)
}

func lx70bOriginalFiles(root string, pkg *packages.Package) map[string]bool {
	original := map[string]bool{}
	for _, file := range pkg.GoFiles {
		if rel := lx70bRel(root, file); rel != "" {
			original[rel] = true
		}
	}
	return original
}

func lx70bNative(job lx70bOracleJob, roots []*packages.Package) lx70bOracleReading {
	result := lx70bOracleReading{RootPackages: len(roots), Results: []lx70bOracleResult{}}
	pkgByFile := map[string][]*packages.Package{}
	syntaxByPkg := map[*packages.Package]map[string]*ast.File{}
	for _, pkg := range roots {
		if pkg.IllTyped || len(pkg.Errors) > 0 {
			result.ErroneousPackages++
			for _, e := range pkg.Errors {
				if len(result.ErrorSamples) < 12 {
					text := strings.ReplaceAll(e.Msg, job.Root, ".")
					result.ErrorSamples = append(result.ErrorSamples, text)
				}
			}
		}
		original := lx70bOriginalFiles(job.Root, pkg)
		syntax := map[string]*ast.File{}
		for _, file := range pkg.Syntax {
			physical := lx70bRel(job.Root, pkg.Fset.PositionFor(file.Package, false).Filename)
			if original[physical] {
				syntax[physical] = file
			}
			logical := lx70bRel(job.Root, pkg.Fset.PositionFor(file.Package, true).Filename)
			if original[logical] {
				syntax[logical] = file
			}
		}
		for f := range original {
			pkgByFile[f] = append(pkgByFile[f], pkg)
		}
		syntaxByPkg[pkg] = syntax
	}
	for _, pair := range job.Pairs {
		row := lx70bOracleResult{File: pair.File, Import: pair.Import, Directory: pair.Directory, Reason: "not-selected"}
		nativeOnly, readerOnly := map[string]bool{}, map[string]bool{}
		ready := false
		for _, pkg := range pkgByFile[pair.File] {
			if pkg.IllTyped || len(pkg.Errors) > 0 || pkg.TypesInfo == nil {
				if !ready {
					row.Reason = "native-package-error"
				}
				continue
			}
			node := syntaxByPkg[pkg][pair.File]
			if node == nil {
				if !ready {
					row.Reason = "native-syntax-unavailable"
				}
				continue
			}
			imported := pkg.Imports[pair.Import]
			if imported == nil || imported.Types == nil {
				if !ready {
					row.Reason = "native-import-unavailable"
				}
				continue
			}
			hasDirectory := false
			for _, gf := range imported.GoFiles {
				hasDirectory = hasDirectory || lx70bRel(job.Root, filepath.Dir(gf)) == pair.Directory
			}
			if !hasDirectory {
				if !ready {
					row.Reason = "native-provider-directory-differs"
				}
				continue
			}
			actual := map[string]bool{}
			ast.Inspect(node, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				obj := pkg.TypesInfo.Uses[id]
				if obj != nil && obj.Pkg() == imported.Types && obj.Parent() == obj.Pkg().Scope() {
					actual[obj.Name()] = true
				}
				return true
			})
			for name := range actual {
				if !slices.Contains(pair.Names, name) {
					nativeOnly[name] = true
				}
			}
			for _, name := range pair.Names {
				if !actual[name] {
					readerOnly[name] = true
				}
			}
			ready = true
			row.Variants = append(row.Variants, pkg.ID)
		}
		if ready {
			row.Reason = ""
			row.Equal = len(nativeOnly) == 0 && len(readerOnly) == 0
			for name := range nativeOnly {
				row.NativeOnly = append(row.NativeOnly, name)
			}
			for name := range readerOnly {
				row.ReaderOnly = append(row.ReaderOnly, name)
			}
			slices.Sort(row.NativeOnly)
			slices.Sort(row.ReaderOnly)
			slices.Sort(row.Variants)
		}
		result.Results = append(result.Results, row)
	}
	return result
}

func TestLX70BTypeOracle(t *testing.T) {
	jobfile := os.Getenv("FATHOM_LX70B_ORACLE_JOB")
	if jobfile == "" {
		t.Skip("opt-in LX-70b native oracle")
	}
	buf, err := os.ReadFile(jobfile)
	if err != nil {
		t.Fatal(err)
	}
	var job lx70bOracleJob
	if err := json.Unmarshal(buf, &job); err != nil {
		t.Fatal(err)
	}
	scope := map[string]bool{}
	for _, pair := range job.Pairs {
		dir := filepath.ToSlash(filepath.Dir(pair.File))
		if dir != "." {
			dir = "./" + dir
		}
		scope[dir] = true
	}
	patterns := make([]string, 0, len(scope))
	for dir := range scope {
		patterns = append(patterns, dir)
	}
	slices.Sort(patterns)
	if len(patterns) == 0 {
		t.Fatal("empty native candidate set")
	}
	t.Setenv("PATH", filepath.Join(job.GOROOT, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GOROOT", job.GOROOT)
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", job.GoFlags)
	t.Setenv("GOOS", job.GoOS)
	t.Setenv("GOARCH", job.GoArch)
	t.Setenv("CGO_ENABLED", job.Cgo)
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOENV", "off")
	t.Setenv("GOPACKAGESDRIVER", "off")
	gov := governTypedPass(t.Context())
	defer gov.close()
	roots, _, err := loadTypedPackages(gov, job.Root, job.Root, patterns, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	result := lx70bNative(job, roots)
	b, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(job.Receipt, b, 0o600); err != nil {
		t.Fatal(err)
	}
	graded, equal := 0, 0
	for _, row := range result.Results {
		if row.Reason == "" {
			graded++
			if row.Equal {
				equal++
			}
		}
	}
	t.Logf("%s %s/%s cgo=%s: %d selected of %d, %d equal, %d erroneous of %d root packages",
		job.Mirror, job.GoOS, job.GoArch, job.Cgo, graded, len(job.Pairs), equal, result.ErroneousPackages, result.RootPackages)
}
