package lang

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/internal/langclass"
	"github.com/geoffmilleraz/fathom/internal/langlink"
	"github.com/geoffmilleraz/fathom/internal/langroute"
	"github.com/geoffmilleraz/fathom/internal/readlimit"
)

// ErrClosed is returned by Extract on a Reader that was closed.
var ErrClosed = errors.New("lang: reader is closed")

// DefaultMaxFileBytes is the largest file a Reader reads: the product's own
// limit, 2 MiB. A larger file is skipped as oversize. The value is a literal;
// TestPublicConstantValues holds it to the product's.
const DefaultMaxFileBytes = 2 * 1024 * 1024

// DefaultReadDeadline is how long Extract waits for one file: 30 seconds, above
// the budgets the tree-sitter engine spends on its own, so a file the engine
// would stop returns its own reason first. A read that passes it returns an
// Incomplete Result and abandons the parser, which keeps running until it
// returns (see Reader.Extract). WithLimits may lower it, never raise it. The
// value is a literal; TestPublicConstantValues holds it.
const DefaultReadDeadline = 30 * time.Second

// maxSiblings bounds the sibling list one call may carry.
const maxSiblings = 1 << 20

// serviceID is the placeholder the extractors key symbols under; it is
// stripped from every key the package returns.
const serviceID = "_"

// Limits are the bounds a Reader works under. A zero field keeps the default.
type Limits struct {
	// MaxFileBytes lowers the file size limit (DefaultMaxFileBytes).
	MaxFileBytes int
	// ReadDeadline lowers the time Extract waits for one file
	// (DefaultReadDeadline).
	ReadDeadline time.Duration
}

// Option configures New.
type Option func(*config) error

type config struct {
	maxFile  int
	deadline time.Duration
	packFS   fs.FS
	natives  []nativeSpec
	families []string
}

// WithLimits lowers the Reader's limits. A limit above the product's, or a
// negative one, is an error: no option raises a limit, and no option raises
// a grammar module's memory cap.
func WithLimits(l Limits) Option {
	return func(c *config) error {
		switch {
		case l.MaxFileBytes < 0:
			return fmt.Errorf("lang: MaxFileBytes %d is negative", l.MaxFileBytes)
		case l.MaxFileBytes > DefaultMaxFileBytes:
			return fmt.Errorf("lang: MaxFileBytes %d is above the limit %d; limits may only be lowered", l.MaxFileBytes, DefaultMaxFileBytes)
		case l.ReadDeadline < 0:
			return fmt.Errorf("lang: ReadDeadline %v is negative", l.ReadDeadline)
		case l.ReadDeadline > DefaultReadDeadline:
			return fmt.Errorf("lang: ReadDeadline %v is above the limit %v; limits may only be lowered", l.ReadDeadline, DefaultReadDeadline)
		}
		if l.MaxFileBytes > 0 {
			c.maxFile = l.MaxFileBytes
		}
		if l.ReadDeadline > 0 {
			c.deadline = l.ReadDeadline
		}
		return nil
	}
}

// Reader reads files into facts. Build one with New and Close it. A Reader
// is safe for concurrent use.
type Reader struct {
	mu           sync.RWMutex
	closed       bool        // set under mu once in-flight reads have finished
	closing      atomic.Bool // set first, so a read arriving during Close does not queue behind it
	router       *langroute.Router
	maxFile      int
	deadline     time.Duration
	abandon      readlimit.Group // reads that passed the deadline and are still running
	levels       map[string]levelRow
	dialects     []DialectInfo
	capabilities *capabilityTable
	pack         *extractor.Pack      // the pack layer's dialects; nil for none
	packDigest   string               // of the pack's files, for ResultCache; "" when unread
	natives      map[string]Extractor // Go extractors, by dialect id
}

// New builds a Reader. It returns the error a bad option or a bad built-in
// dialect gives, and never panics. The Reader links every built-in dialect
// except CUE and Timoni, which a consumer adds by importing pkg/lang/cue. A
// program may also link them into every Reader, as fathom-lang does.
func New(opts ...Option) (r *Reader, err error) {
	defer func() {
		if p := recover(); p != nil {
			r, err = nil, fmt.Errorf("lang: building the reader: %v", p)
		}
	}()
	cfg := config{maxFile: DefaultMaxFileBytes, deadline: DefaultReadDeadline}
	for _, o := range opts {
		if o == nil {
			continue
		}
		if err := o(&cfg); err != nil {
			return nil, err
		}
	}
	levels, err := loadLevels()
	if err != nil {
		return nil, err
	}
	capabilities, err := loadCapabilities()
	if err != nil {
		return nil, err
	}
	linked := map[string]bool{}
	var routerOpts []langroute.Option
	for _, name := range append(cfg.families, langlink.Defaults()...) {
		if linked[name] {
			continue
		}
		fam, ok := langlink.Lookup(name)
		if !ok {
			return nil, fmt.Errorf("lang: family %q is not linked: import its package (for CUE, github.com/geoffmilleraz/fathom/pkg/lang/cue)", name)
		}
		linked[name] = true
		routerOpts = append(routerOpts, fam.Options()...)
	}
	router, err := langroute.NewRouter(routerOpts...)
	if err != nil {
		return nil, fmt.Errorf("lang: %w", err)
	}
	dialects, err := dialectInfos(levels, linked, router.Exts())
	if err != nil {
		router.Close()
		return nil, err
	}
	for i := range dialects {
		d := &dialects[i]
		d.Capabilities = capabilities.Dialects[d.ID]
		if d.Capabilities == nil {
			d.Capabilities = capabilities.Builtin
		}
	}
	rd := &Reader{router: router, maxFile: cfg.maxFile, deadline: cfg.deadline, levels: levels, dialects: dialects, capabilities: capabilities}
	if cfg.packFS != nil || len(cfg.natives) > 0 {
		if err := rd.attachPack(cfg); err != nil {
			router.Close()
			return nil, err
		}
	}
	return rd, nil
}

