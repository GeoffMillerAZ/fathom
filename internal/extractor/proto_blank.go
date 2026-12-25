package extractor

import (
	"bytes"
	"slices"
	"text/scanner"
)

type protoToken struct {
	kind       rune
	text       string
	start, end int
}

// protoTokens scans src as the parser does (see protoRefusal), without its
// comments and single-quoted strings.
func protoTokens(src []byte) []protoToken {
	const base = scanner.ScanIdents | scanner.ScanFloats | scanner.ScanStrings | scanner.ScanRawStrings
	var s scanner.Scanner
	s.Init(bytes.NewReader(src))
	s.Mode = base | scanner.ScanComments
	s.Error = func(*scanner.Scanner, string) {}
	var out []protoToken
	for tok := s.Scan(); tok != scanner.EOF; tok = s.Scan() {
		switch tok {
		case scanner.Comment:
		case '\'':
			s.Mode = base
			for t := s.Scan(); t != scanner.EOF && s.TokenText() != "'"; t = s.Scan() {
			}
			s.Mode = base | scanner.ScanComments
		default:
			out = append(out, protoToken{tok, s.TokenText(), s.Position.Offset, s.Pos().Offset})
		}
	}
	return out
}

// blankProtoConstructs returns src with each construct that buf builds and the
// parser refuses written over with spaces, so every line stays where it was.
// None of them declares a message, field, enum or operation:
//
//   - the option of `import option "x";`
//   - local or export before a message or an enum
//   - an extensions statement, where the parser refuses a comment
func blankProtoConstructs(src []byte) []byte {
	out := slices.Clone(src)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' && out[i] != '\r' {
				out[i] = ' '
			}
		}
	}
	tokens := protoTokens(src)
	at := func(i int) protoToken {
		if i < 0 || i >= len(tokens) {
			return protoToken{}
		}
		return tokens[i]
	}
	for i := 0; i < len(tokens); i++ {
		if before := at(i - 1).text; i > 0 && before != ";" && before != "{" && before != "}" {
			continue // not the first word of a statement
		}
		switch tokens[i].text {
		case "import":
			if o := at(i + 1); o.text == "option" {
				blank(o.start, o.end)
			}
		case "local", "export":
			if k := at(i + 1).text; (k == "message" || k == "enum") && at(i+2).kind == scanner.Ident {
				blank(tokens[i].start, tokens[i].end)
			}
		case "extensions":
			// A number starts a range; a name makes this a field of a type
			// called extensions.
			if first := at(i + 1).text; first == "" || first[0] < '0' || first[0] > '9' {
				continue
			}
			depth := 0
			for j := i + 1; j < len(tokens); j++ {
				switch tokens[j].text {
				case "[", "{":
					depth++
				case "]", "}":
					depth--
				}
				if depth < 0 {
					break // no end: left for the parser to refuse
				}
				if depth == 0 && tokens[j].text == ";" {
					blank(tokens[i].start, tokens[j].end)
					i = j
					break
				}
			}
		}
	}
	return out
}
