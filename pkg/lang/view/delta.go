package view

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	pathpkg "path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Sources supplies the bytes for the two corresponding door results. A
// non-nil empty slice attests an empty snapshot. Delta uses the first pair.
type Sources struct {
	Before, After []byte
}

// DeltaDoc is the provisional exact comparison of two file snapshots.
type DeltaDoc struct {
	Path      string             `json:"path"`
	Partial   bool               `json:"partial"`
	Entries   []DeltaDocEntry    `json:"entries"`
	Residuals []DeltaDocResidual `json:"residuals"`
	// Carried and Residue are written for JavaScript only. With the entries
	// they cover every byte of each side that was read.
	Carried []DeltaCarry   `json:"carried,omitempty"`
	Residue []DeltaResidue `json:"residue,omitempty"`
}

// DeltaIdentity identifies an occurrence by dialect, kind, written name,
// known owner and one-based exact-node order among identical identities. A
// repeated Markdown name may also carry its ancestor-to-section heading path.
type DeltaIdentity struct {
	Dialect     string      `json:"dialect"`
	Kind        string      `json:"kind"`
	Name        string      `json:"name"`
	Owner       string      `json:"owner"`
	Occurrence  int         `json:"occurrence"`
	HeadingPath HeadingPath `json:"heading_path,omitempty"`
}

// HeadingPath is a comparable, injective encoding of a Markdown heading path.
// Its JSON form is an array of the reported heading names.
type HeadingPath string

func newHeadingPath(parts []string) HeadingPath {
	var out []byte
	for _, part := range parts {
		out = binary.AppendUvarint(out, uint64(len(part)))
		out = append(out, part...)
	}
	return HeadingPath(out)
}

func (p HeadingPath) parts() []string {
	data := []byte(p)
	var parts []string
	for len(data) != 0 {
		n, size := binary.Uvarint(data)
		if size <= 0 || n > uint64(len(data)-size) {
			return nil
		}
		data = data[size:]
		parts = append(parts, string(data[:n]))
		data = data[n:]
	}
	return parts
}

func (p HeadingPath) MarshalJSON() ([]byte, error) { return json.Marshal(p.parts()) }

func (p *HeadingPath) UnmarshalJSON(data []byte) error {
	var parts []string
	if err := json.Unmarshal(data, &parts); err != nil {
		return err
	}
	*p = newHeadingPath(parts)
	return nil
}

func compareHeadingPath(a, b HeadingPath) int {
	if a == "" {
		if b == "" {
			return 0
		}
		return -1
	}
	if b == "" {
		return 1
	}
	x, y := a.parts(), b.parts()
	for i := 0; i < min(len(x), len(y)); i++ {
		if c := cmp.Compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(x), len(y))
}

// DeltaDocEntry records one added, removed or changed occurrence.
type DeltaDocEntry struct {
	Kind     string        `json:"kind"`
	Identity DeltaIdentity `json:"identity"`
	Before   *lang.Symbol  `json:"before,omitempty"`
	After    *lang.Symbol  `json:"after,omitempty"`
	// Rules is how many rules each side has, set where a CSS name has several
	// on one. Before and After are then the first pair of rules that differ.
	Rules *DeltaRuleCounts `json:"rules,omitempty"`
}

// DeltaRuleCounts counts the rules of one CSS name on each side.
type DeltaRuleCounts struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