// attachPack validates the pack and the Go extractors together, compiles the
// pack's queries and attaches the layer to the Reader's router. It changes
// nothing on the Reader unless every dialect is accepted.
func (r *Reader) attachPack(cfg config) error {
	pack, err := extractor.NewPack(cfg.packFS)
	if err != nil {
		return publicPackError(err)
	}
	natives := map[string]Extractor{}
	for _, n := range cfg.natives {
		if !extractor.ValidNativeID(n.m.ID) {
			return &PackError{Reason: PackManifest, Dialect: n.m.ID, Detail: fmt.Sprintf("id %q is not [a-z0-9-]+", n.m.ID)}
		}
		if err := pack.AddNative(n.dialect()); err != nil {
			return publicPackError(err)
		}
		natives[n.m.ID] = n.e
	}
	built, err := pack.Build(context.Background())
	if err != nil {
		return publicPackError(err)
	}
	for id := range natives {
		built[id] = nativeStub{}
	}
	if err := r.router.AttachPack(pack, built); err != nil {
		for _, e := range built {
			if ts, ok := e.(*extractor.TSExtractor); ok {
				ts.Close()
			}
		}
		return publicPackError(err)
	}
	r.pack, r.natives = pack, natives
	if cfg.packFS != nil {
		r.packDigest = packDigest(cfg.packFS)
	}
	custom := packDialectInfos(r.levels, pack)
	for i := range custom {
		custom[i].Capabilities = r.capabilities.Defaults
	}
	r.dialects = append(r.dialects, custom...)
	sort.Slice(r.dialects, func(i, j int) bool { return r.dialects[i].ID < r.dialects[j].ID })
	return nil
}

// Close releases the Reader's pooled grammar modules. It is idempotent, and
// waits for extractions in flight, but not for a parser an Extract abandoned at
// its deadline: that one runs until it returns on its own, its result
// discarded, and a grammar module it holds is released when it does. An
// Extract that arrives once Close has begun returns ErrClosed at once.
func (r *Reader) Close() error {
	r.closing.Store(true)
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.mu.Unlock()
	// Outside the lock: closing the grammar pool may wait on a parser an
	// abandoned read still holds, and no Extract should queue behind that.
	r.router.Close()
	return nil
}

// Dialects lists every dialect the Reader reads, sorted by id, with the
// level, grade and provisional capability evidence for it. The caller owns
// all returned data.
func (r *Reader) Dialects() []DialectInfo {
	out := make([]DialectInfo, len(r.dialects))
	for i, d := range r.dialects {
		d.Matches = append([]string{}, d.Matches...)
		d.Capabilities = cloneCapabilities(d.Capabilities)
		out[i] = d
	}
	return out
}

// Extract reads one file. A file no dialect reads is not an error: the
// Result says why in Skipped. The error is for misuse (an empty path, a
// closed Reader, a done context). A file an extractor could not fully read
// returns what it did read, and Notes says what failed.
//
// Extract returns by a deadline (DefaultReadDeadline, lowerable by WithLimits).
// A read that overruns it returns Skipped SkipDeadline and Incomplete, with one
// note naming the deadline and none of the facts it was reading. Go cannot interrupt a goroutine, so the
// parser is abandoned, not stopped: it keeps its CPU, and what it allocates,
// until it returns on its own, and its result is discarded. Once GOMAXPROCS
// abandoned reads are still running the Reader starts no more: Extract returns
// Skipped SkipBusy until some of them finish. A caller reading input it does
// not trust, where a parser may never return, reads through a process it can
// kill (cmd/fathom-lang does, by default). A context that ends first returns
// its error, and abandons the read the same way.
func (r *Reader) Extract(ctx context.Context, f File) (Result, error) {
	if ctx != nil {
		if cache, _ := ctx.Value(resultCacheKey{}).(*ResultCache); cache != nil {
			return cache.Extract(ctx, r, f)
		}
	}
	return r.extract(ctx, f)
}

