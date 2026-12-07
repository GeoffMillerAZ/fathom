package view

import (
	"bytes"
	"path"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func markdownDeltaDocument(logical, before, after string) bool {
	switch {
	case before == "markdown":
		return after == "markdown" || after == ""
	case after == "markdown":
		return before == ""
	default:
		return before == "" && after == "" && path.Ext(logical) == ".md"
	}
}

func (doc *DeltaDoc) compareMarkdown(before, after lang.Result, src Sources) {
	if len(src.Before) == 0 {
		before = lang.Result{Dialect: "markdown"}
	}
	if len(src.After) == 0 {
		after = lang.Result{Dialect: "markdown"}
	}
	if (len(src.Before) != 0 && !deltaMarkdownSideUsable(before, src.Before)) ||
		(len(src.After) != 0 && !deltaMarkdownSideUsable(after, src.After)) {
		doc.residual("symbol", "no-fingerprint", len(before.Symbols), len(after.Symbols))
		return
	}
	if deltaOwnersDiffer(before, after) {
		doc.residual("symbol", "unknown-identity", len(before.Symbols), len(after.Symbols))
		return
	}
	doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
}

func deltaMarkdownSideUsable(result lang.Result, src []byte) bool {
	admitted := false
	for _, symbol := range result.Symbols {
		if symbol.Kind == "DocChunk" && symbol.FingerprintWithheld == "no-exact-node" {
			return false
		}
		admitted = admitted || deltaReadMarkdownOccurrence(symbol, src).exact
	}
	return admitted
}

func deltaReadMarkdownOccurrence(symbol lang.Symbol, src []byte) deltaObservation {
	result := deltaObservation{symbol: symbol, reason: "no-fingerprint"}
	if symbol.Kind != "DocChunk" || symbol.Node == nil || symbol.FingerprintWithheld != "" ||
		!deltaFingerprint.MatchString(symbol.SignatureFingerprint) {
		return result
	}
	start, end := symbol.Node.StartByte, symbol.Node.EndByte
	if start < 0 || end <= start || end > len(src) ||
		(start > 0 && src[start-1] != '\n') || (end < len(src) && src[end] != '\n') {
		return result
	}
	first, body, _ := bytes.Cut(src[start:end], []byte{'\n'})
	if symbol.BodyFingerprint == "" {
		if !deltaMarkdownEmptyBody(src, end-len(body), end) {
			return result
		}
	} else if !deltaFingerprint.MatchString(symbol.BodyFingerprint) {
		return result
	}
	result.span = deltaSpan{start, end}
	result.exact, result.reason = true, ""
	heading := bytes.TrimLeft(bytes.TrimSuffix(first, []byte{'\r'}), " ")
	if len(heading) != 0 && heading[0] == '#' {
		result.writtenHeading = bytes.TrimLeft(heading, "#")
	}
	return result
}

func deltaMarkdownEmptyBody(src []byte, start, end int) bool {
	for i := start; i < end; i++ {
		switch src[i] {
		case ' ', '\t', '\n':
		case '\r':
			if i+1 == len(src) || src[i+1] != '\n' {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func compareMarkdownDeltaPair(entry DeltaDocEntry, before, after *deltaObservation) (DeltaDocEntry, string) {
	levelsEqual := entry.Before.Signature == entry.After.Signature
	signaturesEqual := entry.Before.SignatureFingerprint == entry.After.SignatureFingerprint
	if levelsEqual && !signaturesEqual || !levelsEqual &&
		(before.writtenHeading == nil || after.writtenHeading == nil ||
			!bytes.Equal(before.writtenHeading, after.writtenHeading)) {
		return DeltaDocEntry{}, "unknown-identity"
	}
	if !levelsEqual || entry.Before.BodyFingerprint != entry.After.BodyFingerprint {
		entry.Kind = "changed"
	}
	return entry, ""
}
