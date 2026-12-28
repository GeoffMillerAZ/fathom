package view

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// ResolveStatus is the answer class of ResolveAddress.
type ResolveStatus string

// The closed set of ResolveStatus values. All but ResolveFound are refusals.
const (
	// ResolveFound: the address names the one symbol in Symbol.
	ResolveFound ResolveStatus = "found"
	// ResolveNotFound: the file was read complete and does not declare the address, or there is no such file.
	ResolveNotFound ResolveStatus = "not-found"
	// ResolveAmbiguous: the address alone does not tell which candidate it was given for.
	ResolveAmbiguous ResolveStatus = "ambiguous"
	// ResolveStale: the fingerprint in the address or the expected one differs from every candidate's.
	ResolveStale ResolveStatus = "stale"
	// ResolveUnread: the answer rests on something that was not read.
	ResolveUnread ResolveStatus = "unread"
)

// Precondition says what became of the expected fingerprint.
type Precondition string

// The closed set of Precondition values.
const (
	// PreconditionNone: no fingerprint was given.
	PreconditionNone Precondition = "none"
	// PreconditionHeld: the symbol found has the expected fingerprint.
	PreconditionHeld Precondition = "held"
	// PreconditionRefused: no symbol was shown to have the expected fingerprint.
	PreconditionRefused Precondition = "refused"
	// PreconditionNotApplied: the dialect has no proven fingerprint, so the expected one was not compared.
	PreconditionNotApplied Precondition = "not-applied"
)

// ResolvedSymbol is where one symbol is now. Address is its current address. Fingerprint is the value to give
// as the expected fingerprint later: the body fingerprint, or the signature fingerprint of a symbol with no body.
// It is empty when it is unknown or the dialect has no proven fingerprint.
type ResolvedSymbol struct {
	Address     string            `json:"address"`
	Line        int               `json:"line"`
	EndLine     int               `json:"end_line"`
	Node        *lang.SourceRange `json:"node,omitempty"`
	Fingerprint string            `json:"fingerprint"`
}

// Resolution is the answer for one address. Symbol is set only when Status is found. Candidates holds the
// symbols an ambiguous or stale address may mean, in line order, and is never null. For an unknown key it
// holds up to ten symbols whose key ends in that name, in key order.
type Resolution struct {
	Address      string           `json:"address"`
	Status       ResolveStatus    `json:"status"`
	Reason       string           `json:"reason,omitempty"`
	Dialect      string           `json:"dialect,omitempty"`
	Precondition Precondition     `json:"precondition"`
	Symbol       *ResolvedSymbol  `json:"symbol,omitempty"`
	Candidates   []ResolvedSymbol `json:"candidates"`
}

// resolveDialects holds the dialects ResolveAddress answers for. The value is true when the capability matrix
// reads the dialect's fingerprint as proven.
var resolveDialects = map[string]bool{"go": true, "python": true, "javascript": true, "typescript": false, "java": true, "rust": false}

var addressTail = regexp.MustCompile(`~(?:([0-9a-f]{12})(?:\.([0-9]+))?|([0-9]+))$`)

type symbolAddress struct {
	path, key, print string
	ordinal          bool
}

func parseSymbolAddress(address string) (symbolAddress, error) {
	path, key, ok := strings.Cut(address, "#")
	var a symbolAddress
	tail := ""
	if m := addressTail.FindStringSubmatch(key); m != nil {
		key, tail = strings.TrimSuffix(key, m[0]), m[0][1:]
		a.print, a.ordinal = m[1], m[2] != "" || m[3] != ""
	}
	unescape := strings.NewReplacer("%25", "%", "%23", "#", "%7E", "~")
	a.path, a.key = unescape.Replace(path), unescape.Replace(key)
	if !ok || a.path == "" || a.key == "" || lang.FormatSymbolAddress(a.path, a.key, tail) != address {
		return symbolAddress{}, errors.New("not a symbol address: want PATH#KEY or PATH#KEY~DISAMBIGUATOR")
	}
	return a, nil
}

// AddressPath returns the path a symbol address names, or an error when the address is not spelled as
// lang.FormatSymbolAddress spells one.
func AddressPath(address string) (string, error) {
	a, err := parseSymbolAddress(address)
	return a.path, err
}

// RefuseAddress is the refusal of an address whose file gave no Result.
func RefuseAddress(address, expected string, status ResolveStatus, reason string) Resolution {
	out := Resolution{Address: address, Status: status, Reason: reason, Precondition: PreconditionNone, Candidates: []ResolvedSymbol{}}
	if expected != "" {
		out.Precondition = PreconditionRefused
	}
	return out
}

type resolveCandidate struct {
	ResolvedSymbol
	sym   lang.Symbol
	print string
}