// DeltaDocResidual counts records lacking evidence for exact comparison. Counts
// on either side are observations and do not assert a change.
type DeltaDocResidual struct {
	Record string `json:"record"`
	Reason string `json:"reason"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

type deltaObservation struct {
	symbol         lang.Symbol
	writtenHeading []byte
	span           deltaSpan
	exact          bool
	reason         string
	headingPath    []string
	pathKey        HeadingPath
	ancestors      []deltaMarkdownAncestor
	// candidate marks an exact Markdown section on a side read in part whose
	// path or ancestors change once container headings count (T148-R3).
	candidate bool
	// block is the text of a stage or service, and merged says it takes text from elsewhere in a changed file.
	block  string
	merged bool
}

type deltaMarkdownAncestor struct {
	name, signature, signatureFingerprint string
	writtenHeading                        []byte
	level                                 int
	exact                                 bool
}

type deltaName struct{ owner, name string }

type deltaSnapshot struct {
	groups  map[DeltaIdentity][]deltaObservation
	names   map[deltaName]bool // every exact occurrence of this name has contextual evidence
	unknown int
	lines   []string // every line of a side compared by blocks
}

type deltaCounts struct{ before, after int }

var deltaFingerprint = regexp.MustCompile(`^v1:sha256:[a-f0-9]{64}$`)

// Delta compares exact Go, Java, Kotlin, PHP, Python, JavaScript, Bash function, CSS rule, CUE field and Markdown
// fingerprints supplied by the door, and the lines of Dockerfile stages, global build arguments, Compose
// services, Taskfile tasks and workflow jobs. Go occurrence positions come from source bytes. Python compares unique
// identities. Markdown compares unique names as before and repeated names by
// source-attested heading paths when section spans tile the document from the
// first heading on, so text before it may be a preamble or front matter. The
// path tier assumes each result is the door's whole output for its file: a
// caller that drops the first heading leaves a preamble tiling cannot tell
// apart. Module or document coverage appears as a residual.
func Delta(path string, before, after lang.Result, sources ...Sources) DeltaDoc {
	var src Sources
	if len(sources) != 0 {
		src = sources[0]
	}
	doc := DeltaDoc{
		Path: path, Partial: before.Incomplete || after.Incomplete || before.Skipped != "" || after.Skipped != "",
		Entries: []DeltaDocEntry{}, Residuals: []DeltaDocResidual{},
	}
	doc.residual("fact", "outside-exact-scope", len(before.Facts), len(after.Facts))
	doc.residual("reference", "outside-exact-scope", len(before.References), len(after.References))
	doc.residual("unresolved", "outside-exact-scope", len(before.Unresolved), len(after.Unresolved))
	python := pythonDeltaDocument(path, before.Dialect, after.Dialect)
	bash := bashDeltaDocument(before.Dialect, after.Dialect)
	css := cssDeltaDocument(before.Dialect, after.Dialect)
	markdown := markdownDeltaDocument(path, before.Dialect, after.Dialect)
	blocks := blockDeltaDocument(before.Dialect, after.Dialect)
	javascript := javaScriptDeltaDocument(path, before.Dialect, after.Dialect)
	cuelang := cueDeltaDocument(before.Dialect, after.Dialect)
	typescript := typeScriptDeltaDocument(path, before.Dialect, after.Dialect)
	// The Java grammar reports a syntax error only as a count, and may lose a
	// declaration to it.
	for _, side := range []lang.Result{before, after} {
		doc.Partial = doc.Partial || (side.Dialect == "java" || side.Dialect == "kotlin" || side.Dialect == "php") && side.SyntaxErrorCount != 0
	}
	record := ""
	switch {
	case python, javascript, typescript:
		record = "<module>"
	case bash:
		record = "<script>"
	case css:
		record = "<stylesheet>"
	case markdown, blocks:
		record = "<document>"
	}
	if record != "" {
		doc.Residuals = append(doc.Residuals, DeltaDocResidual{
			Record: record, Reason: "outside-exact-scope",
			Before: deltaSourcePresent(src.Before), After: deltaSourcePresent(src.After),
		})
	}
	switch {
	case cuelang && src.Before != nil && src.After != nil:
		doc.compareCUE(before, after, src)
	case doc.Partial && !(css && cssBounded(before) && cssBounded(after)):
		doc.residual("symbol", "partial-input", len(before.Symbols), len(after.Symbols))
	case src.Before == nil || src.After == nil:
		doc.residual("symbol", "missing-source", len(before.Symbols), len(after.Symbols))
	case before.Dialect != after.Dialect && len(src.Before) != 0 && len(src.After) != 0:
		doc.residual("symbol", "dialect-changed", len(before.Symbols), len(after.Symbols))
	case python:
		doc.comparePython(before, after, src)
	case javascript:
		doc.compareJavaScript(before, after, src)
	case typescript:
		doc.compareTypeScript(before, after, src)
	case bash:
		doc.compareBash(before, after, src)
	case css:
		doc.compareCSS(before, after, src)
	case markdown:
		doc.compareMarkdown(before, after, src)
	case blocks:
		doc.compareBlocks(before, after, src)
	default:
		doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
	}
	if javascript {
		doc.residue(before, after, src)
	}
	slices.SortFunc(doc.Entries, func(a, b DeltaDocEntry) int {
		x, y := a.Identity, b.Identity
		return cmp.Or(cmp.Compare(x.Dialect, y.Dialect), cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Name, y.Name),
			cmp.Compare(x.Owner, y.Owner), cmp.Compare(x.Occurrence, y.Occurrence), compareHeadingPath(x.HeadingPath, y.HeadingPath))
	})
	slices.SortFunc(doc.Residuals, func(a, b DeltaDocResidual) int {
		return cmp.Or(cmp.Compare(a.Record, b.Record), cmp.Compare(a.Reason, b.Reason))
	})
	return doc
}

func comparedDeltaDialect(dialect string) bool {
	switch dialect {
	case "bash", "css", "cue", "go", "java", "kotlin", "php", "javascript", "python", "markdown", "taskfile", "github-actions", "kubernetes",
		"terraform", "typescript":
		return true
	default:
		return false
	}
}

func pythonDeltaDocument(path, before, after string) bool {
	switch {
	case before == "python":
		return after == "python" || after == ""
	case after == "python":
		return before == ""
	default:
		return before == "" && after == "" && strings.EqualFold(pathpkg.Ext(path), ".py")
	}
}

func bashDeltaDocument(before, after string) bool {
	return (before == "bash" || after == "bash") && (before == "bash" || before == "") && (after == "bash" || after == "")
}

func cssDeltaDocument(before, after string) bool {
	return (before == "css" || after == "css") && (before == "css" || before == "") && (after == "css" || after == "")
}

// cssBounded reports whether a side is read in full, or is short of it only by
// parse errors. The extractor then withholds the rules that hold them, or the
// whole file.
func cssBounded(side lang.Result) bool {
	if !side.Incomplete && side.Skipped == "" {
		return true
	}
	return side.Skipped == "" && side.Stop == "" &&
		slices.Contains(side.Notes, "incomplete: css-syntax-errors") &&
		!slices.ContainsFunc(side.Notes, func(n string) bool {
			return strings.HasPrefix(n, "incomplete: ") && n != "incomplete: css-syntax-errors"
		}) &&
		slices.ContainsFunc(side.Symbols, func(s lang.Symbol) bool {
			return s.Kind == "CSSModule" && s.FingerprintWithheld != "unread-css-file"
		})
}

// compareCSS compares rules and custom properties. A file the token reader
// could not read lists nothing, so that side never reads as added or removed.
func (doc *DeltaDoc) compareCSS(before, after lang.Result, src Sources) {
	// An added or deleted file has one side with no text and so no dialect.
	if len(src.Before) == 0 {
		before = lang.Result{Dialect: "css"}
	}
	if len(src.After) == 0 {
		after = lang.Result{Dialect: "css"}
	}
	unread := func(s lang.Symbol) bool { return s.FingerprintWithheld == "unread-css-file" }
	if slices.ContainsFunc(before.Symbols, unread) || slices.ContainsFunc(after.Symbols, unread) {
		doc.residual("symbol", "no-fingerprint", len(before.Symbols), len(after.Symbols))
		return
	}
	// The module symbol is the file, which the <stylesheet> residual covers. It
	// says when the file holds a namespace reset, which no entry compares.
	reset := func(s lang.Symbol) bool { return s.FingerprintWithheld == "css-namespace-reset" }
	oldReset, newReset := 0, 0
	if slices.ContainsFunc(before.Symbols, reset) {
		oldReset = 1
	}
	if slices.ContainsFunc(after.Symbols, reset) {
		newReset = 1
	}
	if !bytes.Equal(src.Before, src.After) {
		doc.residual("symbol", "namespace-reset", oldReset, newReset)
	}
	module := func(s lang.Symbol) bool { return s.Kind == "CSSModule" }
	before.Symbols = slices.DeleteFunc(slices.Clone(before.Symbols), module)
	after.Symbols = slices.DeleteFunc(slices.Clone(after.Symbols), module)
	doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
}

// compareBash compares functions. A side the grammar could not read, or one
// with no exact function, is not compared, so a lost function is never
// reported as removed.
func (doc *DeltaDoc) compareBash(before, after lang.Result, src Sources) {
	if len(src.Before) == 0 {
		before = lang.Result{Dialect: "bash"}
	}
	if len(src.After) == 0 {
		after = lang.Result{Dialect: "bash"}
	}
	// A function whose body is not compared counts as a definition not read.
	unread := func(s lang.Symbol) bool {
		return s.Kind == "BashFunction" && s.FingerprintWithheld == "unread-shell-construct"
	}
	before.Symbols = slices.DeleteFunc(slices.Clone(before.Symbols), unread)
	after.Symbols = slices.DeleteFunc(slices.Clone(after.Symbols), unread)
	usable := func(result lang.Result) bool {
		admitted := false
		for _, symbol := range result.Symbols {
			if symbol.Kind != "BashFunction" {
				continue
			}
			if symbol.FingerprintWithheld == "no-exact-node" {
				return false
			}
			admitted = admitted || deltaReadPythonOccurrence(symbol).exact
		}
		return admitted
	}
	unreadBefore, unreadAfter := unsymboledShellDefinitions(before, after, src)
	if (len(src.Before) != 0 && !usable(before)) || (len(src.After) != 0 && !usable(after)) {
		doc.residual("symbol", "unread-definition", unreadBefore, unreadAfter)
		doc.residual("symbol", "no-fingerprint", len(before.Symbols), len(after.Symbols))
		return
	}
	if deltaOwnersDiffer(before, after) {
		doc.residual("symbol", "unknown-identity", len(before.Symbols), len(after.Symbols))
		return
	}
	hidden := unreadShellDefinitions(before, after, src)
	doc.residual("symbol", "unread-definition", unreadBefore+countNamed(before, hidden), unreadAfter+countNamed(after, hidden))
	named := func(s lang.Symbol) bool { return hidden[s.Name] }
	before.Symbols = slices.DeleteFunc(slices.Clone(before.Symbols), named)
	after.Symbols = slices.DeleteFunc(slices.Clone(after.Symbols), named)
	doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
}

// shellCommentLine matches a line that is only a comment. One with a quote may
// close a string, so it is kept.
var shellCommentLine = regexp.MustCompile("(?m)^[ \t]*#[^\"'`\n]*$")

