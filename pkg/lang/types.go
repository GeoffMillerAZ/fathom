package lang

// Skip reasons: the closed set Result.Skipped holds. A skipped file has no
// symbols; the reason says why.
const (
	SkipBinary       = "binary"        // the bytes are not source text
	SkipOversize     = "oversize"      // over the file limit (2 MiB, lowerable by WithLimits)
	SkipGenerated    = "generated"     // a generated file the dialect excludes
	SkipAmbiguous    = "ambiguous"     // the file could belong to two dialects and the content does not settle it
	SkipUnclassified = "unclassified"  // no dialect reads this path and content
	SkipNotLinked    = "not-linked"    // a dialect owns the file but its extractor is not linked into this Reader
	SkipBusy         = "busy"          // GOMAXPROCS reads past their deadline are still running, so this file was not started
	SkipDeadline     = "read-deadline" // the read passed its deadline and was abandoned, so nothing it read is returned
)

// Stop reasons: the closed set Result.Stop holds (LX-54s). A stop names the
// engine budget that ended the read of the whole file, decided by the engine
// from what it observed of the grammar module, never from a note's text.
// "memory-limit" is not among them: that value keeps its meaning of the
// supervised child's process ceiling (fathom-lang -max-memory).
const (
	StopMemory = "module-memory-limit" // the grammar module's linear memory limit refused a grow
	StopTime   = "parse-deadline"      // the engine's parse and query deadline (ParseTimeout) expired
)

// RangeWithheld reasons: the closed set Fact.RangeWithheld,
// Reference.RangeWithheld and Unresolved.RangeWithheld hold, and a link
// operand's withheld (LX-55b). The reader sets every reason but
// RangeNotWritten, which the links view sets where no operand is written.
const (
	RangeBlockScalar   = "block-scalar"  // a literal or folded scalar
	RangeMultiLine     = "multi-line"    // a plain or quoted scalar that continues on another line
	RangeEscape        = "escape"        // a double-quoted scalar with a backslash
	RangeAlias         = "alias"         // an alias: the text lives at the anchor
	RangeProperty      = "property"      // an anchor or an explicit tag on the value
	RangeMerge         = "merge"         // the value is inherited through a merge key
	RangeInterpolation = "interpolation" // the reader's interpolation rule marks the value
	RangeReadback      = "readback"      // the bytes did not read back to the value: a defect
	RangeNotWritten    = "not-written"   // a default or a convention: no operand is written
)

// Level values Result.Level and DialectInfo.Level hold besides L1 to L4.
const (
	LevelUnmeasured = "unmeasured" // no reading exists for the dialect
	LevelNone       = "none"       // measured, and no level was met
)

// File is one file to read. Path is repository-relative with forward slashes
// and is the only thing the Reader knows about where the file lives.
type File struct {
	Path string
	Src  []byte
	// Siblings is the optional list of the other repository-relative paths in
	// the same repository. Some classifications read it (an Ansible role, a
	// Helm chart's templates, a Timoni module). Empty is legal: the file is
	// then classified alone, and Result.Notes says so when that could change
	// the verdict.
	Siblings []string
}

