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
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goruntime"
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
	// NeedsEntry is the first step of the chain of a file kept through an
	// -entry directory (LX-68), and the kind of the entry's reach. It is never
	// a reason: an entry's files are kept as unit members.
	NeedsEntry = "entry"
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
	// NeedsOutsideCompleteSet: the reading lies outside the set the view
	// can read complete (a -consumer flag, a native file in a needed
	// directory, a replace line in the module file, a go.work file or a
	// vendor directory at the root); the detail names the reason.
	NeedsOutsideCompleteSet            = "outside-complete-set"
	NeedsLocalReplacementUnderProvider = "local-replacement-under-provider"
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
	// Entries (-entry, LX-68) are package directories inside the provider,
	// relative to the root, seeded as needed directories: no tests, embeds
	// kept inside the provider, default.pgo for a main package. Their files
	// are kept as unit members, each chain starting with a step of kind
	// NeedsEntry. A path outside the provider, or one that is not a
	// directory, is ErrNeedsInput; a missing entry, or one with no non-test
	// Go file, is absent under Check and a U2 stopper without it.
	Entries []string
	// Declared (-declared, LX-68) is the content of a declared file: one
	// line per provider file kept by declaration, a clean slash path
	// relative to the root, a tab, and a reason to the end of the line. A
	// declared file is reported, not read. It needs Check.
	Declared []byte
	// Check (-check, LX-68) lists the provider with its own walk and calls
	// every regular file proven, declared or unexplained (NeedsCheck).
	Check bool
	// Exposure (-exposure, LX-70a) counts checked entries by directory
	// and first-step proof, using the check walk. It needs Check.
	Exposure bool
	// Written (-written, LX-69a) reads every regular file under the root
	// outside the provider and WrittenExclude, after every other walk, and
	// keeps each regular non-Go provider file one of them names from the
	// root, with reason NeedsWrittenPath (needs_written.go). It changes no
	// stopper, complete value, needed directory or absent rule. A provider
	// of "." is ErrNeedsInput.
	Written bool
	// WrittenExclude (-written-exclude, LX-69a) are paths relative to the
	// root, files or directories, the written walk does not read. It needs
	// Written; a path outside the root is ErrNeedsInput.
	WrittenExclude []string
	PackageRecord  *NeedsPackageRecordInput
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

