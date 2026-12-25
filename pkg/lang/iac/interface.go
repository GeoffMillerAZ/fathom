package iac

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"runtime"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/iacfacts"
	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// Flag is a boolean a module declares: "true", "false", or "unknown" when it is written as an expression.
type Flag string

// The values of a Flag.
const (
	FlagTrue    Flag = "true"
	FlagFalse   Flag = "false"
	FlagUnknown Flag = "unknown"
)

// Why a module interface is partial.
const (
	GapOverrideFile   = "override-file"
	GapJSONFile       = "json-syntax"
	GapSyntaxError    = "syntax-error"
	GapNotRegular     = "not-regular"
	GapDuplicateName  = "duplicate-name"
	GapMalformedBlock = "malformed-block"
	// GapTofuShadows is a comparison's gap, never a read's: OpenTofu loads a .tofu file where Terraform loads the .tf
	// file of the same name.
	GapTofuShadows = "tofu-shadows-tf"
)

// ModuleInput is one variable block. No default value is held, only whether there is none.
type ModuleInput struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Line int    `json:"line"`
	// Type is the outer word of the type constraint: string, number, bool, list, set, map, object, tuple or any,
	// unset when there is none, unknown when it is none of those.
	Type      string `json:"type"`
	Required  bool   `json:"required"`
	Sensitive Flag   `json:"sensitive"`
	Nullable  Flag   `json:"nullable"`
	shape     inputShape
}

// ModuleOutput is one output block.
type ModuleOutput struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Sensitive Flag   `json:"sensitive"`
	ephemeral Flag
}

// InterfaceGap names a file that leaves the interface partial.
type InterfaceGap struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// ModuleInterface is what a module asks for and gives back. Inputs and Outputs are sorted by name. When Partial
// holds anything, a declaration may be missing or differ.
type ModuleInterface struct {
	Inputs  []ModuleInput  `json:"inputs"`
	Outputs []ModuleOutput `json:"outputs"`
	Partial []InterfaceGap `json:"partial"`
	// needs holds what the module asks of a caller's providers and of Terraform itself, for DiffModuleInterface.
	needs map[needKey]need
	// tf and tofu hold the names, without their suffix, of the directory's .tf and .tofu files.
	tf, tofu map[string]bool
	dir      string
}

// ErrNoModule is returned for a directory that holds no Terraform or OpenTofu configuration file.
var ErrNoModule = errors.New("iac: the directory holds no Terraform or OpenTofu file")