// Result is what one file holds. Equal inputs give byte-equal JSON.
type Result struct {
	// Dialect is the id of the dialect or generic reader (generic-json,
	// generic-toml) that read the file, and "" only when nothing answered: a
	// skipped file (a read that passed its deadline is skipped SkipDeadline),
	// or a read whose process was killed, which names no dialect because none
	// returned. SkipNotLinked names the dialect that owns the file but is not
	// linked into this Reader.
	Dialect string `json:"dialect"`
	// Language is the file's language class from its path.
	Language string `json:"language"`
	// Skipped is a Skip reason, or "" when a dialect read the file.
	Skipped    string       `json:"skipped"`
	Symbols    []Symbol     `json:"symbols"`
	References []Reference  `json:"references"`
	Unresolved []Unresolved `json:"unresolved"`
	Facts      []Fact       `json:"facts"`
	// Level is the dialect's measured level: L1 to L4, LevelNone or
	// LevelUnmeasured. It is what readings proved about the dialect, not a
	// promise about this file. It is "" when Skipped is set (a read that
	// passed its deadline is skipped SkipDeadline), and when a read was
	// killed: no dialect answered, so no level applies.
	Level string `json:"level"`
	// Incomplete is true when an engine could not fully read the file: the
	// symbols, references and facts above are what it did read, and Notes says
	// why. False means no engine reported a failure, which is not a promise
	// that every construct was read. A tree-sitter dialect reports the
	// places its grammar could not fit in SyntaxErrorCount, and does not set
	// Incomplete for them. Line scanners such as CMake and templ have no
	// syntax failure concept. A policy tool that must not pass a file it
	// could not read should refuse when Incomplete is true. In any
	// tree-sitter dialect a SyntaxErrorCount above zero is a ground not to
	// state absence; in a withheld dialect it is no ground to refuse a file.
	// pkg/lang/view applies this to TypeScript and JavaScript only.
	Incomplete bool `json:"incomplete"`
	// Notes disclose what the Reader could not know and that may have changed
	// the result. Empty when nothing did. A note carries a reason and a line,
	// never the file's text.
	Notes []string `json:"notes"`
	// Stop is a Stop reason when an engine budget ended the read of the whole
	// file, and "" otherwise. It is set with Incomplete, beside the note that
	// names the budget. A budget spent inside an injected range, a skip
	// (read-deadline, busy) and a supervised child that was killed carry no
	// stop. Omitted when empty.
	Stop string `json:"stop,omitempty"`
	// SyntaxErrors gives the positions SyntaxErrorCount counts, up to 50. An
	// empty non-nil slice means a syntax check completed and found nothing.
	// A nil slice with a count above zero means a dialect whose grammar is
	// known to reject valid text (its check capability reads ceiling): the
	// reader may have missed declarations there, and the count says nothing
	// about whether the file is valid. Both nil and empty are omitted from
	// the nested JSON.
	SyntaxErrors []SyntaxError `json:"syntax_errors,omitempty"`
	// SyntaxErrorCount is the number of places the dialect's grammar could
	// not fit, including any positions omitted from SyntaxErrors.
	SyntaxErrorCount int `json:"syntax_error_count,omitempty"`
	// Structure holds what breaks the shape a dialect requires of a file that
	// parses, today a GitHub Actions workflow. It is no syntax error, and the
	// facts above are read all the same. Nil means nothing was found or the
	// dialect or path has no such check. A file the parser could not read is
	// not checked. Omitted when nil.
	Structure *Structure `json:"structure,omitempty"`
	// Joins holds exact positions and position-indexed body token counts
	// for the row export. It is not part of the JSON document: a Result
	// decoded from JSON, or built by hand, has none. Nil when the Reader
	// did not compute it.
	Joins *Joins `json:"-"`
	// MarkdownLinks is every local link of a Markdown file that is not an
	// image, in source order, and MarkdownImages the number of image
	// destinations, which are not read. Neither is serialized: a Result that
	// crossed a process as JSON has lost both.
	MarkdownLinks  []MarkdownLink `json:"-"`
	MarkdownImages int            `json:"-"`
	// MarkdownAnchors is every anchor of a Markdown file, sorted: heading
	// slugs and HTML id and a name values. Nil when the file was not read as
	// Markdown. It is not serialized.
	MarkdownAnchors []string `json:"-"`
}

// Structure is what a structure check found. It is never empty.
type Structure struct {
	// Errors gives the positions Count counts, up to 50.
	Errors []SyntaxError `json:"errors,omitempty"`
	// Count is the number of places found, including any omitted from Errors.
	Count int `json:"count,omitempty"`
	// Unfinished is true when the check did not finish: the file's shape is
	// unknown, not clean.
	Unfinished bool `json:"unfinished,omitempty"`
}