// NeedsOutsideModule is one module outside the tree that a reach target
// ended in, with the first file and line that reached it. The view does
// not read it, so it cannot see that module import a package of this
// module back.
type NeedsOutsideModule struct {
	Module string `json:"module"`
	File   string `json:"file"`
	Line   int    `json:"line"`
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
	Module    string   `json:"module"`
	Provider  string   `json:"provider"`
	Consumer  []string `json:"consumer"`
	NoTests   bool     `json:"no_tests"`
	OnUnknown string   `json:"on_unknown"`
	// Complete is true only when no stopper fired. It covers the tree: a
	// reading outside the narrowed set (NeedsOutsideCompleteSet) is never
	// complete, the modules in OutsideModules are not read, and a go.work
	// file above the root or named by GOWORK, which the toolchain would
	// use, is not seen.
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
	PassedThrough []string `json:"passed_through_directories"`
	// OutsideModules are the modules outside the tree that a target ended
	// in. Complete covers the tree: none of them is read.
	OutsideModules []NeedsOutsideModule     `json:"outside_modules"`
	ConsumerFiles  int                      `json:"consumer_files"`
	ProviderFiles  int                      `json:"provider_files"`
	Skipped        []NeedsSkip              `json:"skipped"`
	Limits         NeedsLimits              `json:"limits"`
	PackageRecord  *NeedsPackageRecordProof `json:"package_record,omitempty"`
	// Check is the check of the tree as it is, present only under
	// NeedsOptions.Check. Under it, an absent target is listed there and
	// not as a stopper, so Complete is read with absent targets set aside.
	Check *NeedsCheck `json:"check,omitempty"`
	// Exposure is present under NeedsOptions.Exposure.
	Exposure *NeedsExposure `json:"exposure,omitempty"`
	// NeedsWritten is present only under NeedsOptions.Written: its fields
	// are top-level keys of the report (written_*).
	*NeedsWritten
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
	Conditional bool
	// A target conflict prevents package expansion but leaves Admitted
	// intact for the toolchain's header-only inventory.
	targetConflict bool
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
	Replaces  []needsReplace
	// Requires are the module paths of the require lines.
	Requires []string
	// Broken is why a module file at Dir could not be read or parsed: the
	// reader's code, or "unparsable"; "" when it was read.
	Broken string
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

// needsOutcome is what one reach target (an import, a tool line, a linkname
// path, an embed target, an include path or a search directory) ends in.
// The set is closed: a target is kept, followed, proven outside the tree by
// a rule of needsOutsideRules, or a stopper. There is no fifth outcome, and
// needs_outcomes_test.go fails if one appears.
type needsOutcome string

const (
	// needsKeptTarget: the target is kept, or its provider directory is
	// needed (and kept whole).
	needsKeptTarget needsOutcome = "kept"
	// needsFollowedTarget: the target lies in a directory outside the
	// provider that the view follows and reports (a consumer directory or
	// one it passed through), or is the reaching directory itself.
	needsFollowedTarget needsOutcome = "followed"
	// needsOutsideTarget: a rule of needsOutsideRules proves the target is
	// no file of the tree.
	needsOutsideTarget needsOutcome = "outside"
	// needsStoppedTarget: the target is a stopper.
	needsStoppedTarget needsOutcome = "stopper"
)

// needsOutcomes is the closed list of outcomes.
var needsOutcomes = []needsOutcome{needsKeptTarget, needsFollowedTarget, needsOutsideTarget, needsStoppedTarget}

// The rules that prove a target outside the tree: a closed list.
const (
	// needsOutsideStdlib: a package of the reader's standard library
	// inventory (goruntime), or cgo's "C", outside the main module path,
	// that no local replace covers. Any other path whose first element has
	// no dot is a U2 stopper: only a workspace or a replace resolves it.
	needsOutsideStdlib = "standard library"
	// needsOutsideModule: a module path outside the main module path, or in
	// a nested module outside the provider, that no local replace, vendor
	// directory or workspace file maps into the tree.
	needsOutsideModule = "module outside the tree"
	// needsOutsideNoPackage: a path under the main module path, outside the
	// provider and any nested module, whose directory is absent or holds no
	// Go file any build selects: no build resolves it (listed).
	needsOutsideNoPackage = "no package in the module"
	// needsOutsideSearch: an include or search path that names no file of
	// the tree relative to its directory: the compiler's search path finds
	// it outside the tree, or nowhere.
	needsOutsideSearch = "search path outside the tree"
	// needsOutsideRoot: an absolute path, or one above the root.
	needsOutsideRoot = "absolute or above the root"
)

// needsOutsideRules is the closed list of rules.
var needsOutsideRules = []string{needsOutsideStdlib, needsOutsideModule, needsOutsideNoPackage, needsOutsideSearch, needsOutsideRoot}

// needsDecision is the outcome of one reach target, recorded for the
// closed-list test; it is not reported.
type needsDecision struct {
	From    NeedsStep
	Target  string
	Outcome needsOutcome
	Rule    string
}

type needsRun struct {
	ctx                context.Context
	fsys               fs.FS
	r                  *goUnion
	opt                NeedsOptions
	rep                *NeedsReport
	mod                needsGoModule
	replacements       []needsReplace
	replacementStops   map[int]string
	nestedReplacements map[int]string
	nested             []string
	goFiles            map[string][]string
	natives            map[string][]string // directory -> compiled companion file names
	needed             map[string]bool
	passed             map[string]bool
	kept               map[string]NeedsKept
	stops              map[NeedsStopper]bool
	listed             map[NeedsStopper]bool
	skipped            map[string]string
	widen              map[string]string // unit -> cause
	queue              []needsItem
	consumer           func(string) bool
	roots              map[string]bool // consumer directories followed as roots
	trace              []needsDecision
	outside            map[string]NeedsOutsideModule
	absent             map[NeedsAbsent]bool
	declared           []NeedsDeclaration
	failed             []NeedsFailedDeclaration

	exposureImports map[needsGoExposureImport]struct{}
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
	r, _, err := needsRead(ctx, fsys, opt)
	return r, err
}

// needsRead is Needs with the outcome of every reach target.
func needsRead(ctx context.Context, fsys fs.FS, opt NeedsOptions) (NeedsReport, []needsDecision, error) {
	if opt.NoTests && opt.PackageRecord != nil {
		return NeedsReport{}, nil, fmt.Errorf("%w: -no-tests cannot be used with -package-record", ErrNeedsInput)
	}
	provider, ok := needsCleanPath(opt.Provider)
	if !ok || opt.Provider == "" {
		return NeedsReport{}, nil, fmt.Errorf("%w: the provider must be a relative slash path", ErrNeedsInput)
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
			return NeedsReport{}, nil, fmt.Errorf("%w: a consumer must be a relative slash path", ErrNeedsInput)
		}
		patterns = append(patterns, pattern{dir, subtree})
		if subtree {
			shown = append(shown, path.Join(dir, "..."))
		} else {
			shown = append(shown, dir)
		}
	}
	if len(patterns) == 0 && provider == "." {
		return NeedsReport{}, nil, fmt.Errorf("%w: a provider of the whole module needs -consumer", ErrNeedsInput)
	}
	switch opt.OnUnknown {
	case "":
		opt.OnUnknown = NeedsRefuse
	case NeedsRefuse, NeedsWiden:
	default:
		return NeedsReport{}, nil, fmt.Errorf("%w: -on-unknown is refuse or widen", ErrNeedsInput)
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
		roots: map[string]bool{}, outside: map[string]NeedsOutsideModule{}, absent: map[NeedsAbsent]bool{},
	}
	n.mod = n.r.Module(".")
	if err := n.configureReplacements(); err != nil {
		return NeedsReport{}, nil, err
	}
	n.consumer = func(dir string) bool {
		if n.replacementRoot(dir) != "" {
			return false
		}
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
		return NeedsReport{}, nil, fmt.Errorf("%w: the provider is not a directory of the tree", ErrNeedsInput)
	}
	if err := n.checkInput(); err != nil {
		return NeedsReport{}, nil, err
	}
	if err := n.writtenInput(); err != nil {
		return NeedsReport{}, nil, err
	}
	n.run()
	record := n.applyPackageRecord()
	report := n.finish()
	if report.Complete {
		report.PackageRecord = record
	}
	return report, n.trace, nil
}