// shellDefinition matches text that reads as a function definition. An array
// assignment such as "a=()" does not match.
var shellDefinition = regexp.MustCompile(`(?m)(?:\bfunction[ \t]+(` + shellName + `)|(?:^|[ \t;&|(){}])(` + shellName + `)[ \t]*\([ \t]*\))`)

// shellName matches a word that may name a function, such as "::log".
const shellName = "[^ \t\n;&|()<>{}$=#\"'`\\\\]+"

// unsymboledShellDefinitions counts, on each side, the definitions of names
// that neither side has a symbol for.
func unsymboledShellDefinitions(before, after lang.Result, src Sources) (int, int) {
	read := map[string]bool{}
	for _, result := range []lang.Result{before, after} {
		for _, s := range result.Symbols {
			if s.Kind == "BashFunction" {
				read[s.Name] = true
			}
		}
	}
	count := func(source []byte) int {
		n := 0
		for _, m := range shellDefinition.FindAllSubmatch(shellText(source), -1) {
			if name := string(m[1]) + string(m[2]); !read[name] {
				n++
			}
		}
		return n
	}
	return count(src.Before), count(src.After)
}

// shellText joins continued lines and drops comment lines.
func shellText(src []byte) []byte {
	return shellCommentLine.ReplaceAll(bytes.ReplaceAll(src, []byte("\\\n"), nil), nil)
}

