package iacfacts

// This file reads IAM policy statements from Terraform and OpenTofu: the aws_iam_policy_document data source, a
// jsonencode object and a heredoc of plain JSON. Each is turned into the reader's own node tree, so one set of
// statement rules serves every form. A computed member becomes a node that names why it is computed, and a plain
// reference one that may read reference.

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// Tags of a computed node. The node's value is the reason. A tagged node has no source text.
const (
	tagTFComputed = "!tf"
	tagTFRef      = "!tfref"
	// tfOne is the type of a plain reference that names one string, so it may stand alone.
	tfOne = "one"
)

const tfPolicyDocument = "aws_iam_policy_document"

type tfPolicyReader struct {
	*policyReader
	ix *srcIndex
	// documents names the aws_iam_policy_document data sources of the file, whose statements are read where written.
	documents map[string]bool
}

func (r *tfPolicyReader) span(rng hcl.Range) Span { return r.ix.span(rng.Start.Byte, rng.End.Byte) }

func (r *tfPolicyReader) unread(member, reason string, rng hcl.Range) {
	r.set.Unread = append(r.set.Unread, PolicyGap{Member: member, Reason: reason, Span: r.span(rng)})
}

func tfComputed(reason string, span Span) *node {
	return &node{kind: nodeAlias, tag: tagTFComputed, value: reason, span: span}
}

func tfString(value string, span Span) *node {
	return &node{kind: nodeScalar, typ: "str", value: value, span: span}
}

func tfPair(key string, val *node) pair {
	return pair{key: tfString(key, val.span), val: val, span: val.span}
}

// tfMiss is a member a statement does not read, put into its map so the statement rules name it.
func tfMiss(reason string, span Span) pair {
	n := tfComputed(reason, span)
	return pair{key: n, val: n, span: span}
}

// readTerraformPolicies reads the policy statements of one .tf or .tofu file. An override file has no base to
// merge onto here, so none of it is read.
func readTerraformPolicies(filePath string, src []byte) (*PolicySet, error) {
	pf, err := parseTerraform(filePath, src)
	if err != nil {
		return nil, err
	}
	set := &PolicySet{SyntaxErrors: pf.nerr}
	r := &tfPolicyReader{policyReader: &policyReader{set: set}, ix: newSrcIndex(filePath, src, false)}
	if isOverrideFile(path.Base(filePath)) {
		set.Unread = append(set.Unread, PolicyGap{Member: "document", Reason: "override-file", Span: Span{File: filePath}})
	} else {
		r.documents = map[string]bool{}
		for _, blk := range pf.body.Blocks {
			if blk.Type == "data" && len(blk.Labels) == 2 && blk.Labels[0] == tfPolicyDocument {
				r.documents[blk.Labels[1]] = true
			}
		}
		r.body(pf.body, "", "", false)
	}
	finishPolicies(set)
	return set, nil
}

// body walks the blocks of a file. address names the outermost block, at the nested blocks under it. conditional says
// that an enclosing block may be written no times or many.
func (r *tfPolicyReader) body(b *hclsyntax.Body, address, at string, conditional bool) {
	for _, a := range sortedAttrs(b) {
		r.resource = address
		r.expression(a.Expr, at+a.Name, conditional)
		// An ECR lifecycle policy holds expiry rules and no IAM statement.
		if strings.HasPrefix(address, "aws_") && !strings.HasPrefix(address, "aws_ecr_lifecycle_policy.") && tfPolicyAttribute(address, at+a.Name) {
			r.referenced(a.Expr, at+a.Name)
		}
	}
	for _, blk := range b.Blocks {
		if address != "" {
			r.body(blk.Body, address, at+strings.Join(append([]string{blk.Type}, blk.Labels...), ".")+".", conditional || blk.Type == "dynamic")
			continue
		}
		name := strings.Join(append([]string{blk.Type}, blk.Labels...), ".")
		if blk.Type == "resource" {
			name = strings.Join(blk.Labels, ".")
		}
		if blk.Type == "data" && len(blk.Labels) == 2 && blk.Labels[0] == tfPolicyDocument {
			r.resource, r.property = name, "statement"
			r.dataSource(blk)
		}
		r.body(blk.Body, name, "", tfRepeated(blk.Body))
	}
}

// Attributes of an aws_ resource that hold an IAM policy document.
var tfPolicyAttributes = map[string]bool{
	"policy": true, "assume_role_policy": true, "access_policy": true, "access_policies": true, "key_policy": true,
	"inline_policy.policy": true, "dynamic.inline_policy.content.policy": true,
}

