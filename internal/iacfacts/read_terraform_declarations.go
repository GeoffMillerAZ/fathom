package iacfacts

import (
	"sort"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// TerraformDeclaration is a source block outside the resource list.
type TerraformDeclaration struct {
	Kind, Name string
	Span       Span
	Attrs      []Attr
}

// WithTerraformDeclarations includes declaration data on the standalone
// resource read. Product reads keep their existing resource-only result.
func WithTerraformDeclarations() Option {
	return func(c *config) { c.terraformDeclarations = true }
}

func refuseTerraformOverride(o *ReadObservation) {
	o.Complete = false
	o.Unknowns = append(o.Unknowns, UnknownReason{
		Code: UnknownUnsupportedForm, Span: Span{File: o.Path}, DecidableBy: []DecidableBy{DecidePlan},
	})
}

func (r *tfReader) readTerraformBlocks(set *ResourceSet, body *hclsyntax.Body) error {
	reader := newTFReader(config{}, r.env)
	reader.file, reader.pf = r.file, r.pf
	reader.attrs, reader.pathBytes = r.attrs, r.pathBytes
	reader.nodes, reader.varBytes = r.nodes, r.varBytes
	appendBlock := func(block *hclsyntax.Block, name string) {
		decl := TerraformDeclaration{Kind: block.Type, Name: name, Span: spanOf(block.Range())}
		reader.walkBody(block.Body, "", &tfWalk{file: r.file}, nil, 0, &decl.Attrs)
		sort.SliceStable(decl.Attrs, func(i, j int) bool {
			a, b := decl.Attrs[i], decl.Attrs[j]
			if a.Path != b.Path {
				return a.Path < b.Path
			}
			return a.Span.less(b.Span)
		})
		set.Declarations = append(set.Declarations, decl)
	}
	for _, block := range body.Blocks {
		switch block.Type {
		case "variable", "output":
			if len(block.Labels) == 1 {
				appendBlock(block, block.Labels[0])
			}
		case "locals", "moved", "removed", "import":
			if len(block.Labels) == 0 {
				appendBlock(block, "")
			}
		case "terraform":
			for _, nested := range block.Body.Blocks {
				if nested.Type == "required_providers" && len(nested.Labels) == 0 {
					appendBlock(nested, "")
				}
			}
		}
		if reader.err != nil {
			return reader.err
		}
	}
	r.attrs, r.pathBytes = reader.attrs, reader.pathBytes
	r.nodes, r.varBytes = reader.nodes, reader.varBytes
	return nil
}