// extract is the uncached path, including when a cache lookup missed.
func (r *Reader) extract(ctx context.Context, f File) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if f.Path == "" {
		return Result{}, errors.New("lang: File.Path is empty")
	}
	if len(f.Siblings) > maxSiblings {
		return Result{}, fmt.Errorf("lang: %d siblings is over the limit %d", len(f.Siblings), maxSiblings)
	}
	path := filepath.ToSlash(f.Path)
	if r.closing.Load() {
		return Result{}, ErrClosed
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return Result{}, ErrClosed
	}
	res := newResult(path)

	if len(f.Src) > r.maxFile && r.maxFile < DefaultMaxFileBytes {
		if langroute.BinaryExcluded(path, f.Src) {
			res.Skipped = SkipBinary
		} else {
			res.Skipped = SkipOversize
		}
		return res, nil
	}
	if limit := runtime.GOMAXPROCS(0); r.abandon.Saturated(limit) {
		res.Skipped = SkipBusy
		res.Notes = append(res.Notes, fmt.Sprintf("busy: %d reads past the %v deadline are still running, the most a reader allows is %d, and this file was read but not parsed", r.abandon.Abandoned(), r.deadline, limit))
		return res, nil
	}
	// The goroutine owns its own copy of the Result: an abandoned read keeps
	// running while Extract builds the answer it returns instead.
	start := newResult(path)
	got, out, err := readlimit.Run(ctx, &r.abandon, r.deadline, func() (Result, error) {
		return r.read(ctx, path, f, start)
	})
	switch out {
	case readlimit.DeadlineExceeded:
		res.Skipped = SkipDeadline
		res.Incomplete = true
		res.Notes = append(res.Notes, fmt.Sprintf("read-deadline: the read passed its %v deadline and was abandoned, so none of its facts are returned", r.deadline))
		return res, nil
	case readlimit.Canceled:
		return Result{}, err
	}
	return got, err
}

// read is Extract's body for one file: classify, extract, convert.
func (r *Reader) read(ctx context.Context, path string, f File, res Result) (Result, error) {
	ex, err := r.route(ctx, path, f)
	if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(err, ctxErr) {
		return Result{}, err // the context ended between two stages of this file
	}
	if ex.Skipped != "" {
		res.Skipped = skipReason(ex.Skipped, path)
		if res.Skipped == SkipNotLinked {
			res.Dialect = langroute.DialectOf(nil, "", path, nil)
		}
		res.addSiblingNote(path, f.Siblings)
		return res, nil
	}
	if ex.PackDialect != "" {
		if _, native := r.natives[ex.PackDialect]; native {
			return r.extractNative(ctx, ex.PackDialect, File{Path: path, Src: f.Src, Siblings: f.Siblings}, res)
		}
		res.Dialect = ex.PackDialect
		res.Level = LevelUnmeasured
	} else {
		res.Dialect = langroute.DialectOfContent(ex.Extractor, ex.ToolKind, path, f.Src, ex.Nodes)
		if res.Dialect == "" {
			res.Dialect = ex.RouteDialect // the route knows a file with nothing to emit (a sniffed .cfg)
		}
		res.Level, _ = levelOf(r.levels, res.Dialect)
	}
	if res.Dialect == "" && err != nil {
		res.Dialect = langroute.DialectOf(nil, "", path, nil) // an extractor that failed has no content to name it by
		res.Level, _ = levelOf(r.levels, res.Dialect)
	}
	if err != nil {
		res.Notes = append(res.Notes, errorNote(err))
		res.Incomplete = true
		res.Stop = stopOf(err)
	}
	if ex.Incomplete != "" {
		res.Notes = append(res.Notes, "incomplete: "+scrubNote(ex.Incomplete))
		res.Incomplete = true
	}
	for _, why := range ex.Unlisted {
		res.Notes = append(res.Notes, "names-not-listed: "+scrubNote(why))
	}
	if res.Dialect == "cloudformation" && ex.Doc != nil && ex.PackDialect == "" {
		readTemplateLocations(ex.Doc, path, f.Src)
	}
	seed := res.fill(ex, r.canonicalKind(ex.PackDialect != ""))
	ext := strings.ToLower(filepath.Ext(path))
	isTemplate := (res.Dialect == "helm" || ext == ".yaml" || ext == ".yml") &&
		authoredHelmTemplate(path, f.Siblings)
	switch {
	case isTemplate:
	case r.capabilities.syntaxWithheld(res.Dialect):
		// LX-53b N-D2: a withheld dialect keeps the count of the tree-sitter
		// door's report and no position, and nothing of a document or native
		// report. The count is no syntax finding: a consumer states unknown.
		res.SyntaxErrorCount = treeSitterDoorSyntax(ex).Count
	default:
		syntax := ex.Syntax
		if ex.Doc != nil && ex.Doc.Syntax.Positions != nil {
			syntax = ex.Doc.Syntax
		}
		// The generic JSON reader reads some names with comments, so its syntax and
		// structure are read from the text it decoded.
		src := f.Src
		if _, ok := ex.Extractor.(*extractor.JSONExtractor); ok {
			src = extractor.JSONSource(path, src)
		}
		if syntax.Positions == nil {
			syntax = extractor.ReadNativeSyntax(ex.Extractor, res.Dialect, path, src, err)
		}
		if res.Dialect == "bash" && syntax.Positions != nil {
			// The pinned grammar's verdict is not bash's (extractor.BashSyntax).
			var unknown string
			if syntax, unknown = extractor.BashSyntax(f.Src); unknown != "" {
				res.Notes = append(res.Notes, "shell-syntax-unknown: "+unknown)
			}
		}
		res.fillSyntax(syntax)
		if res.SyntaxErrors != nil && res.SyntaxErrorCount == 0 {
			res.fillStructure(extractor.ReadNativeStructure(ex.Extractor, path, src))
		}
	}
	if res.Dialect == "bash" {
		res.fillShellFileUses(f.Src)
	}
	res.withhold(r.dialectKind(res.Dialect), f.Path)
	if _, isMarkdown := ex.Extractor.(*extractor.MarkdownExtractor); isMarkdown {
		res.fillMarkdownLinks(path, f.Src)
	}
	if _, isGo := ex.Extractor.(*extractor.GoExtractor); isGo {
		res.refineGoTypes(f.Src)
		res.bindGoDocs(f.Src)
	}
	if r.byteTier(res.Dialect) {
		res.fingerprintSpans(f.Src)
	}
	res.resolveTargets()
	res.addSiblingNote(path, f.Siblings)
	res.setJoins(seed, res.sort())
	return res, nil
}