// unreadShellDefinitions names the functions a side's text defines more often
// than its symbols show: the reader takes only a "{ }" body, so another form
// must not read as an added or removed function. Text that only looks like a
// definition withholds the name too.
func unreadShellDefinitions(before, after lang.Result, src Sources) map[string]bool {
	hidden := map[string]bool{}
	names := map[string]bool{}
	for _, result := range []lang.Result{before, after} {
		for _, s := range result.Symbols {
			if s.Kind == "BashFunction" {
				names[s.Name] = true
			}
		}
	}
	for _, side := range []struct {
		result lang.Result
		src    []byte
	}{{before, src.Before}, {after, src.After}} {
		text := shellText(side.src)
		for name := range names {
			quoted := regexp.QuoteMeta(name)
			written := regexp.MustCompile(`(?m)\bfunction[ \t]+` + quoted + `(?:[ \t({]|$)|(?:^|[ \t;&|(){}])` + quoted + `[ \t]*\([ \t]*\)`)
			read := 0
			for _, s := range side.result.Symbols {
				if s.Kind == "BashFunction" && s.Name == name {
					read++
				}
			}
			if len(written.FindAll(text, -1)) > read {
				hidden[name] = true
			}
		}
	}
	return hidden
}

func countNamed(result lang.Result, names map[string]bool) int {
	n := 0
	for _, s := range result.Symbols {
		if names[s.Name] {
			n++
		}
	}
	return n
}

