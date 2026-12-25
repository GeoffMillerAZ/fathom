package extractor

import (
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// TerraformRefs is what one Terraform source declares and reads by name.
type TerraformRefs struct {
	Refs []TerraformRef
	// Hidden are the declarations the reader gives no symbol: ephemeral resources, actions and the data blocks of
	// checks.
	Hidden []string
	// Instanced are the module call names with count or for_each.
	Instanced []string
}

// TerraformRef is one reference to a block of the module directory.
type TerraformRef struct {
	Block   string // the address of the declaration holding the reference, or ""
	Address string // var.N, local.N, module.N, data.T.N, ephemeral.T.N, action.T.N or T.N
	Output  string // the output read from a module call, or ""
	Indexed bool   // Output follows an instance key or splat
	Tried   bool   // inside try or can, which accept an output that does not exist
	Line    int
}

// ScanTerraformRefs lists the references of a Terraform or OpenTofu source. The names each, count, self, path,
// terraform and tofu, the variables of for expressions and the iterators of dynamic blocks are no reference. False
// means the source could not be read whole.
func ScanTerraformRefs(src []byte) (TerraformRefs, bool) {
	var out TerraformRefs
	if hclRefusal(src) != "" {
		return out, false
	}
	file, diags := hclsyntax.ParseConfig(src, "main.tf", hcl.InitialPos)
	if file == nil || diags.HasErrors() {
		return out, false
	}
	body, ok := file.Body.(*hclsyntax.Body)
	if !ok {
		return out, false
	}
	w := &terraformRefWalker{out: &out}
	for _, block := range body.Blocks {
		w.block = terraformBlockAddress(block)
		switch {
		case (block.Type == "ephemeral" || block.Type == "action") && w.block != "":
			out.Hidden = append(out.Hidden, w.block)
		case block.Type == "check":
			for _, inner := range block.Body.Blocks {
				if address := terraformBlockAddress(inner); inner.Type == "data" && address != "" {
					out.Hidden = append(out.Hidden, address)
				}
			}
		case block.Type == "module" && len(block.Labels) == 1:
			if block.Body.Attributes["count"] != nil || block.Body.Attributes["for_each"] != nil {
				out.Instanced = append(out.Instanced, block.Labels[0])
			}
		}
		w.body(block.Type, block.Body)
	}
	slices.SortStableFunc(out.Refs, func(a, b TerraformRef) int { return a.Line - b.Line })
	return out, true
}

func terraformBlockAddress(b *hclsyntax.Block) string {
	switch {
	case len(b.Labels) == 1 && (b.Type == "module" || b.Type == "output" || b.Type == "provider"):
		return b.Type + "." + b.Labels[0]
	case len(b.Labels) == 1 && b.Type == "variable":
		return "var." + b.Labels[0]
	case len(b.Labels) == 2 && b.Type == "resource":
		return b.Labels[0] + "." + b.Labels[1]
	case len(b.Labels) == 2 && (b.Type == "data" || b.Type == "ephemeral" || b.Type == "action"):
		return b.Type + "." + b.Labels[0] + "." + b.Labels[1]
	}
	return ""
}

type terraformRefWalker struct {
	out   *TerraformRefs
	block string
	bound []string
	tried int
	// valuesOnly reads only var and local, in an expression that names a provider configuration.
	valuesOnly bool
}

func (w *terraformRefWalker) body(kind string, body *hclsyntax.Body) {
	block := w.block
	for name, attr := range body.Attributes {
		switch {
		case name == "ignore_changes":
			continue // attribute paths
		case (name == "from" && (kind == "moved" || kind == "removed")) || (name == "to" && (kind == "moved" || kind == "import")):
			continue // a state address
		}
		if kind == "locals" && block == "" {
			w.block = "local." + name
		}
		// required_providers names provider configurations.
		w.valuesOnly = name == "provider" || name == "providers" || kind == "terraform"
		_ = hclsyntax.Walk(attr.Expr, w)
	}
	w.block, w.valuesOnly = block, false
	for _, inner := range body.Blocks {
		if inner.Type != "dynamic" {
			w.body(kind, inner.Body)
			continue
		}
		// The iterator is bound in the content, not in for_each.
		iterator := dynamicIterator(inner)
		if attr := inner.Body.Attributes["for_each"]; attr != nil {
			_ = hclsyntax.Walk(attr.Expr, w)
		}
		w.bound = append(w.bound, iterator)
		for name, attr := range inner.Body.Attributes {
			if name != "for_each" && name != "iterator" {
				_ = hclsyntax.Walk(attr.Expr, w)
			}
		}
		for _, content := range inner.Body.Blocks {
			w.body(kind, content.Body)
		}
		w.bound = w.bound[:len(w.bound)-1]
	}
}

func (w *terraformRefWalker) Enter(n hclsyntax.Node) hcl.Diagnostics {
	switch n := n.(type) {
	case *hclsyntax.ForExpr:
		w.bound = append(w.bound, n.KeyVar, n.ValVar)
	case *hclsyntax.FunctionCallExpr:
		if n.Name == "try" || n.Name == "can" {
			w.tried++
		}
	case *hclsyntax.ScopeTraversalExpr:
		w.traversal(n.Traversal)
	case *hclsyntax.RelativeTraversalExpr:
		if index, ok := n.Source.(*hclsyntax.IndexExpr); ok {
			w.instanceOutput(index.Collection, n.Traversal)
		}
	case *hclsyntax.SplatExpr:
		if each, ok := n.Each.(*hclsyntax.RelativeTraversalExpr); ok {
			w.instanceOutput(n.Source, each.Traversal)
		}
	}
	return nil
}

func (w *terraformRefWalker) Exit(n hclsyntax.Node) hcl.Diagnostics {
	switch n := n.(type) {
	case *hclsyntax.ForExpr:
		w.bound = w.bound[:len(w.bound)-2]
	case *hclsyntax.FunctionCallExpr:
		if n.Name == "try" || n.Name == "can" {
			w.tried--
		}
	}
	return nil
}

// instanceOutput reads the output of module.m[key].o and module.m[*].o.
func (w *terraformRefWalker) instanceOutput(source hclsyntax.Expression, rest hcl.Traversal) {
	x, ok := source.(*hclsyntax.ScopeTraversalExpr)
	if !ok || len(x.Traversal) != 2 || x.Traversal.RootName() != "module" || len(rest) == 0 || w.valuesOnly || slices.Contains(w.bound, "module") {
		return
	}
	call, output := terraformStepName(x.Traversal[1]), terraformStepName(rest[0])
	if call != "" && output != "" {
		w.add(TerraformRef{Address: "module." + call, Output: output, Indexed: true}, x.SrcRange)
	}
}

func (w *terraformRefWalker) traversal(t hcl.Traversal) {
	root := t.RootName()
	if len(t) < 2 || hclMetaRoots[root] || root == "tofu" || slices.Contains(w.bound, root) ||
		(w.valuesOnly && root != "var" && root != "local") {
		return
	}
	names := 1
	switch root {
	case "data", "ephemeral", "action":
		names = 2
	case "resource":
		// resource.T.N is the long form of T.N, whatever word T is.
		a, ok := t[1].(hcl.TraverseAttr)
		if !ok {
			return
		}
		root, t = a.Name, t[1:]
	}
	if len(t) <= names {
		return
	}
	ref := TerraformRef{Address: root}
	for _, step := range t[1 : names+1] {
		a, ok := step.(hcl.TraverseAttr)
		if !ok {
			return
		}
		ref.Address += "." + a.Name
	}
	if root == "module" && len(t) > 2 {
		rest := t[2:]
		if key, ok := rest[0].(hcl.TraverseIndex); ok && (key.Key.Type() != cty.String || len(rest) > 1) {
			rest, ref.Indexed = rest[1:], true
		}
		if len(rest) > 0 {
			ref.Output = terraformStepName(rest[0])
		}
	}
	w.add(ref, t.SourceRange())
}

func (w *terraformRefWalker) add(ref TerraformRef, at hcl.Range) {
	ref.Block, ref.Tried, ref.Line = w.block, w.tried > 0, at.Start.Line
	w.out.Refs = append(w.out.Refs, ref)
}

// terraformStepName is the name a step reads: an attribute or a literal string key.
func terraformStepName(step hcl.Traverser) string {
	switch s := step.(type) {
	case hcl.TraverseAttr:
		return s.Name
	case hcl.TraverseIndex:
		if s.Key.Type() == cty.String && s.Key.IsKnown() && !s.Key.IsNull() {
			return s.Key.AsString()
		}
	}
	return ""
}