// MarkdownLink is one local Markdown link. Target is repository-relative and
// unescaped, "" when Outside: the destination leaves the repository.
// Fragment reports a fragment and FragmentText is its unescaped text.
// AnchorOnly marks a destination that is only a fragment, whose Target is the
// file itself. TrailingSlash reports a written
// trailing slash, which names a directory, and Rooted a written leading
// slash.
type MarkdownLink struct {
	Range         SourceRange `json:"range"`
	Target        string      `json:"target,omitempty"`
	Outside       bool        `json:"outside,omitempty"`
	Fragment      bool        `json:"fragment,omitempty"`
	TrailingSlash bool        `json:"trailing_slash,omitempty"`
	Rooted        bool        `json:"rooted,omitempty"`
	FragmentText  string      `json:"fragment_text,omitempty"`
	AnchorOnly    bool        `json:"anchor_only,omitempty"`
}

// SyntaxError is a parser observation with 1-based positions. A zero
// position means the parser did not report it.
type SyntaxError struct {
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	EndLine  int    `json:"end_line"`
	Kind     string `json:"kind"`               // error or missing
	Expected string `json:"expected,omitempty"` // grammar token for missing
}

// Symbol is one definition.
type Symbol struct {
	// Key is Package and Name joined by a dot, or Name alone when Package is
	// empty. It is not unique within a file: two Go init functions in one file
	// share Key "main.init", and so do the From of their references, which
	// the reference line usually tells apart, and nothing in a reference
	// guarantees it. Reference.From and Reference.ToKey hold Keys. A dialect
	// names a reference target as it writes it (Reference.To), which equals
	// a Key only when the dialect writes targets the way it names
	// definitions; ToKey is the join.
	Key  string `json:"key"`
	Name string `json:"name"`
	// Package is the scope the extractor groups the symbol under, and the part
	// of Key before Name. It is the extractor's own scope, not a normalized
	// package: for most dialects it is the directory or package a definition
	// sits in, and for the Go extractor it is the package name for a function,
	// type, constant and variable but the receiver type for a method and the
	// owner type for a field (method M on type T reads Package "T", Name "T.M",
	// Key "T.T.M"). The scope is part of Key and so of Reference.From; it is
	// pinned by the tests and changes only as a Breaking change.
	Package string `json:"package"`
	// Kind is the dialect's own name for what the symbol is (for example
	// TerraformResource). Kinds may be added and renamed as languages
	// improve; do not branch on a Kind across dialects.
	Kind string `json:"kind"`
	// Canonical is the closed cross-dialect vocabulary. Values only grow. It
	// is empty for a kind that has no canonical meaning (a fact an extractor
	// observes, for example) and for a kind of an extractor no table maps. A
	// Go type reads struct, interface, type_alias (type A = B) or type (a
	// defined type such as type N int) by its declaration.
	Canonical string `json:"canonical"`
	Line      int    `json:"line"`
	// EndLine is the last line, 0 when the extractor does not compute it.
	EndLine int `json:"end_line"`
	// DocLine is the first line of the comment block (or docstring) bound to
	// the symbol by its dialect's rule, DocEndLine its last. Both are 0 when
	// the symbol has none or when the reader cannot decide (an incomplete read,
	// an ambiguous match, a dialect without a rule): 0 means none or not
	// known, so never read 0 as a statement of none. The library prints
	// positions only, never the comment text.
	DocLine    int `json:"doc_line,omitempty"`
	DocEndLine int `json:"doc_end_line,omitempty"`
	// Signature is the declaration's text, under the rule in the package
	// documentation: a code dialect on the quote-led list reads *** from its
	// first quote on, any other code dialect reads empty, and a dialect that is
	// no code reads empty unless the symbol's Kind is one whose Signature is
	// structure and holds no value (and then it is cut at its first quote).
	Signature string `json:"signature"`
	// Tier is how the symbol was established: verified, pre-scan,
	// doc-claimed, sme-stated or assumed.
	Tier string `json:"tier"`
	// BodyFingerprint and SignatureFingerprint (LX-54) are exact hashes of
	// the normalized token streams in the symbol's admitted source range:
	// "v1:sha256:" and 64 lowercase hex characters. Equal values mean equal
	// token streams in the span, never equal behavior. Go normalizes
	// separators. Python preserves logical statement and suite boundaries
	// and the exact bytes of each string literal. TypeScript and JavaScript
	// preserve statement ends and the exact bytes of each template literal.
	// Java values hash javac's scanner tokens; its context is each enclosing
	// declaration's header up to its body (a field's up to its declarator),
	// each enclosing initializer's kind, and a deprecating doc comment's
	// whole text. Imports and the package name are not in it.
	// Comments outside protected literals are dropped from all three values.
	// Equal TypeScript or JavaScript values do not imply equal diagnostics.
	// Rust hashes rustc-style tokens; doc comments are tokens, and a comma
	// before a closer is dropped where no macro reads it and it cannot make a
	// one-element tuple.
	// Markdown hashes the heading level and raw name and the written body
	// lines without their terminators or edge blank lines. CUE hashes the
	// field tokens on either side of the colon, dropping comments and
	// normalizing separators. It reads authored tokens, never unified values.
	// A written rename changes the relevant stream. Empty is unknown:
	// a declaration with no body has no body value. The
	// digest is unkeyed, so a value is no confidentiality control: anyone
	// holding a candidate body can test it.
	BodyFingerprint      string `json:"body_fingerprint,omitempty"`
	SignatureFingerprint string `json:"signature_fingerprint,omitempty"`
	// SignatureShapeFingerprint (LP2-45c) hashes the signature's token
	// stream with the declared name replaced by a fixed mark, for Go and
	// Python functions, methods, classes and types. Empty when the signature
	// holds a string or number literal or the fingerprint is withheld.
	SignatureShapeFingerprint string `json:"signature_shape_fingerprint,omitempty"`
	// ByteFingerprint is the byte-tier value of FingerprintBytes over the
	// symbol's whole lines, provisional. It is set only for a code dialect with
	// no structural fingerprint, and never compares with the values above.
	ByteFingerprint string `json:"byte_fingerprint,omitempty"`
	// ContextFingerprint is the independently hashed authored context.
	// Go includes the declaration keyword, effective const-group context
	// and directives. Python includes the leading module future imports,
	// the nearest enclosing class name and the declaration's decorators.
	// TypeScript includes the extension, authored module indicator,
	// enclosing class and namespace names, directive prologues, declaration
	// keyword when outside its span, export/default and decorators.
	// JavaScript includes the extension, authored module indicator, class
	// owner names, directive prologues, binding keyword, export/default and
	// decorators. A direct callable assignment keeps its target in the
	// signature. Rust includes the item's attributes and doc comments, every
	// enclosing block's header and inner attributes, not the file's imports.
	// C# includes the using and other directives, the namespaces and the
	// enclosing type headers; a C# file with a conditional directive gives
	// no value at all. Equal context means equal authored inputs in the file.
	// No project config is read. A Go implicit const repeat may have only
	// this value.
	ContextFingerprint string `json:"context,omitempty"`
	// Node is the authored byte range the fingerprints are taken from.
	// It is the syntax node for code and a run of whole source lines for
	// Markdown. A CUE range runs from the initial label or alias through
	// the value or last attribute. Physical offsets keep //line directives
	// from moving it.
	// Nil when the exact range is unknown or its shape is outside the
	// admitted cut. A TypeScript or JavaScript node includes the export
	// wrapper and leading decorators where the native declaration owns them.
	Node *SourceRange `json:"node,omitempty"`
	// FingerprintWithheld is why the body and signature are absent.
	// "withheld-scalar" marks a byte-tier span that holds a string or heredoc
	// literal, or a value the literals rule withholds, so it has no byte value:
	// "field" for a Go struct field, Rust field or enum variant, Python class
	// or instance member, or
	// TypeScript class field, interface or type-literal property, enum
	// member or constructor parameter property. "shared-spec" covers Go
	// multi-name specs, Python chained or unpacked writes and TypeScript
	// destructuring. "untiled-bytes" marks a Kotlin or PHP declaration with a byte in
	// no token and no comment. CUE fields have their own values at every depth and
	// never read "field". "implicit-repeat" covers a Go implicit const repeat.
	// For Markdown and CUE, "no-exact-node" can withhold every symbol in a file.
	// "no-exact-node" covers an unknown node or a shape outside the
	// admitted cut. "container-heading" marks a Markdown heading held in a
	// list (LX-74f); a section whose lines hold the first line of such a list
	// reads "no-exact-node", and the delta reads a file with both and an
	// exact section in part. "unread-shell-construct" marks a Bash function
	// holding a construct the token reader does not follow. Empty otherwise.
	FingerprintWithheld string `json:"fingerprint_withheld,omitempty"`
	// Visibility (LP2-40) is "public", "private" or "unknown", read from the
	// symbol's own declaration in its own file. It says nothing about whether
	// an enclosing declaration is itself public. Go reads the identifier's
	// case. Python reads a literal module __all__, else the underscore rule,
	// where a dunder name is public. TypeScript reads export modifiers and
	// export lists, and a member is public unless private or #name. Java
	// reads modifiers: public and protected are public, as is an interface
	// member without private. A function or block local is private. Empty
	// means no claim: another language, an import or a package clause.
	Visibility string `json:"visibility,omitempty"`
	// VisibilityUnknown is why Visibility is "unknown": "computed-all",
	// "script-file" (a TypeScript file with no import or export),
	// "syntax-error" or "no-exact-node". Empty otherwise.
	VisibilityUnknown string `json:"visibility_unknown,omitempty"`
}