func deltaSourcePresent(src []byte) int {
	if len(src) != 0 {
		return 1
	}
	return 0
}

func deltaPythonSideUsable(result lang.Result) bool {
	admitted := false
	for _, symbol := range result.Symbols {
		if (symbol.Kind == "PythonFunc" || symbol.Kind == "PythonClass") && symbol.FingerprintWithheld == "no-exact-node" {
			return false
		}
		admitted = admitted || deltaReadPythonOccurrence(symbol).exact
	}
	return admitted
}

func deltaOwnersDiffer(before, after lang.Result) bool {
	var owner string
	for _, result := range []lang.Result{before, after} {
		for _, symbol := range result.Symbols {
			if symbol.Package == "" {
				continue
			}
			if owner != "" && symbol.Package != owner {
				return true
			}
			owner = symbol.Package
		}
	}
	return false
}

func (doc *DeltaDoc) comparePython(before, after lang.Result, src Sources) {
	if len(src.Before) == 0 {
		before = lang.Result{Dialect: "python"}
	}
	if len(src.After) == 0 {
		after = lang.Result{Dialect: "python"}
	}
	if (len(src.Before) != 0 && !deltaPythonSideUsable(before)) ||
		(len(src.After) != 0 && !deltaPythonSideUsable(after)) {
		doc.residual("symbol", "no-fingerprint", len(before.Symbols), len(after.Symbols))
		return
	}
	if deltaOwnersDiffer(before, after) {
		doc.residual("symbol", "unknown-identity", len(before.Symbols), len(after.Symbols))
		return
	}
	doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
}

func deltaRead(result lang.Result, src []byte) deltaSnapshot {
	snapshot := deltaSnapshot{groups: map[DeltaIdentity][]deltaObservation{}, names: map[deltaName]bool{}}
	var scopes deltaScopes
	if result.Dialect == "go" && len(result.Symbols) != 0 {
		scopes = goDeltaScopes(src)
	}
	for _, symbol := range result.Symbols {
		// An import is no declaration, so it is neither compared nor unread.
		if symbol.Kind == "JavaImport" || symbol.Kind == "KotlinImport" {
			continue
		}
		if result.Dialect == "" || symbol.Kind == "" || symbol.Name == "" || symbol.Package == "" ||
			symbol.Key != symbol.Package+"."+symbol.Name {
			snapshot.unknown++
			continue
		}
		id := DeltaIdentity{Dialect: result.Dialect, Kind: symbol.Kind, Name: symbol.Name, Owner: symbol.Package}
		observation := deltaReadOccurrence(symbol, result.Dialect, scopes, src)
		name := deltaName{id.Owner, id.Name}
		hasContext := observation.hasContext()
		if previous, seen := snapshot.names[name]; seen {
			hasContext = previous && hasContext
		}
		snapshot.names[name] = hasContext
		snapshot.groups[id] = append(snapshot.groups[id], observation)
	}
	return snapshot
}

