package extractor

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func terraformInputFacts(body *hclsyntax.Body, src []byte) []DocFact {
	var facts []DocFact
	for _, block := range body.Blocks {
		switch {
		case block.Type == "module" && len(block.Labels) == 1:
			facts = appendTerraformModuleInput(facts, block, src)
		case block.Type == "terraform" && len(block.Labels) == 0:
			for _, required := range block.Body.Blocks {
				if required.Type == "required_providers" && len(required.Labels) == 0 {
					for _, name := range slices.Sorted(maps.Keys(required.Body.Attributes)) {
						facts = appendTerraformProviderInput(facts, name, required.Body.Attributes[name])
					}
				}
			}
		}
	}
	return facts
}

func appendTerraformModuleInput(facts []DocFact, block *hclsyntax.Block, src []byte) []DocFact {
	attr := block.Body.Attributes["source"]
	if attr == nil {
		return facts
	}
	source, line := terraformInputString(attr.Expr), attr.SrcRange.Start.Line
	owner := "module." + block.Labels[0]
	if path.IsAbs(source) {
		// An absolute path can name a machine. Record its presence only.
		return append(facts, DocFact{Entity: owner, Key: "terraform.module.local_source", Line: line})
	}
	if strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") {
		fact := DocFact{Entity: owner, Key: "terraform.module.local_source", Value: source, Line: line}
		fact.Range, fact.RangeWithheld = terraformStringRange(src, attr.Expr, source)
		return append(facts, fact)
	}
	if suffix := strings.IndexAny(source, "?#"); suffix >= 0 {
		// A locator suffix can carry credentials. Record its presence only.
		facts = append(facts, DocFact{Entity: owner, Key: "terraform.module.source_selector", Value: "present", Line: line})
		source = source[:suffix]
	}
	facts = append(facts, DocFact{Entity: owner, Key: "terraform.module.source", Value: source, Line: line})
	if version := block.Body.Attributes["version"]; version != nil {
		facts = append(facts, terraformConstraintFact(owner, version.Expr, version.SrcRange.Start.Line))
	}
	return facts
}

// terraformStringRange is the byte range between the quotes of a written
// string, or the reason it is withheld. The bytes there must equal value.
func terraformStringRange(src []byte, expr hclsyntax.Expression, value string) (*core.SourceRange, string) {
	r := expr.Range()
	start, end := r.Start.Byte, r.End.Byte
	if start >= 0 && end <= len(src) && end-start >= 2 {
		switch text := string(src[start:end]); {
		case strings.HasPrefix(text, "<<"):
			return nil, RangeBlockScalar
		case text == `"`+value+`"`:
			if out, ok := core.NewSourceIndex(src).Range(start+1, end-1); ok {
				return &out, ""
			}
		case strings.Contains(text, `\`):
			return nil, RangeEscape
		}
	}
	return nil, RangeReadback
}

func appendTerraformProviderInput(facts []DocFact, name string, attr *hclsyntax.Attribute) []DocFact {
	owner := "provider." + name
	source := DocFact{Entity: owner, Key: "terraform.provider.source", Value: terraformImpliedProviderSource(name), Line: attr.SrcRange.Start.Line}
	obj, isObject := attr.Expr.(*hclsyntax.ObjectConsExpr)
	if !isObject {
		if strings.EqualFold(source.Value, "terraform.io/builtin/terraform") {
			return facts
		}
		return append(facts, source, terraformConstraintFact(owner, attr.Expr, attr.SrcRange.Start.Line))
	}
	var seenSource bool
	var constraints []DocFact
	for _, item := range obj.Items {
		switch terraformInputKey(item.KeyExpr) {
		case "source":
			if seenSource {
				source.Value = ""
				continue
			}
			seenSource = true
			source.Value, source.Line = terraformInputString(item.ValueExpr), item.KeyExpr.Range().Start.Line
		case "version":
			constraints = append(constraints, terraformConstraintFact(owner, item.ValueExpr, item.KeyExpr.Range().Start.Line))
		}
	}
	if strings.EqualFold(source.Value, "terraform.io/builtin/terraform") {
		return facts
	}
	return append(append(facts, source), constraints...)
}

// terraformImpliedProviderSource is the source address Terraform and OpenTofu
// imply for a required provider written without one: the built-in provider
// for the local name "terraform", hashicorp/<name> otherwise. A name that is
// not a plain provider type yields "", an unknown source.
func terraformImpliedProviderSource(name string) string {
	name = strings.ToLower(name)
	if name == "terraform" {
		return "terraform.io/builtin/terraform"
	}
	if name == "" || strings.Trim(name, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
		return ""
	}
	return "hashicorp/" + name
}

func terraformInputKey(expr hclsyntax.Expression) string {
	key, ok := expr.(*hclsyntax.ObjectConsKeyExpr)
	if !ok || key.ForceNonLiteral {
		return ""
	}
	if word := hcl.ExprAsKeyword(key.Wrapped); word != "" {
		return word
	}
	return terraformInputString(key.Wrapped)
}

func terraformInputString(expr hclsyntax.Expression) string {
	if value, ok := hclLiteralString(expr); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return ""
}

func terraformConstraintFact(owner string, expr hclsyntax.Expression, line int) DocFact {
	return DocFact{Entity: owner, Key: "input.constraint", Value: terraformInputString(expr), Line: line}
}