// Attributes that hold an IAM policy document on the named resource types only.
var tfTypedPolicyAttributes = map[string]bool{
	"aws_ssoadmin_permission_set_inline_policy.inline_policy": true,
	"aws_organizations_policy.content":                        true,
	"aws_organizations_resource_policy.content":               true,
}

// Resource types whose policy_document holds no IAM statement.
var tfNoIAMPolicyDocument = map[string]bool{
	"aws_networkmanager_core_network_policy_attachment": true,
	"aws_cloudwatch_log_account_policy":                 true,
	"aws_cloudwatch_log_data_protection_policy":         true,
}

func tfPolicyAttribute(address, at string) bool {
	kind, _, _ := strings.Cut(address, ".")
	if tfTypedPolicyAttributes[kind+"."+at] {
		return true
	}
	return tfPolicyAttributes[at] || at == "policy_document" && !tfNoIAMPolicyDocument[kind]
}

// referenced names a policy attribute written as a reference, whose document is not read there.
func (r *tfPolicyReader) referenced(e hclsyntax.Expression, at string) {
	switch x := e.(type) {
	case *hclsyntax.ScopeTraversalExpr, *hclsyntax.RelativeTraversalExpr, *hclsyntax.IndexExpr, *hclsyntax.SplatExpr:
		p := tfPath(e)
		if len(p) == 4 && p[0] == "data" && p[1] == tfPolicyDocument && r.documents[p[2]] && (p[3] == "json" || p[3] == "minified_json") {
			return
		}
		r.unread("document", "reference", e.Range())
	case *hclsyntax.ConditionalExpr:
		r.referenced(x.TrueResult, at)
		r.referenced(x.FalseResult, at)
	case *hclsyntax.ParenthesesExpr:
		r.referenced(x.Expression, at)
	case *hclsyntax.TemplateWrapExpr:
		r.referenced(x.Wrapped, at)
	case *hclsyntax.TupleConsExpr:
		for _, it := range x.Exprs {
			r.referenced(it, at)
		}
	case *hclsyntax.FunctionCallExpr:
		// Another function is already named by call.
		if x.Name == "jsonencode" && len(x.Args) == 1 && r.convert(x.Args[0], 0).tag == tagTFRef {
			r.referenced(x.Args[0], at)
		}
	}
}

// tfPath is the names a reference walks, without its indexes.
func tfPath(e hclsyntax.Expression) []string {
	names := func(t hcl.Traversal) []string {
		out := []string{}
		for _, step := range t {
			switch s := step.(type) {
			case hcl.TraverseRoot:
				out = append(out, s.Name)
			case hcl.TraverseAttr:
				out = append(out, s.Name)
			}
		}
		return out
	}
	switch x := e.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		return names(x.Traversal)
	case *hclsyntax.RelativeTraversalExpr:
		return append(tfPath(x.Source), names(x.Traversal)...)
	case *hclsyntax.IndexExpr:
		return tfPath(x.Collection)
	case *hclsyntax.SplatExpr:
		return append(tfPath(x.Source), tfPath(x.Each)...)
	}
	return nil
}

// expression finds the policy documents an attribute writes: a jsonencode object or plain JSON text.
func (r *tfPolicyReader) expression(e hclsyntax.Expression, at string, conditional bool) {
	switch x := e.(type) {
	case *hclsyntax.FunctionCallExpr:
		r.call(x, at, conditional)
	case *hclsyntax.TemplateExpr, *hclsyntax.LiteralValueExpr:
		r.text(e, at, conditional)
	case *hclsyntax.TemplateWrapExpr:
		r.expression(x.Wrapped, at, conditional)
	case *hclsyntax.ConditionalExpr:
		r.expression(x.TrueResult, at, true)
		r.expression(x.FalseResult, at, true)
	case *hclsyntax.ParenthesesExpr:
		r.expression(x.Expression, at, conditional)
	case *hclsyntax.TupleConsExpr:
		for _, it := range x.Exprs {
			r.expression(it, at+"[*]", conditional)
		}
	case *hclsyntax.ObjectConsExpr:
		for _, it := range x.Items {
			r.expression(it.ValueExpr, at, conditional)
		}
	case *hclsyntax.ForExpr:
		r.expression(x.ValExpr, at, true)
	}
}

