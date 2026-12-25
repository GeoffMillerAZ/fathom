package view

import "slices"

// localUses gives the names a file uses outside their own declaration. A name that a nested scope
// declares again is that other name inside the scope. Imports and export lists are no use.
func localUses(js *jsFile, root *pyNode) map[string]bool {
	type key struct {
		name string
		typ  bool
	}
	used := map[string]bool{}
	hidden := map[key]int{}
	declaring := map[*pyNode]bool{}
	var walk func(n *pyNode)
	walk = func(n *pyNode) {
		var scope []key
		// hide declares a name for the subtree of n, in the value space, the type space or both.
		hide := func(id *pyNode, value, typ bool) {
			declaring[id] = true
			if value {
				scope = append(scope, key{js.text(id), false})
			}
			if typ {
				scope = append(scope, key{js.text(id), true})
			}
		}
		pattern := func(p *pyNode) {
			for _, id := range patternNames(p) {
				hide(id, true, false)
			}
		}
		// declarations hides what the statements of a block declare.
		var declarations func(*pyNode)
		declarations = func(s *pyNode) {
			switch s.kind {
			case "lexical_declaration", "variable_declaration":
				for _, d := range s.kids {
					if len(d.kids) > 0 {
						pattern(d.kids[0])
					}
				}
			case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration",
				"interface_declaration", "type_alias_declaration", "enum_declaration":
				if id := declaredName(s); id != nil {
					hide(id, true, true)
				}
			case "ambient_declaration", "switch_case", "switch_default":
				for _, kid := range s.kids {
					declarations(kid)
				}
			}
		}
		switch n.kind {
		case "variable_declarator":
			if len(n.kids) > 0 {
				for _, id := range patternNames(n.kids[0]) {
					declaring[id] = true
				}
			}
		case "import_statement", "export_clause":
			return
		case "export_statement":
			if slices.ContainsFunc(n.kids, func(kid *pyNode) bool { return kid.kind == "string" }) {
				return
			}
		case "identifier", "shorthand_property_identifier", "type_identifier":
			name := js.text(n)
			if !declaring[n] && hidden[key{name, n.kind == "type_identifier"}] == 0 {
				used[name] = true
			}
		case "nested_type_identifier", "nested_identifier":
			// The names after the first are members.
			if len(n.kids) > 0 {
				walk(n.kids[0])
			}
			return
		case "function_declaration", "generator_function_declaration", "function_signature", "function_expression",
			"class_declaration", "abstract_class_declaration", "class", "interface_declaration", "type_alias_declaration",
			"enum_declaration", "internal_module", "module":
			if id := declaredName(n); id != nil {
				hide(id, true, true)
			}
		case "statement_block", "switch_body":
			for _, kid := range n.kids {
				declarations(kid)
			}
		case "for_statement":
			for _, kid := range n.kids {
				declarations(kid)
			}
		case "for_in_statement", "catch_clause", "index_signature":
			if len(n.kids) > 1 {
				pattern(n.kids[0])
			}
		case "arrow_function":
			if len(n.kids) > 1 && n.kids[0].kind == "identifier" {
				pattern(n.kids[0])
			}
		case "infer_type", "mapped_type_clause":
			if len(n.kids) > 0 {
				declaring[n.kids[0]] = true
			}
		}
		for _, kid := range n.kids {
			switch kid.kind {
			case "formal_parameters":
				for _, param := range kid.kids {
					if param.kind != "required_parameter" && param.kind != "optional_parameter" {
						pattern(param)
						continue
					}
					for _, part := range param.kids {
						if part.kind == "identifier" || part.kind == "object_pattern" || part.kind == "array_pattern" || part.kind == "rest_pattern" {
							pattern(part)
							break
						}
					}
				}
			case "type_parameters":
				for _, param := range kid.kids {
					if len(param.kids) > 0 {
						hide(param.kids[0], false, true)
					}
				}
			}
		}
		for _, name := range scope {
			hidden[name]++
		}
		for _, kid := range n.kids {
			walk(kid)
		}
		for _, name := range scope {
			hidden[name]--
		}
	}
	walk(root)
	return used
}

// declaredName gives the name node of a declaration, or nil.
func declaredName(n *pyNode) *pyNode {
	for _, kid := range n.kids {
		switch kid.kind {
		case "identifier", "type_identifier":
			return kid
		case "nested_identifier":
			return kid.kids[0]
		case "formal_parameters", "statement_block", "class_body":
			return nil
		}
	}
	return nil
}

// patternNames gives the name nodes a pattern binds.
func patternNames(n *pyNode) []*pyNode {
	switch n.kind {
	case "identifier", "shorthand_property_identifier_pattern":
		return []*pyNode{n}
	case "object_pattern", "array_pattern", "rest_pattern":
		var out []*pyNode
		for _, kid := range n.kids {
			out = append(out, patternNames(kid)...)
		}
		return out
	case "pair_pattern":
		return patternNames(n.kids[len(n.kids)-1])
	case "assignment_pattern", "object_assignment_pattern":
		return patternNames(n.kids[0])
	}
	return nil
}