func deltaReadOccurrence(s lang.Symbol, dialect string, scopes deltaScopes, src []byte) deltaObservation {
	observation := deltaObservation{symbol: s, reason: "no-fingerprint"}
	if !comparedDeltaDialect(dialect) {
		return observation
	}
	switch dialect {
	case "java", "kotlin", "php":
		return deltaReadJavaOccurrence(s)
	case "python":
		return deltaReadPythonOccurrence(s)
	case "cue":
		return readCUEDeltaOccurrence(s)
	case "javascript":
		return deltaReadJavaScriptOccurrence(s)
	case "typescript":
		// The values have the shape of Java's: a body is optional.
		return deltaReadJavaOccurrence(s)
	case "bash", "css":
		// The exact-node shape is the same. Only functions, rules and custom
		// properties carry one.
		return deltaReadPythonOccurrence(s)
	case "markdown":
		return deltaReadMarkdownOccurrence(s, src)
	}
	contextual := deltaFingerprint.MatchString(s.ContextFingerprint)
	if s.FingerprintWithheld == "implicit-repeat" {
		observation.reason = "const-group-context"
		if contextual && s.Kind == "GoConst" && s.Node == nil &&
			s.SignatureFingerprint == "" && s.BodyFingerprint == "" {
			key := deltaRepeat{owner: s.Package, name: s.Name, line: s.Line, endLine: s.EndLine}
			if span, ok := scopes.repeats[key]; ok && span.start >= 0 {
				observation.span, observation.exact, observation.reason = span, true, ""
			}
		}
		return observation
	}
	if s.Node == nil {
		return observation
	}
	span := deltaSpan{s.Node.StartByte, s.Node.EndByte}
	scope, ok := scopes.spans[span]
	if !ok {
		if s.SignatureFingerprint != "" || s.BodyFingerprint != "" {
			observation.reason = "node-context-unavailable"
		}
		return observation
	}
	observation.span, observation.exact = span, true
	switch {
	case s.ContextFingerprint != "" && !contextual:
		observation.reason = "context-unavailable"
	case scope.reason != "" && !contextual:
		observation.reason = scope.reason
	case s.FingerprintWithheld == "" && deltaFingerprint.MatchString(s.SignatureFingerprint) &&
		(scope.hasBody && deltaFingerprint.MatchString(s.BodyFingerprint) || !scope.hasBody && s.BodyFingerprint == ""):
		observation.reason = ""
	}
	return observation
}

func deltaReadPythonOccurrence(s lang.Symbol) deltaObservation {
	observation := deltaObservation{symbol: s, reason: "no-fingerprint"}
	if s.Node != nil && s.Node.StartByte >= 0 && s.Node.EndByte > s.Node.StartByte &&
		s.FingerprintWithheld == "" && deltaFingerprint.MatchString(s.SignatureFingerprint) &&
		deltaFingerprint.MatchString(s.BodyFingerprint) && deltaFingerprint.MatchString(s.ContextFingerprint) {
		observation.span = deltaSpan{s.Node.StartByte, s.Node.EndByte}
		observation.exact, observation.reason = true, ""
	}
	return observation
}

// deltaReadJavaOccurrence admits a declaration with no body value, which an
// abstract or interface method has. The signature text is dropped: it can
// hold annotation arguments.
func deltaReadJavaOccurrence(s lang.Symbol) deltaObservation {
	s.Signature = ""
	observation := deltaObservation{symbol: s, reason: "no-fingerprint"}
	if s.Node != nil && s.Node.StartByte >= 0 && s.Node.EndByte > s.Node.StartByte &&
		s.FingerprintWithheld == "" && deltaFingerprint.MatchString(s.SignatureFingerprint) &&
		(s.BodyFingerprint == "" || deltaFingerprint.MatchString(s.BodyFingerprint)) &&
		deltaFingerprint.MatchString(s.ContextFingerprint) {
		observation.span = deltaSpan{s.Node.StartByte, s.Node.EndByte}
		observation.exact, observation.reason = true, ""
	}
	return observation
}

func (d deltaObservation) hasContext() bool {
	return d.exact && d.reason == "" && deltaFingerprint.MatchString(d.symbol.ContextFingerprint)
}

// orderDeltaGroup proves the ordinal in a repeated identity by disjoint
// native syntax-node offsets. A missing or overlapping node has no ordinal.
func orderDeltaGroup(rows []deltaObservation) bool {
	if len(rows) < 2 {
		return true
	}
	for _, row := range rows {
		if !row.exact {
			return false
		}
	}
	slices.SortFunc(rows, func(a, b deltaObservation) int {
		return cmp.Compare(a.span.start, b.span.start)
	})
	for i := 1; i < len(rows); i++ {
		if rows[i-1].span.end > rows[i].span.start {
			return false
		}
	}
	return true
}

