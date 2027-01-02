package extractor

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// tsVariant is one (grammar blob, entry point, dialect rules) triple a
// TSExtractor may parse a file with. A single TSExtractor can span several
// variants keyed by file extension — e.g. the "javascript" extractor parses
// .ts/.tsx with the typescript dialect's grammar and query set (see
// tsExtractorGroups), mirroring the incumbent JSExtractor's combined
// JS/TS/JSX/TSX scope.
type tsVariant struct {
	blob       string // tsengine grammar registry key
	entryPoint string // exported tree_sitter_<x> function
	rules      *tsDialectRules
	// leaseOwner, when set, is the owner prefix whose pooled Parser this
	// variant is leased under instead of the extractor's own: a hosted range
	// read on the parser of the extractor that reads its dialect's own files
	// (hostedLease, LB-F550). "" leases under the extractor's owner.
	leaseOwner string
	// id names a content-selected variant (DialectVar.Sniff): two variants
	// of one grammar entry point (the css dialect's own and its Tailwind
	// reading) compile different queries, so each needs its own Parser.
	id string
}

// tsDefKind maps one query capture suffix (the text after "definition.", as
// written in the .scm files) to fathom's symbol taxonomy and to this
// engine's generic containment-based qualification rule:
//
//   - container: other definitions nested directly inside this one qualify
//     against it (e.g. a class contains methods).
//   - callable: this definition itself gets a qualified name ("Owner.name")
//     when its immediate structural parent is a container.
//
// A definition that is neither (TS interfaces/types/enums, Python module
// vars) is emitted with its bare name.
type tsDefKind struct {
	Kind      core.SourceKind
	Container bool
	Callable  bool
	Signed    bool // manifest signature.kinds: signed though no callable (LB-F290)
	Titled    bool // manifest titled: named by its quoted title, under an enclosing titled definition of its kind (TQ-27)
}

// tsDialectRules is one dialect manifest compiled for the engine: its
// capture-kind table, qualification rule, strategies and query source.
type tsDialectRules struct {
	id    string
	kinds map[string]tsDefKind // capture suffix -> mapping

	// chainContainers: true for dialects where nested containers qualify
	// as "Outer::Inner" (Ruby's module/class nesting). false: only the
	// immediate container's bare name is used (Python, JS/TS) — matching
	// the incumbent CGO extractors' single-level scope tracking exactly.
	chainContainers bool
	containerSep    string   // separator when chainContainers is true
	methodSep       string   // separator between a container's qualified name and a callable's own name
	scopeSep        string   // manifest qualify.scope_sep: the language's own scope operator ("::"), "" when none
	qualifyCalls    bool     // manifest calls.qualify (LB-F65): qualifiedCallee
	callsToModule   bool     // manifest calls.owner "module" (wave lf5): every call is the module symbol's
	callsToScope    bool     // manifest calls.owner "scope" (LB-Q-scss-rest): a call is its smallest enclosing callable's, else the module symbol's
	splitCalls      bool     // manifest calls.split "whitespace" (wave lf5): splitTSCallSites
	trimQuotes      bool     // manifest names.trim_quotes
	stripPrefix     []string // manifest names.strip_prefix
	cutAt           string   // manifest names.cut_at (LB-F124)
	pascalCase      bool     // manifest names.pascal_case (wave lf7): Vue's component name rule

	importStrategy  string // manifest imports.strategy ("" when the dialect has none)
	keepAllRefs     bool   // manifest imports.type_paths: every reference is a type (LB-F74)
	packageStrategy string // manifest package.strategy
	sigMax          int    // manifest signature.max_chars

	queryFile string // dialects/<id>/<tags> (for messages and lang-probe)
	query     string // tags query then imports query

	injectionsQuery string // queries.injections (LB-F6), "" when none
	injectionHost   bool   // manifest injection_host (F2, tsextract_host.go): the file owns its ranges' specs and top-level calls
	refsQuery       string // queries.references (LB-F74), "" when none
	headRefs        bool   // manifest head_refs "declaration": liftDeclarationRefs runs
	localsQuery     string // queries.locals (LB-F254, tsextract_locals.go), "" when none
	marksMembers    bool   // the query writes a member capture (LB-F241, tsextract_members.go): scopeTSMembers runs

	// moduleKind is the manifest's module_symbol kind (K18,
	// tsextract_module.go): the file's module symbol's, nil when none.
	moduleKind *tsDefKind

	// preprocess is the manifest's pre-parse step (tsPreprocessors), nil
	// when it names none.
	preprocess func(src []byte) [][]byte
	// preprocessLenient takes a rewrite that leaves fewer parse errors than
	// the file as written, not only one that parses clean: a variant's
	// preprocess (the Tailwind reading of a .css file) removes the syntax it
	// knows breaks the grammar, and a file with another, contained error
	// still gains from it.
	preprocessLenient bool
	// preprocessSameLength says the rewrite keeps every byte offset: the tree is
	// the rewritten text's, and every name, signature and line is cut from the
	// file as written.
	preprocessSameLength bool
	// preprocessOneTree frees the written tree before the rewrite is parsed.
	preprocessOneTree bool
	// keepWrittenSyntax reports the syntax errors of the file as written when
	// the rewritten text still has some, so a broken file's count never drops.
	keepWrittenSyntax bool
	// callName rewrites every call site's callee after the match is split (a
	// variant's call_names): Tailwind's `@apply hover:btn!` calls `btn`.
	callName func(string) string
}

// tsPreprocessors are the pre-parse steps a manifest's preprocess names:
// each returns the texts, in order, to parse a file as when it does not
// parse as written (none when a rewrite would change nothing).
var tsPreprocessors = map[string]func(src []byte) [][]byte{
	"csharp-conditionals": csharpPreprocessTexts,
	"cpp-macros":          cppMacroTexts,  // tsextract_cppmacros.go (O455)
	"cuda-macros":         cudaMacroTexts, // tsextract_cudamacros.go (LB-Q-cuda)
	"hlsl-macros":         hlslMacroTexts, // tsextract_hlslmacros.go (LB-Q-hlsl)
	// tsextract_javavarargs.go
	"java-varargs-annotations": javaVarargsTexts,
	"objc-macros":              objcMacroTexts, // tsextract_objcmacros.go (LB-Q-objective-c)
	"tailwind-at-rules":        tailwindTexts,  // tsextract_tailwind.go (LB-Q-tailwind)
}

// tsCallNamers are the callee rewrites a manifest variant's call_names names.
var tsCallNamers = map[string]func(string) string{
	"tailwind-candidate": tailwindCandidateRoot, // tsextract_tailwind.go
}

// tsErrorQuery captures every node a tree-sitter parse could not fit to
// the grammar.
const tsErrorQuery = "[(ERROR) (MISSING)] @error"

// tsLangSpec is everything NewTSExtractor needs for one extractor: the
// variant each extension selects.
type tsLangSpec struct {
	name string

	// variantForExt selects the variant for a lowercased file extension
	// (including the leading '.'); an extension absent from this map falls
	// back to defaultVariant.
	variantForExt  map[string]tsVariant
	defaultVariant tsVariant
	// sniffVariants are the variants a file's content selects (DialectVar.
	// Sniff), tried in manifest order for a file no extension-keyed variant
	// claims.
	sniffVariants []tsSniffVariant
}

// tsSniffVariant is one content-selected variant.
type tsSniffVariant struct {
	re      *regexp.Regexp
	variant tsVariant
}

// tsSniffWindow is how much of a file a variant's sniff reads.
const tsSniffWindow = 64 << 10

// tsExtractorGroups are extractor names that span more than one dialect.
// fusion registers one "javascript" extractor for .js/.jsx/.mjs/.cjs AND
// .ts/.tsx/.mts/.cts (the incumbent JSExtractor's combined scope); the
// first member's grammar is the default for an unclaimed extension.
var tsExtractorGroups = map[string][]string{"javascript": {"javascript", "typescript"}}

var (
	tsRegistryOnce sync.Once
	tsRegistryMap  map[string]*tsLangSpec
	tsDialectMap   map[string]*tsLangSpec // one entry per tags dialect id
	tsRegistryErr  error
)

// tsRegistry is built from the embedded dialect manifests (LB-F1, §3.1):
// one spec per tags-engine dialect, plus the tsExtractorGroups.
func tsRegistry() (map[string]*tsLangSpec, error) {
	tsRegistryOnce.Do(func() {
		tsRegistryMap, tsDialectMap, tsRegistryErr = buildTSRegistry()
	})
	return tsRegistryMap, tsRegistryErr
}

func buildTSRegistry() (map[string]*tsLangSpec, map[string]*tsLangSpec, error) {
	ds, err := LoadDialects()
	if err != nil {
		return nil, nil, err
	}
	all := map[string]*tsLangSpec{}
	single := map[string]*tsLangSpec{}
	for i := range ds {
		d := ds[i]
		if d.Engine != "tags" && d.Engine != "tags+doc" {
			continue
		}
		spec, err := tagsSpec(dialectFS, d)
		if err != nil {
			return nil, nil, err
		}
		all[d.ID] = spec
		single[d.ID] = spec
	}
	groups := make([]string, 0, len(tsExtractorGroups))
	for g := range tsExtractorGroups {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		members := tsExtractorGroups[g]
		spec := &tsLangSpec{name: g, variantForExt: map[string]tsVariant{}}
		for i, m := range members {
			ms, ok := single[m]
			if !ok {
				return nil, nil, fmt.Errorf("tsextract: group %q names unknown tags dialect %q", g, m)
			}
			if i == 0 {
				spec.defaultVariant = ms.defaultVariant
			}
			for e, v := range ms.variantForExt {
				spec.variantForExt[e] = v
			}
		}
		all[g] = spec
	}
	return all, single, nil
}

// tagsSpec is the spec of one tags-engine dialect, its queries read from fsys.
func tagsSpec(fsys fs.FS, d Dialect) (*tsLangSpec, error) {
	rules, err := compileDialectRulesFS(fsys, d)
	if err != nil {
		return nil, err
	}
	spec := &tsLangSpec{
		name:           d.ID,
		variantForExt:  map[string]tsVariant{},
		defaultVariant: tsVariant{blob: d.Grammar.Blob, entryPoint: d.Grammar.EntryPoint, rules: rules},
	}
	for _, e := range d.Match.Extensions {
		spec.variantForExt[strings.ToLower(e)] = spec.defaultVariant
	}
	for _, v := range d.Variants {
		vrules, err := variantRulesFS(fsys, d, v, rules)
		if err != nil {
			return nil, err
		}
		vv := tsVariant{blob: d.Grammar.Blob, entryPoint: v.EntryPoint, rules: vrules}
		if vrules != rules {
			// A variant with a tags query of its own is keyed by its id, so its
			// parser and compiled query are its own: the pool and the compiled
			// query cache are keyed by dialect, blob, entry point and variant id,
			// and two variants of one entry point would share the first compiled.
			vv.id = v.ID
		}
		for _, e := range v.Extensions {
			spec.variantForExt[strings.ToLower(e)] = vv
		}
		if v.Sniff != "" {
			re, err := regexp.Compile("(?m)" + v.Sniff)
			if err != nil {
				return nil, fmt.Errorf("dialect %s: variant %s: sniff: %w", d.ID, v.ID, err)
			}
			vv.id = v.ID
			spec.sniffVariants = append(spec.sniffVariants, tsSniffVariant{re: re, variant: vv})
		}
	}
	return spec, nil
}

// variantRulesFS is the rules a variant parses with, its queries read from
// fsys: its dialect's, or, when the variant names a tags query of its own
// (O732, LB-F385), a copy whose query is that file's patterns before the
// dialect's — so a node both name keeps the variant's definition
// (oneDefPerNode) — compiled on the variant's own Parser (leaseFor keys the pool
// by variant).
func variantRulesFS(fsys fs.FS, d Dialect, v DialectVar, rules *tsDialectRules) (*tsDialectRules, error) {
	if v.Queries == nil || v.Queries.Tags == "" {
		return rules, nil
	}
	b, err := fs.ReadFile(fsys, path.Join("dialects", d.ID, v.Queries.Tags))
	if err != nil {
		return nil, fmt.Errorf("dialect %s: variant %s: %w", d.ID, v.ID, err)
	}
	r := *rules
	if v.Preprocess != "" {
		r.preprocess = tsPreprocessors[v.Preprocess]
		r.preprocessLenient = true
		r.preprocessSameLength = true
	}
	if v.CallNames != "" {
		r.callName = tsCallNamers[v.CallNames]
	}
	r.query = string(b) + "\n" + rules.query
	r.queryFile = "dialects/" + d.ID + "/" + v.Queries.Tags + " + " + d.Queries.Tags
	r.marksMembers = strings.Contains(r.query, "@"+tsMemberCapture)
	return &r, nil
}

