package iac

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/iacfacts"
	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// How a module call does not fit the module it calls.
const (
	CallUnknownArgument = "unknown-argument"
	CallMissingInput    = "missing-input"
	CallMissingOutput   = "missing-output"
)

// Why a module call was not judged, beside the Gap reasons of an interface.
const (
	CallRemoteSource    = "remote-source"
	CallComputedSource  = "computed-source"
	CallOutsideTree     = "outside-tree"
	CallNoModule        = "no-module"
	CallUnreadFolder    = "unread-folder"
	CallDuplicateModule = "duplicate-name"
	CallWholeModuleRead = "whole-module-read"
	CallOldNotRead      = "old-not-read"
)

// ModuleCallMisfit is a local module call, or a read of its output, that the module no longer fits. Name is the
// argument, input or output.
type ModuleCallMisfit struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Module string `json:"module"`
	Class  string `json:"class"`
	Name   string `json:"name"`
}

// ModuleCallUnknown is a call, or a whole file when Module is empty, that was not judged.
type ModuleCallUnknown struct {
	Path   string `json:"path"`
	Line   int    `json:"line,omitempty"`
	Module string `json:"module,omitempty"`
	Reason string `json:"reason"`
}

// ModuleCallSkip is a path of one tree, "old" or "new", that was not read.
type ModuleCallSkip struct {
	Tree    string
	Path    string
	Reason  string
	Subtree bool
}

// ModuleCallReport lists the misfits the new tree has and the old one did not. It is complete when Skipped is empty.
type ModuleCallReport struct {
	Complete  bool
	Rows      []ModuleCallMisfit
	Unknown   []ModuleCallUnknown
	Skipped   []ModuleCallSkip
	FilesRead int
}

// ModuleCallLimits bounds the read of each tree. A zero field is not bounded here; MaxFileBytes and the module
// limits of ReadModuleInterface always hold.
type ModuleCallLimits struct {
	MaxEntries, MaxFiles   int
	MaxBytes, MaxFileBytes int64
	Timeout                time.Duration
}

// ReadModuleCallMisfits reads the module blocks and module output reads of both trees and compares each local call
// with the interface of the folder it names. It does not walk .git or .terraform folders.
func ReadModuleCallMisfits(ctx context.Context, oldTree, newTree fs.FS, limits ModuleCallLimits) ModuleCallReport {
	if ctx == nil {
		ctx = context.Background()
	}
	if limits.Timeout <= 0 {
		limits.Timeout = time.Minute
	}
	got, _, err := readlimit.Run(ctx, &abandoned, limits.Timeout, func() (ModuleCallReport, error) {
		ctx, cancel := context.WithTimeout(ctx, limits.Timeout)
		defer cancel()
		return moduleCallMisfits(ctx, oldTree, newTree, limits), nil
	})
	var panicked *readlimit.PanicError
	switch {
	case errors.As(err, &panicked):
		return refusedCalls("unreadable")
	case err != nil || got.Rows == nil:
		return refusedCalls("time-limit")
	}
	return got
}

func refusedCalls(reason string) ModuleCallReport {
	return ModuleCallReport{Rows: []ModuleCallMisfit{}, Unknown: []ModuleCallUnknown{}, Skipped: []ModuleCallSkip{{Tree: "new", Path: ".", Reason: reason, Subtree: true}}}
}

type callKey struct{ path, module, class, name string }

type callSite struct{ dir, module string }

// moduleBlock is one module block: where it is and what it passes. source is empty when unread names why.
type moduleBlock struct {
	path   string
	line   int
	source string
	unread string
	args   map[string]int
}

// outputRead is one reference to a module. output is empty when the whole module is read.
type outputRead struct {
	path, module, output string
	line                 int
}

// callTree is what one tree holds for the comparison.
type callTree struct {
	ctx        context.Context
	fsys       fs.FS
	name       string
	limits     ModuleCallLimits
	report     *ModuleCallReport
	files      int
	bytes      int64
	interfaces map[string]*ModuleInterface
	// misfits maps each misfit to its first line. unsure holds the calls that were not judged.
	misfits map[callKey]int
	unsure  map[callSite]ModuleCallUnknown
	// outputs holds the output names of the folder each judged call names.
	outputs map[callSite][]string
	// gaps holds the folders whose own calls could not all be read.
	gaps  map[string]string
	notes []ModuleCallUnknown
	reads map[string][]outputRead
}

