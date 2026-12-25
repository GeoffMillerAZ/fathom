package view

import (
	"bytes"
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"text/template/parse"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	goTemplateFamily = "go-template"
	// reasonNoTemplate is a missing template name. No path rule explains it.
	reasonNoTemplate = "template-not-defined"
	// reasonOpenSet says more templates may exist than the ones read.
	reasonOpenSet = "template-set-not-read"
)

func goTemplateExt(name string) bool {
	switch path.Ext(name) {
	case ".gotmpl", ".gohtml", ".tmpl", ".html":
		return true
	}
	return false
}

// goTemplateSet is every template name the tree may define, with the places
// that define it, and whether some definition may not have been seen.
type goTemplateSet struct {
	names map[string][]LinkEnd
	open  bool
	// goFiles wait until every import is known: a file may add to a template
	// that another file declares.
	goFiles []goTemplateSource
	// imported reports that some Go file imports a template package.
	imported bool
	// upgrades are the candidates that a traced template value proves.
	upgrades map[goTemplateUpgrade]bool
}

type goTemplateSource struct {
	fset     *token.FileSet
	path     string
	tree     *ast.File
	packages map[string]bool
}

// goTemplateRelevant reports a Go template, or a Go file that names a template
// package.
func goTemplateRelevant(f FileResult) bool {
	return f.Result.Dialect == goTemplateFamily || path.Ext(f.Path) == ".go" &&
		(bytes.Contains(f.Src, []byte(`"text/template"`)) || bytes.Contains(f.Src, []byte(`"html/template"`)))
}

// goTemplateLinks links each template and block call of a Go template to the
// definitions of its name. A definition in another file is only a candidate,
// unless Go code loads both files into one template value.
func goTemplateLinks(files []FileResult, _ map[string][]FileResult, out []Link) []Link {
	if !slices.ContainsFunc(files, goTemplateRelevant) {
		return out
	}
	set := goTemplateSet{names: map[string][]LinkEnd{}}
	parsed := map[string]map[string]*parse.Tree{}
	for _, file := range files {
		set.add(file, parsed)
	}
	for _, source := range set.goFiles {
		set.addCalls(source)
	}
	upgrades := map[goTemplateUpgrade]bool{}
	out = goTemplateSetLinks(files, set.goFiles, parsed, upgrades, out)
	set.upgrades = upgrades
	for _, file := range files {
		if file.Result.Dialect != goTemplateFamily || file.Src == nil {
			continue
		}
		trees := helmParse(file, parsed)
		for from, tree := range trees {
			key := ""
			if from != "" {
				key = goTemplateKey(file, from)
			}
			for _, call := range goTemplateCallNodes(tree.Root, nil) {
				link := Link{Family: goTemplateFamily, Edge: "calls", From: LinkEnd{Path: file.Path, Key: key}, Line: call.Line, Strategy: "template-name"}
				out = set.resolve(link, call.Name, trees, file, out)
			}
		}
	}
	return out
}

func (s *goTemplateSet) resolve(link Link, name string, own map[string]*parse.Tree, file FileResult, out []Link) []Link {
	if _, ok := own[name]; ok && name != "" {
		link.Status, link.Strategy = "linked", "same-file"
		link.To = &LinkEnd{Path: file.Path, Key: goTemplateKey(file, name)}
		return append(out, link)
	}
	ends := s.names[name]
	for _, end := range ends {
		found := link
		found.Status, found.To = "candidate", &end
		if s.upgrades[goTemplateUpgrade{file.Path, name, end}] {
			found.Status, found.Strategy = "linked", goTemplateSetFormed
		}
		out = append(out, found)
	}
	switch {
	case len(ends) > 0:
		return out
	case s.open:
		link.Status, link.Reason = "unknown", reasonOpenSet
	default:
		link.Status, link.Reason, link.Target = "missing", reasonNoTemplate, &LinkEnd{Path: file.Path, Key: name}
	}
	return append(out, link)
}

func goTemplateKey(file FileResult, name string) string {
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind == "GoTemplate" && symbol.Name == name {
			return symbol.Key
		}
	}
	return ""
}

func (s *goTemplateSet) define(name string, end LinkEnd) {
	if !slices.Contains(s.names[name], end) {
		s.names[name] = append(s.names[name], end)
	}
}