func (r *tfPolicyReader) call(x *hclsyntax.FunctionCallExpr, at string, conditional bool) {
	policy := strings.HasSuffix(at, "policy") || at == "access_policies"
	if x.Name != "jsonencode" {
		if policy {
			r.unread("document", "function-call", x.Range())
		}
		for _, a := range x.Args {
			r.expression(a, at, true)
		}
		return
	}
	if len(x.Args) != 1 {
		return
	}
	n := r.convert(x.Args[0], 0)
	if n.kind == nodeAlias {
		if policy && n.tag == tagTFComputed {
			r.gap(n, "document", n.value)
		}
		r.expression(x.Args[0], at, true)
		return
	}
	if n.kind == nodeMap {
		// A computed document key may hide statements, and a computed member beside them is not read either.
		for _, p := range n.pairs {
			switch {
			case p.key.kind == nodeAlias:
				r.gap(p.key, "document", p.key.value)
			case p.key.value != "Statement" && p.val.kind == nodeAlias:
				r.gap(p.val, "document", p.val.value)
			}
		}
	}
	r.find(n, at, conditional, 0)
}

// text reads a string that may be a policy. Only a heredoc of plain text is read as JSON, since only its lines are
// the file's lines. Any other string that holds a policy is named.
func (r *tfPolicyReader) text(e hclsyntax.Expression, at string, conditional bool) {
	var b strings.Builder
	plain := true
	write := func(n hclsyntax.Node) hcl.Diagnostics {
		if l, ok := n.(*hclsyntax.LiteralValueExpr); ok && l.Val.Type() == cty.String && !l.Val.IsNull() {
			b.WriteString(l.Val.AsString())
		}
		return nil
	}
	if t, ok := e.(*hclsyntax.TemplateExpr); ok {
		for _, p := range t.Parts {
			if _, ok := p.(*hclsyntax.LiteralValueExpr); !ok {
				plain = false
			}
		}
	}
	_ = hclsyntax.VisitAll(e, write)
	text := b.String()
	rng := e.Range()
	if !plain {
		// An interpolation may write the statements and their effects, so neither has to be in the text.
		if strings.Contains(text, "Statement") || strings.HasSuffix(at, "policy") {
			r.unread("document", "interpolation", rng)
		}
		return
	}
	if !strings.Contains(text, "Statement") || !strings.Contains(text, "Effect") {
		return
	}
	source := string(r.ix.src[rng.Start.Byte:rng.End.Byte])
	switch {
	case !strings.HasPrefix(source, "<<"):
		r.unread("document", "policy-text", rng)
		return
	}
	root, _, err := parseJSON(newSrcIndex(r.ix.file, []byte(text), false))
	if err != nil || root.get("Statement") == nil {
		r.unread("document", "policy-text", rng)
		return
	}
	// The content starts on the line after the marker. An indented heredoc lost the same prefix on every line.
	_, content, _ := strings.Cut(source, "\n")
	content, _, _ = strings.Cut(content, "\n")
	first, _, _ := strings.Cut(text, "\n")
	indent := max(0, len(strings.TrimRight(content, "\r"))-len(strings.TrimRight(first, "\r")))
	shiftSpans(root, r.span(rng).StartLine, indent, 0)
	r.find(root, at, conditional, 0)
}

func shiftSpans(n *node, lines, cols, depth int) {
	if n == nil || depth > MaxDepth {
		return
	}
	n.span.StartLine += lines
	n.span.EndLine += lines
	n.span.StartCol += cols
	n.span.EndCol += cols
	for _, it := range n.items {
		shiftSpans(it, lines, cols, depth+1)
	}
	for _, p := range n.pairs {
		shiftSpans(p.key, lines, cols, depth+1)
		shiftSpans(p.val, lines, cols, depth+1)
	}
}

