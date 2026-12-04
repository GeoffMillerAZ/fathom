package deps

// needs.go -- LX-67, the Go part of use case U19 (minimal vendoring): for a
// consumer and a provider inside one module tree, the provider files the
// consumer needs over every build configuration at once, as go mod vendor
// defines it, each with a reason and one shortest chain, and the stoppers
// that keep the set from being proven complete. Design note:
// docs/design/minimal-vendoring-needs-go.md. The Go facts come from the Go
// dependency reader's own union read (go_union.go), unexported: the public
// surface is Needs, its options and its result types. Nothing here runs a
// tool, uses the network or follows a symlink.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// NeedsSchemaVersion is the version of the needs report's JSON shape.
const NeedsSchemaVersion = 1

// DefaultNeedsMaxFiles is the default walk limit (stopper U7 when reached).
const DefaultNeedsMaxFiles = 200000

// The Go reader's fixed bounds, stated in every needs report: no option
// raises them, and a file or directory over one is a reached limit (U7).
const (
	NeedsMaxFileBytes        = maxReadBytes
	NeedsMaxDirectoryEntries = maxPackageEntries
)

// The -on-unknown policies.
const (
	NeedsRefuse = "refuse"
	NeedsWiden  = "widen"
)

// The labels of a kept Go file (design N4).
const (
	NeedsSelected       = "selected"
	NeedsNoBuildSelects = "no build selects"
)

// The reasons of a kept file and the kinds of a chain step: a closed set.
const (
	NeedsImport    = "import"
	NeedsUnit      = "unit member"
	NeedsEmbed     = "embed"
	NeedsCompanion = "compiled companion"
	NeedsTool      = "tool line"
	NeedsLinkname  = "linkname"
	NeedsPGO       = "default.pgo"
)

// The stopper causes U1 to U7 of the design note, a tree with no module file
// at its root, and a widened unit that could not be listed whole: a closed
// set.
const (
	NeedsU1Parse      = "U1-unparsable-followed-file"
	NeedsU2Unresolved = "U2-unresolved-provider-import"
	NeedsU3Nested     = "U3-nested-module-in-provider"
	NeedsU4Embed      = "U4-embed-unknown"
	NeedsU5Native     = "U5-native-reach-outside-directory"
	NeedsU6Unread     = "U6-unread-file"
	NeedsU7Limit      = "U7-walk-limit"
	NeedsNoModule     = "no-module-file"
	// NeedsWidenIncomplete: -on-unknown widen could not list a widened unit
	// whole; the stopper names the unit and the reason.
	NeedsWidenIncomplete = "widen-incomplete"
)

// NeedsOptions selects the consumer and the provider of one module tree.
type NeedsOptions struct {
	// Provider is a slash path relative to the root ("." for the module).
	Provider string
	// Consumer narrows the consumer: a package directory, or DIR/... for a
	// subtree. Empty means every package of the module outside the provider.
	Consumer []string
	// NoTests leaves the consumer's test files out of the roots.
	NoTests bool
	// OnUnknown is NeedsRefuse (the default) or NeedsWiden.
	OnUnknown string
	// MaxFiles is the walk limit, DefaultNeedsMaxFiles when 0.
	MaxFiles int
}

// NeedsStep is one step of a chain: the line that reaches the next unit.
type NeedsStep struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}

// NeedsKept is one kept provider file.
type NeedsKept struct {
	Path   string      `json:"path"`
	Unit   string      `json:"unit"`
	Label  string      `json:"label,omitempty"`
	Reason string      `json:"reason"`
	Chain  []NeedsStep `json:"chain"`
}

