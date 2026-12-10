package fusion

// Test-only F113 native census. Copy beside development_oracle_reference.go in
// internal/fusion of an isolated exact candidate. This reads no needs product.

import (
	"encoding/json"
	"go/ast"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type lx70bHoldNativeJob struct {
	Root, Provider, GOOS, GOARCH, GOROOT, GoFlags, Cgo, Receipt string
}

type lx70bHoldNativeVariant struct {
	Package string
	Names   []string
}

type lx70bHoldNativePair struct {
	File, Import, Directory string
	Variants                []lx70bHoldNativeVariant
}

type lx70bHoldNativeReceipt struct {
	RootPackages, ErroneousPackages int
	Pairs                           []lx70bHoldNativePair
}

func lx70bHoldUnder(dir, provider string) bool {
	return dir == provider || strings.HasPrefix(dir, provider+"/")
}

func TestLX70BHoldoutNativeCensus(t *testing.T) {
	jobfile := os.Getenv("FATHOM_LX70B_HOLD_NATIVE_JOB")
	if jobfile == "" {
		t.Skip("opt-in LX-70b native-only census")
	}
	buf, err := os.ReadFile(jobfile)
	if err != nil {
		t.Fatal(err)
	}
	var job lx70bHoldNativeJob
	if err := json.Unmarshal(buf, &job); err != nil {
		t.Fatal(err)
	}
	if job.Root == "" || job.Provider == "" || job.Receipt == "" {
		t.Fatal("incomplete native job")
	}
	t.Setenv("PATH", filepath.Join(job.GOROOT, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GOROOT", job.GOROOT)
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", job.GoFlags)
	t.Setenv("GOOS", job.GOOS)
	t.Setenv("GOARCH", job.GOARCH)
	t.Setenv("CGO_ENABLED", job.Cgo)
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOENV", "off")
	t.Setenv("GOPACKAGESDRIVER", "off")
	gov := governTypedPass(t.Context())
	defer gov.close()
	roots, _, err := loadTypedPackages(gov, job.Root, job.Root, []string{"./..."}, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	index := map[[3]string]*lx70bHoldNativePair{}
	result := lx70bHoldNativeReceipt{RootPackages: len(roots), Pairs: []lx70bHoldNativePair{}}
	for _, pkg := range roots {
		if pkg.IllTyped || len(pkg.Errors) > 0 || pkg.TypesInfo == nil {
			result.ErroneousPackages++
			continue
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
		for file, node := range syntax {
			if lx70bHoldUnder(filepath.ToSlash(file), job.Provider) {
				continue
			}
			for _, spec := range node.Imports {
				importPath, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					continue
				}
				imported := pkg.Imports[importPath]
				if imported == nil || imported.Types == nil {
					continue
				}
				providerDir := ""
				for _, source := range imported.GoFiles {
					dir := lx70bRel(job.Root, filepath.Dir(source))
					if lx70bHoldUnder(dir, job.Provider) {
						providerDir = dir
						break
					}
				}
				if providerDir == "" {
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
				names := make([]string, 0, len(actual))
				for name := range actual {
					names = append(names, name)
				}
				slices.Sort(names)
				key := [3]string{file, importPath, providerDir}
				pair := index[key]
				if pair == nil {
					pair = &lx70bHoldNativePair{File: file, Import: importPath, Directory: providerDir}
					index[key] = pair
				}
				pair.Variants = append(pair.Variants, lx70bHoldNativeVariant{Package: pkg.ID, Names: names})
			}
		}
	}
	keys := make([][3]string, 0, len(index))
	for key := range index {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b [3]string) int {
		for i := range a {
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
		return 0
	})
	for _, key := range keys {
		pair := index[key]
		slices.SortFunc(pair.Variants, func(a, b lx70bHoldNativeVariant) int {
			return strings.Compare(a.Package, b.Package)
		})
		result.Pairs = append(result.Pairs, *pair)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(job.Receipt, data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d gradeable file/package pairs across %d roots; %d erroneous roots", len(result.Pairs), result.RootPackages, result.ErroneousPackages)
}