// fillShellFileUses adds the files a shell script sources (edge sources) and
// the scripts it runs (edge runs). A path the reader can read is a reference
// with Strategy script-dir, invoked-dir or relative; any other is unresolved.
func (res *Result) fillShellFileUses(src []byte) {
	index := NewSourceIndex(src)
	for _, u := range extractor.ShellFileUses(src) {
		var at *SourceRange
		if r, ok := index.Range(u.Start, u.End); ok && u.End > u.Start {
			at = &r
		}
		if u.Reason != "" {
			res.Unresolved = append(res.Unresolved, Unresolved{Edge: u.Edge, Raw: u.Raw, Reason: u.Reason, Line: u.Line, Range: at})
			continue
		}
		res.References = append(res.References, Reference{
			Edge: u.Edge, To: u.Path, Raw: u.Raw, Strategy: u.Strategy, Line: u.Line, Range: at,
		})
	}
}

func (res *Result) fillMarkdownLinks(path string, src []byte) {
	links, anchors, images := extractor.MarkdownLocalLinks(path, src)
	res.MarkdownAnchors, res.MarkdownImages = anchors, images
	index := NewSourceIndex(src)
	for _, l := range links {
		if at, ok := index.Range(l.Start, l.End); ok {
			res.MarkdownLinks = append(res.MarkdownLinks, MarkdownLink{
				Range: at, Target: l.Target, Outside: l.Outside, Fragment: l.Fragment, TrailingSlash: l.Slash, Rooted: l.Rooted,
				FragmentText: l.FragmentText, AnchorOnly: l.AnchorOnly,
			})
		}
	}
}

// treeSitterDoorSyntax is the tree-sitter door's syntax report for the read,
// the zero report when the door gave none. The door's report is the
// extraction's own; a reader whose door engine is the tags engine (the
// Dockerfile reader) relays the same report in its document result.
func treeSitterDoorSyntax(ex langroute.Extraction) extractor.SyntaxReport {
	if ex.Syntax.Positions != nil {
		return ex.Syntax
	}
	if d, ok := ex.Extractor.(interface{ DoorEngine() string }); ok && d.DoorEngine() == "tags" && ex.Doc != nil {
		return ex.Doc.Syntax
	}
	return extractor.SyntaxReport{}
}

func (res *Result) fillSyntax(report extractor.SyntaxReport) {
	if report.Positions == nil {
		return
	}
	res.SyntaxErrors = make([]SyntaxError, len(report.Positions))
	for i, p := range report.Positions {
		res.SyntaxErrors[i] = SyntaxError(p)
	}
	res.SyntaxErrorCount = report.Count
}

func (res *Result) fillStructure(report extractor.SyntaxReport, judged bool) {
	switch {
	case !judged:
	case report.Positions == nil:
		res.Structure = &Structure{Unfinished: true}
	case report.Count > 0:
		res.Structure = &Structure{Count: report.Count}
		for _, p := range report.Positions {
			res.Structure.Errors = append(res.Structure.Errors, SyntaxError(p))
		}
	}
}

// route reads f through the router. A panic in a built-in extractor is the
// file's failure, not the caller's: it comes back as the error an extractor
// returns, which Extract reports as an Incomplete reading, so one file's input
// cannot end the batch it is in. (A stack overflow is fatal and cannot be
// caught, so the extractors that recurse refuse a nesting past maxNesting
// before they reach the parser.)
func (r *Reader) route(ctx context.Context, path string, f File) (ex langroute.Extraction, err error) {
	defer func() {
		if p := recover(); p != nil {
			ex, err = langroute.Extraction{}, fmt.Errorf("the reader failed on this input: %v", p)
		}
	}()
	index := func() *langroute.SiblingIndex { return siblingIndex(path, f.Siblings) }
	return r.router.ExtractFileDocSteps(ctx.Err, serviceID, index, path, f.Src)
}