func moduleCallMisfits(ctx context.Context, oldTree, newTree fs.FS, limits ModuleCallLimits) ModuleCallReport {
	report := ModuleCallReport{Rows: []ModuleCallMisfit{}, Unknown: []ModuleCallUnknown{}, Skipped: []ModuleCallSkip{}}
	old := readCallTree(ctx, oldTree, "old", limits, &report)
	head := readCallTree(ctx, newTree, "new", limits, &report)
	report.Unknown = append(report.Unknown, head.notes...)
	for _, u := range head.unsure {
		report.Unknown = append(report.Unknown, u)
	}
	for key, line := range head.misfits {
		if _, was := old.misfits[key]; was {
			continue
		}
		site := callSite{path.Dir(key.path), key.module}
		if _, unsure := old.unsure[site]; unsure || old.gaps[site.dir] != "" || old.unwalked(site.dir) {
			report.Unknown = append(report.Unknown, ModuleCallUnknown{Path: key.path, Line: line, Module: key.module, Reason: CallOldNotRead})
			continue
		}
		report.Rows = append(report.Rows, ModuleCallMisfit{Path: key.path, Line: line, Module: key.module, Class: key.class, Name: key.name})
	}
	// A module passed on whole may be read for an output that is gone.
	for site, now := range head.outputs {
		lost := slices.ContainsFunc(old.outputs[site], func(name string) bool { return !slices.Contains(now, name) })
		if !lost {
			continue
		}
		for _, read := range head.reads[site.dir] {
			if read.module == site.module && read.output == "" {
				report.Unknown = append(report.Unknown, ModuleCallUnknown{Path: read.path, Line: read.line, Module: site.module, Reason: CallWholeModuleRead})
			}
		}
	}
	slices.SortFunc(report.Rows, func(a, b ModuleCallMisfit) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Module, b.Module), cmp.Compare(a.Class, b.Class), cmp.Compare(a.Name, b.Name))
	})
	slices.SortFunc(report.Unknown, func(a, b ModuleCallUnknown) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Module, b.Module), cmp.Compare(a.Reason, b.Reason))
	})
	report.Unknown = slices.Compact(report.Unknown)
	slices.SortFunc(report.Skipped, func(a, b ModuleCallSkip) int {
		return cmp.Or(cmp.Compare(a.Tree, b.Tree), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	report.Skipped = slices.Compact(report.Skipped)
	report.Complete = len(report.Skipped) == 0
	return report
}

func (t *callTree) skip(name, reason string, subtree bool) {
	t.report.Skipped = append(t.report.Skipped, ModuleCallSkip{Tree: t.name, Path: name, Reason: reason, Subtree: subtree})
}

// unwalked reports whether a skip may hide a file of the folder dir.
func (t *callTree) unwalked(dir string) bool {
	return slices.ContainsFunc(t.report.Skipped, func(s ModuleCallSkip) bool {
		if s.Tree != t.name {
			return false
		}
		return path.Dir(s.Path) == dir && !s.Subtree || s.Subtree && (s.Path == "." || s.Path == dir || strings.HasPrefix(dir, s.Path+"/"))
	})
}

func readCallTree(ctx context.Context, fsys fs.FS, name string, limits ModuleCallLimits, report *ModuleCallReport) *callTree {
	t := &callTree{
		ctx: ctx, fsys: fsys, name: name, limits: limits, report: report,
		interfaces: map[string]*ModuleInterface{}, misfits: map[callKey]int{}, unsure: map[callSite]ModuleCallUnknown{},
		outputs: map[callSite][]string{}, gaps: map[string]string{}, reads: map[string][]outputRead{},
	}
	if fsys == nil {
		t.skip(".", "unreadable", true)
		return t
	}
	dirs, entries := []string{}, 0
	// The callback records every error and goes on, so WalkDir returns none.
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			t.skip(".", "time-limit", true)
			return fs.SkipAll
		case err != nil:
			t.skip(p, "unreadable", true)
			return nil
		}
		if entries++; limits.MaxEntries > 0 && entries > limits.MaxEntries {
			t.skip(".", "inventory-limit", true)
			return fs.SkipAll
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == ".terraform" {
				return fs.SkipDir
			}
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Sort(dirs)
	for _, dir := range dirs {
		t.readDir(dir)
	}
	return t
}

func (t *callTree) readDir(dir string) {
	entries, err := fs.ReadDir(t.fsys, dir)
	if err != nil {
		t.skip(dir, "unreadable", true)
		return
	}
	names, links := interfaceFiles(entries)
	blocks := map[string]*moduleBlock{}
	for _, n := range names {
		p := path.Join(dir, n)
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(n, ".json"), ".tf"), ".tofu")
		gap := ""
		switch {
		case stem == "override" || strings.HasSuffix(stem, "_override"):
			gap = GapOverrideFile
		case strings.HasSuffix(n, ".json"):
			gap = GapJSONFile
		}
		if gap != "" {
			t.gaps[dir] = gap
			t.notes = append(t.notes, ModuleCallUnknown{Path: p, Reason: gap})
			continue
		}
		if reason := t.readFile(dir, p, links[n], blocks); reason != "" {
			t.gaps[dir] = reason
			t.skip(p, reason, false)
		}
	}
	t.judge(dir, blocks)
}