// ReadModuleInterface reads the variable and output blocks of one module directory of fsys. It follows
// ReadModule's file rules, limits, deadline, busy and context rules. Override and JSON syntax files are not read:
// they are named in Partial, as is a file with a syntax error, whose readable blocks are still listed.
func ReadModuleInterface(ctx context.Context, fsys fs.FS, dir string, opts ...Option) (*ModuleInterface, error) {
	c, err := newConfig(opts)
	if err != nil {
		return nil, err
	}
	if fsys == nil {
		return nil, errors.New("iac: fsys is nil")
	}
	if !fs.ValidPath(dir) {
		return nil, fmt.Errorf("iac: dir %q is not a valid fs path (slash-separated, no .. or leading slash; \".\" is the root)", dir)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if abandoned.Saturated(runtime.GOMAXPROCS(0)) {
		return nil, ErrBusy
	}
	got, out, err := readlimit.Run(ctx, &abandoned, c.deadline, func() (*ModuleInterface, error) {
		return readInterface(fsys, dir)
	})
	switch out {
	case readlimit.DeadlineExceeded:
		return nil, ErrDeadline
	case readlimit.Canceled:
		return nil, err
	}
	var pe *readlimit.PanicError
	if errors.As(err, &pe) {
		return nil, errors.New("iac: the reader failed on this input") // the panic's text may hold source text
	}
	if err != nil {
		return nil, err
	}
	return got, nil
}

// interfaceFiles lists the configuration files of a directory as ReadModule does.
func interfaceFiles(entries []fs.DirEntry) (names []string, links map[string]bool) {
	have, links := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		n, t := e.Name(), e.Type()
		if !t.IsRegular() && t&fs.ModeSymlink == 0 {
			continue
		}
		if strings.HasPrefix(n, ".") || strings.HasSuffix(n, "~") || (strings.HasPrefix(n, "#") && strings.HasSuffix(n, "#")) {
			continue
		}
		have[n], links[n] = true, t&fs.ModeSymlink != 0
	}
	for n := range have {
		if stem, ok := strings.CutSuffix(n, ".tf"); ok && have[stem+".tofu"] {
			continue
		}
		if stem, ok := strings.CutSuffix(n, ".tf.json"); ok && have[stem+".tofu.json"] {
			continue
		}
		switch {
		case strings.HasSuffix(n, ".tf"), strings.HasSuffix(n, ".tofu"), strings.HasSuffix(n, ".tf.json"), strings.HasSuffix(n, ".tofu.json"):
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return names, links
}

func readInterface(fsys fs.FS, dir string) (*ModuleInterface, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("iac: read module directory: %w", err)
	}
	names, links := interfaceFiles(entries)
	if len(names) == 0 {
		return nil, ErrNoModule
	}
	if len(names) > iacfacts.MaxModuleFiles {
		return nil, fmt.Errorf("%w: %s: %d files, over %d", ErrLimit, dir, len(names), iacfacts.MaxModuleFiles)
	}
	got := &ModuleInterface{Inputs: []ModuleInput{}, Outputs: []ModuleOutput{}, Partial: []InterfaceGap{}, needs: map[needKey]need{}, dir: dir, tf: map[string]bool{}, tofu: map[string]bool{}}
	for _, e := range entries {
		if stem, ok := strings.CutSuffix(e.Name(), ".tf"); ok {
			got.tf[stem] = true
		}
		if stem, ok := strings.CutSuffix(e.Name(), ".tofu"); ok && slices.Contains(names, e.Name()) {
			got.tofu[stem] = true
		}
	}
	seen := map[string]bool{}
	total := 0
	for _, n := range names {
		p := path.Join(dir, n)
		gap := func(reason string) { got.Partial = append(got.Partial, InterfaceGap{Path: p, Reason: reason}) }
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(n, ".json"), ".tf"), ".tofu")
		switch {
		case stem == "override" || strings.HasSuffix(stem, "_override"):
			gap(GapOverrideFile)
			continue
		case strings.HasSuffix(n, ".json"):
			gap(GapJSONFile)
			continue
		}
		src, err := readRegular(fsys, p, links[n])
		if err != nil {
			return nil, err
		}
		if src == nil {
			gap(GapNotRegular)
			continue
		}
		if total += len(src); total > iacfacts.MaxModuleBytes {
			return nil, fmt.Errorf("%w: %s: module is over %d bytes", ErrLimit, dir, iacfacts.MaxModuleBytes)
		}
		// The resource reader holds the size, nesting and token bounds: a file it accepts is safe to parse here.
		set, err := iacfacts.ReadTerraformFile(p, src)
		if err != nil {
			return nil, err
		}
		if set.SyntaxErrors > 0 {
			gap(GapSyntaxError)
		}
		f, _ := hclsyntax.ParseConfig(src, p, hcl.InitialPos)
		if f == nil {
			continue
		}
		body, ok := f.Body.(*hclsyntax.Body)
		if !ok {
			continue
		}
		for _, b := range body.Blocks {
			if b.Type == "terraform" {
				got.readRequirements(src, p, b)
				continue
			}
			if b.Type != "variable" && b.Type != "output" && b.Type != "provider" {
				continue
			}
			if len(b.Labels) != 1 {
				gap(GapMalformedBlock)
				continue
			}
			name, line := b.Labels[0], b.TypeRange.Start.Line
			if b.Type == "provider" {
				got.readProvider(p, b)
				continue
			}
			if key := b.Type + "." + name; seen[key] {
				gap(GapDuplicateName)
				continue
			} else {
				seen[key] = true
			}
			attrs := b.Body.Attributes
			if b.Type == "output" {
				got.Outputs = append(got.Outputs, ModuleOutput{Name: name, Path: p, Line: line, Sensitive: flagOf(attrs["sensitive"], FlagFalse), ephemeral: flagOf(attrs["ephemeral"], FlagFalse)})
				continue
			}
			got.Inputs = append(got.Inputs, ModuleInput{
				Name: name, Path: p, Line: line, Type: typeKind(attrs["type"]), Required: attrs["default"] == nil,
				Sensitive: flagOf(attrs["sensitive"], FlagFalse), Nullable: flagOf(attrs["nullable"], FlagTrue),
				shape: shapeOf(src, b),
			})
		}
	}
	slices.SortFunc(got.Inputs, func(a, b ModuleInput) int { return cmp.Compare(a.Name, b.Name) })
	slices.SortFunc(got.Outputs, func(a, b ModuleOutput) int { return cmp.Compare(a.Name, b.Name) })
	slices.SortFunc(got.Partial, func(a, b InterfaceGap) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	got.Partial = slices.Compact(got.Partial)
	return got, nil
}

// The kinds of a need, as InterfaceChange.Kind names them.
const (
	kindAlias            = "configuration-alias"
	kindProviderBlock    = "provider-block"
	kindRequiredProvider = "required-provider"
	kindRequiredVersion  = "required-version"
)

type needKey struct{ kind, name string }

// need is where something is first declared, with sorted digests of its constraints, never their text.
type need struct {
	path    string
	line    int
	digests []string
}

func (m *ModuleInterface) addNeed(kind, name, path string, line int, digest string) {
	k := needKey{kind, name}
	n, ok := m.needs[k]
	if !ok {
		n = need{path: path, line: line}
	}
	n.digests = append(n.digests, digest)
	slices.Sort(n.digests)
	m.needs[k] = n
}

func (m *ModuleInterface) readProvider(p string, b *hclsyntax.Block) {
	name := b.Labels[0]
	if a := b.Body.Attributes["alias"]; a != nil {
		if v, diags := a.Expr.Value(nil); !diags.HasErrors() && v.Type() == cty.String && v.IsKnown() && !v.IsNull() {
			name += "." + v.AsString()
		}
	}
	m.addNeed(kindProviderBlock, name, p, b.TypeRange.Start.Line, "")
}

