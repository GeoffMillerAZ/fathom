package iac

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// InterfaceClass says what a change between two versions of a module does to a caller of the older one.
type InterfaceClass string

// The values of an InterfaceClass. Unknown means the answer depends on what the caller passes or reads, or on
// something that was not read.
const (
	InterfaceCompatible InterfaceClass = "compatible"
	InterfaceUnknown    InterfaceClass = "unknown"
	InterfaceBreaking   InterfaceClass = "breaking"
)

// InterfaceChange is one change to one input, output, or provider or Terraform version requirement. Path and Line are the declaration in the newer version,
// or in the older one for a removal.
type InterfaceChange struct {
	Kind   string         `json:"kind"`
	Name   string         `json:"name"`
	Change string         `json:"change"`
	Class  InterfaceClass `json:"class"`
	Path   string         `json:"path"`
	Line   int            `json:"line"`
}

// InterfaceDiff compares two versions of a module. Class is the worst class of its changes, breaking over unknown
// over compatible. When either interface is partial, Class and every change are unknown. Changes are sorted by
// kind, name and change.
type InterfaceDiff struct {
	Class       InterfaceClass    `json:"class"`
	Changes     []InterfaceChange `json:"changes"`
	BasePartial []InterfaceGap    `json:"base_partial"`
	Partial     []InterfaceGap    `json:"partial"`
}

// inputShape is what ReadModuleInterface holds to compare two versions of a variable block: digests of its type
// constraint and validation conditions, never their text. It is empty on a value the reader did not build.
type inputShape struct {
	typ, validation string
	ephemeral       Flag
}

// exprDigest hashes the tokens of the expressions, sorted, without comments or line breaks.
func exprDigest(src []byte, attrs ...*hclsyntax.Attribute) string {
	texts := []string{}
	for _, a := range attrs {
		if a == nil {
			continue
		}
		r := a.Expr.Range()
		tokens, _ := hclsyntax.LexExpression(src[r.Start.Byte:r.End.Byte], r.Filename, hcl.InitialPos)
		var b strings.Builder
		for _, t := range tokens {
			if t.Type != hclsyntax.TokenComment && t.Type != hclsyntax.TokenNewline {
				b.Write(t.Bytes)
				b.WriteByte(0)
			}
		}
		texts = append(texts, b.String())
	}
	slices.Sort(texts)
	sum := sha256.Sum256([]byte(strings.Join(texts, "\x01")))
	return hex.EncodeToString(sum[:])
}

func shapeOf(src []byte, b *hclsyntax.Block) inputShape {
	var conditions []*hclsyntax.Attribute
	for _, inner := range b.Body.Blocks {
		if inner.Type == "validation" {
			conditions = append(conditions, inner.Body.Attributes["condition"])
		}
	}
	return inputShape{
		typ:        exprDigest(src, b.Body.Attributes["type"]),
		validation: exprDigest(src, conditions...),
		ephemeral:  flagOf(b.Body.Attributes["ephemeral"], FlagFalse),
	}
}

// shadowGaps names the files where Terraform and OpenTofu load different configuration: a .tofu file and the .tf
// file of the same name it shadows, or a .tofu file that took the place of a .tf file of the older version.
func (m *ModuleInterface) shadowGaps(older *ModuleInterface) []InterfaceGap {
	out := []InterfaceGap{}
	for _, stem := range slices.Sorted(maps.Keys(m.tofu)) {
		files := []string{}
		switch {
		case m.tf[stem]:
			files = []string{stem + ".tf", stem + ".tofu"}
		case older != nil && older.tf[stem]:
			files = []string{stem + ".tofu"}
		}
		for _, n := range files {
			out = append(out, InterfaceGap{Path: path.Join(m.dir, n), Reason: GapTofuShadows})
		}
	}
	return out
}

// DiffModuleInterface says whether the change from base to head breaks a caller of base. It compares the variable
// and output blocks, provider blocks by name, configuration_aliases, required_providers and required_version. A nil interface reads unknown.
func DiffModuleInterface(base, head *ModuleInterface) *InterfaceDiff {
	d := &InterfaceDiff{Class: InterfaceCompatible, Changes: []InterfaceChange{}, BasePartial: []InterfaceGap{}, Partial: []InterfaceGap{}}
	if base == nil || head == nil {
		d.Class = InterfaceUnknown
		return d
	}
	d.BasePartial = append(d.BasePartial, base.Partial...)
	d.Partial = append(d.Partial, head.Partial...)
	d.BasePartial = append(d.BasePartial, base.shadowGaps(nil)...)
	d.Partial = append(d.Partial, head.shadowGaps(base)...)
	diffInputs(d, base.Inputs, head.Inputs)
	diffOutputs(d, base.Outputs, head.Outputs)
	diffNeeds(d, base.needs, head.needs)
	partial := len(d.BasePartial)+len(d.Partial) > 0
	if partial {
		d.Class = InterfaceUnknown
	}
	for i := range d.Changes {
		switch c := &d.Changes[i]; {
		case partial:
			c.Class = InterfaceUnknown
		case c.Class == InterfaceBreaking:
			d.Class = InterfaceBreaking
		case c.Class == InterfaceUnknown && d.Class == InterfaceCompatible:
			d.Class = InterfaceUnknown
		}
	}
	slices.SortFunc(d.Changes, func(a, b InterfaceChange) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Change, b.Change))
	})
	return d
}

