package coverage

import (
	"maps"
	"slices"
	"strings"
)

// Scope is what a record speaks about.
type Scope string

// The scopes, narrowest first. Any other value is unrecognized.
const (
	ScopeFile Scope = "file"
	ScopeUnit Scope = "unit"
	ScopeTree Scope = "tree"
)

// Family names one kind of fact, such as dependency edges. The names belong to
// the analysis that writes the record. An empty family names nothing and reads
// Unvouched.
type Family string

// State says how far a record stands behind the absence of a fact.
type State string

// The states, strongest first. Any other value reads as Unvouched.
const (
	Vouched   State = "vouched"   // nothing that was not read can hide a fact
	Partial   State = "partial"   // some of the scope was read and a fact may be hidden
	Unvouched State = "unvouched" // no claim about absence
)

// Class says whether a ground can hide a fact.
type Class string

// The classes.
const (
	MayHide    Class = "may-hide"
	CannotHide Class = "cannot-hide"
)

// Code is a ground: a reason a record gives. The set is closed. A Code this
// package does not recognize reads as the weakest: may-hide, and its record is
// Unvouched. A code keeps the spelling its reader writes, so Code(x) converts a
// skip reason, a stop reason or an unknown code of pkg/lang, pkg/lang/deps or
// pkg/lang/iac.
type Code string

// The ground codes.
const (
	CodeDynamicImport        Code = "dynamic-import"
	CodeComputedPath         Code = "computed-path"
	CodeUnresolvedAlias      Code = "unresolved-alias"
	CodeMissingConfig        Code = "missing-config"
	CodeUnboundedGlob        Code = "unbounded-glob"
	CodeUnsupportedConstruct Code = "unsupported-construct"
	CodeParseError           Code = "parse-error"
	CodeUnmeasuredReader     Code = "unmeasured-reader"
	CodeExternalUnpinned     Code = "external-unpinned"
	CodeReadLimit            Code = "read-limit"
	CodeOutsideTree          Code = "outside-tree"
	CodeConfigExtendsUnread  Code = "config-extends-unread"

	CodeBinary       Code = "binary"
	CodeOversize     Code = "oversize"
	CodeGenerated    Code = "generated"
	CodeAmbiguous    Code = "ambiguous"
	CodeUnclassified Code = "unclassified"
	CodeNotLinked    Code = "not-linked"
	CodeBusy         Code = "busy"
	CodeReadDeadline Code = "read-deadline"

	CodeModuleMemoryLimit Code = "module-memory-limit"
	CodeParseDeadline     Code = "parse-deadline"
	CodeIncomplete        Code = "incomplete"   // Result.Incomplete
	CodeSyntaxError       Code = "syntax-error" // a syntax error count above zero
	CodeExtractorError    Code = "extractor-error"
	CodeSiblingsEmpty     Code = "siblings-empty"

	CodeExpression      Code = "expression"
	CodeUnreadInput     Code = "unread-input" // an iac unknown, or a path in the unread set
	CodeUnboundCatalog  Code = "unbound-catalog"
	CodeUnsupportedForm Code = "unsupported-form"
	CodeDroppedEntry    Code = "dropped-entry" // an iac ResourceSet.Dropped entry

	CodeKindNotComplete Code = "kind-not-complete" // a kind outside FileDeps.CompleteKinds
	CodeMixedFamily     Code = "mixed-family"      // MeetCoverage was given two families
	CodeUnrecognized    Code = "unrecognized"
)

// ceilings holds the strongest state each code allows. Only a code that allows
// Vouched is cannot-hide.
var ceilings = map[Code]State{
	CodeDynamicImport:        Partial,   // the target is chosen at run time
	CodeComputedPath:         Partial,   // the target path is computed
	CodeUnresolvedAlias:      Partial,   // the name may stand for any target
	CodeMissingConfig:        Partial,   // the absent file may add targets
	CodeUnboundedGlob:        Partial,   // the pattern may match unlisted files
	CodeUnsupportedConstruct: Partial,   // the construct was not read
	CodeParseError:           Partial,   // text the parser lost may state anything
	CodeUnmeasuredReader:     Partial,   // the reader's misses were never counted
	CodeExternalUnpinned:     Partial,   // not every emitter proves the package absent from the tree
	CodeReadLimit:            Partial,   // input past the limit was not read
	CodeOutsideTree:          Vouched,   // no tracked file can supply the name, and the reader proved it
	CodeConfigExtendsUnread:  Partial,   // an option the parent states is not known
	CodeBinary:               Unvouched, // the file was skipped
	CodeOversize:             Unvouched, // the file was skipped
	CodeGenerated:            Unvouched, // the file was skipped
	CodeAmbiguous:            Unvouched, // the file was skipped
	CodeUnclassified:         Unvouched, // no dialect read the file
	CodeNotLinked:            Unvouched, // the extractor did not run
	CodeBusy:                 Unvouched, // the read was not started
	CodeReadDeadline:         Unvouched, // the read was abandoned and returned nothing
	CodeModuleMemoryLimit:    Partial,   // the engine stopped before the end
	CodeParseDeadline:        Partial,   // the engine stopped before the end
	CodeIncomplete:           Partial,   // an engine did not read the whole file
	CodeSyntaxError:          Partial,   // the grammar could not fit some text
	CodeExtractorError:       Partial,   // the extractor failed part way
	CodeSiblingsEmpty:        Partial,   // the file may have been classed without its neighbors
	CodeExpression:           Partial,   // the value is not static
	CodeUnreadInput:          Partial,   // the input may declare more
	CodeUnboundCatalog:       Partial,   // the names have no catalog to decide them
	CodeUnsupportedForm:      Partial,   // the form was not read
	CodeDroppedEntry:         Partial,   // the entry was not read as a resource
	CodeKindNotComplete:      Partial,   // the kind was not proved complete
	CodeMixedFamily:          Unvouched, // the record speaks for no one family
	CodeUnrecognized:         Unvouched, // the reason is not known
}