// Reference is one edge from a symbol (or the document, From "") to a target.
type Reference struct {
	// From is the Key of the referencing symbol, or "" for a reference the
	// document itself makes.
	From string `json:"from"`
	// To is the target as the dialect names it, with the userinfo of a URL
	// dropped (a withheld value, see the package documentation): a Go call names
	// package.Func, a Terraform reference var.name, a CloudFormation Ref the
	// logical id, a cross-file reference the path, image or address the
	// Strategy resolved. It is not necessarily a Key.
	To string `json:"to"`
	// ToKey is the Key of the symbol in the same file that To names, when To
	// equals exactly one symbol's Key or Name, and empty otherwise (a target
	// in another file, an ambiguous name, a cross-file reference).
	ToKey string `json:"to_key"`
	// ToKeyReason explains an empty ToKey on ring 1 code calls and tool
	// references. "no-file-match" means no symbol Key or Name in this
	// result equals To. "ambiguous-file-match" means several positions
	// match. "strategy-target" means Strategy bypasses the file join.
	// "external-image" is a Dockerfile base image outside the stage
	// namespace. Empty for a unique match or no assessment. None of
	// these outcomes establishes whether the target exists in a project.
	ToKeyReason string `json:"to_key_reason,omitempty"`
	// Edge names the relation: "call" for a call by a code reader (Go, the
	// tree-sitter dialects, templ, Rego, notebooks), "reference" for a plain
	// reference from an engine that declares no relation, and
	// otherwise the edge the dialect declares (uses, imports, depends_on and
	// so on). Do not branch on an Edge across dialects.
	Edge string `json:"edge"`
	// Raw is the value as written, when it differs from To, with the userinfo of
	// a URL dropped.
	Raw string `json:"raw"`
	// Strategy is how a document reference resolved (repo-path, image-ref,
	// module-source and so on), empty for a call.
	Strategy string `json:"strategy"`
	// Line is the line the reference is written on. 0 means the engine does
	// not record one.
	Line int `json:"line"`
	// Lines lists recorded code occurrences in ascending source-line order.
	// Distinct sites on one line repeat that line. Line is the first entry
	// when present. Document references keep their individually declared Line.
	Lines []int `json:"lines,omitempty"`
	// Range is the authored byte range of the written operand this row's
	// value was read from: the text between the quotes of a quoted scalar
	// (LX-55b: the local path operands of Compose and GitHub Actions links).
	// Its line counts LF only, so in a file with CR, NEL, LS or PS line
	// breaks it can differ from Line. Nil when no range is stated.
	Range *SourceRange `json:"range,omitempty"`
	// RangeWithheld is why a written operand has no Range, one of the
	// RangeWithheld reasons. Empty otherwise; at most one of the two is set.
	RangeWithheld string `json:"range_withheld,omitempty"`
}