// readRequirements reads required_version and required_providers of one terraform block.
func (m *ModuleInterface) readRequirements(src []byte, p string, b *hclsyntax.Block) {
	if a := b.Body.Attributes["required_version"]; a != nil {
		m.addNeed(kindRequiredVersion, "terraform", p, a.NameRange.Start.Line, exprDigest(src, a))
	}
	for _, inner := range b.Body.Blocks {
		if inner.Type != "required_providers" {
			continue
		}
		for name, a := range inner.Body.Attributes {
			m.readRequiredProvider(src, p, name, a)
		}
	}
}

// readRequiredProvider records one entry. An object's source, version and other keys are digested one by one, so
// their order does not count. A bare constraint string is the same as an object that holds only a version.
func (m *ModuleInterface) readRequiredProvider(src []byte, p, name string, a *hclsyntax.Attribute) {
	line := a.NameRange.Start.Line
	digest := func(key string, e hcl.Expression) string {
		x, ok := e.(hclsyntax.Expression)
		if !ok {
			return key
		}
		return key + "=" + exprDigest(src, &hclsyntax.Attribute{Expr: x})
	}
	pairs, diags := hcl.ExprMap(a.Expr)
	if diags.HasErrors() {
		m.addNeed(kindRequiredProvider, name, p, line, digest("version", a.Expr))
		return
	}
	parts := []string{}
	for _, kv := range pairs {
		key := hcl.ExprAsKeyword(kv.Key)
		if v, d := kv.Key.Value(nil); key == "" && !d.HasErrors() && v.Type() == cty.String && v.IsKnown() && !v.IsNull() {
			key = v.AsString()
		}
		if key == "configuration_aliases" && m.readAliases(p, kv.Value) {
			continue
		}
		parts = append(parts, digest(key, kv.Value))
	}
	slices.Sort(parts)
	m.addNeed(kindRequiredProvider, name, p, line, strings.Join(parts, "\x00"))
}

// readAliases records a list of provider addresses such as [aws.replica]. It reports false, and records nothing,
// for any other expression.
func (m *ModuleInterface) readAliases(p string, e hcl.Expression) bool {
	items, diags := hcl.ExprList(e)
	if diags.HasErrors() {
		return false
	}
	names := []string{}
	for _, item := range items {
		t, diags := hcl.AbsTraversalForExpr(item)
		if diags.HasErrors() || len(t) != 2 {
			return false
		}
		attr, ok := t[1].(hcl.TraverseAttr)
		if !ok {
			return false
		}
		names = append(names, t.RootName()+"."+attr.Name)
	}
	for i, name := range names {
		m.addNeed(kindAlias, name, p, items[i].Range().Start.Line, "")
	}
	return true
}

// readRegular reads at most one byte past MaxFileBytes. It returns nil bytes and no error for a link that does not
// reach a regular file, which is looked at before it is opened: opening a FIFO blocks.
func readRegular(fsys fs.FS, p string, link bool) ([]byte, error) {
	if link {
		if st, err := fs.Stat(fsys, p); err != nil || !st.Mode().IsRegular() {
			return nil, nil
		}
	}
	f, err := fsys.Open(p)
	if err != nil {
		return nil, fmt.Errorf("iac: open module file: %w", err)
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("iac: read module file: %w", err)
	}
	return src, nil
}

// flagOf reads a literal true or false, bare or quoted. Any other expression is unknown.
func flagOf(a *hclsyntax.Attribute, absent Flag) Flag {
	if a == nil {
		return absent
	}
	switch e := a.Expr.(type) {
	case *hclsyntax.LiteralValueExpr, *hclsyntax.TemplateExpr:
		v, diags := e.Value(nil)
		if diags.HasErrors() || v.IsNull() {
			return FlagUnknown
		}
		switch {
		case v.Type() == cty.Bool && v.True(), v.Type() == cty.String && v.AsString() == "true":
			return FlagTrue
		case v.Type() == cty.Bool, v.Type() == cty.String && v.AsString() == "false":
			return FlagFalse
		}
	}
	return FlagUnknown
}

// typeKind is the outer word of a type constraint, bare, called or in the legacy quoted form.
func typeKind(a *hclsyntax.Attribute) string {
	if a == nil {
		return "unset"
	}
	word := hcl.ExprAsKeyword(a.Expr)
	switch e := a.Expr.(type) {
	case *hclsyntax.FunctionCallExpr:
		switch e.Name {
		case "list", "set", "map", "object", "tuple":
			return e.Name
		}
		return "unknown"
	case *hclsyntax.TemplateExpr:
		if v, diags := e.Value(nil); !diags.HasErrors() && v.Type() == cty.String {
			switch s := v.AsString(); s {
			case "string", "list", "map":
				return s
			}
		}
		return "unknown"
	}
	switch word {
	case "string", "number", "bool", "list", "set", "map", "any":
		return word
	}
	return "unknown"
}