// ResolveAddress finds the symbol that address names in r, the current read of the address's file. It answers
// for Go, Python, JavaScript, TypeScript, Java and Rust. The expected fingerprint is a ResolvedSymbol.Fingerprint from an
// earlier read, or empty. It is compared only for a dialect with a proven fingerprint (Go, Python, JavaScript and Java), and it
// does not cover the symbol's authored context, such as its decorators.
//
// An address with an ordinal is ambiguous without a fingerprint that picks one twin, because a twin added or
// removed above renumbers the rest. PATH#KEY names the only symbol of its key, and is ambiguous in the same way
// when the key has several, also when one of them has no fingerprint. A read that is incomplete,
// skipped or has syntax errors is unread, also when it holds a matching symbol. The error is for a malformed
// argument only.
func ResolveAddress(address, expected string, r lang.Result) (Resolution, error) {
	a, err := parseSymbolAddress(address)
	if err != nil {
		return Resolution{}, err
	}
	if expected != "" && !deltaFingerprint.MatchString(expected) {
		return Resolution{}, errors.New("the expected fingerprint is not v1:sha256: and 64 lowercase hex characters")
	}
	proven, admitted := resolveDialects[r.Dialect]
	refuse := func(status ResolveStatus, reason string, candidates []resolveCandidate) (Resolution, error) {
		out := RefuseAddress(address, expected, status, reason)
		out.Dialect = r.Dialect
		for _, c := range candidates {
			out.Candidates = append(out.Candidates, c.ResolvedSymbol)
		}
		if expected != "" && admitted && !proven {
			out.Precondition = PreconditionNotApplied
		}
		return out, nil
	}
	found := func(c resolveCandidate, precondition Precondition) (Resolution, error) {
		if !known(c.sym) {
			return refuse(ResolveUnread, "span-unknown", nil)
		}
		return Resolution{
			Address: address, Status: ResolveFound, Dialect: r.Dialect, Precondition: precondition,
			Symbol: &c.ResolvedSymbol, Candidates: []ResolvedSymbol{},
		}, nil
	}
	switch {
	case r.Skipped != "":
		return refuse(ResolveUnread, r.Skipped, nil)
	case !admitted:
		return refuse(ResolveUnread, SkipUnmeasuredDialect, nil)
	case r.Incomplete:
		return refuse(ResolveUnread, "incomplete-read", nil)
	case r.SyntaxErrorCount > 0:
		return refuse(ResolveUnread, "syntax-errors", nil)
	}

	same := resolveCandidates(a, r.Symbols, proven)
	if len(same) == 0 {
		return refuse(ResolveNotFound, "no-such-key", meantCandidates(a, r.Symbols, proven))
	}
	var match []resolveCandidate
	bare := a.print == "" && !a.ordinal // PATH#KEY may mean any symbol of the key
	for _, c := range same {
		if bare || c.print == a.print {
			match = append(match, c)
		}
	}
	if len(match) == 0 {
		switch {
		case a.print == "":
			return refuse(ResolveAmbiguous, "several-of-key", same)
		case slices.ContainsFunc(same, func(c resolveCandidate) bool { return c.print == "" }):
			return refuse(ResolveUnread, "fingerprint-unknown", nil)
		case proven:
			return refuse(ResolveStale, "signature-differs", same)
		}
		return refuse(ResolveNotFound, "no-such-disambiguator", nil)
	}
	if expected != "" && proven {
		var equal []resolveCandidate
		unknown := false
		for _, c := range match {
			if c.Fingerprint == expected {
				equal = append(equal, c)
			}
			unknown = unknown || c.Fingerprint == ""
		}
		switch {
		case len(equal) == 1 && !unknown:
			return found(equal[0], PreconditionHeld)
		case len(equal) > 0:
			return refuse(ResolveAmbiguous, "several-of-fingerprint", match)
		case unknown:
			return refuse(ResolveUnread, "fingerprint-unknown", nil)
		}
		return refuse(ResolveStale, "fingerprint-differs", match)
	}
	switch {
	case a.ordinal || len(match) > 1:
		return refuse(ResolveAmbiguous, "several-of-address", match)
	case expected != "":
		return found(match[0], PreconditionNotApplied)
	}
	return found(match[0], PreconditionNone)
}

// maxMeantCandidates bounds the candidates of an unknown key.
const maxMeantCandidates = 10

// meantCandidates returns, by key and then listing order, the symbols whose key ends in "."+a.key.
func meantCandidates(a symbolAddress, symbols []lang.Symbol, proven bool) []resolveCandidate {
	var keys []string
	for _, s := range symbols {
		if strings.HasSuffix(s.Key, "."+a.key) {
			keys = append(keys, s.Key)
		}
	}
	slices.Sort(keys)
	var out []resolveCandidate
	for _, key := range slices.Compact(keys) {
		named := a
		named.key = key
		out = append(out, resolveCandidates(named, symbols, proven)...)
		if len(out) >= maxMeantCandidates {
			return out[:maxMeantCandidates]
		}
	}
	return out
}

// resolveCandidates returns the symbols of a's key in listing order.
func resolveCandidates(a symbolAddress, symbols []lang.Symbol, proven bool) []resolveCandidate {
	var out []resolveCandidate
	addresses := lang.SymbolAddresses(a.path, symbols)
	for i, s := range symbols {
		if s.Key != a.key {
			continue
		}
		c := resolveCandidate{sym: s, ResolvedSymbol: ResolvedSymbol{Address: addresses[i], Line: s.Line, EndLine: s.EndLine, Node: s.Node}}
		if now, err := parseSymbolAddress(addresses[i]); err == nil {
			c.print = now.print
		}
		if proven && s.FingerprintWithheld == "" {
			c.Fingerprint = s.BodyFingerprint
			if c.Fingerprint == "" {
				c.Fingerprint = s.SignatureFingerprint
			}
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(x, y resolveCandidate) int { return order(x.sym, y.sym) })
	return out
}
