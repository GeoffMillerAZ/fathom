package deps

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// NeedsGoPackageExposure counts qualified Go names written by consumers
// whose imports resolve to Directory. A refused file makes WrittenNames
// a lower bound. WrittenShare is the fraction of declared names observed
// in WrittenNames, available when the declarations are known and nonempty.
type NeedsGoPackageExposure struct {
	Directory            string                `json:"directory"`
	DeclaredNames        []string              `json:"declared_names"`
	DeclarationsComplete bool                  `json:"declarations_complete"`
	WrittenNames         []NeedsGoWrittenName  `json:"written_names"`
	WrittenComplete      bool                  `json:"written_complete"`
	WrittenShare         *float64              `json:"written_share,omitempty"`
	UnknownFiles         int                   `json:"unknown_files"`
	UnknownByReason      []NeedsGoWriteRefusal `json:"unknown_by_reason"`
	SideEffectImports    int                   `json:"side_effect_imports"`
}

// NeedsGoWrittenName counts distinct consumer files that write a name.
type NeedsGoWrittenName struct {
	Name          string `json:"name"`
	ConsumerFiles int    `json:"consumer_files"`
}

// NeedsGoWriteRefusal counts consumer files with the same first refusal.
type NeedsGoWriteRefusal struct {
	Reason string `json:"reason"`
	Files  int    `json:"files"`
}

const (
	needsWriteUnread         = "unread-source"
	needsWriteParse          = "parse-error"
	needsWriteDot            = "dot-import"
	needsWriteUnknownAlias   = "unknown-default-alias"
	needsWriteAliasElsewhere = "alias-identifier-outside-selector"
	needsWriteMissingImport  = "missing-import-spec"
)

type needsGoExposureImport struct {
	file, directory, importPath string
}

type needsGoExposureSource struct {
	syntax *ast.File
	reason string
}

type needsGoExposureGroup struct {
	packageRow   NeedsGoPackageExposure
	defaultAlias string
	written      map[string]int
	refused      map[string]int
}

// buildNeedsGoPackageExposure joins consumer import decisions with qualified
// identifiers in the source. It does not perform a second import resolution.
func (n *needsRun) buildNeedsGoPackageExposure() []NeedsGoPackageExposure {
	groups := make(map[string]*needsGoExposureGroup)
	imports := slices.SortedFunc(maps.Keys(n.exposureImports), func(a, b needsGoExposureImport) int {
		return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.directory, b.directory), cmp.Compare(a.importPath, b.importPath))
	})
	var file string
	var source needsGoExposureSource
	for _, imp := range imports {
		group := groups[imp.directory]
		if group == nil {
			alias, declared, complete := n.needsPackageDeclarations(imp.directory)
			group = &needsGoExposureGroup{
				packageRow: NeedsGoPackageExposure{
					Directory: imp.directory, DeclaredNames: declared, DeclarationsComplete: complete,
				},
				defaultAlias: alias, written: make(map[string]int), refused: make(map[string]int),
			}
			groups[imp.directory] = group
		}
		if imp.file != file {
			file = imp.file
			source = n.needsGoExposureSource(file)
		}
		names, blank, reason := needsPackageWrittenNames(source, imp.importPath, group.defaultAlias)
		group.packageRow.SideEffectImports += blank
		if reason != "" {
			group.refused[reason]++
			group.packageRow.UnknownFiles++
			continue
		}
		for name := range names {
			group.written[name]++
		}
	}
	packages := make([]NeedsGoPackageExposure, 0, len(groups))
	for _, directory := range slices.Sorted(maps.Keys(groups)) {
		group := groups[directory]
		row := group.packageRow
		row.WrittenNames = make([]NeedsGoWrittenName, 0, len(group.written))
		for _, name := range slices.Sorted(maps.Keys(group.written)) {
			row.WrittenNames = append(row.WrittenNames, NeedsGoWrittenName{
				Name: name, ConsumerFiles: group.written[name],
			})
		}
		row.WrittenComplete = row.UnknownFiles == 0
		row.UnknownByReason = make([]NeedsGoWriteRefusal, 0, len(group.refused))
		for _, reason := range slices.Sorted(maps.Keys(group.refused)) {
			row.UnknownByReason = append(row.UnknownByReason, NeedsGoWriteRefusal{
				Reason: reason, Files: group.refused[reason],
			})
		}
		if row.DeclarationsComplete && len(row.DeclaredNames) > 0 {
			writtenDeclared := 0
			for _, name := range row.DeclaredNames {
				if group.written[name] > 0 {
					writtenDeclared++
				}
			}
			share := float64(writtenDeclared) / float64(len(row.DeclaredNames))
			row.WrittenShare = &share
		}
		packages = append(packages, row)
	}
	return packages
}