// Codes returns every recognized code, sorted.
func Codes() []Code { return slices.Sorted(maps.Keys(ceilings)) }

// Class returns the code's class. An unrecognized code is MayHide.
func (c Code) Class() Class {
	if ceilings[c] == Vouched {
		return CannotHide
	}
	return MayHide
}

// Record states the coverage of one fact family over one scope. A record as
// written is a claim: read its state from MeetCoverage, which holds it to its
// grounds. MeetCoverage(r, r) reads a single record.
type Record struct {
	Scope   Scope  `json:"scope"`
	Family  Family `json:"family"`
	State   State  `json:"state"`
	Grounds []Code `json:"grounds"`
}

// MeetCoverage composes two records, and is the only composition. The result
// claims no more than either input, so no join or second source raises
// coverage. It is commutative, associative, idempotent and monotone.
//
// The state is the weakest of the two states and of what each ground allows.
// The grounds are the sorted union. The scope is the wider one. Two families
// give an empty family, CodeMixedFamily and Unvouched. An unrecognized scope
// gives an empty scope, CodeUnrecognized and Unvouched.
func MeetCoverage(a, b Record) Record {
	out := Record{Scope: a.Scope, Family: a.Family, Grounds: append(append([]Code{}, a.Grounds...), b.Grounds...)}
	if scopeRank(b.Scope) > scopeRank(a.Scope) {
		out.Scope = b.Scope
	}
	if scopeRank(out.Scope) == scopeRank("") {
		out.Scope = ""
		out.Grounds = append(out.Grounds, CodeUnrecognized)
	}
	if a.Family != b.Family {
		out.Family = ""
		out.Grounds = append(out.Grounds, CodeMixedFamily)
	}
	slices.Sort(out.Grounds)
	out.Grounds = slices.Compact(out.Grounds)

	rank := min(stateRank(a.State), stateRank(b.State))
	for _, c := range out.Grounds {
		ceiling, ok := ceilings[c]
		if !ok {
			ceiling = Unvouched
		}
		rank = min(rank, stateRank(ceiling))
	}
	if out.Family == "" {
		rank = 0
	}
	out.State = []State{Unvouched, Partial, Vouched}[rank]
	return out
}

func stateRank(s State) int {
	switch s {
	case Vouched:
		return 2
	case Partial:
		return 1
	}
	return 0
}

func scopeRank(s Scope) int {
	switch s {
	case ScopeFile:
		return 0
	case ScopeUnit:
		return 1
	case ScopeTree:
		return 2
	}
	return 3
}

// Note is a reader's note with its closed code beside the text.
type Note struct {
	Code Code   `json:"code"`
	Text string `json:"text"`
}

// expressionNote starts the one note with no colon, which the Kubernetes reader writes.
const expressionNote = "expression at line "

// noteCodes maps the text before a note's first colon to its code.
var noteCodes = map[string]Code{
	"busy":            CodeBusy,
	"read-deadline":   CodeReadDeadline,
	"incomplete":      CodeIncomplete,
	"extractor error": CodeExtractorError,
	"siblings-empty":  CodeSiblingsEmpty,
}

// ReadNote gives a note of pkg/lang Result.Notes its code. A note in no known
// form is CodeUnrecognized.
func ReadNote(text string) Note {
	if strings.HasPrefix(text, expressionNote) {
		return Note{CodeExpression, text}
	}
	head, _, ok := strings.Cut(text, ":")
	if code, known := noteCodes[head]; ok && known {
		return Note{code, text}
	}
	return Note{CodeUnrecognized, text}
}