func compileDialectRules(d Dialect) (*tsDialectRules, error) {
	return compileDialectRulesFS(dialectFS, d)
}

func compileDialectRulesFS(fsys fs.FS, d Dialect) (*tsDialectRules, error) {
	query, err := dialectQuerySource(fsys, d)
	if err != nil {
		return nil, err
	}
	r := &tsDialectRules{
		id:              d.ID,
		kinds:           map[string]tsDefKind{},
		chainContainers: *d.Qualify.ChainContainers,
		containerSep:    d.Qualify.ContainerSep,
		methodSep:       d.Qualify.MethodSep,
		scopeSep:        d.Qualify.ScopeSep,
		packageStrategy: d.Package.Strategy,
		sigMax:          d.Signature.MaxChars,
		queryFile:       "dialects/" + d.ID + "/" + d.Queries.Tags,
		query:           query,
	}
	if d.Imports != nil {
		r.importStrategy = d.Imports.Strategy
		r.keepAllRefs = d.Imports.Params.TypePaths != ""
	}
	if d.Calls != nil {
		r.qualifyCalls = d.Calls.Qualify
		r.callsToModule = d.Calls.Owner == "module"
		r.callsToScope = d.Calls.Owner == "scope"
		r.splitCalls = d.Calls.Split == "whitespace"
	}
	if d.Names != nil {
		r.trimQuotes, r.stripPrefix, r.cutAt = d.Names.TrimQuotes, d.Names.StripPrefix, d.Names.CutAt
		r.pascalCase = d.Names.PascalCase
	}
	if d.Preprocess != "" {
		pre, ok := tsPreprocessors[d.Preprocess]
		if !ok {
			return nil, fmt.Errorf("dialect %s: unknown preprocess %q", d.ID, d.Preprocess)
		}
		r.preprocess = pre
		// The blanked text is for the parse only.
		r.preprocessSameLength = d.Preprocess == "java-varargs-annotations"
	}
	// tsextract_css_repair.go (LP2-206); the Tailwind variant runs it too.
	if d.ID == "css" {
		r.preprocess = cssRepairTexts
		r.preprocessLenient, r.preprocessSameLength, r.preprocessOneTree = true, true, true
	}
	// Set here and not by a manifest preprocess name: it repairs the pinned
	// grammar, and the tsx variant takes it too.
	if d.ID == "typescript" {
		r.preprocess = tsRepairTexts
		r.preprocessLenient, r.preprocessSameLength, r.keepWrittenSyntax = true, true, true
	}
	if d.Queries.Injections != "" {
		b, err := fs.ReadFile(fsys, path.Join("dialects", d.ID, d.Queries.Injections))
		if err != nil {
			return nil, fmt.Errorf("dialect %s: %w", d.ID, err)
		}
		r.injectionsQuery = string(b)
	}
	if d.Queries.References != "" {
		b, err := fs.ReadFile(fsys, path.Join("dialects", d.ID, d.Queries.References))
		if err != nil {
			return nil, fmt.Errorf("dialect %s: %w", d.ID, err)
		}
		r.refsQuery = string(b)
	}
	if err := r.loadLocalsQuery(fsys, d); err != nil {
		return nil, err
	}
	r.marksMembers = strings.Contains(r.query, "@"+tsMemberCapture)
	r.moduleKind = moduleKindOf(d)
	r.injectionHost = d.InjectionHost
	r.headRefs = d.HeadRefs == "declaration"
	for key, k := range d.Kinds {
		r.kinds[key] = tsDefKind{Kind: core.SourceKind(k.SourceKind), Container: k.Container, Callable: k.Callable, Titled: k.Titled}
	}
	for _, key := range d.Signature.Kinds {
		k, ok := r.kinds[key]
		if !ok {
			return nil, fmt.Errorf("dialect %s: signature.kinds names %q, no kind of the manifest", d.ID, key)
		}
		k.Signed = true
		r.kinds[key] = k
	}
	return r, nil
}

// TSExtractor implements extractor.Extractor for one language using the
// wazero tree-sitter engine (internal/extractor/tsengine, ADR-021 §4). It is
// parameterized entirely by a tsLangSpec: the grammar(s) to parse with and a
// tree-sitter query (.scm) expressing which nodes are symbol definitions —
// there is no per-language Go code beyond that data (see tsRegistry above
// and internal/extractor/dialects/<id>/).
//
// Performance: a wazero module instantiation (fresh linear memory, data
// segments copied in) costs far more than a CGO ts.NewParser() call, so
// TSExtractor does NOT create one per Extract call the way the CGO
// extractors create a fresh *ts.Parser per call (treesitter.WithTree).
// Instead each (grammar, entry point) variant leases its Parser from the
// process-wide pool (tsengine.AcquireParser, LB-F15) under a key naming
// this extractor, with its compiled queries cached on that Parser: reused
// while the pool keeps it, closed when the pool's six-module LRU cap or its
// two-minute idle bound retires it, and re-instantiated on the next use. fusion's
// pass-3 extraction is documented as sequential/single-goroutine per
// Pipeline (internal/fusion/extract_sink.go's extractAndStore), so e.mu is
// essentially uncontended in practice; it exists so a TSExtractor
// shared across concurrent callers (e.g. two ingests on one long-lived
// daemon Pipeline) degrades to serialized correctness rather than wasm
// linear-memory corruption, never the reverse.
type TSExtractor struct {
	spec *tsLangSpec

	mu sync.Mutex
	// owner prefixes every pool key this extractor leases under, so its
	// Parsers (and the queries cached on them) are its own and Close
	// closes exactly them.
	owner string

	// faults counts engine faults (parse timeout, wasm trap, query-run
	// failure) over this extractor's lifetime (critic M1). Every fault also
	// drops the affected cached parser so the next Extract transparently
	// re-creates it — recovery is ALWAYS parser re-creation, never a
	// fallback to the CGO incumbent extractors (fallback doctrine, plan M2
	// ruling: the incumbents are slated for deletion and must not be a
	// load-bearing path). Surfaced per-ingest as fusion.Report.TSEngineFaults.
	faults atomic.Int64

	// typeRefs counts @reference.class/implementation/type captures over
	// this extractor's lifetime (LB-F4): measured in readings, not stored.
	typeRefs atomic.Int64

	// injectFault is the first part of the file that could not be read in the
	// extraction in progress: an injected range that failed (its dialect,
	// line and reason) or a failed syntax query, "" when none did.
	// ExtractReport reads it; the symbols read stand either way. Guarded by mu.
	injectFault string

	// parses counts every source parse this extractor ran (extract, file
	// specs, injected ranges): the seam the one-parse test reads (EW-52).
	parses atomic.Int64

	// peers maps a variant key to the extractor of the same pipeline that
	// reads that variant's own files (LinkHostedParsers, LB-F550): a hosted
	// range of the variant leases that extractor's pooled Parser. Guarded by
	// mu; nil until linked.
	peers map[string]peerParser
}

// Parses returns the source parses this extractor has run over its lifetime.
func (e *TSExtractor) Parses() int64 { return e.parses.Load() }

// tsParseTotal counts every tags-engine source parse in the process; ParseTotal
// reads it (EW-52, EW-53: a test counts the parses an ingest ran, whichever
// extractor instance ran them).
var tsParseTotal atomic.Int64

// ParseTotal is the number of tags-engine source parses this process has run.
func ParseTotal() int64 { return tsParseTotal.Load() }

// countParse records one source parse.
func (e *TSExtractor) countParse() { e.parses.Add(1); tsParseTotal.Add(1) }

// TypeRefs returns the type references (§3.4) this extractor's queries have
// captured over its lifetime; the harness reads it per file as a delta.
func (e *TSExtractor) TypeRefs() int64 { return e.typeRefs.Load() }

// Name is the registry key the extractor was built for (a tags dialect id,
// or an extractor group such as "javascript").
func (e *TSExtractor) Name() string { return e.spec.name }

// ErrTSEngineFault marks an Extract error as a tree-sitter engine fault
// (parse timeout on pathological input, a wasm trap, or a query-run
// failure) as opposed to a configuration error. fusion's extract loop
// counts errors matching this sentinel (errors.Is) on Report.TSEngineFaults;
// the affected file is fingerprinted like any other extract error (not
// retried until its content or the ExtractorEpoch changes), and the parser
// has already been dropped for re-creation by the time the error returns.
var ErrTSEngineFault = errors.New("tree-sitter engine fault")

// EngineFaults returns the number of engine faults over this extractor's
// lifetime. Zero on a healthy corpus; each fault corresponds to one file
// whose parse or query run was aborted and one parser re-creation.
func (e *TSExtractor) EngineFaults() int64 { return e.faults.Load() }

// noteFault records an engine fault and discards the (possibly dead)
// leased parser — and the queries cached on it — so the next Extract
// instantiates afresh. Caller must hold e.mu.
func (e *TSExtractor) noteFault(l *tsengine.Lease) {
	e.faults.Add(1)
	l.Discard() // best-effort; a timed-out module is already closed
}

// Close releases every grammar module this extractor leased (RT-107): its
// pooled parsers and the queries compiled inside them. The extractor stays
// usable — the next Extract leases afresh. Close does not take e.mu: an
// extraction holds it for its whole parse and query, and the pool already
// defers closing a leased module to its release, so Close never waits for a
// parse (a caller that gave up on one at a deadline would otherwise wait for it).
func (e *TSExtractor) Close() {
	tsengine.CloseParsers(e.owner)
}

// tsOwnerSeq numbers extractors for their pool keys.
var tsOwnerSeq atomic.Uint64

func newTSExtractorFromSpec(spec *tsLangSpec) *TSExtractor {
	return &TSExtractor{spec: spec, owner: fmt.Sprintf("tsx%d|", tsOwnerSeq.Add(1))}
}

// key identifies one (dialect, blob, entry point) triple for the
// parser/query caches — two variants sharing a blob but different entry
// points (the "typescript" grammar's tree_sitter_typescript vs
// tree_sitter_tsx) need their own Parser, since a Parser is bound to one
// TSLanguage at creation, and two dialects on one grammar compile different
// queries.
func (v tsVariant) key() string {
	k := v.rules.id + "|" + v.blob + "|" + v.entryPoint
	if v.id != "" {
		k += "|" + v.id
	}
	return k
}

// NewTSExtractor returns a TSExtractor for a tags-engine dialect id (every
// embedded dialects/<id>/dialect.json with engine "tags") or an extractor
// group (tsExtractorGroups: "javascript" spans the javascript and typescript
// dialects, the extensions fusion registers for the incumbent JSExtractor's
// combined scope).
func NewTSExtractor(name string) (*TSExtractor, error) {
	reg, err := tsRegistry()
	if err != nil {
		return nil, fmt.Errorf("tsextract: dialect registry: %w", err)
	}
	spec, ok := reg[name]
	if !ok {
		return nil, fmt.Errorf("tsextract: unknown language %q", name)
	}
	return newTSExtractorFromSpec(spec), nil
}

// leaseFor leases variant's pooled Parser and returns it with its compiled
// tags query, compiling the query on the Parser's first use. The caller
// releases the lease (or noteFault discards it). Caller must hold e.mu.
func (e *TSExtractor) leaseFor(ctx context.Context, variant tsVariant) (*tsengine.Lease, *tsengine.Query, error) {
	owner := e.owner
	if variant.leaseOwner != "" {
		owner = variant.leaseOwner
	}
	l, err := tsengine.AcquireParser(ctx, owner+variant.key(), variant.blob, variant.entryPoint)
	if err != nil {
		return nil, nil, fmt.Errorf("tsextract[%s]: %w", e.spec.name, err)
	}
	p := l.Parser()
	if q, ok := p.Cached("tags").(*tsengine.Query); ok {
		return l, q, nil
	}
	q, err := p.CompileQuery(variant.rules.query)
	if err != nil {
		l.Discard()
		return nil, nil, fmt.Errorf("tsextract[%s]: compiling %s: %w", e.spec.name, variant.rules.queryFile, err)
	}
	p.SetCached("tags", q)
	return l, q, nil
}