// readFile adds the module blocks and module reads of one file, and says why it was not wholly read.
func (t *callTree) readFile(dir, p string, link bool, blocks map[string]*moduleBlock) string {
	if t.ctx.Err() != nil {
		return "time-limit"
	}
	if t.limits.MaxFiles > 0 && t.files >= t.limits.MaxFiles {
		return "file-limit"
	}
	src, err := readRegular(t.fsys, p, link)
	switch {
	case err != nil:
		return "unreadable"
	case src == nil:
		return GapNotRegular
	case len(src) > MaxFileBytes || t.limits.MaxFileBytes > 0 && int64(len(src)) > t.limits.MaxFileBytes:
		return "byte-limit"
	}
	if t.bytes += int64(len(src)); t.limits.MaxBytes > 0 && t.bytes > t.limits.MaxBytes {
		return "byte-limit"
	}
	t.files++
	// The resource reader holds the size, nesting and token bounds: a file it accepts is safe to parse here.
	set, err := iacfacts.ReadTerraformFile(p, src)
	if err != nil {
		return "parse-refused"
	}
	f, diags := hclsyntax.ParseConfig(src, p, hcl.InitialPos)
	if f == nil {
		return GapSyntaxError
	}
	body, ok := f.Body.(*hclsyntax.Body)
	if !ok {
		return GapSyntaxError
	}
	t.report.FilesRead++
	for _, b := range body.Blocks {
		if b.Type != "module" || len(b.Labels) != 1 {
			continue
		}
		name := b.Labels[0]
		if blocks[name] != nil {
			blocks[name].unread = CallDuplicateModule
			continue
		}
		blocks[name] = readModuleBlock(p, b)
	}
	t.readRefs(dir, p, body)
	if set.SyntaxErrors > 0 || diags.HasErrors() {
		return GapSyntaxError
	}
	return ""
}

func readModuleBlock(p string, b *hclsyntax.Block) *moduleBlock {
	m := &moduleBlock{path: p, line: b.TypeRange.Start.Line, args: map[string]int{}}
	for name, a := range b.Body.Attributes {
		switch name {
		case "source", "version", "count", "for_each", "providers", "depends_on":
		default:
			m.args[name] = a.NameRange.Start.Line
		}
	}
	source := ""
	if a := b.Body.Attributes["source"]; a != nil {
		if v, diags := a.Expr.Value(nil); !diags.HasErrors() && v.IsKnown() && !v.IsNull() && v.Type() == cty.String {
			source = v.AsString()
		}
	}
	switch {
	case source == "":
		m.unread = CallComputedSource
	case !strings.HasPrefix(source, "./") && !strings.HasPrefix(source, "../"):
		m.unread = CallRemoteSource
	default:
		m.source = source
	}
	return m
}

// readRefs records every reference to a module in a body. The addresses of moved, import and removed blocks and of
// depends_on read no output.
func (t *callTree) readRefs(dir, p string, body *hclsyntax.Body) {
	used := map[*hclsyntax.ScopeTraversalExpr]bool{}
	add := func(module, output string, line int) {
		t.reads[dir] = append(t.reads[dir], outputRead{path: p, module: module, output: output, line: line})
	}
	visit := func(node hclsyntax.Node) hcl.Diagnostics {
		switch e := node.(type) {
		case *hclsyntax.RelativeTraversalExpr:
			if root, name := moduleRoot(e.Source); root != nil {
				if output := firstAttr(e.Traversal); output != "" {
					used[root] = true
					add(name, output, e.SrcRange.Start.Line)
				}
			}
		case *hclsyntax.SplatExpr:
			each := e.Each
			for {
				index, ok := each.(*hclsyntax.IndexExpr)
				if !ok {
					break
				}
				each = index.Collection
			}
			rel, ok := each.(*hclsyntax.RelativeTraversalExpr)
			if root, name := moduleRoot(e.Source); ok && root != nil {
				if output := firstAttr(rel.Traversal); output != "" {
					used[root] = true
					add(name, output, e.SrcRange.Start.Line)
				}
			}
		case *hclsyntax.ScopeTraversalExpr:
			if used[e] || e.Traversal.RootName() != "module" || len(e.Traversal) < 2 {
				return nil
			}
			if name, ok := e.Traversal[1].(hcl.TraverseAttr); ok {
				add(name.Name, firstAttr(e.Traversal[2:]), e.SrcRange.Start.Line)
			}
		}
		return nil
	}
	var walk func(*hclsyntax.Body, string)
	walk = func(body *hclsyntax.Body, top string) {
		for name, a := range body.Attributes {
			address := (top == "moved" || top == "import" || top == "removed") && (name == "from" || name == "to")
			if name != "depends_on" && !address {
				hclsyntax.VisitAll(a.Expr, visit)
			}
		}
		for _, b := range body.Blocks {
			walk(b.Body, cmp.Or(top, b.Type))
		}
	}
	walk(body, "")
}