// refineGoTypes sets the Canonical of each GoType symbol from its declaration:
// the extractor emits one kind for a struct, a defined type (`type N int`) and
// an alias, and the closed vocabulary tells them apart (struct, interface,
// type_alias, type).
func (res *Result) refineGoTypes(src []byte) {
	canon := extractor.GoTypeCanonicals(src)
	for i := range res.Symbols {
		if res.Symbols[i].Kind != "GoType" {
			continue
		}
		if c, ok := canon[res.Symbols[i].Name]; ok {
			res.Symbols[i].Canonical = c
		}
	}
}

// errorNote is the one-line Notes entry for an extractor's error: the engine
// budget it spent, when it spent one, else the error's first line. A wasm trap
// carries a multi-line stack, which is no use to a caller and never printed.
func errorNote(err error) string {
	var be *tsengine.BudgetError
	if errors.As(err, &be) {
		return "extractor error: " + be.Reason()
	}
	line := err.Error()
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	if len(line) > 200 {
		line = line[:200]
	}
	return "extractor error: " + scrubNote(strings.TrimSpace(line))
}

// stopOf is the Stop reason of an extractor's error for the whole file: the
// budget of the engine's BudgetError, or "" for any other failure (LX-54s).
func stopOf(err error) string {
	var be *tsengine.BudgetError
	if !errors.As(err, &be) {
		return ""
	}
	switch be.Budget {
	case tsengine.BudgetMemory:
		return StopMemory
	case tsengine.BudgetTime:
		return StopTime
	}
	return ""
}

func newResult(path string) Result {
	return Result{
		Language:   langclass.LanguageForPath(path),
		Symbols:    []Symbol{},
		References: []Reference{},
		Unresolved: []Unresolved{},
		Facts:      []Fact{},
		Notes:      []string{},
	}
}

// dialectKind is the Kind ("language" or "tooling") of the dialect the Reader
// lists under id, and "" for one it does not list, which the literals rule reads
// as a dialect that is no code.
func (r *Reader) dialectKind(id string) string {
	for _, d := range r.dialects {
		if d.ID == id {
			if d.Kind == "" {
				return "language"
			}
			return d.Kind
		}
	}
	return ""
}

// canonicalKind is the closed-vocabulary kind of a source kind. A pack's kind
// table applies only to the nodes a pack dialect read (packRead), so a pack
// that declares a built-in source kind cannot change what the built-ins read
// as; every other node is the built-in registry's.
func (r *Reader) canonicalKind(packRead bool) func(string) (string, bool) {
	return func(sk string) (string, bool) {
		if packRead && r.pack != nil {
			if c, ok := r.pack.CanonicalKind(sk); ok {
				return c, true
			}
		}
		return extractor.DoorCanonicalKind(sk)
	}
}

// skipReason maps the router's reason onto the closed set. A file the router
// has no extractor for is not-linked when the dialect that owns its path needs
// an extractor this Reader does not link (CUE), otherwise unclassified.
func skipReason(s, path string) string {
	switch s {
	case "binary":
		return SkipBinary
	case "oversize":
		return SkipOversize
	case "generated":
		return SkipGenerated
	case "ambiguous":
		return SkipAmbiguous
	case "no-extractor":
		if strings.EqualFold(filepath.Ext(path), ".cue") {
			return SkipNotLinked
		}
	}
	return SkipUnclassified
}

func symbolKey(pkg, name string) string {
	if pkg == "" {
		return name
	}
	return pkg + "." + name
}

// edgeCall is the Edge of a call; edgeReference the Edge of a same-file
// reference an engine gave no relation for.
const (
	edgeCall      = "call"
	edgeReference = "reference"
)

// callsAreCalls reports whether the node.Calls of e's extractor are calls. It
// is a closed list: the Go and tree-sitter readers, the templ, Rego and
// notebook readers record calls. Every other engine's Calls field is a
// reference (a CMake target link, a Markdown link, a Kubernetes embed's
// entity, a workflow's needs), which reads "reference" unless the engine says
// more through DocResult.Refs. TestCallEdgesComeFromCallEngines holds the list.
func callsAreCalls(e extractor.Extractor) bool {
	switch e.(type) {
	case *extractor.GoExtractor, *extractor.TSExtractor, *extractor.TagsDocExtractor,
		*extractor.CHeaderExtractor, *extractor.TemplExtractor, *extractor.RegoExtractor,
		*extractor.NotebookExtractor:
		return true
	}
	return false
}