// extOf returns the lowercased extension (including the leading '.') of
// relPath, or "" if there is none.
func extOf(relPath string) string {
	for i := len(relPath) - 1; i >= 0; i-- {
		switch relPath[i] {
		case '.':
			return strings.ToLower(relPath[i:])
		case '/', '\\':
			return ""
		}
	}
	return ""
}

// variantFor is the variant that reads relPath: the one its extension keys,
// else, when the dialect has content-selected variants, the first whose sniff
// matches the head of src, else the default.
func (e *TSExtractor) variantFor(relPath string, src []byte) tsVariant {
	v, ok := e.spec.variantForExt[extOf(relPath)]
	if !ok {
		v = e.spec.defaultVariant
	}
	if len(e.spec.sniffVariants) > 0 && ok && v.rules == e.spec.defaultVariant.rules {
		head := src
		if len(head) > tsSniffWindow {
			head = head[:tsSniffWindow]
		}
		for _, sv := range e.spec.sniffVariants {
			if sv.re.Match(head) {
				return sv.variant
			}
		}
	}
	return v
}

// Extract parses src with this language's tree-sitter grammar, runs its
// query set, and turns the flat matches into core.SymbolNode via generic
// containment-based qualification (see tsDef/resolveParents/qualifyTSDefs
// below) — the same mechanism for every language, driven only by which
// capture kinds are marked Container/Callable in tsRegistry. Output is
// sorted by Line then Name for determinism, matching every other extractor.
func (e *TSExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	variant := e.variantFor(relPath, src)

	e.mu.Lock()
	defer e.mu.Unlock()

	nodes, _, err := e.extractNodesLocked(variant, service, relPath, src, nil, nil)
	e.injectFault = ""
	return nodes, err
}

var _ ReportingExtractor = (*TSExtractor)(nil)

// ExtractReport is Extract and, when an injected range failed to read (a
// budget spent inside a <script>, say), a one-line reason: the host's symbols
// stand and the file is not fully read (ReportingExtractor).
func (e *TSExtractor) ExtractReport(service, relPath string, src []byte) ([]core.SymbolNode, string, error) {
	return e.extractReport(service, relPath, src, nil)
}

func (e *TSExtractor) ExtractCallLines(service, relPath string, src []byte) ([]core.SymbolNode, []CallLines, string, error) {
	nodes, out, why, err := e.ExtractDoor(service, relPath, src, DoorWant{CallLines: true})
	return nodes, out.CallLines, why, err
}

// ExtractDoor is ExtractReport and the requested door-only outputs, each
// indexed by the returned nodes. Bash functions, CSS rules, Python, TypeScript, JavaScript, Java,
// Rust, C#, Kotlin and PHP supply exact-node fingerprints. JSX and TSX cuts return explicit withholds.
// A DocSpans want is claimed only for a dialect with a doc-span rule
// (tsDocRules); any other yields none, as the Fingerprints want does.
func (e *TSExtractor) ExtractDoor(service, relPath string, src []byte, want DoorWant) ([]core.SymbolNode, DoorOut, string, error) {
	dialect := e.variantFor(relPath, src).rules.id
	out := DoorOut{Want: DoorWant{CallLines: want.CallLines, DocSpans: want.DocSpans, Syntax: want.Syntax}}
	switch dialect {
	case "bash", "css", "python", "typescript", "javascript", "rust", "java", "csharp", "kotlin", "php":
		out.Want.Fingerprints, out.Want.Tokens = want.Fingerprints, want.Tokens
	}
	switch dialect {
	case "python", "typescript", "java":
		out.Want.Visibility = want.Visibility
	}
	nodes, why, err := e.extractReport(service, relPath, src, &out)
	return nodes, out, why, err
}

