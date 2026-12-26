package extractor

import "slices"

// PHP token fingerprints (LP2-199). A string, heredoc, nowdoc or command is one
// token with its whole text, as is the text outside <?php ?> with its tags, since
// the grammar leaves line breaks of their content in no leaf. A name written
// with space around its separators keeps that space.
var phpTokenDialect = tokenDialect{
	query: "(_ _ @child) @parent",
	atoms: map[string]bool{"string": true, "encapsed_string": true, "heredoc": true, "nowdoc": true,
		"shell_command_expression": true, "text_interpolation": true},
	spaced:      map[string]bool{"namespace_name": true, "qualified_name": true, "relative_name": true},
	comments:    map[string]bool{"comment": true},
	space:       " \t\r\n",
	fingerprint: (*tokenFile).php,
}

// phpHeaders are the kinds whose header is part of the context of what they
// enclose.
var phpHeaders = map[string]bool{
	"namespace_definition": true, "class_declaration": true, "interface_declaration": true,
	"trait_declaration": true, "enum_declaration": true, "anonymous_class": true,
	"function_definition": true, "method_declaration": true,
}

// phpBody is where the body of n starts among its children, or their count.
func phpBody(n *tsFingerprintSyntax) int {
	if i := slices.IndexFunc(n.children, func(c *tsFingerprintSyntax) bool {
		switch c.kind {
		case "compound_statement", "declaration_list", "enum_declaration_list":
			return true
		case "=":
			return n.kind == "property_element" || n.kind == "const_element" || n.kind == "property_promotion_parameter"
		}
		return false
	}); i >= 0 {
		return i
	}
	return len(n.children)
}

// phpContext is, for each step from the file down to n, the namespace, use
// declarations and declare directives written before it and the header of
// each enclosing declaration.
func (f *tokenFile) phpContext(n *tsFingerprintSyntax) ([]goToken, bool) {
	out := []goToken{{kind: "token-context-v1"}}
	var chain []*tsFingerprintSyntax
	for p := n; p != nil; p = p.parent {
		chain = append(chain, p)
	}
	slices.Reverse(chain)
	for i, p := range chain[:len(chain)-1] {
		if phpHeaders[p.kind] && !f.run(&out, p.children[:phpBody(p)]) {
			return nil, false
		}
		for _, c := range p.children {
			if c == chain[i+1] {
				break
			}
			var head []*tsFingerprintSyntax
			switch c.kind {
			case "namespace_use_declaration":
				head = c.children
			case "namespace_definition":
				if phpBody(c) == len(c.children) {
					head = c.children
				}
			case "declare_statement":
				head = c.children[:slices.IndexFunc(c.children, func(c *tsFingerprintSyntax) bool { return c.kind == ")" })+1]
			}
			if !f.run(&out, head) {
				return nil, false
			}
		}
	}
	return out, true
}

func (f *tokenFile) php(def *tsDef) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	span := tsFingerprintSpan{def.start, def.end}
	if f.shared[span] > 1 {
		return NodeFingerprint{Withheld: WithheldSharedSpec}
	}
	var n *tsFingerprintSyntax
	for _, c := range f.nodes[span] {
		// The outermost node of the span is the declaration.
		if c.parent != nil && (n == nil || n.parent == c) {
			n = c
		}
	}
	if n == nil {
		return unknown
	}
	untiled := NodeFingerprint{Withheld: WithheldUntiledBytes}
	var signature, body []goToken
	// The modifiers and type of a property or constant stand outside its
	// element, and are part of each element's signature.
	if n.kind == "property_element" || n.kind == "const_element" {
		for _, c := range n.parent.children {
			if c.kind != n.kind && c.kind != "," && c.kind != ";" && !f.walk(&signature, c, nil) {
				return untiled
			}
		}
	}
	// No byte of the declaration may be before or after its children.
	if len(n.children) == 0 || n.children[0].start != n.start || n.children[len(n.children)-1].end != n.end {
		return untiled
	}
	at := phpBody(n)
	if !f.run(&signature, n.children[:at]) ||
		at > 0 && at < len(n.children) && !f.between(&body, string(f.src[n.children[at-1].end:n.children[at].start])) ||
		!f.run(&body, n.children[at:]) {
		return untiled
	}
	context, ok := f.phpContext(n)
	if !ok {
		return untiled
	}
	rng, ranged := f.ranges.Range(int(n.start), int(n.end))
	if !ranged || len(signature) == 0 {
		return unknown
	}
	fp := NodeFingerprint{Signature: encodeTokens(signature), Context: encodeTokens(context), Node: &rng}
	if len(body) != 0 {
		fp.Body = encodeTokens(body)
	}
	return fp
}