// convert turns an expression into a node. What is not written out becomes a computed node.
func (r *tfPolicyReader) convert(e hclsyntax.Expression, depth int) *node {
	span := r.span(e.Range())
	if depth > MaxDepth {
		return tfComputed("expression", span)
	}
	switch x := e.(type) {
	case *hclsyntax.LiteralValueExpr, *hclsyntax.TemplateExpr:
		v, diags := e.Value(nil)
		switch {
		case diags.HasErrors() || !v.IsKnown():
			return tfComputed("interpolation", span)
		case v.IsNull():
			return &node{kind: nodeScalar, typ: "null", span: span}
		case v.Type() == cty.String:
			return tfString(v.AsString(), span)
		case v.Type() == cty.Bool:
			return &node{kind: nodeScalar, typ: "bool", span: span}
		}
		return &node{kind: nodeScalar, typ: "int", span: span}
	case *hclsyntax.TupleConsExpr:
		n := &node{kind: nodeSeq, span: span}
		for _, it := range x.Exprs {
			n.items = append(n.items, r.convert(it, depth+1))
		}
		return n
	case *hclsyntax.ObjectConsExpr:
		n := &node{kind: nodeMap, span: span}
		for _, it := range x.Items {
			val := r.convert(it.ValueExpr, depth+1)
			keySpan := r.span(it.KeyExpr.Range())
			key := tfComputed("computed-key", keySpan)
			if k, diags := it.KeyExpr.Value(nil); !diags.HasErrors() && k.IsKnown() && !k.IsNull() && k.Type() == cty.String {
				key = tfString(k.AsString(), keySpan)
			}
			n.pairs = append(n.pairs, pair{key: key, val: val, span: val.span})
		}
		return n
	case *hclsyntax.ScopeTraversalExpr:
		n := &node{kind: nodeAlias, tag: tagTFRef, value: "reference", span: span}
		if namesOne(x.Traversal) {
			n.typ = tfOne
		}
		return n
	case *hclsyntax.ParenthesesExpr:
		return r.convert(x.Expression, depth+1)
	case *hclsyntax.TemplateWrapExpr, *hclsyntax.TemplateJoinExpr:
		return tfComputed("interpolation", span)
	case *hclsyntax.ForExpr:
		return tfComputed("for", span)
	case *hclsyntax.FunctionCallExpr:
		return tfComputed("function-call", span)
	case *hclsyntax.ConditionalExpr:
		return tfComputed("conditional", span)
	}
	return tfComputed("expression", span)
}

