package view

import (
	"bytes"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func cueDeltaDocument(before, after string) bool {
	return (before == "cue" || after == "cue") && (before == "cue" || before == "") && (after == "cue" || after == "")
}

func cueField(s lang.Symbol) bool { return s.Kind == "CUEField" || s.Kind == "CUEDefinition" }

// readCUEDeltaOccurrence admits a field with an exact node. CUE has no context
// fingerprint.
func readCUEDeltaOccurrence(s lang.Symbol) deltaObservation {
	observation := deltaObservation{symbol: s, reason: "no-fingerprint"}
	if s.Node != nil && s.Node.StartByte >= 0 && s.Node.EndByte > s.Node.StartByte &&
		s.FingerprintWithheld == "" && deltaFingerprint.MatchString(s.SignatureFingerprint) &&
		deltaFingerprint.MatchString(s.BodyFingerprint) {
		observation.span = deltaSpan{s.Node.StartByte, s.Node.EndByte}
		observation.exact, observation.reason = true, ""
	}
	return observation
}

// compareCUE compares the fields written once and reached through plain struct
// braces. A side that did not parse, or has no fingerprint, compares nothing.
func (doc *DeltaDoc) compareCUE(before, after lang.Result, src Sources) {
	doc.Residuals = append(doc.Residuals, DeltaDocResidual{
		Record: "<file>", Reason: "outside-exact-scope",
		Before: deltaSourcePresent(src.Before), After: deltaSourcePresent(src.After),
	})
	if len(src.Before) == 0 {
		before = lang.Result{Dialect: "cue"}
	}
	if len(src.After) == 0 {
		after = lang.Result{Dialect: "cue"}
	}
	fields := func(r lang.Result) []lang.Symbol {
		return slices.DeleteFunc(slices.Clone(r.Symbols), func(s lang.Symbol) bool { return !cueField(s) })
	}
	count := func(r lang.Result, kind string) int {
		n := 0
		for _, s := range r.Symbols {
			if s.Kind == kind {
				n++
			}
		}
		return n
	}
	usable := func(r lang.Result, src []byte) bool {
		symbols := fields(r)
		return !r.Incomplete && r.Skipped == "" &&
			!bytes.HasPrefix(src, []byte("\ufeff")) && bytes.IndexByte(src, '\r') < 0 &&
			(len(symbols) == 0 || slices.ContainsFunc(symbols, func(s lang.Symbol) bool { return readCUEDeltaOccurrence(s).exact }))
	}
	doc.residual("package", "outside-exact-scope", count(before, "CUEPackage"), count(after, "CUEPackage"))
	doc.residual("import", "outside-exact-scope", count(before, "CUEImport"), count(after, "CUEImport"))
	if !usable(before, src.Before) || !usable(after, src.After) {
		doc.Residuals = append(doc.Residuals, DeltaDocResidual{"symbol", "no-fingerprint", len(fields(before)), len(fields(after))})
		return
	}
	old, new := scanCUEDelta(src.Before), scanCUEDelta(src.After)
	doc.residual("let", "outside-exact-scope", old.lets, new.lets)
	doc.residual("pattern", "outside-exact-scope", old.patterns, new.patterns)
	before.Symbols, after.Symbols = fields(before), fields(after)
	if deltaOwnersDiffer(before, after) {
		doc.residual("symbol", "unknown-identity", len(before.Symbols), len(after.Symbols))
		return
	}
	// A name with one occurrence outside plain braces is withheld on both sides.
	hidden := map[string]bool{}
	mark := func(symbols []lang.Symbol, scan cueDeltaScan) {
		for _, s := range symbols {
			if s.Node == nil || !scan.plain[s.Node.StartByte] {
				hidden[s.Name] = true
			}
		}
	}
	mark(before.Symbols, old)
	mark(after.Symbols, new)
	named := func(s lang.Symbol) bool { return hidden[s.Name] }
	withheld := func(symbols []lang.Symbol) int {
		n := 0
		for _, s := range symbols {
			if named(s) {
				n++
			}
		}
		return n
	}
	doc.residual("symbol", "unknown-scope", withheld(before.Symbols), withheld(after.Symbols))
	before.Symbols = slices.DeleteFunc(before.Symbols, named)
	after.Symbols = slices.DeleteFunc(after.Symbols, named)
	doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
}

// cueDeltaScan holds the byte offsets of the field labels reached through plain
// struct braces, and counts of the let clauses and pattern constraints.
type cueDeltaScan struct {
	plain          map[int]bool
	lets, patterns int
}

type cueDeltaToken struct {
	start int
	text  string
	// word marks a name, number or string.
	word, newline bool
}

// cueDeltaFrame is one open bracket. plain holds the labels found inside it.
type cueDeltaFrame struct {
	bad     bool
	plain   []int
	segment []cueDeltaToken // the tokens since the last member or label boundary
	tainted bool            // a label earlier in this member's chain was not plain
}

// scanCUEDelta reads a file CUE's parser has accepted. What it does not
// recognize stays out of plain, so the field is withheld.
func scanCUEDelta(src []byte) cueDeltaScan {
	out := cueDeltaScan{plain: map[int]bool{}}
	tokens := cueDeltaTokens(src)
	stack := []*cueDeltaFrame{{}}
	var last cueDeltaToken
	for i, t := range tokens {
		top := stack[len(stack)-1]
		ended := last.word || last.text == "}" || last.text == "]" || last.text == ")" || last.text == "."
		if t.newline && ended {
			top.segment, top.tainted = nil, false
		}
		switch t.text {
		case ",":
			top.segment, top.tainted = nil, false
		case ":":
			if len(top.segment) != 0 {
				if top.segment[0].text == "[" {
					out.patterns++
				}
				top.tainted = top.tainted || !plainCUELabel(top.segment)
				if !top.tainted && !top.bad {
					top.plain = append(top.plain, top.segment[0].start)
				}
			}
			top.segment = nil
		case "{", "[", "(":
			bad := top.bad || top.tainted || t.text != "{" || last.text != ":"
			top.segment = append(top.segment, t)
			stack = append(stack, &cueDeltaFrame{bad: bad})
		case "}", "]", ")":
			if len(stack) == 1 {
				break
			}
			stack = stack[:len(stack)-1]
			parent := stack[len(stack)-1]
			// Braces that are an operand of a larger expression are not plain.
			whole := i+1 == len(tokens) || tokens[i+1].newline ||
				tokens[i+1].text == "," || tokens[i+1].text == "}" || tokens[i+1].text == "@"
			if whole {
				parent.plain = append(parent.plain, top.plain...)
			}
			parent.segment = append(parent.segment, t)
		default:
			if len(top.segment) == 0 && t.text == "let" && i+1 < len(tokens) && tokens[i+1].word {
				out.lets++
			}
			top.segment = append(top.segment, t)
		}
		last = t
	}
	if len(stack) == 1 {
		for _, start := range stack[0].plain {
			out.plain[start] = true
		}
	}
	return out
}

// plainCUELabel reports whether segment is one static label: a name or a string
// with no dot or escape, with an optional alias before and ? or ! after.
func plainCUELabel(segment []cueDeltaToken) bool {
	if len(segment) > 2 && segment[0].word && segment[1].text == "=" {
		segment = segment[2:]
	}
	if len(segment) == 2 && (segment[1].text == "?" || segment[1].text == "!") {
		segment = segment[:1]
	}
	return len(segment) == 1 && segment[0].word && !strings.ContainsAny(segment[0].text, ".\\")
}

func cueDeltaTokens(src []byte) []cueDeltaToken {
	var out []cueDeltaToken
	newline := false
	for i := 0; i < len(src); {
		r, size := utf8.DecodeRune(src[i:])
		switch {
		case r == '\n':
			newline = true
			i++
		case unicode.IsSpace(r):
			i += size
		case bytes.HasPrefix(src[i:], []byte("//")):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		default:
			end, word := cueDeltaStringEnd(src, i), true
			if end == i {
				for end < len(src) {
					r, n := utf8.DecodeRune(src[end:])
					if r != '_' && r != '#' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
						break
					}
					end += n
				}
			}
			if end == i {
				end, word = i+size, false
			}
			out = append(out, cueDeltaToken{i, string(src[i:end]), word, newline})
			newline, i = false, end
		}
	}
	return out
}

// cueDeltaStringEnd returns the offset after the string literal at i, or i when
// none starts there.
func cueDeltaStringEnd(src []byte, i int) int {
	j := i
	for j < len(src) && src[j] == '#' {
		j++
	}
	hashes := string(src[i:j])
	if j == len(src) || src[j] != '"' && src[j] != '\'' {
		return i
	}
	quote := string(src[j : j+1])
	if triple := strings.Repeat(quote, 3); bytes.HasPrefix(src[j:], []byte(triple)) {
		quote = triple
	}
	escape, closing := []byte(`\`+hashes), []byte(quote+hashes)
	for j += len(quote); j < len(src); {
		switch {
		case bytes.HasPrefix(src[j:], closing):
			return j + len(closing)
		case bytes.HasPrefix(src[j:], escape):
			j += len(escape)
			if j < len(src) && src[j] == '(' {
				j = cueDeltaInterpolationEnd(src, j)
			} else {
				j++
			}
		default:
			j++
		}
	}
	return len(src)
}

func cueDeltaInterpolationEnd(src []byte, i int) int {
	depth := 0
	for i < len(src) {
		if end := cueDeltaStringEnd(src, i); end != i {
			i = end
			continue
		}
		switch src[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return i
}
