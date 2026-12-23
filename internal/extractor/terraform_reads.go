package extractor

import (
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// TerraformReads says where one Terraform source writes a name, as byte pairs in source order.
type TerraformReads struct {
	Names     [][2]int // a reference to the name, or an identifier token equal to a name with no dot
	Whole     [][2]int // a reference to the object holding the name: it may read the name
	Computed  [][2]int // a reference whose computed key may be a part of the name
	Comments  [][2]int
	Strings   [][2]int // literal text of quoted strings, heredocs and block labels
	Unbounded string   // why the source could not be read; the lists are then empty
}

// ScanTerraformReads reads name from a Terraform or OpenTofu source. A dotted name such as var.x, module.m.out or
// TYPE.NAME.ATTR matches the references of expressions, with instance keys and splats left out. A literal key of a
// var or local value is an attribute, self is the resource or data block holding it, and the addresses of moved,
// import and removed blocks read nothing. A source the parser refuses or cannot read whole answers nothing.
func ScanTerraformReads(src []byte, parts []string) TerraformReads {
	if why := hclRefusal(src); why != "" {
		return TerraformReads{Unbounded: "parse-limit"}
	}
	file, diags := hclsyntax.ParseConfig(src, "main.tf", hcl.InitialPos)
	if file == nil || diags.HasErrors() {
		return TerraformReads{Unbounded: "syntax-errors"}
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return TerraformReads{Unbounded: "syntax-errors"}
	}
	var out TerraformReads
	tokens, _ := hclsyntax.LexConfig(src, "main.tf", hcl.InitialPos)
	for _, t := range tokens {
		span := [2]int{t.Range.Start.Byte, t.Range.End.Byte}
		switch t.Type {
		case hclsyntax.TokenComment:
			out.Comments = append(out.Comments, span)
		case hclsyntax.TokenQuotedLit, hclsyntax.TokenStringLit:
			out.Strings = append(out.Strings, span)
		case hclsyntax.TokenIdent:
			if len(parts) == 1 && string(src[span[0]:span[1]]) == parts[0] {
				out.Names = append(out.Names, span)
			}
		}
	}
	if len(parts) > 1 {
		out.references(body, parts, "", nil)
		byStart := func(a, b [2]int) int { return a[0] - b[0] }
		slices.SortFunc(out.Names, byStart)
		slices.SortFunc(out.Whole, byStart)
		slices.SortFunc(out.Computed, byStart)
	}
	return out
}

func (out *TerraformReads) references(body *hclsyntax.Body, parts []string, top string, self []string) {
	for name, attr := range body.Attributes {
		if (name == "from" && (top == "moved" || top == "removed")) || (name == "to" && (top == "moved" || top == "import")) {
			continue // a state address, not a value
		}
		// depends_on orders objects and reads no value of them.
		out.expression(attr.Expr, parts, self, name != "depends_on")
	}
	for _, block := range body.Blocks {
		kind, own := top, self
		if top == "" {
			kind = block.Type
			switch {
			case block.Type == "resource" && len(block.Labels) == 2:
				own = block.Labels
			case block.Type == "data" && len(block.Labels) == 2:
				own = []string{"data", block.Labels[0], block.Labels[1]}
			}
		}
		out.references(block.Body, parts, kind, own)
	}
}

func (out *TerraformReads) expression(root hclsyntax.Expression, parts, self []string, values bool) {
	spine := map[hclsyntax.Node]bool{} // the inner nodes of a chain already judged
	hclsyntax.VisitAll(root, func(node hclsyntax.Node) hcl.Diagnostics {
		x, ok := node.(hclsyntax.Expression)
		if !ok || spine[node] {
			return nil
		}
		c := terraformChains{spine: spine, self: self}
		steps, ok := c.chain(x, nil)
		if ok {
			out.judge(x, steps, parts, values)
		}
		return nil
	})
}

// judge matches one reference chain against the name. A computed key stands for nothing, as a list index does, or
// for one part of the name, which the text does not say.
func (out *TerraformReads) judge(x hclsyntax.Expression, steps []terraformStep, parts []string, values bool) {
	const none, exact, guessed = 0, 2, 1
	at := make([]int, len(parts)+1) // how the steps so far reach each count of matched parts
	at[0] = exact
	start, computed := x.Range().Start.Byte, false
	for _, step := range steps {
		next := make([]int, len(parts)+1)
		for n, how := range at[:len(parts)] {
			switch {
			case how == none:
			case step.computed:
				next[n] = max(next[n], how)
				next[n+1] = max(next[n+1], guessed)
			case step.name == parts[n]:
				next[n+1] = max(next[n+1], how)
			}
		}
		at = next
		switch at[len(parts)] {
		case exact:
			out.Names = append(out.Names, [2]int{start, step.end})
			return
		case guessed:
			computed = true
		}
	}
	whole := [2]int{start, x.Range().End.Byte}
	switch {
	case computed:
		out.Computed = append(out.Computed, whole)
	case values && len(parts) > 2 && slices.ContainsFunc(at[2:len(parts)], func(how int) bool { return how != none }):
		out.Whole = append(out.Whole, whole)
	}
}

type terraformStep struct {
	name     string
	end      int
	computed bool // a key that is not a literal
}

type terraformChains struct {
	spine map[hclsyntax.Node]bool
	self  []string
}

// chain returns the steps a reference expression walks after prefix, and marks the expressions it is built from.
// False means x is not a reference chain.
func (c terraformChains) chain(x hclsyntax.Expression, prefix []terraformStep) ([]terraformStep, bool) {
	c.spine[x] = true
	switch e := x.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		return c.traverse(prefix, e.Traversal), true
	case *hclsyntax.RelativeTraversalExpr:
		base, ok := c.chain(e.Source, prefix)
		return c.traverse(base, e.Traversal), ok
	case *hclsyntax.IndexExpr:
		base, ok := c.chain(e.Collection, prefix)
		if key, literal := e.Key.(*hclsyntax.LiteralValueExpr); literal {
			return terraformKey(base, key.Val, e.SrcRange.End.Byte), ok
		}
		if !terraformInstance(base) {
			base = append(base, terraformStep{end: e.SrcRange.End.Byte, computed: true})
		}
		return base, ok
	case *hclsyntax.SplatExpr:
		base, ok := c.chain(e.Source, prefix)
		if !ok {
			return nil, false
		}
		out, _ := c.chain(e.Each, base)
		return out, true
	case *hclsyntax.AnonSymbolExpr:
		return prefix, true
	}
	delete(c.spine, x)
	return nil, false
}