// fill converts the router's extraction into the public types. It returns
// where each reference, unresolved reference and fact came from, for the
// positions setJoins computes after the sort.
func (res *Result) fill(ex langroute.Extraction, canonicalKind func(string) (string, bool)) *joinSeed {
	seed := newJoinSeed(res)
	keyOf := map[string]string{} // an entity's name -> its symbol key
	for i, n := range ex.Nodes {
		key := symbolKey(n.Package, n.Name)
		if _, seen := keyOf[n.Name]; !seen {
			keyOf[n.Name] = key
		}
		canonical, _ := canonicalKind(string(n.Kind))
		sym := Symbol{
			Key: key, Name: n.Name, Package: n.Package, Kind: string(n.Kind), Canonical: canonical,
			Line: n.Line, EndLine: n.EndLine, Signature: n.Signature, Tier: string(n.Tier),
		}
		if i < len(ex.Fingerprints) {
			fp := ex.Fingerprints[i]
			sym.BodyFingerprint, sym.SignatureFingerprint = fp.Body, fp.Signature
			sym.SignatureShapeFingerprint = fp.SignatureShape
			sym.ContextFingerprint = fp.Context
			sym.Node, sym.FingerprintWithheld = fp.Node, fp.Withheld
			if fp.BodyTokenCount > 0 {
				if seed.bodyTokens == nil {
					seed.bodyTokens = make([]int, len(ex.Nodes))
				}
				seed.bodyTokens[i] = fp.BodyTokenCount
			}
		}
		if i < len(ex.DocSpans) && !res.Incomplete {
			// LX-6: an incomplete read binds no doc span (design A, PR step 4)
			sym.DocLine, sym.DocEndLine = ex.DocSpans[i].Line, ex.DocSpans[i].EndLine
		}
		res.Symbols = append(res.Symbols, sym)
	}
	ReadVisibility(res.Symbols, ex.Visibility)
	// A document dialect's same-file references carry the edge it declared and
	// the line they are written on (DocResult.Refs). Anything else in a node's
	// Calls is a call, or a plain reference when a document dialect gave no detail.
	type refDetail struct {
		edge string
		line int
	}
	type refKey struct {
		from, to string
		fromNode int
	}
	detail := map[refKey][]refDetail{}
	if ex.Doc != nil {
		for _, r := range ex.Doc.Refs {
			k := refKey{r.From, r.To, r.FromNode}
			detail[k] = append(detail[k], refDetail{r.Edge, r.Line})
		}
	}
	for i, n := range ex.Nodes {
		key := symbolKey(n.Package, n.Name)
		for _, c := range n.Calls {
			to := strings.TrimPrefix(c, serviceID+"::")
			var ds []refDetail
			if len(detail) != 0 {
				ds = detail[refKey{from: n.Name, to: c}]
				if len(ds) == 0 {
					ds = detail[refKey{n.Name, c, i + 1}]
				}
			}
			if len(ds) > 0 {
				for _, d := range ds {
					res.References = append(res.References, Reference{From: key, To: to, Edge: d.edge, Line: d.line})
					seed.refs = append(seed.refs, origin{node: i})
				}
				continue
			}
			edge := edgeReference
			if ex.Doc == nil && callsAreCalls(ex.Extractor) {
				edge = edgeCall
			}
			ref := Reference{From: key, To: to, Edge: edge}
			if i < len(ex.CallLines) {
				ref.Lines = ex.CallLines[i][c]
				if len(ref.Lines) != 0 {
					// Producers emit ascending lines since HK-8; kept as a guard for
					// any extractor that does not.
					sort.Ints(ref.Lines)
					ref.Line = ref.Lines[0]
				}
			}
			res.References = append(res.References, ref)
			seed.refs = append(seed.refs, origin{node: i})
		}
	}
	d := ex.Doc
	if d == nil {
		return seed
	}
	for _, note := range d.Notes {
		res.Notes = append(res.Notes, scrubNote(note))
	}
	from := func(name string) string {
		if k, ok := keyOf[name]; ok {
			return k
		}
		return name
	}
	for _, c := range d.CrossFile {
		if c.Target == "" {
			res.Unresolved = append(res.Unresolved, Unresolved{From: from(c.From), Edge: c.Edge, Raw: c.Raw, Reason: "no-target", Line: c.Line,
				Range: c.Range, RangeWithheld: c.RangeWithheld})
			seed.unresolved = append(seed.unresolved, origin{node: -1, name: c.From})
			continue
		}
		raw := c.Raw
		if raw == c.Target {
			raw = ""
		}
		res.References = append(res.References, Reference{From: from(c.From), To: c.Target, Edge: c.Edge, Raw: raw, Strategy: c.Strategy, Line: c.Line,
			Range: c.Range, RangeWithheld: c.RangeWithheld})
		seed.refs = append(seed.refs, origin{node: -1, name: c.From})
	}
	for _, u := range d.Unresolved {
		res.Unresolved = append(res.Unresolved, Unresolved{From: from(u.From), Edge: u.Edge, Raw: u.Raw, Reason: u.Reason, Line: u.Line,
			Range: u.Range, RangeWithheld: u.RangeWithheld})
		seed.unresolved = append(seed.unresolved, origin{node: -1, name: u.From})
	}
	for _, f := range d.Facts {
		res.Facts = append(res.Facts, Fact{Entity: from(f.Entity), Key: f.Key, Value: f.Value, Line: f.Line,
			Range: f.Range, RangeWithheld: f.RangeWithheld})
		seed.facts = append(seed.facts, origin{node: -1, name: f.Entity})
	}
	return seed
}