// namesOne reports a reference whose last name says it holds one string: arn, id or name, alone or as a suffix.
// Any other reference standing alone may be a whole list.
func namesOne(t hcl.Traversal) bool {
	for i := len(t) - 1; i >= 0; i-- {
		if a, ok := t[i].(hcl.TraverseAttr); ok {
			words := strings.FieldsFunc(a.Name, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
			return len(words) > 0 && slices.Contains([]string{"arn", "id", "name"}, words[len(words)-1])
		}
	}
	return false
}

// Arguments of the data source that merge other documents into this one.
var tfMergeArguments = []string{"source_json", "override_json", "source_policy_documents", "override_policy_documents"}

// dataSource reads the statement blocks of an aws_iam_policy_document. Its effect is Allow when not written.
func (r *tfPolicyReader) dataSource(blk *hclsyntax.Block) {
	merged := false
	for _, name := range tfMergeArguments {
		if a := blk.Body.Attributes[name]; a != nil {
			merged = true
			r.unread("document", "merged-document", a.SrcRange)
		}
	}
	for _, name := range []string{"version", "policy_id"} {
		if a := blk.Body.Attributes[name]; a != nil {
			if n := r.convert(a.Expr, 0); n.kind == nodeAlias {
				r.unread("document", n.value, a.SrcRange)
			}
		}
	}
	// A repeated block writes no document, one or many, and its statements may read the repetition.
	repeated := tfRepeated(blk.Body)
	for _, s := range blk.Body.Blocks {
		switch {
		case s.Type == "statement":
			n := r.statementBlock(s)
			if repeated {
				n.pairs = append(n.pairs, tfMiss("repeated-block", n.span))
			}
			if merged {
				n.pairs = append(n.pairs, tfMiss("merged-document", n.span))
			}
			r.statement(n, false)
		case s.Type == "dynamic" && slices.Equal(s.Labels, []string{"statement"}):
			r.unread("statement", "dynamic-block", s.Range())
		}
	}
}

// tfRepeated says that a block may be written no times or many: it has for_each, or a count that is not the literal 1.
func tfRepeated(b *hclsyntax.Body) bool {
	if b.Attributes["for_each"] != nil {
		return true
	}
	count := b.Attributes["count"]
	if count == nil {
		return false
	}
	l, ok := count.Expr.(*hclsyntax.LiteralValueExpr)
	return !ok || !l.Val.RawEquals(cty.NumberIntVal(1))
}

// literal converts an argument of the data source, which writes a policy variable as &{name}.
func (r *tfPolicyReader) literal(e hclsyntax.Expression) *node {
	n := r.convert(e, 0)
	for _, v := range append([]*node{n}, n.items...) {
		if v.isStr() {
			v.value = strings.ReplaceAll(v.value, "&{", "${")
		}
	}
	return n
}

// list converts a list argument. A reference standing for the whole list is computed, and ok is false for one that
// writes nothing.
func (r *tfPolicyReader) list(e hclsyntax.Expression) (*node, bool) {
	n := r.literal(e)
	if n.tag == tagTFRef {
		n = tfComputed("reference", n.span)
	}
	// The provider holds a list as a set, so a string written twice is rendered once.
	seen := map[string]bool{}
	n.items = slices.DeleteFunc(n.items, func(v *node) bool {
		if !v.isStr() {
			return false
		}
		again := seen[v.value]
		seen[v.value] = true
		return again
	})
	return n, (n.kind != nodeSeq || len(n.items) > 0) && n.typ != "null"
}

var tfElements = map[string]string{"actions": "Action", "not_actions": "NotAction", "resources": "Resource", "not_resources": "NotResource"}

// statementBlock writes a statement block as the statement the provider renders from it.
func (r *tfPolicyReader) statementBlock(s *hclsyntax.Block) *node {
	n := &node{kind: nodeMap, span: r.span(s.Range())}
	effect := false
	for _, a := range sortedAttrs(s.Body) {
		switch {
		case a.Name == "sid":
			n.pairs = append(n.pairs, tfPair("Sid", r.literal(a.Expr)))
		case a.Name == "effect":
			effect = true
			n.pairs = append(n.pairs, tfPair("Effect", r.literal(a.Expr)))
		case tfElements[a.Name] != "":
			if v, ok := r.list(a.Expr); ok {
				n.pairs = append(n.pairs, tfPair(tfElements[a.Name], v))
			}
		default:
			n.pairs = append(n.pairs, tfMiss("unknown-member", r.span(a.SrcRange)))
		}
	}
	if !effect {
		n.pairs = append(n.pairs, tfPair("Effect", tfString("Allow", n.span)))
	}
	principals := map[string]*node{}
	var condition *node
	for _, b := range s.Body.Blocks {
		span := r.span(b.Range())
		switch b.Type {
		case "principals", "not_principals":
			element := "Principal"
			if b.Type == "not_principals" {
				element = "NotPrincipal"
			}
			typ, ids := b.Body.Attributes["type"], b.Body.Attributes["identifiers"]
			if typ == nil || ids == nil {
				n.pairs = append(n.pairs, tfMiss("unreadable", span))
				continue
			}
			t := r.literal(typ.Expr)
			list, some := r.list(ids.Expr)
			switch {
			case !t.isStr():
				n.pairs = append(n.pairs, tfMiss(tfReason(t), span))
			case !some:
			case t.value == "*" && list.kind == nodeSeq && len(list.items) == 1 && list.items[0].isStr() && list.items[0].value == "*":
				n.pairs = append(n.pairs, tfPair(element, tfString("*", span)))
			default:
				if principals[element] == nil {
					principals[element] = &node{kind: nodeMap, span: span}
					n.pairs = append(n.pairs, tfPair(element, principals[element]))
				}
				tfMerge(principals[element], t.value, list)
			}
		case "condition":
			test, variable, values := b.Body.Attributes["test"], b.Body.Attributes["variable"], b.Body.Attributes["values"]
			if test == nil || variable == nil || values == nil {
				n.pairs = append(n.pairs, tfMiss("unreadable", span))
				continue
			}
			if condition == nil {
				condition = &node{kind: nodeMap, span: span}
				n.pairs = append(n.pairs, tfPair("Condition", condition))
			}
			op, key := r.literal(test.Expr), r.literal(variable.Expr)
			var under *node
			if op.isStr() {
				under = condition.get(op.value)
			} else {
				op = tfComputed(tfReason(op), op.span)
			}
			if under == nil {
				under = &node{kind: nodeMap, span: span}
				condition.pairs = append(condition.pairs, pair{key: op, val: under, span: span})
				condition.exact = nil
			}
			v, _ := r.list(values.Expr)
			if key.isStr() {
				tfMerge(under, key.value, v)
			} else {
				under.pairs = append(under.pairs, pair{key: tfComputed(tfReason(key), key.span), val: v, span: span})
			}
		case "dynamic":
			n.pairs = append(n.pairs, tfMiss("dynamic-block", span))
		default:
			n.pairs = append(n.pairs, tfMiss("unknown-member", span))
		}
	}
	return n
}

func tfReason(n *node) string {
	if n.kind == nodeAlias {
		return n.value
	}
	return "unreadable"
}

// tfMerge adds a list under a key of a map. A key written twice holds both lists, and a computed one stays
// computed beside the written one.
func tfMerge(m *node, key string, v *node) {
	for i, p := range m.pairs {
		if !p.key.isStr() || p.key.value != key {
			continue
		}
		switch {
		case p.val.kind == nodeSeq && v.kind == nodeSeq:
			p.val.items = append(p.val.items, v.items...)
		case p.val.kind == nodeSeq:
			p.val.items = append(p.val.items, v)
		case v.kind == nodeSeq:
			v.items = append(v.items, p.val)
			m.pairs[i].val = v
		}
		return
	}
	m.pairs = append(m.pairs, tfPair(key, v))
	m.exact = nil
}
