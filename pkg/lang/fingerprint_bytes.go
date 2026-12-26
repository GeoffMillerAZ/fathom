package lang

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// FingerprintBytes is the byte-tier fingerprint of a span, provisional:
// "byte:sha256:" and the SHA-256 of src in lowercase hex, with CRLF and CR read
// as LF and nothing else normalized. Spacing and comments count, so it is not a
// structural fingerprint. The digest is unkeyed, so it is no confidentiality
// control.
func FingerprintBytes(src []byte) string {
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	sum := sha256.Sum256(bytes.ReplaceAll(src, []byte("\r"), []byte("\n")))
	return "byte:sha256:" + hex.EncodeToString(sum[:])
}

// byteDigestDialects are the code dialects that may take the byte digest,
// sorted. The digest is unkeyed, so a configuration line could be guessed back
// from it: no document dialect belongs here, whatever its cells say.
var byteDigestDialects = []string{"css", "html", "jenkinsfile", "php", "rego"}

// byteTier reports whether dialect takes byte fingerprints: on
// byteDigestDialects, L3 or L4, span proven and the structural fingerprint
// unmeasured.
func (r *Reader) byteTier(dialect string) bool {
	if !slices.Contains(byteDigestDialects, dialect) {
		return false
	}
	for _, d := range r.dialects {
		if d.ID != dialect {
			continue
		}
		has := func(name, state string) bool {
			return slices.ContainsFunc(d.Capabilities, func(f FactCapability) bool { return f.Name == name && f.State == state })
		}
		return (d.Level == "L3" || d.Level == "L4") &&
			has("span", "proven") && has("fingerprint", "unmeasured")
	}
	return false
}

// holdsLiteral reports whether span may hold a string, char or heredoc
// literal of dialect, bound to a name or not. It is no parser: a quote in a
// comment reads as a literal too, since over-withholding is the safe error.
func holdsLiteral(dialect, span string) bool {
	if cutAtQuote(span, false, false) != span {
		return true
	}
	switch dialect {
	case "php":
		return strings.Contains(span, "<<<") || strings.Contains(span, "?>") // heredoc, inline text
	case "jenkinsfile":
		// Any slash that opens no comment may open a Groovy slashy string.
		return strings.Contains(commentMarks.Replace(span), "/")
	}
	return false
}

// commentMarks drops the Groovy comment markers. No slashy string is empty, so
// "//" never opens one.
var commentMarks = strings.NewReplacer("//", "", "/*", "", "*/", "")

// fingerprintSpans sets each symbol's byte fingerprint over its whole lines. It
// withholds the value of a span that holds a literal or that the literals rule
// changes.
func (res *Result) fingerprintSpans(src []byte) {
	lines := bytes.SplitAfter(src, []byte("\n"))
	for i := range res.Symbols {
		s := &res.Symbols[i]
		if res.Incomplete || s.Line < 1 || s.EndLine < s.Line || s.EndLine > len(lines) {
			s.FingerprintWithheld = "no-exact-node"
			continue
		}
		span := bytes.TrimRight(bytes.Join(lines[s.Line-1:s.EndLine], nil), "\r\n")
		if text := string(span); holdsLiteral(res.Dialect, text) || withholdFactValue(text) != text {
			s.FingerprintWithheld = "withheld-scalar"
			continue
		}
		s.ByteFingerprint = FingerprintBytes(span)
	}
}