// resolveTargets sets each same-file reference's ToKey: the Key of the one
// symbol its To equals by Key or by Name, empty when none or several do.
func (res *Result) resolveTargets() {
	// LX-12 distinguishes file matches from strategy-specific targets.
	// A document edge can also be named "call" (e.g. Dockerfile).
	var explainCalls, explainTools bool
	switch res.Dialect {
	case "c", "cpp", "csharp", "go", "java", "javascript", "python", "rust", "typescript":
		explainCalls = true
	case "cloudformation", "docker-compose", "dockerfile", "github-actions", "helm", "kubernetes", "kustomize", "terraform":
		explainTools = true
	}
	byKey := map[string][]int{}
	byName := map[string][]int{}
	for i, s := range res.Symbols {
		byKey[s.Key] = append(byKey[s.Key], i)
		byName[s.Name] = append(byName[s.Name], i)
	}
	for i := range res.References {
		r := &res.References[i]
		r.ToKey, r.ToKeyReason = "", ""
		if r.Strategy != "" || r.Edge == "docker.base_image" {
			switch {
			case res.Dialect == "dockerfile" && r.Edge == "docker.base_image":
				r.ToKeyReason = "external-image"
			case explainTools && r.Strategy != "":
				r.ToKeyReason = "strategy-target"
			}
			continue // the target does not use the exact file join
		}
		match := map[int]bool{}
		for _, j := range byKey[r.To] {
			match[j] = true
		}
		for _, j := range byName[r.To] {
			match[j] = true
		}
		if len(match) == 1 {
			for j := range match {
				r.ToKey = res.Symbols[j].Key
			}
		} else if explainTools || (explainCalls && r.Edge == edgeCall) {
			r.ToKeyReason = "no-file-match"
			if len(match) > 1 {
				r.ToKeyReason = "ambiguous-file-match"
			}
		}
	}
}

// sort orders every slice, so equal inputs give equal output whatever order
// an extractor walked in. It returns, for each sorted array, where each
// element came from: perm[i] is the position before the sort of the element
// now at i.
func (res *Result) sort() sortPerms {
	var p sortPerms
	p.symbols = stableWithPerm(res.Symbols, func(a, b Symbol) bool {
		switch {
		case a.Line != b.Line:
			return a.Line < b.Line
		case a.Key != b.Key:
			return a.Key < b.Key
		case a.Kind != b.Kind:
			return a.Kind < b.Kind
		}
		return a.EndLine < b.EndLine
	})
	p.references = stableWithPerm(res.References, func(a, b Reference) bool {
		// A code occurrence does not change the existing edge order.
		if len(a.Lines) != 0 {
			a.Line = 0
		}
		if len(b.Lines) != 0 {
			b.Line = 0
		}
		switch {
		case a.From != b.From:
			return a.From < b.From
		case a.To != b.To:
			return a.To < b.To
		case a.Edge != b.Edge:
			return a.Edge < b.Edge
		case a.Line != b.Line:
			return a.Line < b.Line
		}
		return a.Raw < b.Raw
	})
	p.unresolved = stableWithPerm(res.Unresolved, func(a, b Unresolved) bool {
		switch {
		case a.Line != b.Line:
			return a.Line < b.Line
		case a.From != b.From:
			return a.From < b.From
		case a.Edge != b.Edge:
			return a.Edge < b.Edge
		}
		return a.Raw < b.Raw
	})
	p.facts = stableWithPerm(res.Facts, func(a, b Fact) bool {
		switch {
		case a.Line != b.Line:
			return a.Line < b.Line
		case a.Entity != b.Entity:
			return a.Entity < b.Entity
		case a.Key != b.Key:
			return a.Key < b.Key
		}
		return a.Value < b.Value
	})
	sort.Strings(res.Notes)
	return p
}

// A chart's templates/ directory controls syntax observation even for
// basenames that the incumbent extractor classifies before template routing.
func authoredHelmTemplate(file string, siblings []string) bool {
	if !strings.Contains("/"+file, "/templates/") {
		return false
	}
	for _, sibling := range siblings {
		sibling = filepath.ToSlash(sibling)
		if path.Base(sibling) == "Chart.yaml" &&
			strings.HasPrefix(file, path.Join(path.Dir(sibling), "templates")+"/") {
			return true
		}
	}
	return false
}

// siblingIndex is the classification index for path and its siblings: the
// repository as far as the caller described it.
func siblingIndex(path string, siblings []string) *langroute.SiblingIndex {
	refs := make([]core.SourceRef, 0, len(siblings)+1)
	refs = append(refs, core.SourceRef{Path: path})
	for _, s := range siblings {
		refs = append(refs, core.SourceRef{Path: filepath.ToSlash(s)})
	}
	return langroute.BuildSiblingIndex(refs)
}