// NeedsStopper is one stopper, or one unresolved import that is listed and
// does not stop the reading.
type NeedsStopper struct {
	Cause  string `json:"cause"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Raw    string `json:"raw,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// NeedsWidened is one file kept without proof by -on-unknown widen.
type NeedsWidened struct {
	Path  string `json:"path"`
	Unit  string `json:"unit"`
	Cause string `json:"cause"`
}

// NeedsReach is one edge into a needed directory, or one embed line to a
// kept file (To is then the file).
type NeedsReach struct {
	From string `json:"from"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
	To   string `json:"to"`
}

// NeedsSkip is one file the view did not read, with the reader's reason.
type NeedsSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// NeedsLimits are the bounds the view walked under, and which were reached.
// MaxFiles is raised by NeedsOptions.MaxFiles. MaxFileBytes and
// MaxDirectoryEntries are the Go reader's fixed bounds: no option raises
// them, and a file or directory over one is a reached limit (U7).
// MaxMemoryBytes is the memory ceiling of the process that read, when the
// caller ran the view under one (fathom-lang needs does); 0 means none was
// stated.
type NeedsLimits struct {
	MaxFiles            int      `json:"max_files"`
	MaxFileBytes        int      `json:"max_file_bytes"`
	MaxDirectoryEntries int      `json:"max_directory_entries"`
	MaxMemoryBytes      uint64   `json:"max_memory_bytes,omitempty"`
	FilesWalked         int      `json:"files_walked"`
	Reached             []string `json:"reached"`
}

// NeedsReport is the need set of one consumer on one provider.
type NeedsReport struct {
	Module           string         `json:"module"`
	Provider         string         `json:"provider"`
	Consumer         []string       `json:"consumer"`
	NoTests          bool           `json:"no_tests"`
	OnUnknown        string         `json:"on_unknown"`
	Complete         bool           `json:"complete"`
	Needed           []string       `json:"needed_directories"`
	Kept             []NeedsKept    `json:"kept"`
	Stoppers         []NeedsStopper `json:"stoppers"`
	UnresolvedListed []NeedsStopper `json:"unresolved_listed"`
	KeptWithoutProof []NeedsWidened `json:"kept_without_proof"`
	Reaches          []NeedsReach   `json:"reaches"`
	ConsumerDirs     []string       `json:"consumer_directories"`
	// PassedThrough are the in-module directories outside the consumer and
	// the provider whose admitted non-test Go files were followed to reach
	// the provider. They are not kept.
	PassedThrough []string    `json:"passed_through_directories"`
	ConsumerFiles int         `json:"consumer_files"`
	ProviderFiles int         `json:"provider_files"`
	Skipped       []NeedsSkip `json:"skipped"`
	Limits        NeedsLimits `json:"limits"`
}

// needsGoImport is one import spec, or one tool line of a module file.
type needsGoImport struct {
	Raw  string
	Line int
}

// needsGoComment is one comment line with its line number.
type needsGoComment struct {
	Line int
	Text string
}

// needsGoFile is what the union read of one Go file observed.
type needsGoFile struct {
	// Skip is the reader's reason a file was not read ("" when it was).
	Skip string
	// Package is the package clause, "" when none parses.
	Package string
	// Header is true when the package clause and every import parsed, as
	// the toolchain reads them (an import-only parse).
	Header bool
	// Admitted is the toolchain's "any tag" rule over the header. Ignore is
	// true when the header names the ignore tag.
	Admitted bool
	Ignore   bool
	Imports  []needsGoImport
	// Directives is every //go: line comment of the file, by a lexical scan.
	Directives []needsGoComment
	// Cgo holds the preamble lines of import "C", each with its line.
	Cgo []needsGoComment
}

// needsGoModule is the module configuration that governs a directory.
type needsGoModule struct {
	// Dir is the directory of the governing go.mod, "" when none.
	Dir  string
	Path string
	// Ambiguous is true when a go.work or a vendor directory makes the
	// module context undecidable from the tree.
	Ambiguous bool
	Tools     []needsGoImport
	// LocalReplaces are module paths a replace line points at a local path.
	LocalReplaces []string
}

// needsGoResolution is the reader's answer for one import in union mode.
type needsGoResolution struct {
	// Dir is the package directory when the import resolves inside the tree.
	Dir string
	// Codes are the reader's unknown codes recorded while resolving.
	Codes []string
}

// ErrNeedsInput identifies a malformed provider or consumer.
var ErrNeedsInput = errors.New("needs: invalid input")

type needsRun struct {
	ctx      context.Context
	fsys     fs.FS
	r        *goUnion
	opt      NeedsOptions
	rep      *NeedsReport
	mod      needsGoModule
	nested   []string
	goFiles  map[string][]string
	natives  map[string][]string // directory -> compiled companion file names
	needed   map[string]bool
	passed   map[string]bool
	kept     map[string]NeedsKept
	stops    map[NeedsStopper]bool
	listed   map[NeedsStopper]bool
	skipped  map[string]string
	widen    map[string]string // unit -> cause
	queue    []needsItem
	consumer func(string) bool
}

type needsItem struct {
	dir   string
	chain []NeedsStep
	pass  bool // a directory outside the consumer and the provider
}

func needsUnder(dir, prefix string) bool {
	return prefix == "." || dir == prefix || strings.HasPrefix(dir, prefix+"/")
}

func needsCleanPath(p string) (string, bool) {
	p = path.Clean(strings.TrimPrefix(p, "./"))
	return p, fs.ValidPath(p)
}

// Needs computes the need set of opt.Consumer on opt.Provider in the module
// tree fsys, whose root holds the module file. The Go facts come from the
// reader's own Go read in union mode (go_union.go), which no caller can
// replace. It reads under the reader's bounds, never follows a symlink and
// runs no tool.
func Needs(ctx context.Context, fsys fs.FS, opt NeedsOptions) (NeedsReport, error) {
	provider, ok := needsCleanPath(opt.Provider)
	if !ok || opt.Provider == "" {
		return NeedsReport{}, fmt.Errorf("%w: the provider must be a relative slash path", ErrNeedsInput)
	}
	type pattern struct {
		dir     string
		subtree bool
	}
	var patterns []pattern
	var shown []string
	for _, c := range opt.Consumer {
		dir, subtree := strings.CutSuffix(c, "/...")
		if c == "..." {
			dir, subtree = ".", true
		}
		dir, ok := needsCleanPath(dir)
		if !ok {
			return NeedsReport{}, fmt.Errorf("%w: a consumer must be a relative slash path", ErrNeedsInput)
		}
		patterns = append(patterns, pattern{dir, subtree})
		if subtree {
			shown = append(shown, path.Join(dir, "..."))
		} else {
			shown = append(shown, dir)
		}
	}
	if len(patterns) == 0 && provider == "." {
		return NeedsReport{}, fmt.Errorf("%w: a provider of the whole module needs -consumer", ErrNeedsInput)
	}
	switch opt.OnUnknown {
	case "":
		opt.OnUnknown = NeedsRefuse
	case NeedsRefuse, NeedsWiden:
	default:
		return NeedsReport{}, fmt.Errorf("%w: -on-unknown is refuse or widen", ErrNeedsInput)
	}
	if opt.MaxFiles <= 0 {
		opt.MaxFiles = DefaultNeedsMaxFiles
	}
	opt.Provider = provider
	slices.Sort(shown)
	shown = slices.Compact(shown)
	if shown == nil {
		shown = []string{}
	}
	r := newGoUnion(ctx, fsys)
	n := &needsRun{
		ctx: ctx, fsys: fsys, r: r, opt: opt,
		rep: &NeedsReport{Provider: provider, Consumer: shown, NoTests: opt.NoTests, OnUnknown: opt.OnUnknown,
			Limits: NeedsLimits{MaxFiles: opt.MaxFiles, MaxFileBytes: NeedsMaxFileBytes, MaxDirectoryEntries: NeedsMaxDirectoryEntries}},
		goFiles: map[string][]string{}, natives: map[string][]string{}, needed: map[string]bool{}, passed: map[string]bool{}, kept: map[string]NeedsKept{},
		stops: map[NeedsStopper]bool{}, listed: map[NeedsStopper]bool{}, skipped: map[string]string{}, widen: map[string]string{},
	}
	n.consumer = func(dir string) bool {
		if len(patterns) == 0 {
			return !needsUnder(dir, provider)
		}
		for _, p := range patterns {
			if dir == p.dir || (p.subtree && needsUnder(dir, p.dir)) {
				return true
			}
		}
		return false
	}
	if info, err := r.Stat(provider); err != nil || !info.IsDir() {
		return NeedsReport{}, fmt.Errorf("%w: the provider is not a directory of the tree", ErrNeedsInput)
	}
	n.run()
	return n.finish(), nil
}

func (n *needsRun) provider(dir string) bool {
	return needsUnder(dir, n.opt.Provider) && !n.consumer(dir)
}

func (n *needsRun) stop(cause, file string, line int, raw, detail string) {
	s := NeedsStopper{Cause: cause, File: file, Line: line, Raw: raw, Detail: detail}
	if n.stops[s] {
		return
	}
	n.stops[s] = true
	n.rep.Stoppers = append(n.rep.Stoppers, s)
	if n.opt.OnUnknown != NeedsWiden {
		return
	}
	unit := n.opt.Provider
	switch cause {
	case NeedsU2Unresolved:
		if detail != "" && n.isDir(detail) {
			unit = detail
		}
	case NeedsU4Embed:
		if d := path.Dir(file); n.provider(d) {
			unit = d
		}
	case NeedsU3Nested, NeedsU5Native:
		if detail != "" {
			unit = detail
		}
	case NeedsU6Unread:
		if file != "" && file != "." {
			unit = file
		}
	case NeedsU7Limit:
		if detail == "max_file_bytes" && file != "" {
			unit = file
		}
	}
	if _, ok := n.widen[unit]; !ok {
		n.widen[unit] = cause
	}
}

func (n *needsRun) isDir(name string) bool {
	info, err := n.r.Stat(name)
	return err == nil && info.IsDir()
}

func (n *needsRun) skip(name, reason string) {
	if _, ok := n.skipped[name]; !ok {
		n.skipped[name] = reason
	}
}

// unread records a file the reader did not read: a file over the reader's
// byte bound is a reached limit (U7), any other reason an unread file (U6).
func (n *needsRun) unread(name, code string) {
	n.skip(name, code)
	if code == string(UnknownReadLimit) {
		n.limitReached("max_file_bytes")
		n.stop(NeedsU7Limit, name, 0, "", "max_file_bytes")
		return
	}
	n.stop(NeedsU6Unread, name, 0, "", code)
}

func (n *needsRun) limitReached(which string) {
	if !slices.Contains(n.rep.Limits.Reached, which) {
		n.rep.Limits.Reached = append(n.rep.Limits.Reached, which)
	}
}

func (n *needsRun) run() {
	n.walk()
	n.mod = n.r.Module(".")
	n.rep.Module = n.mod.Path
	if n.mod.Dir != "." {
		n.stop(NeedsNoModule, "go.mod", 0, "", "")
		return
	}
	reachedLimit := len(n.rep.Limits.Reached) > 0
	if reachedLimit {
		return
	}
	dirs := slices.Sorted(func(yield func(string) bool) {
		for d := range n.goFiles {
			if !yield(d) {
				return
			}
		}
	})
	for _, dir := range dirs {
		if !n.consumer(dir) || n.inNested(dir) != "" {
			continue
		}
		consumerPkg := false
		for _, name := range n.goFiles[dir] {
			if n.opt.NoTests && strings.HasSuffix(name, "_test.go") {
				continue
			}
			full := path.Join(dir, name)
			f := n.r.File(full)
			if f.Skip != "" {
				n.unread(full, f.Skip)
				continue
			}
			// A file the rule does not admit is not followed, so a missing
			// package clause there is no U1; follow decides U1 otherwise.
			if !f.Admitted {
				continue
			}
			consumerPkg = true
			n.rep.ConsumerFiles++
			n.follow(full, f, nil, true)
		}
		if consumerPkg {
			n.rep.ConsumerDirs = append(n.rep.ConsumerDirs, dir)
			for _, name := range n.natives[dir] {
				n.nativeIncludes(path.Join(dir, name), dir)
			}
		}
	}
	// A tool line or a linkname path outside the module path still goes
	// through resolve, whose local replace check makes it a U2 stopper.
	for _, tool := range n.mod.Tools {
		if to, ok := n.resolve(".", tool.Raw, "go.mod", tool.Line, true); ok {
			n.edge(NeedsStep{File: "go.mod", Line: tool.Line, Kind: NeedsTool}, to, nil)
		}
	}
	for len(n.queue) > 0 {
		if n.ctx.Err() != nil {
			n.limitReached("deadline")
			n.stop(NeedsU7Limit, "", 0, "", "deadline")
			return
		}
		it := n.queue[0]
		n.queue = n.queue[1:]
		n.expand(it.dir, it.chain, it.pass)
	}
}

// edge follows one reach. A provider directory becomes needed. An in-module
// directory outside the consumer, the provider and any nested module is
// passed through: its admitted non-test Go files are followed and it is
// listed, not kept.
func (n *needsRun) edge(from NeedsStep, to string, base []NeedsStep) {
	switch {
	case n.provider(to):
		n.reach(from, to, base)
	case !n.consumer(to) && n.inNested(to) == "":
		if n.passed[to] {
			return
		}
		n.passed[to] = true
		n.queue = append(n.queue, needsItem{dir: to, chain: append(slices.Clone(base), from), pass: true})
	}
}

func needsSuffix(operand, prefix string) (string, bool) {
	if operand == prefix {
		return "", true
	}
	return strings.CutPrefix(operand, prefix+"/")
}

func (n *needsRun) reach(from NeedsStep, to string, base []NeedsStep) {
	n.rep.Reaches = append(n.rep.Reaches, NeedsReach{From: from.File, Line: from.Line, Kind: from.Kind, To: to})
	if n.needed[to] {
		return
	}
	n.needed[to] = true
	chain := append(slices.Clone(base), from)
	n.queue = append(n.queue, needsItem{dir: to, chain: chain})
}

// walk lists Go files per package directory as go list ./... sees them: no
// testdata, no directory starting with "." or "_", no nested module. A
// symlink is never followed.
func (n *needsRun) walk() {
	files := 0
	err := fs.WalkDir(n.fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if n.ctx.Err() != nil {
			n.limitReached("deadline")
			n.stop(NeedsU7Limit, "", 0, "", "deadline")
			return fs.SkipAll
		}
		if err != nil {
			if n.consumer(name) || n.provider(name) {
				n.skip(name, "walk")
				n.stop(NeedsU6Unread, name, 0, "", "walk")
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if files >= n.opt.MaxFiles {
			n.limitReached("max_files")
			n.stop(NeedsU7Limit, name, 0, "", "max_files")
			return fs.SkipAll
		}
		base := d.Name()
		if d.IsDir() {
			if name == "." {
				return nil
			}
			if base == "testdata" || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
				return fs.SkipDir
			}
			if _, err := n.r.Stat(path.Join(name, "go.mod")); err == nil {
				n.nested = append(n.nested, name)
				return fs.SkipDir
			}
			return nil
		}
		files++
		dir := path.Dir(name)
		if !strings.HasPrefix(base, ".") && !strings.HasPrefix(base, "_") && n.r.Companion(base) {
			n.natives[dir] = append(n.natives[dir], base)
		}
		if !strings.HasSuffix(base, ".go") || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			return nil
		}
		if !d.Type().IsRegular() {
			if n.consumer(dir) || n.provider(dir) {
				n.skip(name, "irregular")
				n.stop(NeedsU6Unread, name, 0, "", "irregular")
			}
			return nil
		}
		n.goFiles[dir] = append(n.goFiles[dir], base)
		return nil
	})
	if err != nil {
		n.stop(NeedsU6Unread, ".", 0, "", "walk")
	}
	n.rep.Limits.FilesWalked = files
}

func (n *needsRun) inNested(dir string) string {
	for _, d := range n.nested {
		if dir == d || strings.HasPrefix(dir, d+"/") {
			return d
		}
	}
	return ""
}

// resolve maps an import or tool path to a module directory through the
// reader's own resolution in union mode. ok is false for every import outside
// the module; a module-internal import that does not resolve is a stopper on
// the provider's side and is listed elsewhere.
func (n *needsRun) resolve(fromDir, raw, file string, line int, command bool) (string, bool) {
	suffix, local := needsSuffix(raw, n.mod.Path)
	if !local || n.mod.Path == "" {
		for _, old := range n.mod.LocalReplaces {
			if _, covers := needsSuffix(raw, old); covers {
				n.stop(NeedsU2Unresolved, file, line, raw, "replace with a local path")
				return "", false
			}
		}
		return "", false
	}
	target := path.Join(".", suffix)
	if target == fromDir && !command {
		return "", false
	}
	res := n.r.Resolve(fromDir, raw, line, command)
	if res.Dir != "" {
		return res.Dir, true
	}
	detail := strings.Join(res.Codes, ",")
	if nested := n.inNested(target); nested != "" && n.provider(nested) {
		n.stop(NeedsU3Nested, file, line, raw, nested)
	} else if n.provider(target) {
		n.stop(NeedsU2Unresolved, file, line, raw, target)
	} else {
		s := NeedsStopper{Cause: "unresolved", File: file, Line: line, Raw: raw, Detail: detail}
		if !n.listed[s] {
			n.listed[s] = true
			n.rep.UnresolvedListed = append(n.rep.UnresolvedListed, s)
		}
	}
	return "", false
}

// follow reads the imports, embeds, linkname lines and cgo preamble of one
// admitted Go file.
func (n *needsRun) follow(name string, f needsGoFile, base []NeedsStep, root bool) {
	if !f.Header {
		n.stop(NeedsU1Parse, name, 0, "", "imports do not parse")
		return
	}
	dir := path.Dir(name)
	hasEmbed := false
	for _, imp := range f.Imports {
		hasEmbed = hasEmbed || imp.Raw == "embed"
		if imp.Raw == "C" || !n.r.ValidImport(imp.Raw) {
			continue
		}
		if to, ok := n.resolve(dir, imp.Raw, name, imp.Line, false); ok && to != dir {
			n.edge(NeedsStep{File: name, Line: imp.Line, Kind: NeedsImport}, to, base)
		}
	}
	for _, c := range f.Cgo {
		n.cLine(name, dir, strings.TrimSpace(c.Text), c.Line, true)
	}
	if f.Package == "main" && n.provider(dir) {
		pgo := path.Join(dir, "default.pgo")
		if info, err := n.r.Stat(pgo); err == nil && info.Mode().IsRegular() {
			n.keep(pgo, dir, "", NeedsPGO, base)
		}
	}
	for _, c := range f.Directives {
		d, ok := ast.ParseDirective(token.Pos(1), c.Text)
		if !ok || d.Tool != "go" {
			continue
		}
		args := d.Args
		directive := d.Name
		switch directive {
		case "embed":
			if strings.HasSuffix(name, "_test.go") && !root {
				continue
			}
			patterns, err := d.ParseArgs()
			if err != nil || len(patterns) == 0 || !hasEmbed {
				n.stop(NeedsU4Embed, name, c.Line, strings.TrimSpace(args), "directive")
				continue
			}
			for _, p := range patterns {
				n.embed(name, dir, p.Arg, c.Line, base, root)
			}
		case "linkname":
			fields := strings.Fields(args)
			if len(fields) != 2 {
				continue
			}
			target := fields[1]
			slash := strings.LastIndexByte(target, '/')
			dot := strings.IndexByte(target[slash+1:], '.')
			if dot < 0 {
				continue
			}
			pkg := target[:slash+1+dot]
			if to, ok := n.resolve(dir, pkg, name, c.Line, false); ok && to != dir {
				n.edge(NeedsStep{File: name, Line: c.Line, Kind: NeedsLinkname}, to, base)
			}
		}
	}
}

func (n *needsRun) keep(name, unit, label, reason string, chain []NeedsStep) {
	if _, ok := n.kept[name]; ok {
		return
	}
	if chain == nil {
		chain = []NeedsStep{}
	}
	n.kept[name] = NeedsKept{Path: name, Unit: unit, Label: label, Reason: reason, Chain: chain}
}

// readDir lists a directory under the reader's entry bound.
func (n *needsRun) readDir(dir string) ([]fs.DirEntry, string) {
	if _, err := n.r.Stat(dir); err != nil {
		return nil, "missing-config"
	}
	f, err := n.fsys.Open(dir)
	if err != nil {
		return nil, "missing-config"
	}
	defer f.Close()
	d, ok := f.(fs.ReadDirFile)
	if !ok {
		return nil, "missing-config"
	}
	limit := NeedsMaxDirectoryEntries
	var entries []fs.DirEntry
	for len(entries) <= limit {
		more, err := d.ReadDir(limit + 1 - len(entries))
		entries = append(entries, more...)
		if len(entries) > limit {
			return nil, "read-limit"
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(more) == 0 {
			return nil, "missing-config"
		}
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, ""
}

// expand keeps a needed directory as one unit (E3) and follows its admitted
// non-test Go files (E4). A passed-through directory is followed the same
// way and nothing in it is kept.
func (n *needsRun) expand(dir string, chain []NeedsStep, pass bool) {
	entries, code := n.readDir(dir)
	if code != "" {
		if code == "read-limit" {
			n.limitReached("max_directory_entries")
			n.stop(NeedsU7Limit, dir, 0, "", "max_directory_entries")
			return
		}
		n.stop(NeedsU6Unread, dir, 0, "", code)
		return
	}
	for _, e := range entries {
		name := e.Name()
		full := path.Join(dir, name)
		if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if strings.HasSuffix(name, ".go") {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			if !pass {
				n.rep.ProviderFiles++
			}
			if !e.Type().IsRegular() {
				n.skip(full, "irregular")
				n.stop(NeedsU6Unread, full, 0, "", "irregular")
				continue
			}
			f := n.r.File(full)
			if f.Skip != "" {
				n.unread(full, f.Skip)
				continue
			}
			// A file the rule does not admit is kept, labelled and not
			// followed, so a missing package clause there is no U1.
			label := NeedsNoBuildSelects
			if f.Admitted {
				label = NeedsSelected
			}
			if !pass {
				n.keep(full, dir, label, NeedsUnit, chain)
			}
			if f.Admitted {
				n.follow(full, f, chain, pass)
			}
			continue
		}
		if n.r.Companion(name) {
			if !e.Type().IsRegular() {
				n.skip(full, "irregular")
				n.stop(NeedsU6Unread, full, 0, "", "irregular")
				continue
			}
			if !pass {
				n.keep(full, dir, "", NeedsCompanion, chain)
			}
			n.nativeIncludes(full, dir)
		}
	}
}

// embed expands one pattern as cmd/go's resolveEmbed does (E5).
func (n *needsRun) embed(file, dir, pattern string, line int, chain []NeedsStep, root bool) {
	glob, all := strings.CutPrefix(pattern, "all:")
	unknown := func(why string) { n.stop(NeedsU4Embed, file, line, pattern, why) }
	if glob == "." || !fs.ValidPath(glob) {
		unknown("invalid pattern")
		return
	}
	if _, err := path.Match(glob, ""); err != nil {
		unknown("invalid pattern")
		return
	}
	isGlob := strings.ContainsAny(glob, "*?[\\")
	if isGlob && strings.ContainsAny(dir, "*?[\\") {
		unknown("directory name has glob characters")
		return
	}
	var matches []string
	if isGlob {
		m, err := fs.Glob(n.fsys, path.Join(dir, glob))
		if err != nil {
			unknown("glob")
			return
		}
		matches = m
	} else {
		matches = []string{path.Join(dir, glob)}
	}
	var list []string
	for _, m := range matches {
		info, err := n.r.Stat(m)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			unknown("symlink or irregular path")
			return
		}
		for d := m; len(d) > len(dir) && d != dir; d = path.Dir(d) {
			if _, err := n.r.Stat(path.Join(d, "go.mod")); err == nil {
				unknown("in a nested module")
				return
			}
			switch path.Base(d) {
			case ".bzr", ".hg", ".git", ".svn":
				unknown("invalid name")
				return
			}
		}
		switch {
		case info.Mode().IsRegular():
			list = append(list, m)
		case info.IsDir():
			count := 0
			walkErr := fs.WalkDir(n.fsys, m, func(q string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				nm := d.Name()
				if q != m {
					bad := nm == ".bzr" || nm == ".hg" || nm == ".git" || nm == ".svn" || !n.r.ValidFileName(nm)
					if bad || ((nm[0] == '.' || nm[0] == '_') && !all) {
						if d.IsDir() {
							return fs.SkipDir
						}
						return nil
					}
				}
				if d.IsDir() {
					if q != m {
						if _, err := n.r.Stat(path.Join(q, "go.mod")); err == nil {
							return fs.SkipDir
						}
					}
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				count++
				list = append(list, q)
				return nil
			})
			if walkErr != nil {
				unknown("unreadable directory")
				return
			}
			if count == 0 {
				unknown("empty directory")
				return
			}
		default:
			unknown("irregular file")
			return
		}
	}
	if len(list) == 0 {
		unknown("matches nothing")
		return
	}
	for _, f := range list {
		if root && !n.provider(path.Dir(f)) {
			continue // an embed target of a root file is kept only inside the provider
		}
		n.rep.Reaches = append(n.rep.Reaches, NeedsReach{From: file, Line: line, Kind: NeedsEmbed, To: f})
		n.keep(f, dir, "", NeedsEmbed, append(slices.Clone(chain), NeedsStep{File: file, Line: line, Kind: NeedsEmbed}))
	}
}

// cLine checks one preamble or native source line for reach outside the
// package directory (U5). System headers and plain library flags are not
// stoppers.
func (n *needsRun) cLine(name, dir, l string, line int, preamble bool) {
	if rest, ok := strings.CutPrefix(strings.TrimSpace(strings.TrimPrefix(l, "#")), "include"); ok && strings.HasPrefix(l, "#") {
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, "\"") {
			return
		}
		inc, _, _ := strings.Cut(rest[1:], "\"")
		if inc == "" || strings.HasPrefix(inc, "/") || !strings.Contains(inc, "/") {
			return
		}
		target := path.Join(dir, inc)
		if target == ".." || strings.HasPrefix(target, "../") {
			return // outside the tree
		}
		// A target that exists reaches outside the directory; a Stat error
		// other than not-exist (a symlink or an irregular file anywhere
		// along the path) cannot be ruled out.
		if _, err := n.r.Stat(target); err == nil || !errors.Is(err, fs.ErrNotExist) {
			n.stop(NeedsU5Native, name, line, "#include \""+inc+"\"", path.Dir(target))
		}
		return
	}
	if !preamble {
		return
	}
	fields := strings.Fields(l)
	if len(fields) == 0 || fields[0] != "#cgo" {
		return
	}
	for i := 1; i < len(fields); i++ {
		f := fields[i]
		var arg, flag string
		switch {
		case f == "-I" || f == "-L":
			if i+1 >= len(fields) {
				continue
			}
			flag, arg = f, fields[i+1]
			i++
		case strings.HasPrefix(f, "-I") || strings.HasPrefix(f, "-L"):
			flag, arg = f[:2], f[2:]
		default:
			continue
		}
		arg = strings.Trim(arg, "\"'")
		if rel, ok := strings.CutPrefix(arg, "${SRCDIR}"); ok {
			rel = strings.TrimPrefix(rel, "/")
			if rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/..") {
				n.stop(NeedsU5Native, name, line, flag+arg, n.opt.Provider)
				continue
			}
			arg = rel
			if arg == "" {
				continue
			}
		}
		if arg == "" || strings.HasPrefix(arg, "/") {
			continue
		}
		target := path.Join(dir, arg)
		if target == dir || target == ".." || strings.HasPrefix(target, "../") {
			continue
		}
		if info, err := n.r.Stat(target); (err == nil && info.IsDir()) || (err != nil && !errors.Is(err, fs.ErrNotExist)) {
			n.stop(NeedsU5Native, name, line, flag+arg, target)
		}
	}
}

// nativeIncludes scans a compiled companion, by the reader's closed list,
// for quoted includes that reach outside its directory. A .syso file is an
// object file and holds no source line to scan.
func (n *needsRun) nativeIncludes(name, dir string) {
	if strings.EqualFold(path.Ext(name), ".syso") {
		return
	}
	src, code := n.r.Read(name)
	if code != "" {
		n.unread(name, code)
		return
	}
	for i, l := range strings.Split(string(src), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") {
			n.cLine(name, dir, l, i+1, false)
		}
	}
}

// widenIncomplete states that a widened unit could not be listed whole, and
// why, so kept_without_proof is never read as the whole unit.
func (n *needsRun) widenIncomplete(unit, at, reason string) {
	s := NeedsStopper{Cause: NeedsWidenIncomplete, File: unit, Raw: at, Detail: reason}
	if !n.stops[s] {
		n.stops[s] = true
		n.rep.Stoppers = append(n.rep.Stoppers, s)
	}
}

// widenUnits keeps every regular file of each widened unit without proof.
// A unit that cannot be listed whole (the deadline, the file limit, a
// symlink or an unreadable entry) gets a widen-incomplete stopper. Only the
// version control directories are not walked: no rule reaches into them.
func (n *needsRun) widenUnits() {
	units := slices.Sorted(func(yield func(string) bool) {
		for u := range n.widen {
			if !yield(u) {
				return
			}
		}
	})
	seen := map[string]bool{}
	count := 0
	list := func(q, unit, cause string) {
		if _, ok := n.kept[q]; ok || seen[q] {
			return
		}
		seen[q] = true
		n.rep.KeptWithoutProof = append(n.rep.KeptWithoutProof, NeedsWidened{Path: q, Unit: unit, Cause: cause})
	}
	for _, unit := range units {
		cause := n.widen[unit]
		if n.ctx.Err() != nil {
			n.widenIncomplete(unit, "", "deadline: the unit was not listed")
			continue
		}
		info, err := n.r.Stat(unit)
		switch {
		case err != nil && errors.Is(err, fs.ErrNotExist):
			n.widenIncomplete(unit, "", "missing: the unit was not listed")
			continue
		case err != nil || (!info.Mode().IsRegular() && !info.IsDir()):
			n.widenIncomplete(unit, "", "symlink or irregular path, not followed: the unit was not listed")
			continue
		case info.Mode().IsRegular():
			list(unit, unit, cause)
			continue
		}
		_ = fs.WalkDir(n.fsys, unit, func(q string, d fs.DirEntry, err error) error {
			if n.ctx.Err() != nil {
				n.widenIncomplete(unit, q, "deadline: the listing is partial")
				return fs.SkipAll
			}
			if err != nil {
				n.widenIncomplete(unit, q, "unreadable entry: the listing is partial")
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				switch d.Name() {
				case ".git", ".hg", ".svn", ".bzr":
					if q != unit {
						return fs.SkipDir
					}
				}
				return nil
			}
			if !n.provider(path.Dir(q)) {
				return nil
			}
			if !d.Type().IsRegular() {
				n.widenIncomplete(unit, q, "symlink or irregular file, not followed: the listing is partial")
				return nil
			}
			if count >= n.opt.MaxFiles {
				n.widenIncomplete(unit, q, fmt.Sprintf("max_files: the listing stopped at %d files", n.opt.MaxFiles))
				return fs.SkipAll
			}
			count++
			list(q, unit, cause)
			return nil
		})
	}
}

func (n *needsRun) finish() NeedsReport {
	if n.opt.OnUnknown == NeedsWiden && len(n.widen) > 0 {
		n.widenUnits()
	}
	r := n.rep
	r.Needed = slices.Sorted(func(yield func(string) bool) {
		for d := range n.needed {
			if !yield(d) {
				return
			}
		}
	})
	for _, k := range n.kept {
		r.Kept = append(r.Kept, k)
	}
	slices.SortFunc(r.Kept, func(a, b NeedsKept) int { return strings.Compare(a.Path, b.Path) })
	cmpStop := func(a, b NeedsStopper) int {
		return cmp.Or(strings.Compare(a.Cause, b.Cause), strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line),
			strings.Compare(a.Raw, b.Raw), strings.Compare(a.Detail, b.Detail))
	}
	slices.SortFunc(r.Stoppers, cmpStop)
	slices.SortFunc(r.UnresolvedListed, cmpStop)
	slices.SortFunc(r.KeptWithoutProof, func(a, b NeedsWidened) int { return strings.Compare(a.Path, b.Path) })
	slices.SortFunc(r.Reaches, func(a, b NeedsReach) int {
		return cmp.Or(strings.Compare(a.To, b.To), strings.Compare(a.From, b.From), cmp.Compare(a.Line, b.Line), strings.Compare(a.Kind, b.Kind))
	})
	r.Reaches = slices.Compact(r.Reaches)
	for name, reason := range n.skipped {
		r.Skipped = append(r.Skipped, NeedsSkip{Path: name, Reason: reason})
	}
	slices.SortFunc(r.Skipped, func(a, b NeedsSkip) int { return strings.Compare(a.Path, b.Path) })
	slices.Sort(r.ConsumerDirs)
	slices.Sort(r.Limits.Reached)
	r.PassedThrough = slices.Sorted(func(yield func(string) bool) {
		for d := range n.passed {
			if !yield(d) {
				return
			}
		}
	})
	r.Complete = len(r.Stoppers) == 0
	for _, s := range []*[]string{&r.Needed, &r.ConsumerDirs, &r.PassedThrough, &r.Limits.Reached} {
		if *s == nil {
			*s = []string{}
		}
	}
	if r.Kept == nil {
		r.Kept = []NeedsKept{}
	}
	if r.Stoppers == nil {
		r.Stoppers = []NeedsStopper{}
	}
	if r.UnresolvedListed == nil {
		r.UnresolvedListed = []NeedsStopper{}
	}
	if r.KeptWithoutProof == nil {
		r.KeptWithoutProof = []NeedsWidened{}
	}
	if r.Reaches == nil {
		r.Reaches = []NeedsReach{}
	}
	if r.Skipped == nil {
		r.Skipped = []NeedsSkip{}
	}
	return *r
}