func (n *needsRun) needsGoExposureSource(file string) needsGoExposureSource {
	src, code := n.r.Read(file)
	if code != "" {
		return needsGoExposureSource{reason: needsWriteUnread}
	}
	syntax, err := parser.ParseFile(token.NewFileSet(), file, src, parser.SkipObjectResolution)
	if err != nil {
		return needsGoExposureSource{reason: needsWriteParse}
	}
	return needsGoExposureSource{syntax: syntax}
}

func (n *needsRun) needsPackageDeclarations(dir string) (alias string, declared []string, complete bool) {
	entries, code := n.readDir(dir)
	declared = []string{}
	if code != "" {
		return "", declared, false
	}
	clauses := make(map[string]bool)
	names := make(map[string]bool)
	clausesKnown, complete := true, true
	for _, entry := range entries {
		base := entry.Name()
		if entry.IsDir() || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") ||
			!strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") {
			continue
		}
		file := path.Join(dir, base)
		union := n.r.File(file)
		if union.Skip != "" {
			clausesKnown, complete = false, false
			continue
		}
		if !union.Admitted {
			continue
		}
		if union.Package == "" || union.Package == "_" {
			clausesKnown = false
		} else {
			clauses[union.Package] = true
		}
		if union.Ignore {
			continue
		}
		source := n.needsGoExposureSource(file)
		if source.reason != "" {
			complete = false
			continue
		}
		collectNeedsPackageDeclarations(source.syntax, names)
	}
	if clausesKnown && len(clauses) == 1 {
		for name := range clauses {
			alias = name
		}
	}
	return alias, append(declared, slices.Sorted(maps.Keys(names))...), complete
}

func collectNeedsPackageDeclarations(file *ast.File, names map[string]bool) {
	add := func(id *ast.Ident) {
		if token.IsExported(id.Name) {
			names[id.Name] = true
		}
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil {
				add(decl.Name)
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					add(spec.Name)
				case *ast.ValueSpec:
					for _, id := range spec.Names {
						add(id)
					}
				}
			}
		}
	}
}

func needsPackageWrittenNames(source needsGoExposureSource, importPath, defaultAlias string) (map[string]bool, int, string) {
	if source.reason != "" {
		return nil, 0, source.reason
	}
	file := source.syntax
	var specs []*ast.ImportSpec
	blank := 0
	for _, spec := range file.Imports {
		raw, err := strconv.Unquote(spec.Path.Value)
		if err == nil && raw == importPath {
			specs = append(specs, spec)
			if spec.Name != nil && spec.Name.Name == "_" {
				blank++
			}
		}
	}
	if len(specs) == 0 {
		return nil, 0, needsWriteMissingImport
	}
	names := make(map[string]bool)
	for _, spec := range specs {
		alias := defaultAlias
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		switch alias {
		case "_":
			continue
		case ".":
			return nil, blank, needsWriteDot
		case "":
			return nil, blank, needsWriteUnknownAlias
		}
		if !collectNeedsWrittenSelectors(file, spec.Name, alias, names) {
			return nil, blank, needsWriteAliasElsewhere
		}
	}
	return names, blank, ""
}

func collectNeedsWrittenSelectors(file *ast.File, importAlias *ast.Ident, alias string, names map[string]bool) bool {
	left := map[*ast.Ident]bool{importAlias: true}
	ast.Inspect(file, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if id, ok := selector.X.(*ast.Ident); ok && id.Name == alias {
				left[id] = true
				if token.IsExported(selector.Sel.Name) {
					names[selector.Sel.Name] = true
				}
			}
		}
		return true
	})
	safe := true
	ast.Inspect(file, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok && id.Name == alias && !left[id] {
			safe = false
		}
		return safe
	})
	return safe
}