// add takes the definitions of one file, or opens the set when the file may
// hold definitions that were not seen.
func (s *goTemplateSet) add(file FileResult, parsed map[string]map[string]*parse.Tree) {
	goFile, template := path.Ext(file.Path) == ".go", goTemplateExt(file.Path)
	switch {
	// A skipped or unread directory, or a stopped inventory, may hide any file.
	case file.Err == lang.SkipFolder || file.Err == "unreadable" || file.Err == "inventory-limit" || file.Path == ".":
		s.open = true
		return
	// A .tpl file is often parsed with the others and is not read here.
	case path.Ext(file.Path) == ".tpl" && !helmTemplate(file.Path):
		s.open = true
	case !goFile && !template:
		return
	// An unclassified file was read and holds no Go action.
	case file.Err != "" || file.Result.Incomplete || file.Result.Skipped != "" && file.Result.Skipped != "unclassified":
		s.open = true
	case goFile && file.Src == nil:
		s.open = true
	}
	switch {
	case goFile && file.Src != nil:
		s.addGo(file)
	case template:
		// ParseFiles names each file by its base name.
		s.define(path.Base(file.Path), LinkEnd{Path: file.Path})
		// Another dialect may claim a file that still defines templates.
		if file.Result.Dialect != goTemplateFamily && !bytes.Contains(file.Src, []byte("{{")) {
			return
		}
		trees := helmParse(file, parsed)
		if trees == nil {
			s.open = true
		}
		for name := range trees {
			if name != "" {
				s.define(name, LinkEnd{Path: file.Path, Key: cmp.Or(goTemplateKey(file, name), name)})
			}
		}
	}
}

// addGo parses a Go file and notes the packages it imports.
func (s *goTemplateSet) addGo(file FileResult) {
	// Object resolution tells a local variable from a package one, and the
	// comments hold the go:embed lines.
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, "", file.Src, parser.ParseComments)
	if err != nil {
		s.open = true
		return
	}
	source := goTemplateSource{fset: fset, path: file.Path, tree: tree, packages: map[string]bool{}}
	for _, spec := range tree.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(imported)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if imported == "text/template" || imported == "html/template" {
			s.imported = true
		} else {
			source.packages[name] = true
		}
	}
	s.goFiles = append(s.goFiles, source)
}

// addCalls reads the templates a Go file names in literals, and opens the set
// where the file adds one by a value built at run time.
func (s *goTemplateSet) addCalls(source goTemplateSource) {
	ast.Inspect(source.tree, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fun, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := fun.X.(*ast.Ident); ok && source.packages[x.Name] {
			return true
		}
		switch method := fun.Sel.Name; {
		case method == "AddParseTree":
			s.open = true
		case method == "Delims" && s.imported:
			// Other delimiters hide definitions from the template reader.
			s.open = true
		case (method == "New" || method == "Parse") && len(call.Args) == 1:
			text, literal := goStringLiteral(call.Args[0])
			switch {
			case !literal:
				s.open = s.open || s.imported
			case method == "New":
				if s.imported {
					s.define(text, LinkEnd{Path: source.path, Key: text})
				}
			case strings.Contains(text, "{{"):
				s.addText(source.path, text)
			}
		}
		return true
	})
}

func (s *goTemplateSet) addText(name, text string) {
	trees := map[string]*parse.Tree{}
	tree := parse.New("")
	tree.Mode = parse.SkipFuncCheck
	if _, err := tree.Parse(text, "", "", trees); err != nil {
		s.open = true
		return
	}
	for define := range trees {
		if define != "" {
			s.define(define, LinkEnd{Path: name, Key: define})
		}
	}
}

func goStringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(lit.Value)
	return text, err == nil
}

// goTemplateCallNodes appends every template call under n.
func goTemplateCallNodes(n parse.Node, out []*parse.TemplateNode) []*parse.TemplateNode {
	var branch *parse.BranchNode
	switch x := n.(type) {
	case *parse.TemplateNode:
		return append(out, x)
	case *parse.ListNode:
		if x != nil {
			for _, c := range x.Nodes {
				out = goTemplateCallNodes(c, out)
			}
		}
	case *parse.IfNode:
		branch = &x.BranchNode
	case *parse.RangeNode:
		branch = &x.BranchNode
	case *parse.WithNode:
		branch = &x.BranchNode
	}
	if branch != nil {
		out = goTemplateCallNodes(branch.List, out)
		out = goTemplateCallNodes(branch.ElseList, out)
	}
	return out
}