// src is read only to carry unchanged JavaScript spans.
func (doc *DeltaDoc) compare(before, after deltaSnapshot, sources ...Sources) {
	var src Sources
	if len(sources) != 0 {
		src = sources[0]
	}
	doc.residual("symbol", "unknown-identity", before.unknown, after.unknown)
	residuals := map[string]deltaCounts{}
	add := func(reason string, b, a int) {
		c := residuals[reason]
		residuals[reason] = deltaCounts{c.before + b, c.after + a}
	}
	compare := func(id DeltaIdentity, old, new []deltaObservation) {
		if id.Dialect == "css" && (len(old) > 1 || len(new) > 1) {
			if entry, ok := compareCSSRules(id, old, new); !ok {
				add("unknown-occurrence", len(old), len(new))
			} else if entry.Kind != "" {
				doc.Entries = append(doc.Entries, entry)
			}
			return
		}
		if (id.Dialect == "bash" || id.Dialect == "cue" || id.Dialect == "javascript" || id.Dialect == "python" || id.Dialect == "markdown") && (len(old) > 1 || len(new) > 1) {
			add("unknown-occurrence", len(old), len(new))
			return
		}
		// Stages with one name match by order, which says nothing once one of them came or went.
		if id.Dialect == "dockerfile" && len(old) != len(new) && len(old) > 0 && len(new) > 0 {
			add("unknown-occurrence", len(old), len(new))
			return
		}
		name := deltaName{id.Owner, id.Name}
		oldContext, oldName := before.names[name]
		newContext, newName := after.names[name]
		kindBoundary := len(old) == 0 && oldName || len(new) == 0 && newName
		if kindBoundary && (!oldContext || !newContext) {
			add("kind-changed", len(old), len(new))
			return
		}
		if !orderDeltaGroup(old) || !orderDeltaGroup(new) {
			add("unknown-occurrence", len(old), len(new))
			return
		}
		var pairs []deltaPair
		if (id.Dialect == "java" || id.Dialect == "kotlin" || id.Dialect == "php" || id.Dialect == "typescript") && (len(old) > 1 || len(new) > 1) {
			var unpairedOld, unpairedNew int
			pairs, unpairedOld, unpairedNew = pairDeclarationOverloads(old, new)
			if unpairedOld+unpairedNew != 0 {
				add("unknown-occurrence", unpairedOld, unpairedNew)
			}
		} else {
			for i := range max(len(old), len(new)) {
				pair := deltaPair{occurrence: i + 1}
				if i < len(old) {
					pair.old = &old[i]
				}
				if i < len(new) {
					pair.new = &new[i]
				}
				pairs = append(pairs, pair)
			}
		}
		for _, pair := range pairs {
			id.Occurrence = pair.occurrence
			left, right := pair.old, pair.new
			var leftCount, rightCount int
			if left != nil {
				leftCount = 1
			}
			if right != nil {
				rightCount = 1
			}
			entry, reason := compareDeltaOccurrence(id, left, right)
			if reason != "" {
				add(reason, leftCount, rightCount)
			} else if entry.Kind != "" {
				doc.Entries = append(doc.Entries, entry)
			} else if id.Dialect == "javascript" {
				doc.carry(left.span, right.span, src)
			}
		}
	}
	for id, rows := range before.groups {
		compare(id, rows, after.groups[id])
	}
	for id, rows := range after.groups {
		if len(before.groups[id]) == 0 {
			compare(id, nil, rows)
		}
	}
	for reason, counts := range residuals {
		doc.residual("symbol", reason, counts.before, counts.after)
	}
}

type deltaPair struct {
	old, new   *deltaObservation
	occurrence int
}

// pairDeclarationOverloads matches the exact declarations of one repeated
// name, each side in source order. Declarations with all three values equal
// pair first, then a signature value that one declaration of each side has,
// then the last one of each side. When one side has none left, the rest are
// added or removed. Anything else is counted as unpaired. A pair has the
// ordinal of its new declaration. A removed one is numbered after them.
func pairDeclarationOverloads(old, new []deltaObservation) (pairs []deltaPair, unpairedOld, unpairedNew int) {
	match := make([]int, len(new)) // one-based index into old, or zero
	used := make([]bool, len(old))
	join := func(i, j int) { match[j], used[i] = i+1, true }
	type values struct{ signature, body, context string }
	all := func(s lang.Symbol) values {
		return values{s.SignatureFingerprint, s.BodyFingerprint, s.ContextFingerprint}
	}
	same := map[values][]int{}
	for i, o := range old {
		same[all(o.symbol)] = append(same[all(o.symbol)], i)
	}
	for j, n := range new {
		if rows := same[all(n.symbol)]; len(rows) != 0 {
			join(rows[0], j)
			same[all(n.symbol)] = rows[1:]
		}
	}
	left, right := map[string][]int{}, map[string][]int{}
	for i, o := range old {
		if !used[i] {
			left[o.symbol.SignatureFingerprint] = append(left[o.symbol.SignatureFingerprint], i)
		}
	}
	for j, n := range new {
		if match[j] == 0 {
			right[n.symbol.SignatureFingerprint] = append(right[n.symbol.SignatureFingerprint], j)
		}
	}
	for signature, rows := range right {
		if len(rows) == 1 && len(left[signature]) == 1 {
			join(left[signature][0], rows[0])
		}
	}
	var restOld, restNew []int
	for i := range old {
		if !used[i] {
			restOld = append(restOld, i)
		}
	}
	for j := range new {
		if match[j] == 0 {
			restNew = append(restNew, j)
		}
	}
	if len(restOld) == 1 && len(restNew) == 1 {
		join(restOld[0], restNew[0])
		restOld, restNew = nil, nil
	}
	ambiguous := len(restOld) != 0 && len(restNew) != 0
	for j := range new {
		pair := deltaPair{new: &new[j], occurrence: j + 1}
		if match[j] != 0 {
			pair.old = &old[match[j]-1]
		} else if ambiguous {
			continue
		}
		pairs = append(pairs, pair)
	}
	if ambiguous {
		return pairs, len(restOld), len(restNew)
	}
	for k, i := range restOld {
		pairs = append(pairs, deltaPair{old: &old[i], occurrence: len(new) + k + 1})
	}
	return pairs, 0, 0
}