// Unresolved is a reference the Reader read and refused to guess.
type Unresolved struct {
	From   string `json:"from"`
	Edge   string `json:"edge"`
	Raw    string `json:"raw"`
	Reason string `json:"reason"`
	Line   int    `json:"line"`
	// Range is the authored byte range of the written operand this row's
	// value was read from: the text between the quotes of a quoted scalar
	// (LX-55b: the local path operands of Compose and GitHub Actions links).
	// Its line counts LF only, so in a file with CR, NEL, LS or PS line
	// breaks it can differ from Line. Nil when no range is stated.
	Range *SourceRange `json:"range,omitempty"`
	// RangeWithheld is why a written operand has no Range, one of the
	// RangeWithheld reasons. Empty otherwise; at most one of the two is set.
	RangeWithheld string `json:"range_withheld,omitempty"`
}

// Fact is one scalar a dialect declares an entity writes.
type Fact struct {
	// Entity is the Key of the symbol the fact belongs to, or the entity's name
	// when it is no symbol of this file.
	Entity string `json:"entity"`
	Key    string `json:"key"`
	// Value is returned as written, except that it reads *** under a key whose
	// last segment looks like a credential (password, secret, token, apikey)
	// and where it binds a literal with =, := or :, and the userinfo of a URL
	// is dropped (see the package documentation).
	Value string `json:"value"`
	Line  int    `json:"line"`
	// Range is the authored byte range of the written operand this row's
	// value was read from: the text between the quotes of a quoted scalar
	// (LX-55b: the local path operands of Compose and GitHub Actions links).
	// Its line counts LF only, so in a file with CR, NEL, LS or PS line
	// breaks it can differ from Line. Nil when no range is stated.
	Range *SourceRange `json:"range,omitempty"`
	// RangeWithheld is why a written operand has no Range, one of the
	// RangeWithheld reasons. Empty otherwise; at most one of the two is set.
	RangeWithheld string `json:"range_withheld,omitempty"`
}

// DialectInfo describes one dialect a Reader can read.
type DialectInfo struct {
	ID string `json:"id"`
	// Kind is "language" or "tooling".
	Kind string `json:"kind"`
	// Engine is what reads the dialect: tags (a tree-sitter grammar and its
	// queries), doc (the document engine), tags+doc, or native (a Go reader
	// wired by hand, such as CMake, proto, nginx or Kubernetes). It is the
	// engine of the extractor the Reader dispatches to, which for a few
	// dialects is not the one their manifest declares.
	Engine string `json:"engine"`
	// Matches is the sorted extensions, basenames and globs the dialect claims.
	Matches []string `json:"matches"`
	// Level and Grade are what readings proved: Level is L1 to L4, LevelNone
	// or LevelUnmeasured, Grade the grade at that level ("" when none).
	Level string `json:"level"`
	Grade string `json:"grade"`
	// Capabilities is the provisional, evidence-scoped fact metadata.
	Capabilities []FactCapability `json:"capabilities"`
}
