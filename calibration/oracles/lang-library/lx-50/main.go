// LX-50 development census. It does not resolve or grade graph edges.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

type occurrence struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Address string `json:"address"`
	Form    string `json:"form"`
	Match   string `json:"match"`
}
type moduleSite struct {
	File                 string `json:"file"`
	Line                 int    `json:"line"`
	Name                 string `json:"name"`
	Class                string `json:"class"`
	ConfigurationUnknown bool   `json:"configuration_unknown"`
}
type result struct {
	Modules     map[string]int    `json:"modules"`
	References  map[string]int    `json:"references"`
	Gaps        map[string]int    `json:"gaps"`
	Occurrences []occurrence      `json:"occurrences"`
	ModuleSites []moduleSite      `json:"module_sites"`
	GapFiles    map[string]string `json:"gap_files"`
}
type parsed struct {
	path  string
	body  *hclsyntax.Body
	bytes []byte
}

func census(root string) (result, error) {
	r := result{Modules: map[string]int{}, References: map[string]int{}, Gaps: map[string]int{}, GapFiles: map[string]string{}}
	dirs := map[string][]parsed{}
	gaps := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == ".terraform" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return e
		}
		dir := filepath.Dir(rel)
		if strings.HasSuffix(path, ".tf.json") || strings.HasSuffix(path, ".tofu.json") {
			r.Gaps["json-config"]++
			r.GapFiles[rel] = "json-config"
			gaps[dir] = true
			return nil
		}
		if !strings.HasSuffix(path, ".tf") && !strings.HasSuffix(path, ".tofu") {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			r.Gaps["symlink"]++
			r.GapFiles[rel] = "symlink"
			gaps[dir] = true
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		f, diags := hclsyntax.ParseConfig(b, rel, hcl.InitialPos)
		if diags.HasErrors() {
			r.Gaps["parse"]++
			r.GapFiles[rel] = "parse"
			gaps[dir] = true
			return nil
		}
		dirs[dir] = append(dirs[dir], parsed{rel, f.Body.(*hclsyntax.Body), b})
		return nil
	})
	if err != nil {
		return r, err
	}
	keys := make([]string, 0, len(dirs))
	for k := range dirs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, dir := range keys {
		files := dirs[dir]
		decl := map[string][]string{}
		overrides := false
		for _, f := range files {
			base := filepath.Base(f.path)
			if base == "override.tf" || strings.HasSuffix(base, "_override.tf") || base == "override.tofu" || strings.HasSuffix(base, "_override.tofu") {
				overrides = true
			}
			for _, b := range f.body.Blocks {
				switch b.Type {
				case "variable":
					if len(b.Labels) == 1 {
						decl["var."+b.Labels[0]] = append(decl["var."+b.Labels[0]], f.path)
					}
				case "module":
					if len(b.Labels) == 1 {
						decl["module."+b.Labels[0]] = append(decl["module."+b.Labels[0]], f.path)
					}
				case "resource":
					if len(b.Labels) == 2 {
						k := b.Labels[0] + "." + b.Labels[1]
						decl[k] = append(decl[k], f.path)
					}
				case "data":
					if len(b.Labels) == 2 {
						k := "data." + b.Labels[0] + "." + b.Labels[1]
						decl[k] = append(decl[k], f.path)
					}
				case "locals":
					for name := range b.Body.Attributes {
						k := "local." + name
						decl[k] = append(decl[k], f.path)
					}
				}
			}
		}
		for _, f := range files {
			for _, b := range f.body.Blocks {
				switch b.Type {
				case "resource", "data", "variable", "output", "locals", "module":
				default:
					continue
				}
				if b.Type == "module" {
					class := "missing"
					if a := b.Body.Attributes["source"]; a != nil {
						class = "nonliteral"
						if t, ok := a.Expr.(*hclsyntax.TemplateExpr); ok && len(t.Parts) == 1 {
							if l, ok := t.Parts[0].(*hclsyntax.LiteralValueExpr); ok && l.Val.Type() == cty.String && l.Val.IsKnown() && !l.Val.IsNull() {
								s := l.Val.AsString()
								class = "nonlocal"
								if strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") {
									class = "relative"
								}
							}
						}
					}
					r.Modules[class]++
					name := ""
					if len(b.Labels) > 0 {
						name = b.Labels[0]
					}
					r.ModuleSites = append(r.ModuleSites, moduleSite{f.path, b.DefRange().Start.Line, name, class, overrides || gaps[dir]})
					if overrides {
						r.Modules["override-directory-overlap"]++
					}
					if gaps[dir] {
						r.Modules["gap-directory-overlap"]++
					}
				}
				var walk func(*hclsyntax.Body, bool)
				walk = func(body *hclsyntax.Body, dynamic bool) {
					names := make([]string, 0, len(body.Attributes))
					for n := range body.Attributes {
						names = append(names, n)
					}
					sort.Strings(names)
					for _, n := range names {
						a := body.Attributes[n]
						form := "compound"
						if _, ok := a.Expr.(*hclsyntax.ScopeTraversalExpr); ok {
							form = "plain"
						}
						x := a.Expr.Range()
						if strings.Contains(string(f.bytes[x.Start.Byte:x.End.Byte]), "[") {
							form = "indexed"
						}
						if dynamic {
							form = "dynamic"
						}
						for _, v := range a.Expr.Variables() {
							parts := []string{}
							indexed := false
							for _, step := range v {
								switch x := step.(type) {
								case hcl.TraverseRoot:
									parts = append(parts, x.Name)
								case hcl.TraverseAttr:
									parts = append(parts, x.Name)
								case hcl.TraverseIndex:
									indexed = true
								}
							}
							kind, addr := "excluded", ""
							if len(parts) >= 2 {
								switch parts[0] {
								case "var":
									kind = "variable"
									addr = strings.Join(parts[:2], ".")
								case "local":
									kind = "local"
									addr = strings.Join(parts[:2], ".")
								case "module":
									kind = "module"
									addr = strings.Join(parts[:2], ".")
								case "data":
									if len(parts) >= 3 {
										kind = "data"
										addr = strings.Join(parts[:3], ".")
									}
								default:
									if strings.Contains(parts[0], "_") {
										kind = "resource"
										addr = strings.Join(parts[:2], ".")
									}
								}
							}
							ff := form
							if indexed && !dynamic {
								ff = "indexed"
							}
							match := "excluded"
							if kind != "excluded" {
								match = "none"
								if gaps[dir] || overrides {
									match = "configuration-unknown"
								} else if len(decl[addr]) > 1 {
									match = "ambiguous"
								} else if len(decl[addr]) == 1 {
									match = "cross"
									if decl[addr][0] == f.path {
										match = "same"
									}
								}
							}
							p := v.SourceRange().Start
							r.References[b.Type+"|"+kind+"|"+ff+"|"+match]++
							r.Occurrences = append(r.Occurrences, occurrence{f.path, p.Line, p.Column, b.Type, kind, addr, ff, match})
						}
					}
					for _, child := range body.Blocks {
						walk(child.Body, dynamic || child.Type == "dynamic")
					}
				}
				walk(b.Body, false)
			}
		}
	}
	return r, nil
}
func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: census CHECKOUT")
		os.Exit(2)
	}
	r, e := census(os.Args[1])
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if e = enc.Encode(r); e != nil {
		panic(e)
	}
}