func compareDeltaOccurrence(id DeltaIdentity, before, after *deltaObservation) (DeltaDocEntry, string) {
	entry := DeltaDocEntry{Identity: id}
	if before != nil {
		if before.reason != "" {
			return DeltaDocEntry{}, before.reason
		}
		entry.Before = &before.symbol
	}
	if after != nil {
		if after.reason != "" {
			return DeltaDocEntry{}, after.reason
		}
		entry.After = &after.symbol
	}
	switch {
	case entry.Before == nil:
		entry.Kind = "added"
	case entry.After == nil:
		entry.Kind = "removed"
	case id.Dialect == "markdown":
		return compareMarkdownDeltaPair(entry, before, after)
	case before.block != after.block:
		entry.Kind = "changed"
	case before.merged || after.merged:
		return DeltaDocEntry{}, "merged-configuration"
	case before.hasContext() != after.hasContext():
		return DeltaDocEntry{}, "context-unavailable"
	case entry.Before.SignatureFingerprint != entry.After.SignatureFingerprint ||
		entry.Before.BodyFingerprint != entry.After.BodyFingerprint ||
		entry.Before.ContextFingerprint != entry.After.ContextFingerprint:
		entry.Kind = "changed"
	}
	return entry, ""
}

// compareCSSRules compares a name that has several rules on a side as the
// ordered list of their fingerprints. ok is false when one has none.
func compareCSSRules(id DeltaIdentity, old, new []deltaObservation) (DeltaDocEntry, bool) {
	for _, rows := range [][]deltaObservation{old, new} {
		if slices.ContainsFunc(rows, func(o deltaObservation) bool { return !o.exact || !o.hasContext() }) {
			return DeltaDocEntry{}, false
		}
		slices.SortStableFunc(rows, func(a, b deltaObservation) int { return cmp.Compare(a.span.start, b.span.start) })
	}
	same := func(a, b deltaObservation) bool {
		return a.symbol.SignatureFingerprint == b.symbol.SignatureFingerprint &&
			a.symbol.BodyFingerprint == b.symbol.BodyFingerprint &&
			a.symbol.ContextFingerprint == b.symbol.ContextFingerprint
	}
	if slices.EqualFunc(old, new, same) {
		return DeltaDocEntry{}, true
	}
	at := 0
	for at < min(len(old), len(new)) && same(old[at], new[at]) {
		at++
	}
	id.Occurrence = at + 1
	entry := DeltaDocEntry{Kind: "changed", Identity: id, Rules: &DeltaRuleCounts{len(old), len(new)}}
	if len(old) == 0 {
		entry.Kind = "added"
	} else {
		entry.Before = &old[min(at, len(old)-1)].symbol
	}
	if len(new) == 0 {
		entry.Kind = "removed"
	} else {
		entry.After = &new[min(at, len(new)-1)].symbol
	}
	return entry, true
}

func (doc *DeltaDoc) residual(record, reason string, before, after int) {
	if before != 0 || after != 0 {
		doc.Residuals = append(doc.Residuals, DeltaDocResidual{record, reason, before, after})
	}
}