func (n *needsRun) provider(dir string) bool {
	return n.providerOwns(dir) && !n.consumer(dir)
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
		if detail != "" && n.isDir(detail) {
			unit = detail
		}
	case NeedsU6Unread:
		// Only a provider file is its own unit: an unread consumer or
		// passed-through file could reach anywhere in the provider.
		if file != "" && file != "." && n.provider(path.Dir(file)) {
			unit = file
		}
	case NeedsU7Limit:
		if detail == "max_file_bytes" && file != "" && n.provider(path.Dir(file)) {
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

func (n *needsRun) decide(from NeedsStep, target string, out needsOutcome, rule string) {
	n.trace = append(n.trace, needsDecision{From: from, Target: target, Outcome: out, Rule: rule})
}

func (n *needsRun) limitReached(which string) {
	if !slices.Contains(n.rep.Limits.Reached, which) {
		n.rep.Limits.Reached = append(n.rep.Limits.Reached, which)
	}
}

func (n *needsRun) run() {
	n.walk()
	n.rep.Module = n.mod.Path
	n.narrow()
	if n.mod.Dir != "." {
		n.stop(NeedsNoModule, "go.mod", 0, "", "")
		return
	}
	switch n.mod.Broken {
	case "":
	case "unparsable":
		n.stop(NeedsU6Unread, "go.mod", 0, "", "the module file does not parse")
	default:
		n.unread("go.mod", n.mod.Broken)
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
	// The roots are decided before any is followed, so an edge into a
	// consumer directory finds it a root whatever the order.
	rootFiles := map[string][]string{}
	for _, dir := range dirs {
		if !n.consumer(dir) || n.inNested(dir) != "" {
			continue
		}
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
			n.roots[dir] = true
			rootFiles[dir] = append(rootFiles[dir], full)
		}
	}
	for _, dir := range dirs {
		if !n.roots[dir] {
			continue
		}
		n.rep.ConsumerDirs = append(n.rep.ConsumerDirs, dir)
		for _, full := range rootFiles[dir] {
			n.rep.ConsumerFiles++
			n.follow(full, n.r.File(full), nil, true)
		}
		for _, name := range n.natives[dir] {
			n.nativeIncludes(path.Join(dir, name), dir)
		}
	}
	for _, tool := range n.mod.Tools {
		n.goTarget(NeedsStep{File: "go.mod", Line: tool.Line, Kind: NeedsTool}, ".", tool.Raw, nil, true)
	}
	n.seedEntries()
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

// edge ends a Go reach that resolved to the module directory to. A provider
// directory becomes needed (kept). A consumer directory followed as a root
// is followed already. Any other in-module directory outside the provider
// and outside a nested module is passed through: its admitted non-test Go
// files are followed and it is listed, not kept, whether or not the
// consumer pattern covers it (a testdata or underscore directory the walk
// skipped).
func (n *needsRun) edge(from NeedsStep, raw, to string, base []NeedsStep) needsOutcome {
	switch nested := n.nestedModule(to); {
	case nested != "":
		n.stop(NeedsU3Nested, from.File, from.Line, raw, nested)
		return needsStoppedTarget
	case n.provider(to):
		n.reach(from, to, base)
		return needsKeptTarget
	case n.roots[to]:
		return needsFollowedTarget
	}
	if !n.passed[to] {
		n.passed[to] = true
		n.queue = append(n.queue, needsItem{dir: to, chain: append(slices.Clone(base), from), pass: true})
	}
	return needsFollowedTarget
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
			if n.replacementRoot(name) == name {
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

// nestedModule answers whether dir is inside a nested module: the
// outermost directory from the root (excluded) down to dir itself that
// holds a go.mod, "" when none does. It finds a nested module the walk
// skipped with its directory (an underscore, a dot or testdata), which
// inNested does not know; every place that keeps or follows a provider
// directory, or seeds an entry, asks it (LX-68 round 2).
func (n *needsRun) nestedModule(dir string) string {
	if root := n.replacementRoot(dir); root != "" {
		return n.moduleBoundary(root, dir)
	}
	if d := n.inNested(dir); d != "" {
		return d
	}
	return n.moduleBoundary(".", dir)
}

// narrow adds one NeedsOutsideCompleteSet stopper per reason the reading
// lies outside the set the view reads complete, as far as the module file
// and the root tell: a -consumer flag, a replace line in the module file, a
// go.work file or a vendor directory at the root. A native file in a needed
// directory is checked in finish.
func (n *needsRun) narrow() {
	if len(n.opt.Consumer) > 0 {
		n.stop(NeedsOutsideCompleteSet, "", 0, "", "a -consumer flag: complete is read only for the whole consumer")
	}
	if n.mod.Dir == "." {
		for _, replacement := range n.mod.Replaces {
			if target := n.nestedReplacements[replacement.line]; target != "" {
				n.stop(NeedsLocalReplacementUnderProvider, "go.mod", replacement.line, replacement.module, target)
			}
			if reason := n.replacementStops[replacement.line]; reason != "" {
				n.stop(NeedsOutsideCompleteSet, "go.mod", replacement.line, "", reason)
			}
		}
	}
	if _, err := n.r.Stat("go.work"); err == nil || !errors.Is(err, fs.ErrNotExist) {
		n.stop(NeedsOutsideCompleteSet, "go.work", 0, "", "a go.work file at the root")
	}
	if _, err := n.r.Stat("vendor"); err == nil || !errors.Is(err, fs.ErrNotExist) {
		n.stop(NeedsOutsideCompleteSet, "vendor", 0, "", "a vendor directory at the root")
	}
}

// outsideModule records the module outside the tree a target ended in: the
// longest require path that holds it, else the path itself, with the first
// file and line that reached it.
func (n *needsRun) outsideModule(from NeedsStep, raw string) {
	mod := raw
	for _, req := range n.mod.Requires {
		if _, ok := needsSuffix(raw, req); ok && (mod == raw || len(req) > len(mod)) {
			mod = req
		}
	}
	o := NeedsOutsideModule{Module: mod, File: from.File, Line: from.Line}
	if prev, ok := n.outside[mod]; ok && cmp.Or(strings.Compare(prev.File, o.File), cmp.Compare(prev.Line, o.Line)) <= 0 {
		return
	}
	n.outside[mod] = o
}

// goTarget ends one Go reach target (an import, a tool line or a linkname
// package) in exactly one outcome of needsOutcomes, and records it. Every
// branch returns an outcome: none drops the target.
func (n *needsRun) goTarget(from NeedsStep, fromDir, raw string, base []NeedsStep, command bool) (out needsOutcome) {
	rule := ""
	defer func() { n.decide(from, raw, out, rule) }()
	stop := func(cause, detail string) needsOutcome {
		n.stop(cause, from.File, from.Line, raw, detail)
		return needsStoppedTarget
	}
	outside := func(r string) needsOutcome {
		rule = r
		return needsOutsideTarget
	}
	// A module file that cannot be read or parsed is a stopper for every
	// import of its module: no rule can say where any path maps.
	if n.mod.Broken != "" {
		return stop(NeedsU6Unread, "the module file cannot be read: "+n.mod.Broken)
	}
	if raw == "C" && from.Kind == NeedsImport {
		return outside(needsOutsideStdlib)
	}
	if !n.r.ValidImport(raw) {
		return stop(NeedsU2Unresolved, "not a valid import path")
	}
	// A local replace maps the path into the tree: checked first, for every
	// path, a replace of the main module path itself excepted.
	for _, r := range n.mod.Replaces {
		if r.targetVersion != "" || r.module == n.mod.Path || (n.replacementStops[r.line] == "" && n.nestedReplacements[r.line] == "") {
			continue
		}
		if _, covers := needsSuffix(raw, r.module); covers {
			return stop(NeedsU2Unresolved, "replace with a local path")
		}
	}
	if outcome, handled := n.replacedTarget(from, fromDir, raw, base, command); handled {
		return outcome
	}
	suffix, local := needsSuffix(raw, n.mod.Path)
	if !local {
		// A workspace or vendor directory can supply a package on a port
		// where the standard library does not provide it.
		if goruntime.ContainsOnAnyPort(raw) && (!n.mod.Ambiguous || goruntime.ContainsTarget("go:"+raw)) {
			return outside(needsOutsideStdlib)
		}
		if first, _, _ := strings.Cut(raw, "/"); !strings.Contains(first, ".") {
			// Not a standard library package: only a workspace or a
			// replace can map it, and either may map it into the tree.
			return stop(NeedsU2Unresolved, "no dot in the first element and not a standard library package")
		}
		if n.mod.Ambiguous {
			return stop(NeedsU2Unresolved, "a vendor directory or workspace file may map it into the tree")
		}
		n.outsideModule(from, raw)
		return outside(needsOutsideModule)
	}
	target := path.Join(".", suffix)
	if target == fromDir && !command {
		return needsFollowedTarget // the importing directory itself
	}
	res := n.r.Resolve(fromDir, raw, from.Line, command)
	if res.Dir != "" {
		outcome := n.edge(from, raw, res.Dir, base)
		if n.opt.Exposure && outcome == needsKeptTarget && from.Kind == NeedsImport && n.consumer(fromDir) {
			if n.exposureImports == nil {
				n.exposureImports = make(map[needsGoExposureImport]struct{})
			}
			n.exposureImports[needsGoExposureImport{file: from.File, directory: res.Dir, importPath: raw}] = struct{}{}
		}
		return outcome
	}
	detail := strings.Join(res.Codes, ",")
	if n.mod.Ambiguous {
		return stop(NeedsU2Unresolved, "a vendor directory or workspace file may map it into the tree")
	}
	if nested := n.nestedModule(target); nested != "" {
		if n.provider(nested) {
			return stop(NeedsU3Nested, nested)
		}
		// No local replace covers it (checked above), so no build maps
		// the nested module's directory into this module.
		n.outsideModule(from, raw)
		return outside(needsOutsideModule)
	}
	if n.provider(target) {
		if n.isAbsent(target) {
			n.markAbsent(target, from)
			return needsStoppedTarget
		}
		return stop(NeedsU2Unresolved, target)
	}
	info, err := n.r.Stat(target)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		n.skip(target, "stat")
		return stop(NeedsU6Unread, target)
	case err == nil && info.IsDir():
		found, code := n.r.PackageState(target, !command)
		switch {
		case code == string(UnknownReadLimit):
			n.limitReached("max_directory_entries")
			return stop(NeedsU7Limit, "max_directory_entries")
		case code != "":
			return stop(NeedsU6Unread, target)
		case found:
			// A package the reader would not resolve (a replace or exclude
			// line, a legacy graph, an overlapping requirement): it may be
			// built from the tree.
			return stop(NeedsU2Unresolved, detail)
		}
	}
	s := NeedsStopper{Cause: "unresolved", File: from.File, Line: from.Line, Raw: raw, Detail: detail}
	if !n.listed[s] {
		n.listed[s] = true
		n.rep.UnresolvedListed = append(n.rep.UnresolvedListed, s)
	}
	return outside(needsOutsideNoPackage)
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
		n.goTarget(NeedsStep{File: name, Line: imp.Line, Kind: NeedsImport}, dir, imp.Raw, base, false)
	}
	for _, c := range f.Cgo {
		n.cLine(name, dir, strings.TrimSpace(c.Text), c.Line, true)
	}
	if f.Package == "main" && n.provider(dir) {
		pgo := path.Join(dir, "default.pgo")
		if info, err := n.r.Stat(pgo); err == nil && info.Mode().IsRegular() {
			n.keep(pgo, dir, "", NeedsPGO, base)
			n.decide(NeedsStep{File: name, Kind: NeedsPGO}, pgo, needsKeptTarget, "")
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
			// The one-argument form names no other package: no target.
			fields := strings.Fields(args)
			if len(fields) < 2 {
				continue
			}
			step := NeedsStep{File: name, Line: c.Line, Kind: NeedsLinkname}
			target := fields[1]
			slash := strings.LastIndexByte(target, '/')
			dot := strings.IndexByte(target[slash+1:], '.')
			if len(fields) != 2 || dot < 0 {
				n.stop(NeedsU2Unresolved, name, c.Line, strings.TrimSpace(args), "linkname target names no package")
				n.decide(step, target, needsStoppedTarget, "")
				continue
			}
			n.goTarget(step, dir, target[:slash+1+dot], base, false)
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
	membership := GoDirectoryMembers(n.ctx, n.fsys, dir)
	if !membership.Listed {
		if membership.failure == UnknownReadLimit {
			n.limitReached("max_directory_entries")
			n.stop(NeedsU7Limit, dir, 0, "", "max_directory_entries")
			return
		}
		n.stop(NeedsU6Unread, dir, 0, "", string(membership.failure))
		return
	}
	for _, e := range membership.entries {
		name := e.Name()
		full := path.Join(dir, name)
		if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if goDirectoryCandidate(e) {
			if !pass {
				n.rep.ProviderFiles++
			}
			if !e.Type().IsRegular() {
				n.skip(full, "irregular")
				n.stop(NeedsU6Unread, full, 0, "", "irregular")
				continue
			}
			f := membership.files[full]
			n.r.files[full] = f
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
				n.follow(full, *f, chain, pass)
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
	unknown := func(why string) {
		n.stop(NeedsU4Embed, file, line, pattern, why)
		n.decide(NeedsStep{File: file, Line: line, Kind: NeedsEmbed}, pattern, needsStoppedTarget, "")
	}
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
		if n.opt.Check && n.provider(dir) {
			// A pruned embed target (E3): absent, not a stopper.
			n.markAbsent(path.Join(dir, glob), NeedsStep{File: file, Line: line, Kind: NeedsEmbed})
			n.decide(NeedsStep{File: file, Line: line, Kind: NeedsEmbed}, pattern, needsStoppedTarget, "")
			return
		}
		unknown("matches nothing")
		return
	}
	for _, f := range list {
		if root && !n.provider(path.Dir(f)) {
			// An embed target of a root or passed-through file is kept only
			// inside the provider; elsewhere it is in the directory the
			// view follows and reports.
			n.decide(NeedsStep{File: file, Line: line, Kind: NeedsEmbed}, f, needsFollowedTarget, "")
			continue
		}
		n.decide(NeedsStep{File: file, Line: line, Kind: NeedsEmbed}, f, needsKeptTarget, "")
		n.rep.Reaches = append(n.rep.Reaches, NeedsReach{From: file, Line: line, Kind: NeedsEmbed, To: f})
		n.keep(f, dir, "", NeedsEmbed, append(slices.Clone(chain), NeedsStep{File: file, Line: line, Kind: NeedsEmbed}))
	}
}

// cLine reads one cgo preamble line, or one line of a native file of the
// given extension, for a reach outside the package directory (U5). Every
// include form the view knows ends in includeTarget; a #cgo flag in
// cgoFlags; any other directive or flag form that can name a file is a
// stopper, never ignored. System headers and plain library flags are not
// stoppers.
func (n *needsRun) cLine(name, dir, l string, line int, preamble bool) {
	l = strings.TrimSpace(l)
	ext := strings.ToLower(path.Ext(name))
	if preamble {
		ext = ".c"
	}
	unchecked := func(form string) {
		n.stop(NeedsU5Native, name, line, l, "a form the view does not check: "+form)
		n.decide(NeedsStep{File: name, Line: line, Kind: "native"}, l, needsStoppedTarget, "")
	}
	switch ext {
	case ".swig", ".swigcxx":
		// SWIG: %include, %import and %extern take a quoted or angle file;
		// %insert takes a section and, optionally, a quoted file.
		rest, ok := strings.CutPrefix(l, "%")
		if !ok {
			break
		}
		word, arg := needsDirectiveWord(rest)
		switch word {
		case "include", "import", "extern":
			n.includeArg(name, dir, arg, line, l, unchecked)
		case "insert":
			if _, after, found := strings.Cut(arg, ")"); found && strings.TrimSpace(after) != "" {
				n.includeArg(name, dir, strings.TrimSpace(after), line, l, unchecked)
			}
		}
		return
	case ".f", ".for", ".f90":
		// Fortran: an include line, as the compiler reads it, before the
		// preprocessor's #include below.
		if word, arg := needsDirectiveWord(l); strings.EqualFold(word, "include") && arg != "" {
			n.includeArg(name, dir, strings.ReplaceAll(arg, "'", "\""), line, l, unchecked)
			return
		}
	case ".s":
		// The GNU assembler's own include and binary include.
		if word, arg := needsDirectiveWord(strings.TrimPrefix(l, ".")); strings.HasPrefix(l, ".") && (word == "include" || word == "incbin") {
			n.includeArg(name, dir, arg, line, l, unchecked)
			return
		}
	}
	rest, ok := strings.CutPrefix(l, "#")
	if !ok {
		return
	}
	word, arg := needsDirectiveWord(rest)
	switch word {
	case "include", "import", "include_next":
		n.includeArg(name, dir, arg, line, l, unchecked)
	case "cgo":
		if preamble {
			n.cgoFlags(name, dir, arg, line, l, unchecked)
		}
	}
}

// needsDirectiveWord splits a directive into its word and the rest.
func needsDirectiveWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	i := strings.IndexFunc(s, func(r rune) bool { return !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') })
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimSpace(s[i:])
}

// includeArg reads the operand of an include form: a quoted or angle name
// goes to includeTarget, any other operand (a macro) is a stopper.
func (n *needsRun) includeArg(name, dir, arg string, line int, raw string, unchecked func(string)) {
	var inc string
	switch {
	case strings.HasPrefix(arg, "\""):
		inc, _, _ = strings.Cut(arg[1:], "\"")
	case strings.HasPrefix(arg, "<"):
		inc, _, _ = strings.Cut(arg[1:], ">")
	default:
		unchecked("computed include")
		return
	}
	n.includeTarget(name, dir, inc, line, raw)
}

// includeTarget ends one included file in exactly one outcome: a file of the
// tree in its own directory is kept as a unit member (a compiled companion)
// or held by the consumer or passed-through directory it is in; any other
// file of the tree, an unkept file of a needed directory, or a path the view
// cannot stat is a stopper; a name that is no file of the tree is found on
// the compiler's search path outside the tree, and an absolute path or one
// above the root names no file under the root.
func (n *needsRun) includeTarget(name, dir, inc string, line int, raw string) {
	step := NeedsStep{File: name, Line: line, Kind: "include"}
	if inc == "" {
		n.stop(NeedsU5Native, name, line, raw, "an empty include")
		n.decide(step, inc, needsStoppedTarget, "")
		return
	}
	target := path.Join(dir, inc)
	if strings.HasPrefix(inc, "/") || target == ".." || strings.HasPrefix(target, "../") {
		n.decide(step, inc, needsOutsideTarget, needsOutsideRoot)
		return
	}
	info, err := n.r.Stat(target)
	switch {
	case err != nil && errors.Is(err, fs.ErrNotExist):
		n.decide(step, inc, needsOutsideTarget, needsOutsideSearch)
		return
	case err == nil && path.Dir(target) == dir && info.Mode().IsRegular():
		base := path.Base(target)
		switch {
		case !n.provider(dir):
			n.decide(step, inc, needsFollowedTarget, "")
			return
		case n.r.Companion(base) && !strings.HasPrefix(base, ".") && !strings.HasPrefix(base, "_"):
			n.decide(step, inc, needsKeptTarget, "")
			return
		}
		n.stop(NeedsU5Native, name, line, raw, "a file of the directory the view does not keep")
	default:
		// A file elsewhere in the tree, a directory, or a Stat error
		// other than not-exist (a symlink or an irregular file anywhere
		// along the path) cannot be ruled out.
		n.stop(NeedsU5Native, name, line, raw, path.Dir(target))
	}
	n.decide(step, inc, needsStoppedTarget, "")
}

// cgoFlags reads the flags of one #cgo line. -I and -L name a search
// directory (searchDir); a flag of needsInertFlags names no file; any other
// flag, or a bare operand that names a file of the tree, is a stopper.
func (n *needsRun) cgoFlags(name, dir, rest string, line int, raw string, unchecked func(string)) {
	head, flags, ok := strings.Cut(rest, ":")
	if !ok {
		unchecked("#cgo line with no variable")
		return
	}
	verb := ""
	if f := strings.Fields(head); len(f) > 0 {
		verb = f[len(f)-1]
	}
	switch verb {
	case "pkg-config":
		return // package names, resolved by pkg-config outside the tree
	case "CFLAGS", "CPPFLAGS", "CXXFLAGS", "FFLAGS", "LDFLAGS":
	default:
		unchecked("#cgo " + verb)
		return
	}
	fields := strings.Fields(flags)
	for i := 0; i < len(fields); i++ {
		f := strings.Trim(fields[i], "\"'")
		switch {
		case f == "-I" || f == "-L":
			if i+1 >= len(fields) {
				continue
			}
			i++
			n.searchDir(name, dir, f, strings.Trim(fields[i], "\"'"), line)
		case strings.HasPrefix(f, "-I") || strings.HasPrefix(f, "-L"):
			n.searchDir(name, dir, f[:2], f[2:], line)
		case f == "-framework":
			i++ // a framework name, found on the framework search path
		case strings.HasPrefix(f, "-"):
			if !needsInertFlag(f) {
				unchecked(f)
			}
		default:
			// A bare operand is a file the linker or compiler reads.
			n.includeTarget(name, dir, strings.ReplaceAll(f, "${SRCDIR}", "."), line, raw)
		}
	}
}

// needsInertFlags are the flag prefixes that name no file, unless a value
// after "=" or "," holds a path.
var needsInertFlags = []string{"-D", "-U", "-O", "-W", "-f", "-m", "-g", "-std=", "-l", "-pthread", "-pedantic",
	"-ansi", "-static", "-shared", "-rdynamic", "-s", "-w"}

func needsInertFlag(f string) bool {
	if strings.Contains(f, "/") || strings.Contains(f, "${SRCDIR}") {
		return false
	}
	for _, p := range needsInertFlags {
		if strings.HasPrefix(f, p) {
			return true
		}
	}
	return false
}

// searchDir ends one -I or -L directory in one outcome: the package
// directory itself (its companions are kept with it), a directory of the
// tree outside it or a path the view cannot stat (a stopper), or a path
// that names no directory under the root.
func (n *needsRun) searchDir(name, dir, flag, arg string, line int) {
	step := NeedsStep{File: name, Line: line, Kind: "search directory"}
	raw := flag + arg
	if rel, ok := strings.CutPrefix(arg, "${SRCDIR}"); ok {
		rel = strings.TrimPrefix(rel, "/")
		if rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/..") {
			n.stop(NeedsU5Native, name, line, raw, n.opt.Provider)
			n.decide(step, raw, needsStoppedTarget, "")
			return
		}
		arg = rel
		if arg == "" {
			arg = "."
		}
	}
	if arg == "" || strings.HasPrefix(arg, "/") {
		n.decide(step, raw, needsOutsideTarget, needsOutsideRoot)
		return
	}
	target := path.Join(dir, arg)
	switch {
	case target == dir:
		if n.provider(dir) {
			n.decide(step, raw, needsKeptTarget, "")
		} else {
			n.decide(step, raw, needsFollowedTarget, "")
		}
		return
	case target == ".." || strings.HasPrefix(target, "../"):
		n.decide(step, raw, needsOutsideTarget, needsOutsideRoot)
		return
	}
	info, err := n.r.Stat(target)
	if err != nil && errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		n.decide(step, raw, needsOutsideTarget, needsOutsideSearch)
		return
	}
	n.stop(NeedsU5Native, name, line, raw, target)
	n.decide(step, raw, needsStoppedTarget, "")
}

// nativeIncludes scans a compiled companion, by the reader's closed list,
// for every form that can reach outside its directory. A .syso file is an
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
		if l = strings.TrimSpace(l); l != "" {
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
	// A native file in a needed directory puts the reading outside the set
	// the view reads complete: one stopper per needed directory, on its
	// first native file.
	native := map[string]string{}
	for name, k := range n.kept {
		if k.Reason == NeedsCompanion && n.needed[k.Unit] {
			if prev, ok := native[k.Unit]; !ok || name < prev {
				native[k.Unit] = name
			}
		}
	}
	for _, unit := range slices.Sorted(maps.Keys(native)) {
		n.stop(NeedsOutsideCompleteSet, native[unit], 0, "", "a native file in a needed directory")
	}
	var files, irregular []string
	var links []needsCheckLink
	var sizes map[string]int64
	if n.opt.Check {
		files, links, irregular, sizes = n.checkProvider()
	}
	if n.opt.OnUnknown == NeedsWiden && len(n.widen) > 0 {
		n.widenUnits()
	}
	if n.opt.Written {
		n.written()
		// A file proven during the last walk leaves the unproven set.
		n.rep.KeptWithoutProof = slices.DeleteFunc(n.rep.KeptWithoutProof, func(file NeedsWidened) bool {
			_, proven := n.kept[file.Path]
			return proven
		})
	}
	if n.opt.Check {
		n.classifyProvider(files, links, irregular)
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
	for _, o := range n.outside {
		r.OutsideModules = append(r.OutsideModules, o)
	}
	slices.SortFunc(r.OutsideModules, func(a, b NeedsOutsideModule) int { return strings.Compare(a.Module, b.Module) })
	if r.OutsideModules == nil {
		r.OutsideModules = []NeedsOutsideModule{}
	}
	r.Complete = len(r.Stoppers) == 0
	if r.Check != nil {
		n.verdict()
		if n.opt.Exposure {
			r.Exposure = n.buildNeedsExposure(files, links, irregular, sizes)
		}
	}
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
