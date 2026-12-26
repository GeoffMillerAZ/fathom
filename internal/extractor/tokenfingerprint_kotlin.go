package extractor

import (
	"bytes"
	"slices"
	"strings"
)

// WithheldUntiledBytes marks a declaration with a byte in no leaf and no
// comment, so its tokens cannot be told.
const WithheldUntiledBytes = "untiled-bytes"

// Kotlin token fingerprints (LP2-192). A string or character literal is one
// token with its whole text, since the grammar hides parts of it.
var kotlinTokenDialect = tokenDialect{
	query:       "(_ _ @child) @parent",
	atoms:       map[string]bool{"string_literal": true, "character_literal": true},
	comments:    map[string]bool{"line_comment": true, "multiline_comment": true},
	lines:       true,
	hidden:      []string{"constructor", ".", ";", "u", "U", "L"},
	fingerprint: (*tokenFile).kotlin,
}

// kotlinDeclarations are the kinds whose header is part of the context of
// what they enclose.
var kotlinDeclarations = map[string]bool{
	"class_declaration": true, "object_declaration": true, "companion_object": true, "object_literal": true,
	"enum_entry": true, "function_declaration": true, "property_declaration": true,
	"secondary_constructor": true, "getter": true, "setter": true, "anonymous_initializer": true,
}

// operatorBytes are the bytes of which two tokens written together can read
// differently from the same two written apart.
const operatorBytes = "!?:.=<>-+*/%&|@"

// mark appends what the layout before the leaf n adds to the reading.
func (f *tokenFile) mark(out *[]goToken, n *tsFingerprintSyntax) {
	if len(*out) != 0 && f.last <= n.start {
		switch between := f.src[f.last:n.start]; {
		case bytes.IndexByte(between, '\n') >= 0:
			*out = append(*out, goToken{kind: "line-break"})
		case len(between) == 0 && n.start > 0 &&
			strings.IndexByte(operatorBytes, f.src[n.start-1]) >= 0 &&
			(strings.IndexByte(operatorBytes, f.src[n.start]) >= 0 || f.src[n.start] == 'i'):
			*out = append(*out, goToken{kind: "glued"})
		}
	}
	f.last = n.end
}

// between reads the bytes of no leaf, and reports false for what it cannot.
func (f *tokenFile) between(out *[]goToken, text string) bool {
	for {
		if f.dialect.space != "" {
			text = strings.TrimLeft(text, f.dialect.space)
		} else {
			text = strings.TrimLeftFunc(text, isTokenSpace)
		}
		if text == "" {
			return true
		}
		if f.dialect.hidden == nil {
			return false
		}
		if strings.HasPrefix(text, "//") {
			_, text, _ = strings.Cut(text, "\n")
			continue
		}
		if rest, ok := skipBlockComment(text); ok {
			text = rest
			continue
		}
		i := slices.IndexFunc(f.dialect.hidden, func(w string) bool { return strings.HasPrefix(text, w) })
		if i < 0 {
			return false
		}
		*out = append(*out, goToken{kind: "hidden", text: f.dialect.hidden[i]})
		text = text[len(f.dialect.hidden[i]):]
	}
}

// skipBlockComment returns what follows the nesting block comment that opens
// text.
func skipBlockComment(text string) (string, bool) {
	depth := 0
	for i := 0; i+1 < len(text); i++ {
		switch text[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
		}
		if depth == 0 {
			return text[i+1:], i > 0
		}
	}
	return "", false
}

// kotlinBody is where the body of n starts among its children, or their count.
func kotlinBody(n *tsFingerprintSyntax) int {
	if i := slices.IndexFunc(n.children, func(c *tsFingerprintSyntax) bool {
		switch c.kind {
		case "function_body", "class_body", "enum_class_body":
			return true
		case "=", "property_delegate", "getter", "setter":
			return n.kind == "property_declaration"
		case "{":
			return n.kind == "secondary_constructor"
		}
		return false
	}); i >= 0 {
		return i
	}
	return len(n.children)
}

// kotlinAccessors are the getter and setter written after a property, which
// the grammar reads as siblings of it.
func kotlinAccessors(n *tsFingerprintSyntax) []*tsFingerprintSyntax {
	var out []*tsFingerprintSyntax
	if n.kind != "property_declaration" || n.parent == nil {
		return out
	}
	for _, c := range n.parent.children[slices.Index(n.parent.children, n)+1:] {
		switch c.kind {
		case "getter", "setter":
			out = append(out, c)
		case "line_comment", "multiline_comment", ";":
		default:
			return out
		}
	}
	return out
}

// run appends the tokens of siblings, and reports false where a byte of them
// or between them cannot be read.
func (f *tokenFile) run(out *[]goToken, nodes []*tsFingerprintSyntax) bool {
	for i, n := range nodes {
		if i > 0 && !f.between(out, string(f.src[nodes[i-1].end:n.start])) {
			return false
		}
		if !f.walk(out, n, nil) {
			return false
		}
	}
	return true
}

// kotlinHead is the file annotations, the package and the imports.
func (f *tokenFile) kotlinHead(root *tsFingerprintSyntax) ([]goToken, bool) {
	if !f.headRead {
		out := []goToken{{kind: "token-context-v1"}}
		for _, c := range root.children {
			switch c.kind {
			case "file_annotation", "package_header", "import_list", "import_header":
				if !f.walk(&out, c, nil) {
					return nil, false
				}
			}
		}
		f.head, f.headRead = out, true
	}
	return slices.Clip(f.head), true
}

func (f *tokenFile) kotlin(def *tsDef) NodeFingerprint {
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
	root := n
	var chain []*tsFingerprintSyntax
	for root.parent != nil {
		root = root.parent
		chain = append(chain, root)
	}
	untiled := NodeFingerprint{Withheld: WithheldUntiledBytes}
	accessors := kotlinAccessors(n)
	var signature, body []goToken
	if len(n.children) == 0 {
		if !f.walk(&signature, n, nil) {
			return untiled
		}
	} else {
		// No byte of the declaration may be before or after its children.
		if n.children[0].start != n.start || n.children[len(n.children)-1].end != n.end {
			return untiled
		}
		at := kotlinBody(n)
		all := append(slices.Clone(n.children), accessors...)
		if !f.run(&signature, all[:at]) ||
			at > 0 && at < len(all) && !f.between(&body, string(f.src[all[at-1].end:all[at].start])) ||
			!f.run(&body, all[at:]) {
			return untiled
		}
	}
	head, ok := f.kotlinHead(root)
	if !ok {
		return untiled
	}
	context := head
	for _, p := range slices.Backward(chain) {
		if kotlinDeclarations[p.kind] && !f.run(&context, p.children[:kotlinBody(p)]) {
			return untiled
		}
	}
	end := n.end
	if len(accessors) != 0 {
		end = accessors[len(accessors)-1].end
	}
	rng, ranged := f.ranges.Range(int(n.start), int(end))
	if !ranged || len(signature) == 0 {
		return unknown
	}
	fp := NodeFingerprint{Signature: encodeTokens(signature), Context: encodeTokens(context), Node: &rng}
	if len(body) != 0 {
		fp.Body = encodeTokens(body)
	}
	return fp
}