// moduleRoot gives the module.NAME an expression indexes, with its name.
func moduleRoot(e hclsyntax.Expression) (*hclsyntax.ScopeTraversalExpr, string) {
	for {
		index, ok := e.(*hclsyntax.IndexExpr)
		if !ok {
			break
		}
		e = index.Collection
	}
	root, ok := e.(*hclsyntax.ScopeTraversalExpr)
	if !ok || root.Traversal.RootName() != "module" || len(root.Traversal) < 2 || firstAttr(root.Traversal[2:]) != "" {
		return nil, ""
	}
	name, ok := root.Traversal[1].(hcl.TraverseAttr)
	if !ok {
		return nil, ""
	}
	return root, name.Name
}

// firstAttr is the first name a traversal reads past its indexes, or empty.
func firstAttr(steps hcl.Traversal) string {
	for _, step := range steps {
		if a, ok := step.(hcl.TraverseAttr); ok {
			return a.Name
		}
	}
	return ""
}

// interfaceOf reads a called folder once. It gives the reason when the interface cannot judge a call.
func (t *callTree) interfaceOf(dir string) (*ModuleInterface, string) {
	got, seen := t.interfaces[dir]
	if !seen {
		var err error
		got, err = ReadModuleInterface(t.ctx, t.fsys, dir)
		switch {
		case errors.Is(err, ErrNoModule), errors.Is(err, fs.ErrNotExist):
			got = &ModuleInterface{Partial: []InterfaceGap{{Path: dir, Reason: CallNoModule}}}
		case err != nil:
			got = &ModuleInterface{Partial: []InterfaceGap{{Path: dir, Reason: CallUnreadFolder}}}
		}
		t.interfaces[dir] = got
	}
	if len(got.Partial) > 0 {
		return nil, got.Partial[0].Reason
	}
	return got, ""
}

func (t *callTree) judge(dir string, blocks map[string]*moduleBlock) {
	for name, m := range blocks {
		site := callSite{dir, name}
		unsure := func(reason string) {
			t.unsure[site] = ModuleCallUnknown{Path: m.path, Line: m.line, Module: name, Reason: reason}
		}
		if reason := cmp.Or(t.gaps[dir], m.unread); reason != "" {
			unsure(reason)
			continue
		}
		target := path.Join(dir, m.source)
		if !fs.ValidPath(target) {
			unsure(CallOutsideTree)
			continue
		}
		module, reason := t.interfaceOf(target)
		if reason != "" {
			unsure(reason)
			continue
		}
		misfit := func(file string, line int, class, what string) {
			key := callKey{file, name, class, what}
			if was, ok := t.misfits[key]; !ok || line < was {
				t.misfits[key] = line
			}
		}
		inputs := map[string]bool{}
		for _, in := range module.Inputs {
			inputs[in.Name] = true
			if _, passed := m.args[in.Name]; in.Required && !passed {
				misfit(m.path, m.line, CallMissingInput, in.Name)
			}
		}
		for arg, line := range m.args {
			if !inputs[arg] {
				misfit(m.path, line, CallUnknownArgument, arg)
			}
		}
		outputs := []string{}
		for _, out := range module.Outputs {
			outputs = append(outputs, out.Name)
		}
		t.outputs[site] = outputs
		for _, read := range t.reads[dir] {
			if read.module == name && read.output != "" && !slices.Contains(outputs, read.output) {
				misfit(read.path, read.line, CallMissingOutput, read.output)
			}
		}
	}
}
