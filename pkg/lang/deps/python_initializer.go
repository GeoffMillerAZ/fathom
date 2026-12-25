package deps

import (
	"bytes"
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The captures other than id, exec and error name the places where one of the
// watched names is only read.
const pythonInitializerQuery = `
[(ERROR) (MISSING)] @error
(exec_statement) @exec
(comment) @comment
(identifier) @id
(import_statement name: (dotted_name . (identifier) @imported .))
(import_statement name: (dotted_name (identifier) @module))
(import_statement name: (aliased_import name: (dotted_name (identifier) @module)))
(import_from_statement module_name: (dotted_name (identifier) @module))
(import_from_statement module_name: (relative_import (dotted_name (identifier) @module)))
(import_from_statement name: (dotted_name . (identifier) @imported .))
(import_from_statement module_name: (dotted_name . (identifier) @from .) name: (_) @from.name)
(import_from_statement module_name: (dotted_name . (identifier) @from .) (wildcard_import) @from.name)
(attribute object: (_) @object attribute: (identifier) @member)
(call function: (identifier) @function arguments: (argument_list . (_) @argument))
(comparison_operator (identifier) @read)
(not_operator argument: (identifier) @read)
(binary_operator (identifier) @read)
(interpolation expression: (identifier) @read)
(if_statement condition: (identifier) @read)
(if_statement condition: (boolean_operator (identifier) @read))
(elif_clause condition: (identifier) @read)
`

// pythonInitializerCheck is a variable so that a measurement can compare the
// check with another one.
var pythonInitializerCheck = pythonPackagePathMayChange

var pythonCoding = regexp.MustCompile(`coding[=:][ \t]*([-_.A-Za-z0-9]+)`)

// pythonSysMember reports a member of sys through which the modules of a package
// can change, or through which any member can be reached. sys.path is not one:
// it only finds top-level names.
func pythonSysMember(name string) bool {
	switch name {
	case "modules", "meta_path", "path_hooks", "path_importer_cache",
		"__dict__", "__getattr__", "__getattribute__":
		return true
	}
	return false
}

// pythonPackagePathMayChange decides from the names in an initializer whether
// it can change where the modules of its package come from. Comments and
// strings hold no names. What cannot be classified counts as may change.
func pythonPackagePathMayChange(src []byte, pkg string) bool {
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	// A lone carriage return ends a Python comment but not a grammar comment.
	if !utf8.Valid(src) || bytes.IndexByte(src, 0) >= 0 ||
		bytes.IndexByte(bytes.ReplaceAll(src, []byte("\r\n"), nil), '\r') >= 0 {
		return true
	}
	matches, err := pythonQueryMatches(context.Background(), src, "dependency-python-initializer", pythonInitializerQuery, true)
	if err != nil {
		return true
	}
	// Positions of identifiers: where they start, or for a member, where the
	// object they end stops.
	imported, read, module := map[uint32]bool{}, map[uint32]bool{}, map[uint32]bool{}
	members := map[uint32]string{}
	arguments := map[uint32]string{}
	var names []int
	for i, match := range matches {
		first := match.Captures[0]
		switch first.Name {
		case "error", "exec":
			return true
		case "comment":
			if first.Node.Line() <= 2 {
				coding := pythonCoding.FindStringSubmatch(first.Node.Text(src))
				if coding != nil && !slices.Contains([]string{"utf-8", "utf8", "ascii", "us-ascii"}, strings.ToLower(coding[1])) {
					return true
				}
			}
		case "id":
			names = append(names, i)
		case "imported":
			imported[first.Node.StartByte] = true
		case "from":
			from := first.Node.Text(src)
			if from != "sys" {
				continue
			}
			imported[first.Node.StartByte] = true
			name := strings.Fields(match.Captures[1].Node.Text(src))
			if len(name) == 0 || name[0] == "*" || pythonSysMember(name[0]) {
				return true
			}
		case "module":
			module[first.Node.StartByte] = true
		case "object":
			members[first.Node.EndByte] = match.Captures[1].Node.Text(src)
		case "function":
			argument := match.Captures[1]
			if argument.Type == "identifier" {
				arguments[first.Node.StartByte] = argument.Node.Text(src)
			}
		case "read":
			read[first.Node.StartByte] = true
		}
	}
	for _, i := range names {
		node := matches[i].Captures[0].Node
		name := node.Text(src)
		// Python folds other spellings of a name to ASCII (NFKC).
		if strings.ContainsFunc(name, func(r rune) bool { return r >= utf8.RuneSelf }) {
			return true
		}
		member, through := members[node.EndByte]
		switch name {
		case "importlib", "__import__", "exec", "eval", "setattr", "locals", "__builtins__",
			"__path__", "extend_path", "declare_namespace", "meta_path", "path_hooks", "path_importer_cache":
			return true
		case "globals":
			if !module[node.StartByte] {
				return true
			}
		case "sys":
			if !imported[node.StartByte] && (!through || pythonSysMember(member)) {
				return true
			}
		case "getattr", "vars":
			argument, plain := arguments[node.StartByte]
			if !plain || argument == "sys" || argument == "importlib" || argument == pkg {
				return true
			}
		case "__spec__":
			if !read[node.StartByte] && (!through || !slices.Contains([]string{"name", "origin", "parent", "has_location", "cached"}, member)) {
				return true
			}
		case "__package__":
			if !read[node.StartByte] && (!through || strings.HasPrefix(member, "__")) {
				return true
			}
		}
	}
	return false
}
