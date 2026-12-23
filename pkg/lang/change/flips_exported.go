package change

import (
	"bytes"
	"cmp"
	"context"
	"go/token"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// noteNotFollowed marks a flip of a name: a move to another file or a rename
// reads as a name that went away.
const noteNotFollowed = "name-not-followed"

var exportedPredicate = Predicate{
	Name: "exported", Match: exportCarrier, As: func(name string) string { return name }, Read: readExported,
	Amend: amendPython, AbsentIsNo: true, FlipNote: noteNotFollowed,
}

// Exported is the predicate "this name is part of the file's public surface",
// for Go and Python. A site is a path and a name the file declares. A name is
// in the surface when LP2-40 reads it public and every type or class around it
// is public too. An imported name is not declared by the file. A name absent
// from a file read whole is no. Provisional.
func Exported() Predicate { return exportedPredicate }

func exportCarrier(name string) bool {
	ext := path.Ext(name)
	return ext == ".go" || ext == ".py"
}

var (
	augmentedAll = regexp.MustCompile(`(?m)^__all__[ \t]*\+=`)
	assignedAll  = regexp.MustCompile(`(?m)^__all__[^=\n]*=\s*[\[(]`)
	comment      = regexp.MustCompile(`#[^\n]*`)
	quotedString = regexp.MustCompile(`"([^"\n]*)"|'([^'\n]*)'`)
)

// amendPython holds a file that adds to __all__ as computed, which is stricter
// than LP2-40. It also declares every name an assignment binds, since the
// reader leaves out list, nested, starred and later chain targets.
func amendPython(name string, src []byte, r *view.ReviewRead) string {
	if path.Ext(name) != ".py" || r.Result.Skipped != "" {
		return ""
	}
	if augmentedAll.Match(src) {
		return "computed-all"
	}
	targets, err := assignedNames(src)
	if err != nil {
		return reasonUnreadable
	}
	listed := literalAll(src)
	for _, t := range targets {
		public := !strings.HasPrefix(t.name, "_") || strings.HasPrefix(t.name, "__") && strings.HasSuffix(t.name, "__")
		// __all__ rules the module's names, not those of its classes.
		if listed != nil && !t.member {
			public = listed[t.name]
		}
		added := lang.Symbol{Name: t.name, Kind: "PythonVar", Line: t.line, EndLine: t.line, Visibility: lang.VisibilityPrivate}
		if public {
			added.Visibility = lang.VisibilityPublic
		}
		r.Result.Symbols = append(r.Result.Symbols, added)
	}
	return ""
}

type assigned struct {
	name   string
	line   int
	member bool
}

// assignedNames is each plain name that an assignment with a value binds
// outside a function. An attribute or a subscript target binds no name.
func assignedNames(src []byte) ([]assigned, error) {
	const key = "change:exported"
	lease, err := tsengine.AcquireParser(context.Background(), key, "python", "tree_sitter_python")
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached(key).(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(`(assignment left: (_) @left right: (_))
(identifier) @name
[(attribute) (subscript)] @other
(function_definition) @function
(class_definition) @class`); err != nil {
			return nil, err
		}
		parser.SetCached(key, query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, err
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, err
	}
	nodes := map[string][]tsengine.Node{}
	for _, m := range matches {
		for _, c := range m.Captures {
			nodes[c.Name] = append(nodes[c.Name], c.Node)
		}
	}
	within := func(n tsengine.Node, kind string) bool {
		return slices.ContainsFunc(nodes[kind], func(o tsengine.Node) bool {
			return o.StartByte <= n.StartByte && n.EndByte <= o.EndByte
		})
	}
	byStart := func(a, b tsengine.Node) int { return cmp.Compare(a.StartByte, b.StartByte) }
	names := nodes["name"]
	slices.SortFunc(names, byStart)
	var out []assigned
	for _, left := range nodes["left"] {
		if within(left, "function") {
			continue
		}
		i, _ := slices.BinarySearchFunc(names, left, byStart)
		for ; i < len(names) && names[i].StartByte < left.EndByte; i++ {
			if !within(names[i], "other") {
				out = append(out, assigned{names[i].Text(src), names[i].Line(), within(left, "class")})
			}
		}
	}
	return out, nil
}

// literalAll is the names of the last __all__ a module assigns, nil without
// one. LP2-40 has already held a computed one as unknown.
func literalAll(src []byte) map[string]bool {
	all := assignedAll.FindAllIndex(src, -1)
	if all == nil {
		return nil
	}
	body := comment.ReplaceAll(src[all[len(all)-1][1]:], nil)
	if end := bytes.IndexAny(body, "])"); end >= 0 {
		body = body[:end]
	}
	out := map[string]bool{}
	for _, m := range quotedString.FindAllSubmatch(body, -1) {
		out[string(m[1])+string(m[2])] = true
	}
	return out
}

func readExported(name string, r view.ReviewRead) ([]Reading, string) {
	res := r.Result
	switch {
	case r.Err != "":
		return nil, r.Err
	case res.Skipped != "":
		return nil, res.Skipped
	case res.SyntaxErrorCount > 0:
		return nil, "syntax-error"
	case res.Incomplete:
		return nil, "incomplete"
	case res.Dialect != "go" && res.Dialect != "python":
		return nil, reasonDialectNotRead
	}
	var classes, functions []lang.Symbol
	for _, s := range res.Symbols {
		if s.VisibilityUnknown != "" {
			return nil, s.VisibilityUnknown
		}
		switch s.Kind {
		case "PythonClass":
			classes = append(classes, s)
		case "PythonFunc":
			functions = append(functions, s)
		}
	}
	lines := map[string]int{}
	for _, s := range res.Symbols {
		// A field set inside a function is an instance attribute, which is not
		// a declaration of the file.
		if !surface(s, classes) || s.Kind == "PythonField" && slices.ContainsFunc(functions, encloses(s)) {
			continue
		}
		s.Name = member(s, classes)
		if at, ok := lines[s.Name]; !ok || s.Line < at {
			lines[s.Name] = s.Line
		}
	}
	out := []Reading{}
	for _, n := range slices.Sorted(maps.Keys(lines)) {
		out = append(out, Reading{Name: n, Line: lines[n], Answer: Yes})
	}
	slices.SortStableFunc(out, func(a, b Reading) int { return cmp.Compare(a.Line, b.Line) })
	return out, ""
}

// encloses matches a symbol whose lines hold those of s, and are not the same.
func encloses(s lang.Symbol) func(lang.Symbol) bool {
	return func(c lang.Symbol) bool {
		return c.Line <= s.Line && s.EndLine <= c.EndLine && (c.Line != s.Line || c.EndLine != s.EndLine)
	}
}

// member names a class attribute after its innermost class. The reader leaves
// an annotated one bare.
func member(s lang.Symbol, classes []lang.Symbol) string {
	if s.Kind != "PythonVar" || strings.Contains(s.Name, ".") {
		return s.Name
	}
	class, at := "", 0
	for _, c := range classes {
		if encloses(s)(c) && c.Line > at {
			class, at = c.Name+".", c.Line
		}
	}
	return class + s.Name
}

// surface reports whether a symbol is part of its file's public surface.
func surface(s lang.Symbol, classes []lang.Symbol) bool {
	if s.Visibility != lang.VisibilityPublic {
		return false
	}
	switch s.Kind {
	case "GoFunc", "GoMethod", "GoType", "GoInterface", "GoConst", "GoVar", "GoField":
		// A method or a field is reached through its type.
		return !slices.ContainsFunc(strings.Split(s.Name, "."), func(part string) bool { return !token.IsExported(part) })
	case "PythonClass", "PythonFunc", "PythonVar", "PythonTypeAlias", "PythonField":
		around := encloses(s)
		return !slices.ContainsFunc(classes, func(c lang.Symbol) bool {
			return around(c) && c.Visibility != lang.VisibilityPublic
		})
	}
	return false
}