func (c terraformChains) traverse(steps []terraformStep, t hcl.Traversal) []terraformStep {
	for _, step := range t {
		switch s := step.(type) {
		case hcl.TraverseRoot:
			if s.Name == "self" && c.self != nil {
				for _, part := range c.self {
					steps = append(steps, terraformStep{name: part, end: s.SrcRange.End.Byte})
				}
				continue
			}
			steps = append(steps, terraformStep{name: s.Name, end: s.SrcRange.End.Byte})
		case hcl.TraverseAttr:
			steps = append(steps, terraformStep{name: s.Name, end: s.SrcRange.End.Byte})
		case hcl.TraverseIndex:
			steps = terraformKey(steps, s.Key, s.SrcRange.End.Byte)
		}
	}
	return steps
}

// terraformInstance says whether a key after these steps picks an instance of a module, resource or data block.
func terraformInstance(steps []terraformStep) bool {
	if len(steps) == 0 || steps[0].name == "var" || steps[0].name == "local" {
		return false
	}
	if steps[0].name == "data" {
		return len(steps) == 3
	}
	return len(steps) == 2
}

// terraformKey adds a literal key: a string names an attribute of a value, and a number or an instance key adds
// nothing to the name.
func terraformKey(steps []terraformStep, key cty.Value, end int) []terraformStep {
	if terraformInstance(steps) || key.IsNull() || !key.IsKnown() || key.Type() != cty.String {
		return steps
	}
	return append(steps, terraformStep{name: key.AsString(), end: end})
}