// siblingDirs are the directory names whose YAML or CUE files classify by
// what sits beside or above them.
var siblingDirs = map[string]bool{
	"templates": true, "tasks": true, "handlers": true, "defaults": true, "vars": true, "meta": true,
	"roles": true, "group_vars": true, "host_vars": true, "inventory": true,
}

// addSiblingNote discloses an empty Siblings when it could have changed the
// verdict: a YAML or CUE file the classification could not settle alone, or
// one under a directory that sibling facts key on.
func (res *Result) addSiblingNote(path string, siblings []string) {
	if len(siblings) > 0 {
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml", ".cue":
	default:
		return
	}
	dependent := res.Skipped == SkipUnclassified || res.Skipped == SkipNotLinked
	for _, seg := range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
		dependent = dependent || siblingDirs[seg]
	}
	if strings.EqualFold(filepath.Ext(path), ".cue") {
		dependent = true
	}
	if dependent {
		res.Notes = append(res.Notes, "siblings-empty: this file's classification reads sibling paths (chart, role or module roots), and none were given")
	}
}

// dialectInfos lists the manifest dialects, the native Go extractor, the
// generic JSON and TOML readers and the templ reader.
func dialectInfos(levels map[string]levelRow, linked map[string]bool, exts map[string]extractor.Extractor) ([]DialectInfo, error) {
	ds, err := extractor.LoadDialects()
	if err != nil {
		return nil, fmt.Errorf("lang: %w", err)
	}
	unlinked := map[string]bool{}
	for family, ids := range langlink.FamilyDialects {
		if !linked[family] {
			for _, id := range ids {
				unlinked[id] = true
			}
		}
	}
	out := make([]DialectInfo, 0, len(ds)+1)
	for _, d := range ds {
		if unlinked[d.ID] {
			continue // a family this Reader did not link reads nothing: Dialects lists what it can read
		}
		if !langroute.DoorReadable(d.ID) {
			continue // refused by its plan row, or read only by the product's router: Extract skips its files
		}
		set := map[string]bool{}
		for _, e := range d.Match.Extensions {
			set[strings.ToLower(e)] = true
		}
		for _, v := range d.Variants {
			for _, e := range v.Extensions {
				set[strings.ToLower(e)] = true
			}
		}
		for _, b := range d.Match.Basenames {
			set[b] = true
		}
		for _, g := range d.Match.Globs {
			set[g] = true
		}
		if d.Match.Sniff != nil {
			for _, e := range d.Match.Sniff.Extensions {
				set[strings.ToLower(e)] = true
			}
		}
		engine := d.Engine
		if e := dispatchedEngine(exts, d); e != "" {
			engine = e
		}
		out = append(out, newDialectInfo(levels, d.ID, d.Kind, engine, set))
	}
	out = append(out, newDialectInfo(levels, "go", "language", "native", map[string]bool{".go": true}))
	// The generic readers read the .json and .toml files no dialect claims, and
	// templ has no manifest, so they are listed, unmeasured, and a file they read
	// has a Dialect.
	out = append(out,
		newDialectInfo(levels, langroute.GenericJSON, "tooling", "native", map[string]bool{".json": true}),
		newDialectInfo(levels, langroute.GenericTOML, "tooling", "native", map[string]bool{".toml": true}),
		newDialectInfo(levels, langroute.Templ, "language", "native", map[string]bool{".templ": true}),
		newDialectInfo(levels, langroute.GoTemplate, "language", "native", map[string]bool{".gotmpl": true, ".gohtml": true, ".tmpl": true, ".html": true}))
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// dispatchedEngine is the engine of the extractor the router dispatches the
// dialect's basenames and extensions to, when it dispatches all of them to one
// kind: a manifest declares an engine, but a few dialects (CMake, proto) are
// read by a Go reader wired by hand, and Engine says what reads the file. It is
// "" when the router holds no entry for the dialect's keys, or its entries
// differ (a header router sends C and C++ to different readers), and the
// manifest's engine stands.
func dispatchedEngine(exts map[string]extractor.Extractor, d extractor.Dialect) string {
	keys := append([]string(nil), d.Match.Basenames...)
	for _, e := range d.Match.Extensions {
		keys = append(keys, strings.ToLower(e))
	}
	found := ""
	for _, k := range keys {
		e, ok := exts[k]
		if !ok {
			continue
		}
		var class string
		switch e := e.(type) {
		case interface{ DoorEngine() string }:
			class = e.DoorEngine()
		case *extractor.TSExtractor:
			class = "tags"
		case *extractor.TagsDocExtractor:
			class = "tags+doc"
		case *extractor.DocExtractor:
			class = "doc"
		default:
			class = "native"
		}
		if found != "" && found != class {
			return ""
		}
		found = class
	}
	return found
}

func newDialectInfo(levels map[string]levelRow, id, kind, engine string, matches map[string]bool) DialectInfo {
	m := make([]string, 0, len(matches))
	for k := range matches {
		m = append(m, k)
	}
	sort.Strings(m)
	level, grade := levelOf(levels, id)
	return DialectInfo{ID: id, Kind: kind, Engine: engine, Matches: m, Level: level, Grade: grade}
}