func (e *TSExtractor) extractReport(service, relPath string, src []byte, out *DoorOut) ([]core.SymbolNode, string, error) {
	variant := e.variantFor(relPath, src)
	if out != nil && out.Want.DocSpans && !tsDocSpanDialect(variant.rules.id) {
		out.Want.DocSpans = false
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	e.injectFault = ""
	nodes, _, err := e.extractNodesLocked(variant, service, relPath, src, nil, out)
	why := e.injectFault
	e.injectFault = ""
	return nodes, why, err
}

// noteReadFault records why part of the file could not be read, when no
// earlier part was recorded. Caller holds e.mu.
func (e *TSExtractor) noteReadFault(why string) {
	if e.injectFault == "" {
		e.injectFault = why
	}
}

// noteInjectFault records the first injected range that failed. Caller holds
// e.mu.
func (e *TSExtractor) noteInjectFault(inj tsInjection, err error) {
	if e.injectFault != "" {
		return
	}
	var be *tsengine.BudgetError
	msg := err.Error()
	if errors.As(err, &be) {
		msg = be.Reason()
	}
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if len(msg) > 120 {
		msg = msg[:120]
	}
	e.injectFault = fmt.Sprintf("injected %s range at line %d not read: %s", inj.dialect, inj.row+1, msg)
}

// ExtractWithFileSpecs is Extract and ExtractFileSpecs from one parse and one
// tags-query run (EW-52, O361): nodes is exactly what Extract returns, and
// specs, when ok, exactly what ExtractFileSpecs returns for the same bytes.
// ok is false when specs could not be taken from this parse (a dialect
// preprocessing step swapped the tree, or the references query faulted); the
// caller then asks ExtractFileSpecs, which reproduces the answer or the fault.
func (e *TSExtractor) ExtractWithFileSpecs(service, relPath string, src []byte) (nodes []core.SymbolNode, specs FileSpecs, ok bool, err error) {
	variant := e.variantFor(relPath, src)

	e.mu.Lock()
	defer e.mu.Unlock()

	var out tsSpecsOut
	nodes, _, err = e.extractNodesLocked(variant, service, relPath, src, &out, nil)
	return nodes, out.specs, out.ok, err
}

// tsSpecsOut receives the file specs extractLocked can read from its own
// parse.
type tsSpecsOut struct {
	specs FileSpecs
	ok    bool
}

// extractNodesLocked is Extract's body: the variant's symbols plus its
// injected ranges', sorted. Caller holds e.mu.
func (e *TSExtractor) extractNodesLocked(variant tsVariant, service, relPath string, src []byte, sp *tsSpecsOut, out *DoorOut) ([]core.SymbolNode, []tsInjection, error) {
	nodes, injected, err := e.extractLocked(variant, service, relPath, src, "", 0, true, sp, out)
	if err != nil {
		return nil, nil, err
	}
	if len(injected) > 0 {
		nodes = append(nodes, e.extractInjections(variant.rules, injected, service, relPath, src, nodes, sp, out)...)
	}
	if variant.rules.injectionHost && sp != nil && sp.ok {
		sp.specs = hostDefaultExport(sp.specs) // F2: the file's default export is its module symbol (tsextract_host.go)
	}
	if err := sortNodesWithSidecars(nodes, out); err != nil {
		e.faults.Add(1) // no lease to drop: the extraction itself is misaligned
		return nil, nil, fmt.Errorf("tsextract[%s] %s: door sidecar: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	return nodes, injected, nil
}

// tsInjection is one embedded-language range an injections query found.
type tsInjection struct {
	dialect    string
	start, end uint32
	row        int // 0-based host row the range starts on
}

// extractLocked runs one variant over src and returns its symbols (unsorted)
// and, when withInjections, the injection ranges its injections query found.
// pkgOverride replaces the dialect's package rule when non-empty (an
// injected range takes its host file's package); lineOffset shifts every
// line (an injected range's first row in the host). Caller holds e.mu.
func (e *TSExtractor) extractLocked(variant tsVariant, service, relPath string, src []byte, pkgOverride string, lineOffset int, withInjections bool, sp *tsSpecsOut, out *DoorOut) ([]core.SymbolNode, []tsInjection, error) {
	ctx := context.Background()
	l, q, err := e.leaseFor(ctx, variant)
	if err != nil {
		return nil, nil, err
	}
	defer l.Release() // a no-op after noteFault's Discard
	p := l.Parser()

	e.countParse()
	parsed := src
	if variant.rules.id == "csharp" {
		parsed = csharpRegionText(src)
	}
	tree, err := p.Parse(parsed)
	if err != nil {
		// Engine fault (critic M1 — this was previously a silent nil,nil
		// that fingerprinted the file AND kept reusing a possibly-dead
		// parser): count it, drop the parser for re-creation, and surface a
		// typed error the fusion pipeline counts per-ingest. The pipeline's
		// existing non-fatal extract-error path fingerprints the file so it
		// is not retried until its bytes or the ExtractorEpoch change.
		e.noteFault(l)
		return nil, nil, fmt.Errorf("tsextract[%s] %s: parse: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	treeOpen := true
	defer func() { // the tree preprocessing swaps in, when it does
		if treeOpen {
			tree.Close()
		}
	}()

	rules := variant.rules
	written := src
	swapped := false
	step := rules.preprocess
	if step != nil && rules.keepWrittenSyntax {
		// A clean file, or one the step rewrites nothing in, keeps its tree and the one error run below (LX-53b N-D2a).
		var texts [][]byte
		if flagged, err := tree.RootErrorFlag(); flagged || err != nil {
			texts = step(src)
		}
		if step = nil; len(texts) > 0 {
			step = func([]byte) [][]byte { return texts }
		}
	}
	asWritten := tsErrorRun{p: p, tree: tree, src: written}
	if step != nil && rules.keepWrittenSyntax && out != nil && out.Want.Syntax {
		_, _ = asWritten.run() // before the step closes the tree; a failure is read again below
	}
	if step != nil {
		raw := tree
		if rules.preprocessOneTree {
			tree, src, err = cssPreprocessed(p, tree, src, step)
			treeOpen = tree != nil
		} else {
			tree, src, err = tsPreprocessed(p, tree, src, step, rules.preprocessLenient)
		}
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: preprocess: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
		swapped = tree != raw
		if swapped {
			e.countParse()
			if rules.preprocessSameLength && len(src) == len(written) {
				src = written
			}
		}
	}

	matches, err := q.Run(tree)
	if err != nil {
		e.noteFault(l)
		return nil, nil, fmt.Errorf("tsextract[%s] %s: query: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	if rules.localsQuery != "" {
		matches = keepNonLocalCalls(q, src, matches) // LB-F254: a bare identifier is a call only where no local binds it
	}
	if sp != nil && !swapped {
		// The tree is the one ExtractFileSpecs would parse (src as written),
		// so its tags matches are that call's: take the specs before the
		// symbol pass reads them.
		if fs, serr := e.fileSpecsLocked(l, tree, rules, relPath, src, matches); serr == nil {
			sp.specs, sp.ok = fs, true
		}
	}

	var injected []tsInjection
	if withInjections && rules.injectionsQuery != "" {
		injected, err = e.injectionRanges(variant, l, tree, src)
		if err != nil {
			return nil, nil, err
		}
	}

	var callLocations tsCallLocations
	locations := out.wantsCallLines()
	if locations {
		callLocations, err = readTSCallLocations(p, tree, rules.id)
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: call locations: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
	}
	defs, calls, attaches, typeRefs := splitTSMatchesWith(matches, rules.kinds, src, written, rules.nameNormalizer(), rules.qualifyCalls, locations, callLocations)
	if rules.callName != nil {
		for i := range calls {
			calls[i].text = rules.callName(calls[i].text)
		}
	}
	if rules.id == "bash" {
		var unread string
		if defs, calls, unread = readBashShape(src, rules.kinds, defs, calls); unread != "" {
			e.noteReadFault(unread)
		}
	}
	defs = oneDefPerNode(defs)
	var cssErrors []tsengine.Node
	if rules.id == "css" {
		var templated string
		if defs, calls, templated = cssDropTemplated(written, swapped, defs, calls); templated != "" {
			e.noteReadFault(templated)
		}
		var unread string
		if unread, cssErrors = shapeCSSRead(p, tree, defs); unread != "" {
			e.noteReadFault(unread)
		}
	}
	script := rules.id == "javascript" || rules.id == "typescript"
	if script {
		methods, err := scriptObjectMethods(p, tree, src, rules.kinds["method"])
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: object methods: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
		assigned, err := scriptAssignments(p, tree, src, rules.kinds, defs)
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: assignments: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
		bound, unread, err := scriptPatternNames(p, tree, src, rules.kinds["constant"])
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: binding patterns: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
		if unread != "" {
			e.noteReadFault(unread)
		}
		// A tags query may already define a hoisted name as a function.
		named := map[uint32]bool{}
		for _, d := range defs {
			named[d.nameStart] = true
		}
		bound = slices.DeleteFunc(bound, func(d *tsDef) bool { return named[d.nameStart] })
		if methods = append(append(methods, assigned...), bound...); len(methods) > 0 {
			defs = append(defs, methods...)
			slices.SortStableFunc(defs, func(a, b *tsDef) int { return cmp.Compare(a.start, b.start) })
		}
	}
	tsSignatureLeads(matches, defs)
	if rules.id == "kotlin" {
		lost, err := kotlinLostFunction(p, tree)
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: functions: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
		if lost {
			e.noteReadFault(tsSyntaxError)
		}
		kotlinSignatureLeads(src, defs)
	}
	comments, err := tsComments(p, tree)
	if err != nil {
		e.noteFault(l)
		return nil, nil, fmt.Errorf("tsextract[%s] %s: comments: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	var literals, broken []tsengine.Node
	if names := tsLiteralTypes[rules.id]; len(names) > 0 {
		if literals, err = tsNodes(p, tree, "signature-literals", names); err == nil {
			broken, err = tsNodes(p, tree, "signature-errors", []string{"ERROR", "MISSING"})
		}
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: literals: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
	}
	for _, d := range defs {
		d.comments, d.literals, d.broken = comments, literals, broken
	}
	e.typeRefs.Add(int64(typeRefs))
	resolveTSParents(defs)
	qualifyTSDefs(defs, rules)
	if rules.id == "sql" {
		var unread string
		if defs, unread = sqlRoutines(src, defs, lineOffset); unread != "" {
			e.noteReadFault(unread)
		}
	}
	all := defs
	defs = scopeTSMembers(matches, defs, src, rules) // LB-F241: @member marks (tsextract_members.go); no-op without them
	if rules.id == "python" {
		keepPythonAttributeCalls(matches, all, defs, attaches) // LP2-239 (pythonmembers.go)
	}
	if rules.splitCalls {
		calls = splitTSCallSites(calls) // wave lf5: one callee per token of a set (tsextract_callsowner.go)
	}
	if !rules.callsToModule {
		attachTSCalls(defs, calls, locations, attaches...)
	}
	defs = mintTSModule(defs, calls, attaches, src, rules, withInjections, locations) // K18: the file's module symbol (tsextract_module.go); no-op without module_symbol and for an injected range
	// Added after calls and members are read: a namespace owns no call, and its
	// members keep their keys.
	if kind, ok := rules.kinds["namespace"]; ok && script {
		namespaces, unread, err := scriptNamespaceNames(p, tree, src, kind)
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: namespaces: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
		if unread != "" {
			e.noteReadFault(unread)
		}
		if len(namespaces) > 0 {
			for _, d := range namespaces {
				d.comments = comments
			}
			defs = append(defs, namespaces...)
			slices.SortStableFunc(defs, func(a, b *tsDef) int { return cmp.Compare(a.start, b.start) })
		}
	}
	var docs []DocSpan
	if out.wantsDocSpans() && withInjections && lineOffset == 0 {
		// LX-6: the file's own definitions; an injected range's read 0 (tsextract_docspans.go)
		docs, err = readTSDocSpans(p, tree, rules, src, defs)
		if err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: doc spans: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
	}

	// LX-53b N-D2a: the file's one run of the error query. On a whole-file
	// read the fingerprint guard and the syntax report both read it, so the
	// first of the two runs it, ahead of the fingerprint read.
	errorRun := tsErrorRun{p: p, tree: tree, src: written}
	if asWritten.done && asWritten.err == nil && asWritten.report.Count > 0 {
		if n, ok := errorRun.count(); !swapped || ok && n > 0 {
			errorRun = asWritten
		}
	}
	guardCount := errorRun.count
	if !withInjections || len(injected) > 0 {
		guardCount = func() (int, bool) { // an injected range keeps the guard's own count
			n, err := tsErrorCount(p, tree)
			return n, err == nil
		}
	}
	pkg := pkgFromPath(relPath)
	switch {
	case pkgOverride != "":
		pkg = pkgOverride
	case rules.packageStrategy == "none":
		pkg = ""
	case rules.packageStrategy == "file": // F1, LB-F519: the base name WITH its extension (X.psd1 beside X.psm1)
		pkg = relPath[strings.LastIndexAny(relPath, `/\`)+1:]
	case rules.packageStrategy == "capture":
		tsPackageFromCapture(matches, src, defs, pkg)
	}
	var python *pythonFacts
	var bash *bashFacts
	var css *cssFacts
	var typescript *tsFingerprintFile
	var javascript *jsFingerprintFile
	var rust *rustFile
	var java *javaFacts
	var csharp *csharpFingerprintFile
	var tokens *tokenFile
	tokenized := out.wantsFingerprints() && out.Want.Tokens && tokenDialects[rules.id].ends != nil
	// Java reads its own tokens from src as written; the swapped tree of its
	// same-length rewrite gives the same ranges. So does the tree of a repaired
	// TypeScript file (LP2-241), whose blanked words are read back as tokens.
	// The token reader takes every tree of the same-length TypeScript rewrite.
	var repair TSRepair
	repaired := false
	if swapped && rules.id == "typescript" && out != nil {
		repair, repaired = RepairTypeScript(written)
	}
	if out.wantsFingerprints() && (!swapped || repaired || rules.id == "java" || rules.id == "css" || tokenized) {
		switch {
		case tokenized || rules.id == "kotlin" || rules.id == "php":
			tokens = readTokenFingerprints(p, tree, rules.id, src, defs, repair.Blanked, guardCount)
		case rules.id == "csharp":
			csharp = readCSharpFingerprints(p, tree, src, guardCount)
		case rules.id == "bash":
			bash = readBashFacts(p, tree, src)
		case rules.id == "css":
			css = readCSSFacts(src)
			css.claim(defs, cssErrors)
		case rules.id == "python":
			python = readPythonFacts(p, tree, src)
		case rules.id == "typescript" && variant.entryPoint == "tree_sitter_typescript":
			typescript = readTypeScriptFingerprints(p, tree, relPath, src, guardCount)
			typescript.addBlanked(repair.Blanked)
		case rules.id == "javascript":
			javascript = readJavaScriptFingerprints(p, tree, relPath, src, guardCount)
		case rules.id == "rust":
			rust = readRustFingerprints(src, guardCount)
		case rules.id == "java":
			java = readJavaFacts(p, tree, src, guardCount)
		}
	}
	var visibility *visibilityFacts
	if out.wantsVisibility() && (!swapped || repaired) {
		visibility = readVisibilityFacts(p, tree, rules.id, src)
	}
	if script || rules.id == "python" {
		if err := decoratedLines(p, tree, src, defs); err != nil {
			e.noteFault(l)
			return nil, nil, fmt.Errorf("tsextract[%s] %s: decorators: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
		}
	}
	if rules.id == "csharp" {
		defs = slices.DeleteFunc(defs, func(d *tsDef) bool { return isCSharpExtensionBlock(src, d) })
	}
	nodes := make([]core.SymbolNode, 0, len(defs))
	for _, d := range defs {
		p := pkg
		if d.pkg != "" {
			p = d.pkg
		}
		n := core.SymbolNode{
			Service:  service,
			Package:  p,
			Name:     d.qualName,
			Kind:     d.kind,
			FilePath: relPath,
			Line:     d.line + lineOffset,
			EndLine:  tsEndLine(src, d) + lineOffset,
			Tier:     core.TierVerified,
			Calls:    d.calls,
		}
		if d.callable || d.signed {
			// A Kotlin function without a body shows its whole header.
			n.Signature = tsSignature(src, d, rules.sigMax, d.declared || d.kind == "KotlinFunction")
		}
		nodes = append(nodes, n)
		if locations {
			out.CallLines = append(out.CallLines, d.callLines(lineOffset))
		}
		if out.wantsVisibility() {
			out.Visibility = append(out.Visibility, visibility.mark(d))
		}
		if out.wantsFingerprints() {
			switch rules.id {
			case "csharp":
				out.Fingerprints = append(out.Fingerprints, csharp.fingerprint(d))
			case "typescript":
				if tokenized {
					out.Fingerprints = append(out.Fingerprints, tokens.fingerprint(d))
				} else {
					out.Fingerprints = append(out.Fingerprints, typescript.fingerprint(d))
				}
			case "javascript":
				out.Fingerprints = append(out.Fingerprints, javascript.fingerprint(d))
			case "bash":
				out.Fingerprints = append(out.Fingerprints, bash.fingerprint(d))
			case "css":
				out.Fingerprints = append(out.Fingerprints, cssFingerprint(css, d))
			case "python":
				out.Fingerprints = append(out.Fingerprints, python.fingerprint(d))
			case "rust":
				out.Fingerprints = append(out.Fingerprints, rust.fingerprint(d))
			case "java":
				out.Fingerprints = append(out.Fingerprints, java.fingerprint(d))
			case "kotlin", "php":
				out.Fingerprints = append(out.Fingerprints, tokens.fingerprint(d))
			}
			if d.lead.EndByte != 0 {
				fp := &out.Fingerprints[len(out.Fingerprints)-1]
				fp.Node = startAtDecorator(fp.Node, src, d.lead)
			}
		}
		if out.wantsDocSpans() {
			var span DocSpan
			if docs != nil {
				span = docs[len(nodes)-1]
			}
			out.DocSpans = append(out.DocSpans, span)
		}
	}
	if out != nil && out.Want.Syntax && withInjections && len(injected) == 0 && (!swapped || rules.preprocessSameLength) {
		if report, reportErr := errorRun.run(); reportErr == nil {
			out.Syntax = report
		} else {
			// LX-53b N-D2b: the count never goes missing in silence. The
			// read is incomplete; the symbols read stand.
			e.noteReadFault(tsSyntaxQueryFailed)
		}
	}
	if errorRun.done && errorRun.err != nil {
		// The fault is noted after the parser's last use on this file: the
		// tree is closed first, and the lease discarded after it.
		tree.Close()
		treeOpen = false
		e.noteFault(l)
	}
	return nodes, injected, nil
}

// tsSyntaxQueryFailed is the door's reason when the error query failed on a
// whole-file read that asked for the syntax report (LX-53b N-D2b).
const tsSyntaxQueryFailed = "syntax-query-failed"

// tsErrorRun is a read's one run of the error query (LX-53b N-D2a), made by
// its first reader: the syntax report, or the fingerprint guard, which reads
// the report's count. done when it ran, err when it failed. After a failure
// the parser is used for nothing more on the file.
type tsErrorRun struct {
	p      *tsengine.Parser
	tree   *tsengine.Tree
	src    []byte
	report SyntaxReport
	err    error
	done   bool
}

func (r *tsErrorRun) run() (SyntaxReport, error) {
	if !r.done {
		// LX-3c: a root whose error cost is zero holds no ERROR and no MISSING
		// node, so the error query would match nothing: the report is clean and
		// the query does not run. A set flag, or a flag read that fails, runs
		// the query as before, and its outcome decides. A failed flag read is
		// not a fault.
		if flagged, err := r.tree.RootErrorFlag(); !flagged && err == nil {
			r.report, r.err, r.done = cleanSyntax(), nil, true
			return r.report, r.err
		}
		r.report, r.err = tsSyntax(r.p, r.tree, r.src)
		r.done = true
	}
	return r.report, r.err
}

// count is the tree's error count as the fingerprint guard reads it; ok is
// false when the run failed, and then there are no fingerprints.
func (r *tsErrorRun) count() (int, bool) {
	report, err := r.run()
	return report.Count, err == nil
}

// tsPreprocessed applies a dialect's pre-parse step (O148): when tree has a
// syntax error, each text pre gives is parsed in turn, and the first tree
// with none replaces tree, its text src. A file that parses as written is
// read as written. Every tree not returned is closed.
func tsPreprocessed(p *tsengine.Parser, tree *tsengine.Tree, src []byte, pre func([]byte) [][]byte, lenient bool) (*tsengine.Tree, []byte, error) {
	res, err := tsPreprocessedAt(p, tree, src, pre, lenient)
	return res.Tree, res.Text, err
}

// ProbeParseResult is which text the extractor reads a file as: the tree and
// text, Candidate (0 for the file as written, k for the pre-parse step's k-th
// text) of Candidates texts the step gave, and the errors as written.
type ProbeParseResult struct {
	Tree                  *tsengine.Tree
	Text                  []byte
	Candidate, Candidates int
	WrittenErrors         int
}

// tsPreprocessedAt is tsPreprocessed, saying which text it chose.
func tsPreprocessedAt(p *tsengine.Parser, tree *tsengine.Tree, src []byte, pre func([]byte) [][]byte, lenient bool) (ProbeParseResult, error) {
	res := ProbeParseResult{Tree: tree, Text: src}
	raw, err := tsErrorCount(p, tree)
	res.WrittenErrors = raw
	if err != nil || raw == 0 {
		return res, err
	}
	texts := pre(src)
	res.Candidates = len(texts)
	for k, text := range texts {
		t2, err := p.Parse(text)
		if err != nil {
			return res, err
		}
		n, err := tsErrorCount(p, t2)
		if err != nil {
			t2.Close()
			return res, err
		}
		if n > 0 && !(lenient && n < raw) {
			t2.Close()
			continue
		}
		tree.Close()
		res.Tree, res.Text, res.Candidate = t2, text, k+1
		return res, nil
	}
	return res, nil
}

// tsErrorCount is the number of ERROR and MISSING nodes in tree.
func tsErrorCount(p *tsengine.Parser, tree *tsengine.Tree) (int, error) {
	q, ok := p.Cached("errors").(*tsengine.Query)
	if !ok {
		var err error
		if q, err = p.CompileQuery(tsErrorQuery); err != nil {
			return 0, err
		}
		p.SetCached("errors", q)
	}
	ms, err := q.Run(tree)
	return len(ms), err
}

// injectionRanges runs variant's injections query over tree: every
// @injection.content capture whose pattern sets a static
// injection.language naming a registered tags dialect, sorted by start.
// Caller holds e.mu.
func (e *TSExtractor) injectionRanges(variant tsVariant, l *tsengine.Lease, tree *tsengine.Tree, src []byte) ([]tsInjection, error) {
	p := l.Parser()
	iq, ok := p.Cached("injections").(*tsengine.Query)
	if !ok {
		var err error
		iq, err = p.CompileQuery(variant.rules.injectionsQuery)
		if err != nil {
			return nil, fmt.Errorf("tsextract[%s]: compiling injections of %s: %w", e.spec.name, variant.rules.id, err)
		}
		p.SetCached("injections", iq)
	}
	matches, err := iq.Run(tree)
	if err != nil {
		e.noteFault(l)
		return nil, fmt.Errorf("tsextract[%s]: injections query: %w: %w", e.spec.name, err, ErrTSEngineFault)
	}
	if _, err := tsRegistry(); err != nil {
		return nil, err
	}
	var out []tsInjection
	for _, m := range matches {
		lang := iq.PatternSetting(m.PatternIndex, "injection.language")
		if _, known := tsDialectMap[lang]; !known {
			continue
		}
		for _, c := range m.Captures {
			if c.Name == "injection.content" && c.Node.EndByte > c.Node.StartByte && int(c.Node.EndByte) <= len(src) {
				out = append(out, tsInjection{dialect: lang, start: c.Node.StartByte, end: c.Node.EndByte, row: int(c.Node.StartRow)})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].start != out[j].start {
			return out[i].start < out[j].start
		}
		return out[i].dialect < out[j].dialect
	})
	return out, nil
}

// extractInjections (LB-F6, design §3.6) runs each injected dialect over
// its byte range as its own document: lines offset into the host, the host
// file's package, one level deep (an injected range's own injections are
// not run), and no qualification across the boundary — injected symbols
// never nest under host definitions. A range whose extraction faults is
// skipped (the fault is counted); the host's symbols stand. A host whose
// manifest names injection_host (F2) also takes each range's file specs into
// sp and its top-level calls onto its module symbol (extractHostedInjections).
// Caller holds e.mu.
func (e *TSExtractor) extractInjections(rules *tsDialectRules, injected []tsInjection, service, relPath string, src []byte, host []core.SymbolNode, sp *tsSpecsOut, door *DoorOut) []core.SymbolNode {
	pkg := pkgFromPath(relPath)
	if len(host) > 0 && host[0].Package != "" {
		pkg = host[0].Package
	}
	if rules.injectionHost {
		return e.extractHostedInjections(rules, injected, service, relPath, src, pkg, host, sp, door)
	}
	var out []core.SymbolNode
	for _, inj := range injected {
		v := tsDialectMap[inj.dialect].defaultVariant
		nodes, _, err := e.extractLocked(v, service, relPath, src[inj.start:inj.end], pkg, inj.row, false, nil, door)
		if err != nil {
			e.noteInjectFault(inj, err)
			continue
		}
		out = append(out, nodes...)
	}
	return out
}

// tsDef is one query-captured symbol definition, positioned by byte range so
// containment (nesting) can be recovered without ever walking the tree
// directly — the query already told us exactly which nodes matter.
type tsDef struct {
	kind       core.SourceKind
	container  bool
	callable   bool
	signed     bool // a signature.kinds kind: signed like a callable (LB-F290)
	titled     bool // the kind's titled (TQ-27): a quoted title, nested under an enclosing titled def of its kind
	macro      bool // a @definition.macro: the preprocessor has no scope, so no @local.scope drops it
	leaf       bool // a @definition.member_constant: never the parent of another definition
	name       string
	start, end uint32
	line       int
	// defLine is the DEFINITION node's own start line (defNode.Line()),
	// independent of `line` above (nameNode.Line() -- see splitTSMatchesWith).
	// tsEndLine adds its within-range newline count to THIS, never to
	// `line`: the two diverge exactly when N names share one definition
	// (CSS's grouped selector list is the only case today), and using
	// `line` there double-counts the gap between the name and the
	// definition's own start, both for group members after the first.
	defLine int
	// lead is the first decorator written before the definition node.
	lead tsengine.Node
	// member marks a method of an object literal.
	member bool
	// spanEnd extends the reported span without affecting lexical ownership.
	spanEnd   uint32
	parent    int    // index into the defs slice, -1 if none
	bodyStart uint32 // start of the @body capture, when hasBody
	hasBody   bool
	// declared marks a @declared match: a declaration without a body whose
	// signature runs to its end.
	declared bool
	static   bool // @modifier.static separates the class and instance sides of a member
	// unowned marks a member of an object expression inside a local scope.
	unowned bool
	// sigStart is where the signature starts when it does not start at the
	// node: the first @signature.lead of the chain ending here (TQ-27).
	sigStart    uint32
	hasSigStart bool
	comments    []tsengine.Node // the file's comments, by start byte
	literals    []tsengine.Node // the file's literals by start byte, for a grammar-cut dialect
	broken      []tsengine.Node // the file's ERROR and MISSING nodes, for a grammar-cut dialect
	pkg         string          // @scope.package's answer (LB-F5), "" for the file default
	qualName    string
	callSet     map[string]struct{}
	callSites   map[tsCallSpan]int
	calls       []string
	pattern     uint16 // the query pattern that named it (oneDefPerNode)
	parts       int    // name.part captures the name was joined from (tsNameParts), 0 for a plain @name
	nameStart   uint32 // the name node's first byte (the doc-span binder's prefix end, LX-6)
	unproven    bool   // the span may be wrong, so it gets no fingerprint
}

type tsCallSite struct {
	text       string
	start, end uint32
	position   tsCallPosition
	parts      int // name.part captures the callee was joined from (tsNameParts), 0 for a plain @name
}

type tsCallPosition struct {
	offset uint32
	line   int
}

// A shared capture (such as a macro's argument list) can contain distinct
// callee names at different offsets. Collapse only repeat matches for the
// same target, capture span, and callee position.
type tsCallSpan struct {
	target     string
	start, end uint32
	nameOffset uint32
}

func (d *tsDef) recordCall(c tsCallSite) {
	if c.position.line == 0 {
		return
	}
	if d.callSites == nil {
		d.callSites = make(map[tsCallSpan]int)
	}
	span := tsCallSpan{c.text, c.start, c.end, c.position.offset}
	// A narrower callee capture can start later within the same site.
	if c.position.line > d.callSites[span] {
		d.callSites[span] = c.position.line
	}
}

func (d *tsDef) callLines(offset int) CallLines {
	if len(d.callSites) == 0 {
		return nil
	}
	lines := make(CallLines)
	for site, line := range d.callSites {
		lines[site.target] = append(lines[site.target], line+offset)
	}
	// HK-8: the map walk above is unordered; each target's lines are emitted
	// ascending (duplicates kept) at the place they are produced.
	for _, ls := range lines {
		slices.Sort(ls)
	}
	return lines
}

// tsCallAttach gives the calls inside from (a decorator, a module-level
// variable's statement) to the definition whose node spans exactly to — a
// call no callable definition encloses still has an owner (LB-F65). A query
// says so with one match capturing @calls.to (that definition's node) and
// @calls.from; a dialect whose query has neither is unaffected.
type tsCallAttach struct {
	toStart, toEnd     uint32
	fromStart, fromEnd uint32
	toName             string // when set, picks among the definitions of one node
}

// typeRefCaptures are the reference captures §3.4 counts but does not store
// until a consumer exists.
var typeRefCaptures = map[string]bool{"reference.class": true, "reference.implementation": true, "reference.type": true}

// tsCalleeName is a call site's callee (LB-F4, design §3.4): the @name
// captured inside the match's @reference.call when the query has one (the
// tags convention), else the @reference.call node's own text (the five
// pre-manifest queries capture the callee expression itself). ok is false
// when the match has no @reference.call.
func tsCalleeName(m tsengine.Match, src []byte, locations bool) (callee string, site tsengine.Node, position tsCallPosition, ok bool) {
	var name *tsengine.Node
	for i := range m.Captures {
		c := &m.Captures[i]
		switch c.Name {
		case "reference.call":
			site, ok = c.Node, true
		case "name":
			n := c.Node
			name = &n
		}
	}
	if !ok {
		return "", site, tsCallPosition{}, false
	}
	if name != nil && name.StartByte >= site.StartByte && name.EndByte <= site.EndByte {
		text := name.Text(src)
		position = tsCallPosition{name.StartByte, name.Line()}
		if locations && strings.Contains(text, "\n") && strings.Contains(text, "::") {
			position.line += scopedCallNameLineOffset(text)
		}
		return text, site, position, true
	}
	position = tsCallPosition{site.StartByte, site.Line()}
	if sel, n := tsNameParts(m, src, &site); n > 0 {
		return sel, site, position, true
	}
	text := site.Text(src)
	if locations && strings.Contains(text, "\n") {
		// A whole callee such as a receiver chain can start before the
		// selected identifier. Its final identifier is on the last
		// non-trivia line of the capture. Other expressions use its start.
		end := strings.TrimRightFunc(text, func(r rune) bool { return r == '!' || unicode.IsSpace(r) })
		if last, _ := utf8.DecodeLastRuneInString(end); last == '_' || unicode.IsLetter(last) || unicode.IsDigit(last) {
			position.line += strings.Count(end, "\n")
		}
	}
	return text, site, position, true
}

// scopedCallNameLineOffset locates the named token in a C++ @name capture.
// This uses the same template argument boundaries as target normalization.
func scopedCallNameLineOffset(text string) int {
	operator := operatorKeyword(text)
	head := text
	if operator >= 0 {
		head = text[:operator]
	}
	name := stripTemplateArgs(head, true)
	// The C++ grammar can recover an entire declaration as a callee.
	// Its trailing token is no basis for moving the reference there.
	if strings.ContainsAny(name, "{};\\/") {
		return 0
	}
	if operator >= 0 {
		after := text[operator+len("operator"):]
		space := len(after) - len(strings.TrimLeftFunc(after, unicode.IsSpace))
		return strings.Count(text[:operator+len("operator")+space], "\n")
	}
	sep := strings.LastIndex(name, "::")
	if sep < 0 {
		return 0
	}
	prefix, leaf := name[:sep+2], name[sep+2:]
	space := len(leaf) - len(strings.TrimLeftFunc(leaf, unicode.IsSpace))
	return strings.Count(prefix+leaf[:space], "\n")
}

// tsNameParts joins a match's @name.part captures into one name, each part
// followed by ':' (an Objective-C selector `initWithFrame:style:` is a run of
// keyword identifiers split by their arguments, so no single node holds it):
// the parts are taken in document order, n is how many there were, and a match
// with none answers ("", 0). A query writes one pattern per arity, and a
// pattern for a shorter selector also matches a longer one's leading keywords,
// so dropShorterParts keeps only the longest per definition or call site.
func tsNameParts(m tsengine.Match, src []byte, within *tsengine.Node) (string, int) {
	var b strings.Builder
	n := 0
	for i := range m.Captures {
		c := &m.Captures[i]
		if c.Name != "name.part" {
			continue
		}
		if within != nil && (c.Node.StartByte < within.StartByte || c.Node.EndByte > within.EndByte) {
			continue
		}
		b.WriteString(c.Node.Text(src))
		b.WriteByte(':')
		n++
	}
	return b.String(), n
}

// dropShorterParts removes every definition and call site that a longer
// name.part match over the same span supersedes (see tsNameParts).
func dropShorterParts(defs []*tsDef, calls []tsCallSite) ([]*tsDef, []tsCallSite) {
	type span struct{ start, end uint32 }
	longestDef := map[span]int{}
	for _, d := range defs {
		if d.parts > 0 {
			k := span{d.start, d.end}
			longestDef[k] = max(longestDef[k], d.parts)
		}
	}
	longestCall := map[span]int{}
	for _, c := range calls {
		if c.parts > 0 {
			k := span{c.start, c.end}
			longestCall[k] = max(longestCall[k], c.parts)
		}
	}
	if len(longestDef) == 0 && len(longestCall) == 0 {
		return defs, calls
	}
	keepDefs := defs[:0:0]
	for _, d := range defs {
		if d.parts > 0 && d.parts < longestDef[span{d.start, d.end}] {
			continue
		}
		keepDefs = append(keepDefs, d)
	}
	keepCalls := calls[:0:0]
	for _, c := range calls {
		if c.parts > 0 && c.parts < longestCall[span{c.start, c.end}] {
			continue
		}
		keepCalls = append(keepCalls, c)
	}
	return keepDefs, keepCalls
}

// qualifiedCallee is a call site's callee under the manifest's
// calls.qualify (LB-F65): the called name joined to its receiver
// (@call.receiver, by ".") or its scope (@call.scope, by "::") when the
// match captures one inside @reference.call, else the whole callee
// expression compacted (compactCallee). Either way the text after the last
// '.' or ':' is the called name, as BareName and the store's CalleeName
// read it.
func qualifiedCallee(m tsengine.Match, src []byte, callee string, site tsengine.Node) string {
	var named bool
	var recv, scope *tsengine.Node
	for i := range m.Captures {
		c := &m.Captures[i]
		if c.Node.StartByte < site.StartByte || c.Node.EndByte > site.EndByte {
			continue
		}
		switch c.Name {
		case "name":
			named = true
		case "call.receiver":
			n := c.Node
			recv = &n
		case "call.scope":
			n := c.Node
			scope = &n
		}
	}
	if !named {
		return compactCallee(callee)
	}
	switch {
	case scope != nil:
		if q, ok := compactExpr(scope.Text(src), true); ok && q != "" {
			return q + "::" + callee
		}
	case recv != nil:
		if q, ok := compactExpr(recv.Text(src), true); ok && q != "" && q != "()" {
			return q + "." + callee
		}
		return "()." + callee // a receiver with no name of its own: (new Foo)->bar()
	}
	return callee
}

// compactCallee is a whole callee expression as stored call text (LB-F65):
// compactExpr's, unless it ends in no name (a subscript or a call's result
// called), when it names no callee: "". A text whose groups the compaction
// cannot follow (a quote or bracket inside a comment or a regular
// expression) is kept as written, whitespace collapsed: its last segment is
// still the called name.
func compactCallee(text string) string {
	out, ok := compactExpr(text, false)
	if !ok {
		return strings.Join(strings.Fields(text), "")
	}
	if strings.HasSuffix(out, ")") || strings.HasSuffix(out, "]") || strings.HasSuffix(out, "}") {
		return ""
	}
	return out
}

// compactExpr is a callee, receiver or scope expression compacted (LB-F65):
// whitespace dropped, the contents of every (), [] and {} group dropped
// (string literals inside them skipped; a ' after a letter or digit is an
// apostrophe, not a quote), `->` and `?->` (PHP) and `?.` (TypeScript) read
// as '.', TypeScript's non-null `!` after a name or group dropped (LB-F172),
// and with sigils PHP's `$` before a name dropped. ok is false when a group
// never closes.
func compactExpr(text string, sigils bool) (string, bool) {
	var b strings.Builder
	depth := 0
	var quote byte
	for i := 0; i < len(text); i++ {
		c := text[i]
		if depth > 0 {
			switch {
			case quote != 0:
				if c == '\\' {
					i++
				} else if c == quote {
					quote = 0
				}
			case c == '"' || c == '`' || (c == '\'' && (i == 0 || !isIdentByte(text[i-1]))):
				quote = c
			case c == '(' || c == '[' || c == '{':
				depth++
			case c == ')' || c == ']' || c == '}':
				depth--
				if depth == 0 {
					b.WriteByte(c)
				}
			}
			continue
		}
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
		case c == '(' || c == '[' || c == '{':
			depth++
			b.WriteByte(c)
		case sigils && c == '$' && i+1 < len(text) && isIdentByte(text[i+1]):
		case c == '?' && i+1 < len(text) && text[i+1] == '.':
		case c == '!' && i > 0 && (isIdentByte(text[i-1]) || text[i-1] == '$' || text[i-1] == ')' || text[i-1] == ']') && (i+1 == len(text) || text[i+1] != '='):
			// TypeScript's non-null assertion (`a!.b`, `f!()`) is no part of a name.
		case c == '?' && i+2 < len(text) && text[i+1] == '-' && text[i+2] == '>':
		case c == '-' && i+1 < len(text) && text[i+1] == '>':
			b.WriteByte('.')
			i++
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), depth == 0
}

// splitTSMatchesWith separates a query's flat match list into definitions (a
// "name" + "definition.<kind>" capture pair) and call sites (a
// "reference.call" capture, its callee per tsCalleeName, qualified under the
// manifest's calls.qualify) using src to resolve capture text, returns the
// query's call attachments (@calls.to, @calls.from), and counts type
// references (typeRefCaptures).
func splitTSMatchesWith(matches []tsengine.Match, kinds map[string]tsDefKind, src, written []byte, norm func(string) string, qualify, locations bool, callLocations tsCallLocations) ([]*tsDef, []tsCallSite, []tsCallAttach, int) {
	var defs []*tsDef
	var calls []tsCallSite
	var attaches []tsCallAttach
	typeRefs := 0
	type span struct{ start, end uint32 }
	var notCalls map[span]bool
	var locals, objects []span
	var fileSpans []*tsDef
	var fileSpanEnds []tsengine.Node
	for _, m := range matches {
		if n, ok := tsCaptureOf(m, "local.scope"); ok {
			locals = append(locals, span{n.StartByte, n.EndByte})
			continue
		}
		if n, ok := tsCaptureOf(m, "local.kept"); ok {
			objects = append(objects, span{n.StartByte, n.EndByte})
			continue
		}
		if n, ok := tsCaptureOf(m, "call.none"); ok {
			if notCalls == nil {
				notCalls = map[span]bool{}
			}
			notCalls[span{n.StartByte, n.EndByte}] = true
			continue
		}
		if callee, site, position, ok := tsCalleeName(m, src, locations); ok {
			if qualify {
				callee = qualifiedCallee(m, src, callee, site)
			}
			if norm != nil && callee != "" {
				callee = norm(callee)
			}
			if callee != "" {
				_, parts := tsNameParts(m, src, &site)
				if locations {
					position = callLocations.position(m, site, position, callee, src)
				}
				calls = append(calls, tsCallSite{text: callee, start: site.StartByte, end: site.EndByte, position: position, parts: parts})
			}
			continue
		}
		if a, ok := tsCallAttachOf(m); ok {
			attaches = append(attaches, a)
			continue
		}
		var nameNode, defNode, bodyNode, endNode, fromNode *tsengine.Node
		var defSuffix string
		var spanEnd uint32
		fileSpan, declared, static := false, false, false
		var receiver tsengine.Node
		for i := range m.Captures {
			c := &m.Captures[i]
			switch {
			case typeRefCaptures[c.Name]:
				typeRefs++
			case c.Name == "calls.from":
				n := c.Node
				fromNode = &n
			case c.Name == "name":
				n := c.Node
				nameNode = &n
			case c.Name == "body":
				n := c.Node
				bodyNode = &n
			case c.Name == capReceiver:
				receiver = c.Node
			case c.Name == "modifier.static":
				static = true
			case c.Name == "declared":
				declared = true
			case c.Name == "span.file":
				fileSpan = true
			case c.Name == "span.file-end":
				fileSpanEnds = append(fileSpanEnds, c.Node)
			case c.Name == "span.directive":
				spanEnd = continuedDirectiveEnd(src, c.Node.StartByte)
			case c.Name == "end":
				n := c.Node
				endNode = &n
			case strings.HasPrefix(c.Name, "definition."):
				n := c.Node
				defNode = &n
				defSuffix = strings.TrimPrefix(c.Name, "definition.")
			}
		}
		partName, parts := tsNameParts(m, src, nil)
		if defNode == nil || (nameNode == nil && parts == 0) {
			continue
		}
		dk, ok := kinds[defSuffix]
		if !ok {
			continue
		}
		var name string
		if nameNode != nil {
			name = nameNode.Text(src)
			if receiver.EndByte != 0 {
				// `def obj.x` is named as written.
				name = string(src[receiver.StartByte:nameNode.EndByte])
			}
		} else {
			// A selector: the first keyword names the definition's row
			// (a name.part capture is a name, tsNameParts).
			name = partName
			for i := range m.Captures {
				if m.Captures[i].Name == "name.part" {
					n := m.Captures[i].Node
					nameNode = &n
					break
				}
			}
		}
		if norm != nil {
			name = norm(name)
		}
		if name == "" {
			continue
		}
		if dk.Titled {
			name = strconv.Quote(name)
		}
		d := &tsDef{
			macro:     defSuffix == "macro",
			leaf:      defSuffix == "member_constant",
			kind:      dk.Kind,
			container: dk.Container,
			callable:  dk.Callable,
			signed:    dk.Signed,
			titled:    dk.Titled,
			name:      name,
			start:     defNode.StartByte,
			end:       defNode.EndByte,
			// The definition's OWN name's row, not the (possibly
			// shared) definition node's row: for a single name per
			// definition -- every kind but one -- the two coincide, so
			// this changes nothing. CSS's grouped selector list is the
			// exception a query alone cannot express: one rule_set
			// (@definition.selector, needed whole for a correct
			// EndLine -- the rule's closing brace) produces N matches,
			// one per comma-separated @name, each on its OWN source
			// line when the group spans multiple lines. Before this,
			// every selector past the first inherited the rule_set's
			// STARTING line -- up to many lines wrong, both in the
			// store (a wrong find_symbol/references location) and
			// against ctags, which reports each selector's real line
			// (design section 1.4's matching tolerance is |line delta| <= 2).
			line:      nameNode.Line(),
			defLine:   defNode.Line(),
			spanEnd:   spanEnd,
			parent:    -1,
			pattern:   m.PatternIndex,
			parts:     parts,
			nameStart: nameNode.StartByte,
			declared:  declared,
			static:    static,
		}
		// @end: a grammar that puts a callable's body in a sibling of its
		// signature (tree-sitter-dart) has no node spanning both, so the match
		// captures the sibling and the definition reaches its end. Never shorter.
		if endNode != nil && endNode.StartByte >= d.start && endNode.EndByte > d.end {
			d.end = endNode.EndByte
		}
		if bodyNode != nil && bodyNode.StartByte >= d.start && bodyNode.StartByte <= d.end {
			d.bodyStart, d.hasBody = bodyNode.StartByte, true
		}
		defs = append(defs, d)
		if fileSpan {
			fileSpans = append(fileSpans, d)
		}
		if fromNode != nil {
			// A definition's own match may carry @calls.from (LB-F382, O732):
			// the calls inside it are the definition's, as a separate
			// @calls.to/@calls.from match would say, without a second
			// pattern and match for the same node.
			attaches = append(attaches, tsCallAttach{toStart: d.start, toEnd: d.end, fromStart: fromNode.StartByte, fromEnd: fromNode.EndByte})
		}
	}
	if locals != nil {
		kept := defs[:0]
		for _, d := range defs {
			holds := func(l span) bool { return d.start >= l.start && d.end <= l.end }
			i := slices.IndexFunc(locals, holds)
			if i >= 0 && !d.macro {
				l := locals[i]
				d.unowned = slices.ContainsFunc(objects, func(o span) bool { return holds(o) && o.start >= l.start && o.end <= l.end })
				if !d.unowned {
					continue
				}
			}
			kept = append(kept, d)
		}
		defs = kept
	}
	if notCalls != nil {
		kept := calls[:0]
		for _, c := range calls {
			if !notCalls[span{c.start, c.end}] {
				kept = append(kept, c)
			}
		}
		calls = kept
	}
	if len(fileSpans) > 0 {
		// Recovery can blank directives while preserving definition offsets.
		inactive := csharpInactiveLines(written)
		var fileSpanEnd uint32
		for _, n := range fileSpanEnds {
			if !inactive[n.Line()] {
				fileSpanEnd = max(fileSpanEnd, n.EndByte)
			}
		}
		for _, d := range defs {
			if !inactive[d.defLine] {
				fileSpanEnd = max(fileSpanEnd, d.end)
			}
		}
		for _, d := range fileSpans {
			d.spanEnd = fileSpanEnd
		}
	}
	defs, calls = dropShorterParts(defs, calls)
	return defs, calls, attaches, typeRefs
}

// tsCaptureOf reads a match capturing the named marker, one of two:
//   - @call.none, a call-shaped node the language does not call (an HLSL
//     attribute, [numthreads(8, 8, 1)], or a register(b0) clause, which the
//     grammar parses as a call_expression): a @reference.call over that same
//     node is dropped, so a query excludes such a call by where it is written,
//     never by a list of its names;
//   - @local.scope, a range that holds locals (a function's body): a
//     definition inside it is dropped, so a query may name a declaration under
//     a preprocessor conditional at any depth and still keep only the file's;
//     a @definition.macro is never dropped (a #define inside a body is the
//     file's: the preprocessor has no scope).
func tsCaptureOf(m tsengine.Match, name string) (tsengine.Node, bool) {
	for i := range m.Captures {
		if m.Captures[i].Name == name {
			return m.Captures[i].Node, true
		}
	}
	return tsengine.Node{}, false
}

// oneDefPerNode keeps one kind per node and name (LB-F382): when two patterns
// name one node by one name as two kinds, the earlier pattern's definition
// stands and the later one's is dropped, so a query may name a broad shape (a
// module-level const) after the narrower ones that claim some of its nodes (a
// const bound to a function, a component) without predicates that rule each of
// them out. One node named by two names (a grouped CSS selector) keeps both,
// and two matches of one node, name and kind are the member pass's to settle
// (scopeTSMembers). The rest keep their order.
func oneDefPerNode(defs []*tsDef) []*tsDef {
	type key struct {
		start, end uint32
		name       string
	}
	first := make(map[key]int, len(defs))
	var drop map[int]bool
	for i, d := range defs {
		k := key{d.start, d.end, d.name}
		j, ok := first[k]
		switch {
		case !ok:
			first[k] = i
		case defs[j].kind == d.kind:
			// the member pass's to settle
		case d.pattern < defs[j].pattern:
			if drop == nil {
				drop = map[int]bool{}
			}
			drop[j], first[k] = true, i
		default:
			if drop == nil {
				drop = map[int]bool{}
			}
			drop[i] = true
		}
	}
	if drop == nil {
		return defs
	}
	out := make([]*tsDef, 0, len(defs)-len(drop))
	for i, d := range defs {
		if !drop[i] {
			out = append(out, d)
		}
	}
	return out
}

// tsCallAttachOf reads a match capturing @calls.to and @calls.from.
func tsCallAttachOf(m tsengine.Match) (tsCallAttach, bool) {
	var to, from *tsengine.Node
	for i := range m.Captures {
		c := &m.Captures[i]
		switch c.Name {
		case "calls.to":
			n := c.Node
			to = &n
		case "calls.from":
			n := c.Node
			from = &n
		}
	}
	if to == nil || from == nil {
		return tsCallAttach{}, false
	}
	return tsCallAttach{toStart: to.StartByte, toEnd: to.EndByte, fromStart: from.StartByte, fromEnd: from.EndByte}, true
}

// tsPackageFromCapture applies @scope.package (LB-F5, design §3.5) for a
// manifest with package.strategy "capture". A capture whose match has no
// @scope range is a file-wide package clause (Kotlin, Java, PHP): it
// answers every definition. One whose match also captures @scope (a block
// namespace, C#'s shape) answers the definitions inside that range, nested
// ranges joined with "."; the innermost range chain wins over the file-wide
// clause. A file with no capture keeps fallback (pkgFromPath).
func tsPackageFromCapture(matches []tsengine.Match, src []byte, defs []*tsDef, fallback string) {
	type scoped struct {
		name       string
		start, end uint32
	}
	fileWide := ""
	var scopes []scoped
	for _, m := range matches {
		var name, scope *tsengine.Node
		for i := range m.Captures {
			c := &m.Captures[i]
			switch c.Name {
			case "scope.package":
				n := c.Node
				name = &n
			case "scope":
				n := c.Node
				scope = &n
			}
		}
		if name == nil {
			continue
		}
		text := strings.Join(strings.Fields(name.Text(src)), "")
		if text == "" {
			continue
		}
		if scope == nil {
			if fileWide == "" {
				fileWide = text
			}
			continue
		}
		scopes = append(scopes, scoped{name: text, start: scope.StartByte, end: scope.EndByte})
	}
	sort.SliceStable(scopes, func(i, j int) bool { return scopes[i].start < scopes[j].start })
	for _, d := range defs {
		var parts []string
		for _, s := range scopes {
			if d.start >= s.start && d.end <= s.end {
				parts = append(parts, s.name) // outer ranges sort first
			}
		}
		switch {
		case len(parts) > 0:
			d.pkg = strings.Join(parts, ".")
		case fileWide != "":
			d.pkg = fileWide
		default:
			d.pkg = fallback
		}
	}
}

// tsEndLine is the 1-based line of the definition node's last byte (§3.3).
func tsEndLine(src []byte, d *tsDef) int {
	end := max(d.end, d.spanEnd)
	if end <= d.start || int(end) > len(src) {
		return d.line
	}
	// defLine, not line: they diverge when N names share one definition
	// (see tsDef.defLine's doc) and the newline count below is counted
	// from the DEFINITION's own start (d.start), never the name's.
	return d.defLine + bytes.Count(src[d.start:end-1], []byte{'\n'})
}

// signatureWithoutComments is src from start to end with each comment replaced
// by one space. Comment text is never part of a signature. comments are the
// file's comment nodes in source order.
func signatureWithoutComments(src []byte, comments []tsengine.Node, start, end uint32) []byte {
	var out []byte
	at := start
	first, _ := slices.BinarySearchFunc(comments, start, func(c tsengine.Node, b uint32) int { return cmp.Compare(c.StartByte, b) })
	for _, c := range comments[first:] {
		if c.StartByte >= end {
			break
		}
		if c.StartByte >= at {
			out = append(append(out, src[at:c.StartByte]...), ' ')
			at = min(c.EndByte, end)
		}
	}
	return append(out, src[at:end]...)
}

// tsSignature is a callable's signature (LB-F3, design §3.3): the
// definition's source from its start (or its first @signature.lead,
// tsSignatureLeads) to the start of its @body capture. With no body captured it
// runs to the definition's end when whole is set, else to the end of its first
// line. Whitespace runs collapsed to
// one space, trimmed, and capped at maxChars runes with a trailing "…".
func tsSignature(src []byte, d *tsDef, maxChars int, whole bool) string {
	end := d.end
	// A Ruby method with no body on one line stops before its `end` keyword.
	if d.kind == "RubyMethod" && !d.hasBody && int(d.end) <= len(src) && bytes.HasPrefix(src[d.start:d.end], []byte("def")) &&
		bytes.HasSuffix(src[d.start:d.end], []byte("end")) && bytes.IndexByte(src[d.start:d.end], '\n') < 0 {
		end = d.start + uint32(len(bytes.TrimRight(src[d.start:d.end-3], " \t;")))
	}
	if d.hasBody {
		end = d.bodyStart
	} else if nl := bytes.IndexByte(src[d.start:d.end], '\n'); nl >= 0 && !whole {
		end = d.start + uint32(nl)
	}
	if end <= d.start || int(end) > len(src) {
		return ""
	}
	start := d.start
	if d.hasSigStart && d.sigStart < start {
		start = d.sigStart
	}
	// A grammar-cut dialect's header ends at its first literal, and one the
	// grammar could not read is not returned. An ERROR around the whole
	// definition is the file's, not the header's.
	for _, b := range d.broken {
		if b.StartByte <= d.start && b.EndByte >= d.end && b.EndByte > b.StartByte {
			continue
		}
		if b.StartByte <= end && b.EndByte >= start && (b.StartByte < end || b.EndByte == b.StartByte) {
			return ""
		}
	}
	suffix := ""
	first, _ := slices.BinarySearchFunc(d.literals, start, func(c tsengine.Node, b uint32) int { return cmp.Compare(c.StartByte, b) })
	if first < len(d.literals) && d.literals[first].StartByte < end {
		end, suffix = d.literals[first].StartByte, "***"
	}
	header := signatureWithoutComments(src, d.comments, start, end)
	sig := strings.Join(strings.Fields(string(header)), " ")
	if suffix != "" {
		if n := len(header); n > 0 && unicode.IsSpace(rune(header[n-1])) {
			sig += " "
		}
		sig += suffix
	}
	if maxChars <= 0 {
		maxChars = 200
	}
	if utf8.RuneCountInString(sig) > maxChars {
		r := []rune(sig)
		sig = strings.TrimRight(string(r[:maxChars-1]), " ") + "…"
	}
	return sig
}

// tsSyntaxError is why a read is incomplete when the grammar lost a declaration.
const tsSyntaxError = "syntax-error"

// kotlinLostFunctionQueries find a function the tree does not hold. `fun` is a
// hard keyword, so a `fun` read as a name, or left in an ERROR, was a
// declaration's keyword.
var kotlinLostFunctionQueries = []string{
	`((simple_identifier) @node (#eq? @node "fun"))`,
	`((type_identifier) @node (#eq? @node "fun"))`,
	`(ERROR "fun" @node)`,
	// An anonymous function has no name: one with a name in an ERROR was declared.
	`(anonymous_function (ERROR (simple_identifier) @node))`,
}

func kotlinLostFunction(p *tsengine.Parser, tree *tsengine.Tree) (bool, error) {
	queries, ok := p.Cached("lost-functions").([]*tsengine.Query)
	if !ok {
		for _, src := range kotlinLostFunctionQueries {
			q, err := p.CompileQuery(src)
			if err != nil {
				return false, err
			}
			queries = append(queries, q)
		}
		p.SetCached("lost-functions", queries)
	}
	for _, q := range queries {
		matches, err := q.Run(tree)
		if err != nil || len(matches) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// ktToken is one Kotlin token: a word, or one byte of punctuation. Comments
// are no tokens and a string or character literal is one.
type ktToken struct{ start, end uint32 }

func ktWordByte(c byte) bool {
	return c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// ktLex appends the tokens of src from i on to out. In a template expression
// (nested) it stops after the "}" that closes it.
func ktLex(src []byte, i int, nested bool, out *[]ktToken) int {
	for depth := 0; i < len(src); {
		c, start := src[i], i
		rest := src[i:]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
			continue
		case bytes.HasPrefix(rest, []byte("//")):
			if nl := bytes.IndexByte(rest, '\n'); nl >= 0 {
				i += nl
			} else {
				i = len(src)
			}
			continue
		case bytes.HasPrefix(rest, []byte("/*")):
			level := 0
			for i < len(src) {
				if bytes.HasPrefix(src[i:], []byte("/*")) {
					level, i = level+1, i+2
				} else if bytes.HasPrefix(src[i:], []byte("*/")) {
					level, i = level-1, i+2
					if level == 0 {
						break
					}
				} else {
					i++
				}
			}
			continue
		case c == '"' || c == '\'' || c == '`':
			quote := []byte{c}
			if bytes.HasPrefix(rest, []byte(`"""`)) {
				quote = []byte(`"""`)
			}
			for i += len(quote); i < len(src) && !bytes.HasPrefix(src[i:], quote); i++ {
				if c != '`' && len(quote) == 1 && src[i] == '\\' {
					i++
				} else if c == '"' && bytes.HasPrefix(src[i:], []byte("${")) {
					var inner []ktToken
					i = ktLex(src, i+2, true, &inner) - 1
				}
			}
			i = min(i+len(quote), len(src))
			// A raw string may end in quotes: the whole run closes it.
			for len(quote) == 3 && i < len(src) && src[i] == '"' {
				i++
			}
		case ktWordByte(c):
			for i < len(src) && ktWordByte(src[i]) {
				i++
			}
		default:
			i++
			if c == '{' {
				depth++
			} else if c == '}' {
				if nested && depth == 0 {
					return i
				}
				depth--
			}
		}
		*out = append(*out, ktToken{uint32(start), uint32(i)})
	}
	return len(src)
}

// ktModifiers may stand between an annotation or context clause and `fun`.
var ktModifiers = map[string]bool{
	"public": true, "private": true, "internal": true, "protected": true, "override": true, "open": true,
	"final": true, "abstract": true, "inline": true, "suspend": true, "operator": true, "infix": true,
	"tailrec": true, "external": true, "actual": true, "expect": true,
}

// kotlinSignatureLeads starts each callable's signature at the first
// annotation or context(...) clause in front of it. The grammar reads a
// context clause, and often the annotations around it, as nodes outside the
// declaration, so the tokens before it are read instead.
func kotlinSignatureLeads(src []byte, defs []*tsDef) {
	var toks []ktToken
	ktLex(src, 0, false, &toks)
	text := func(i int) string {
		if i < 0 || i >= len(toks) {
			return ""
		}
		return string(src[toks[i].start:toks[i].end])
	}
	word := func(i int) bool { return i >= 0 && ktWordByte(src[toks[i].start]) }
	// open is the token that opens the pair closed at i, or -1.
	open := func(i int, from, to string) int {
		for depth := 0; i >= 0; i-- {
			switch text(i) {
			case to:
				depth++
			case from:
				if depth--; depth == 0 {
					return i
				}
			}
		}
		return -1
	}
	// at is i when it is the "@" of an annotation, not of a label, else -1.
	at := func(i int) int {
		if text(i) != "@" || word(i-1) && toks[i-1].end == toks[i].start {
			return -1
		}
		return i
	}
	// annotation is the "@" of the annotation whose name ends at i, or -1.
	annotation := func(i int) int {
		if text(i) == ">" {
			i = open(i, "<", ">") - 1
		}
		if !word(i) {
			return -1
		}
		for text(i-1) == "." && word(i-2) {
			i -= 2
		}
		if text(i-1) == ":" && word(i-2) && text(i-2) != "file" {
			return at(i - 3)
		}
		return at(i - 1)
	}
	lead := func(i int) int {
		switch text(i) {
		case ")":
			k := open(i, "(", ")")
			if text(k-1) == "context" && text(k-2) != "." && text(k-2) != "=" {
				return k - 1
			}
			return annotation(k - 1)
		case "]":
			k := open(i, "[", "]")
			if text(k-1) == ":" && text(k-2) != "file" {
				return at(k - 3)
			}
			return at(k - 1)
		}
		return annotation(i)
	}
	for _, d := range defs {
		if !d.callable {
			continue
		}
		i, _ := slices.BinarySearchFunc(toks, d.start, func(t ktToken, b uint32) int { return cmp.Compare(t.start, b) })
		for i > 0 {
			if k := lead(i - 1); k >= 0 {
				i = k
				if !d.hasSigStart || toks[i].start < d.sigStart {
					d.sigStart, d.hasSigStart = toks[i].start, true
				}
			} else if ktModifiers[text(i-1)] {
				i--
			} else {
				break
			}
		}
	}
}

// tsCommentTypes are the node names the grammars give a comment.
var tsCommentTypes = []string{"comment", "line_comment", "block_comment", "multiline_comment", "documentation_comment"}

// tsLiteralTypes are the node names a grammar gives a literal, for the
// dialects whose Signature the grammar cuts: they have literals no quote opens
// (heredocs, % literals, ?c). A Ruby heredoc_body can sit inside a header that
// opened its heredoc on an earlier line.
var tsLiteralTypes = map[string][]string{
	"php": {"string", "encapsed_string", "heredoc", "nowdoc", "shell_command_expression"},
	"ruby": {"string", "subshell", "regex", "heredoc_beginning", "heredoc_body", "character",
		"string_array", "symbol_array", "delimited_symbol"},
}

// tsComments lists the tree's comment nodes by start byte.
func tsComments(p *tsengine.Parser, tree *tsengine.Tree) ([]tsengine.Node, error) {
	return tsNodes(p, tree, "signature-comments", tsCommentTypes)
}

// tsNodes lists the tree's nodes of the named types by start byte. Each name has
// its own query, since a grammar refuses a query for a node it does not have.
// key names the list in the parser's cache.
func tsNodes(p *tsengine.Parser, tree *tsengine.Tree, key string, names []string) ([]tsengine.Node, error) {
	queries, ok := p.Cached(key).([]*tsengine.Query)
	if !ok {
		for _, name := range names {
			if q, err := p.CompileQuery("(" + name + ") @node"); err == nil {
				queries = append(queries, q)
			}
		}
		p.SetCached(key, queries)
	}
	var out []tsengine.Node
	for _, q := range queries {
		matches, err := q.Run(tree)
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			for _, c := range m.Captures {
				out = append(out, c.Node)
			}
		}
	}
	slices.SortFunc(out, func(a, b tsengine.Node) int { return cmp.Compare(a.StartByte, b.StartByte) })
	return out, nil
}

// resolveTSParents computes each def's immediate structural parent (the
// smallest def whose byte range strictly contains it) via a standard
// ascending-start / stack-based interval containment pass — O(n log n).
func resolveTSParents(defs []*tsDef) {
	order := make([]int, len(defs))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		da, db := defs[order[a]], defs[order[b]]
		if da.start != db.start {
			return da.start < db.start
		}
		return da.end > db.end // wider range first when tied, so it's seen as the outer one
	})

	var stack []int
	for _, idx := range order {
		d := defs[idx]
		for len(stack) > 0 && d.start >= defs[stack[len(stack)-1]].end {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			d.parent = stack[len(stack)-1]
		}
		if !d.leaf {
			stack = append(stack, idx)
		}
	}
}

// qualifyTSDefs computes each def's qualified name. Containers qualify
// against their own enclosing container only when the language chains
// nested containers (Ruby's "Outer::Inner"); callables ("function"/
// "method") qualify as "Owner.name" ONLY when their immediate parent is
// itself a container — a function nested inside another function never
// inherits a class name, matching every incumbent CGO extractor's scope
// rules exactly (see pyextract.go/jsextract.go/rubyextract.go).
func qualifyTSDefs(defs []*tsDef, spec *tsDialectRules) {
	resolved := make([]bool, len(defs))
	var resolve func(i int) string
	resolve = func(i int) string {
		if resolved[i] {
			return defs[i].qualName
		}
		d := defs[i]
		// A container outside an object expression owns none of its members.
		owned := d.parent >= 0 && defs[d.parent].container && (!d.unowned || defs[d.parent].unowned)
		var q string
		switch {
		case d.titled && d.parent >= 0 && defs[d.parent].titled && defs[d.parent].kind == d.kind:
			q = resolve(d.parent) + " " + d.name
		case d.container:
			if spec.chainContainers && owned {
				q = resolve(d.parent) + spec.containerSep + d.name
			} else {
				q = d.name
			}
		case d.callable:
			if owned {
				q = resolve(d.parent) + spec.methodSep + d.name
			} else if p := d.parent; p >= 0 && inParamList(d, defs[p]) && defs[p].parent >= 0 && defs[defs[p].parent].container {
				// A definition in a method's parameter list, before its body
				// (PHP's promoted constructor property), is a member of the
				// method's owner, not a local of the method (#364 B21).
				q = resolve(defs[p].parent) + spec.methodSep + d.name
			} else {
				q = d.name
			}
		default:
			q = d.name
		}
		defs[i].qualName = q
		resolved[i] = true
		return q
	}
	for i := range defs {
		resolve(i)
	}
}

// inParamList reports whether d lies in callable p's signature, before the
// start of p's @body: a parameter-level definition, not one of its body.
func inParamList(d, p *tsDef) bool {
	return p.callable && p.hasBody && d.start >= p.start && d.end <= p.bodyStart
}

// attachTSCalls assigns each call site to its smallest enclosing callable
// def (the naive same-file collection the incumbent extractors already do
// via treesitter.CollectCalls — not a typed/resolved edge; ADR-021 §3's
// typed Go enrichment pass is unaffected). Deduplicated and sorted, matching
// CollectCalls's contract exactly.
//
// An attachment (@calls.to/@calls.from, LB-F65) gives a call inside its
// from range to its definition when no callable definition encloses the
// call more tightly than that range: a decorator's call goes to the
// definition it decorates, a module-level assignment's to its variable.
func attachTSCalls(defs []*tsDef, calls []tsCallSite, locations bool, attaches ...tsCallAttach) {
	for _, c := range calls {
		best := -1
		for i, d := range defs {
			if !d.callable {
				continue
			}
			if c.start >= d.start && c.end <= d.end {
				if best == -1 || (defs[best].end-defs[best].start) > (d.end-d.start) {
					best = i
				}
			}
		}
		var span uint32
		if best >= 0 {
			span = defs[best].end - defs[best].start
		}
		for _, a := range attaches {
			if c.start < a.fromStart || c.end > a.fromEnd || (best >= 0 && a.fromEnd-a.fromStart >= span) {
				continue
			}
			for i, d := range defs {
				if d.start == a.toStart && d.end == a.toEnd && (a.toName == "" || d.name == a.toName) {
					best, span = i, a.fromEnd-a.fromStart
					break
				}
			}
		}
		if best < 0 {
			continue
		}
		d := defs[best]
		if d.callSet == nil {
			d.callSet = map[string]struct{}{}
		}
		d.callSet[c.text] = struct{}{}
		if locations {
			d.recordCall(c)
		}
	}
	for _, d := range defs {
		if len(d.callSet) == 0 {
			continue
		}
		out := make([]string, 0, len(d.callSet))
		for text := range d.callSet {
			out = append(out, text)
		}
		sort.Strings(out)
		d.calls = out
	}
}

// EngineProvenance reports, for every extension a tags dialect claims, which
// extraction engine actually runs: "tree-sitter-wasm" (this package,
// wazero-executed, ADR-021 §4, ADR-048). A language whose CGO incumbent was
// kept once read "cgo-tree-sitter" (ADR-013); wave lf3 deleted the last CGO
// walker and LB-F19 the bindings (ADR-066), so no extension reads that value
// now. Surfaced via the `capabilities` MCP tool (XT-5) so a
// caller can tell which evidence tier's mechanism produced a given file's
// symbols without reading source. This is deliberately scoped to the
// tags dialects, not a full language registry — Go (go/parser), the
// config/IaC formats, and the doc-engine dialects on their own parsers are
// out of scope for this map.
//
// Only extensions the connector actually discovers AND fusion registers are
// claimed (critic M3): .pyi is parseable by this engine (the tsVariant
// table maps it) but the connector's ext->kind registry and fusion.New's
// dispatch don't know it, so no such file ever reaches an extractor —
// claiming it here would be provenance for an index entry that cannot
// exist. Registering it is a deliberate scope-addition for a future slice.
//
// .mjs/.cjs/.mts/.cts (J1, app-kit O18/O32/O33) joined this map once THAT
// future slice landed: connector.extClassMap classifies them, fusion.New
// dispatches them to this same "javascript" TSExtractor, and
// TestTSExtractor_MjsExports/_CjsModuleExports/_MtsCtsRouting plus
// TestIngest_MjsCjsMtsCtsSymbolsIndexed (internal/fusion) pin real symbols
// indexed end to end.
func EngineProvenance() map[string]string {
	out := map[string]string{}
	ds, err := LoadDialects()
	if err != nil {
		return out
	}
	for _, d := range ds {
		if d.Engine != "tags" && d.Engine != "tags+doc" {
			continue
		}
		for _, e := range dialectExtensions(d) {
			out[e] = "tree-sitter-wasm"
		}
	}
	return out
}