func diffInputs(d *InterfaceDiff, base, head []ModuleInput) {
	old := map[string]ModuleInput{}
	for _, in := range base {
		old[in.Name] = in
	}
	for _, in := range head {
		add := func(change string, class InterfaceClass) {
			d.Changes = append(d.Changes, InterfaceChange{"input", in.Name, change, class, in.Path, in.Line})
		}
		was, ok := old[in.Name]
		delete(old, in.Name)
		switch {
		case !ok && in.Required:
			add("added-required", InterfaceBreaking)
		case !ok:
			add("added-optional", InterfaceCompatible)
		}
		if !ok {
			continue
		}
		switch {
		case in.Required && !was.Required:
			add("default-removed", InterfaceBreaking)
		case !in.Required && was.Required:
			add("default-added", InterfaceCompatible)
		}
		if in.Sensitive != was.Sensitive {
			add("sensitive-changed", InterfaceCompatible)
		}
		if in.Nullable != was.Nullable || in.Nullable == FlagUnknown {
			add("nullable-changed", InterfaceUnknown)
		}
		if in.shape.typ == "" || was.shape.typ == "" {
			add("not-compared", InterfaceUnknown)
			continue
		}
		if in.shape.typ != was.shape.typ {
			add("type-changed", InterfaceUnknown)
		}
		if in.shape.validation != was.shape.validation {
			add("validation-changed", InterfaceUnknown)
		}
		if in.shape.ephemeral != was.shape.ephemeral || in.shape.ephemeral == FlagUnknown {
			add("ephemeral-changed", InterfaceUnknown)
		}
	}
	for _, in := range old {
		d.Changes = append(d.Changes, InterfaceChange{"input", in.Name, "removed", InterfaceBreaking, in.Path, in.Line})
	}
}

func diffOutputs(d *InterfaceDiff, base, head []ModuleOutput) {
	old := map[string]ModuleOutput{}
	for _, out := range base {
		old[out.Name] = out
	}
	for _, out := range head {
		add := func(change string, class InterfaceClass) {
			d.Changes = append(d.Changes, InterfaceChange{"output", out.Name, change, class, out.Path, out.Line})
		}
		was, ok := old[out.Name]
		delete(old, out.Name)
		if !ok {
			add("added", InterfaceCompatible)
			continue
		}
		if out.Sensitive != was.Sensitive || out.Sensitive == FlagUnknown {
			add("sensitive-changed", InterfaceUnknown)
		}
		switch {
		case out.ephemeral == "" || was.ephemeral == "":
			add("not-compared", InterfaceUnknown)
		case out.ephemeral != was.ephemeral || out.ephemeral == FlagUnknown:
			add("ephemeral-changed", InterfaceUnknown)
		}
	}
	for _, out := range old {
		d.Changes = append(d.Changes, InterfaceChange{"output", out.Name, "removed", InterfaceBreaking, out.Path, out.Line})
	}
}

// diffNeeds reads a new configuration alias as breaking: every caller must pass it. Any other difference depends on
// the caller, so it reads unknown.
func diffNeeds(d *InterfaceDiff, base, head map[needKey]need) {
	add := func(k needKey, n need, change string, class InterfaceClass) {
		d.Changes = append(d.Changes, InterfaceChange{k.kind, k.name, change, class, n.path, n.line})
	}
	for k, n := range head {
		switch was, ok := base[k]; {
		case !ok && k.kind == kindAlias:
			add(k, n, "added", InterfaceBreaking)
		case !ok:
			add(k, n, "added", InterfaceUnknown)
		case !slices.Equal(n.digests, was.digests) && k.kind != kindProviderBlock:
			add(k, n, "changed", InterfaceUnknown)
		}
	}
	for k, n := range base {
		if _, ok := head[k]; !ok {
			add(k, n, "removed", InterfaceUnknown)
		}
	}
}
