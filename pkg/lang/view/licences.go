package view

import (
	"bytes"
	"context"
	"io/fs"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// States of a file.
const (
	// LicenceWritten is a file with at least one SPDX tag.
	LicenceWritten = "written"
	// LicenceNoneWritten is a file read whole with no tag. It never says that the file has no licence.
	LicenceNoneWritten = "none-written"
	// LicenceUnknown is a file that was not read or is binary.
	LicenceUnknown = "unknown"
)

// States of one tag.
const (
	// LicenceListed is an expression that parses and uses only listed ids.
	LicenceListed = "listed"
	// LicenceCustom is any other written value. Its text is withheld.
	LicenceCustom = "custom"
)

// LicenceExpression is the value of one SPDX tag and where it is written.
type LicenceExpression struct {
	Expression string           `json:"expression,omitempty"`
	State      string           `json:"state"`
	Range      lang.SourceRange `json:"range"`
}

// LicenceFile is what one file states. Reason is set for an unknown file.
type LicenceFile struct {
	Path        string              `json:"path"`
	State       string              `json:"state"`
	Reason      string              `json:"reason,omitempty"`
	Expressions []LicenceExpression `json:"expressions"`
	// Manifest is set for a package.json and for a Cargo.toml that describes a package or was not read.
	Manifest *ManifestLicence `json:"manifest,omitempty"`
	source   *manifestSource
}

// LicenceTreeResult lists every file of a tree, the version of the SPDX list
// that judged the ids, and what the walk skipped.
type LicenceTreeResult struct {
	SPDXListVersion string        `json:"spdx_list_version"`
	Files           []LicenceFile `json:"files"`
	FilesRead       int           `json:"files_read"`
	Skipped         []TreeSkip    `json:"skipped"`
}

// ReadLicences reads the SPDX-License-Identifier tags of every file in a
// bounded tree. Copyright lines are not read. Regions between
// REUSE-IgnoreStart and REUSE-IgnoreEnd are skipped. It gives no verdict on
// use. A package.json and a Cargo.toml also give the licence they declare. The tree uses the same inventory, time and data bounds as ReadTree.
func ReadLicences(ctx context.Context, fsys fs.FS, opts TreeOptions) LicenceTreeResult {
	scanned := scanTree(ctx, fsys, opts, nil, func() (treeReader[LicenceFile], func(), error) {
		return func(_ context.Context, file lang.File) (*LicenceFile, string) {
			read := readLicenceFile(file.Src)
			if read.State != LicenceUnknown {
				read.source = readManifestSource(file.Path, file.Src)
			}
			return &read, ""
		}, func() {}, nil
	})
	result := LicenceTreeResult{
		SPDXListVersion: SPDXListVersion, Files: make([]LicenceFile, 0, len(scanned.files)),
		FilesRead: scanned.filesRead, Skipped: scanned.skipped,
	}
	subtrees := map[string]bool{}
	for _, skip := range scanned.skipped {
		if skip.Subtree || skip.Reason == "vcs-metadata" {
			subtrees[skip.Path] = true
		}
	}
	for _, entry := range scanned.files {
		switch {
		case entry.result != nil:
			entry.result.Path = entry.path
			result.Files = append(result.Files, *entry.result)
		case !subtrees[entry.path]:
			result.Files = append(result.Files, LicenceFile{
				Path: entry.path, State: LicenceUnknown, Reason: entry.reason, Expressions: []LicenceExpression{},
			})
		}
	}
	readManifestLicences(result.Files)
	return result
}

const (
	licenceTag         = "SPDX-License-" + "Identifier:"
	licenceIgnoreStart = "REUSE-" + "IgnoreStart"
	licenceIgnoreEnd   = "REUSE-" + "IgnoreEnd"
	// A longer value is not an expression a person wrote. The bound also
	// bounds the parser's recursion.
	maxLicenceValue = 1024
)

func readLicenceFile(source []byte) LicenceFile {
	out := LicenceFile{State: LicenceNoneWritten, Expressions: []LicenceExpression{}}
	if bytes.IndexByte(source, 0) >= 0 {
		out.State, out.Reason = LicenceUnknown, "binary"
		return out
	}
	index := lang.NewSourceIndex(source)
	ignored := false
	for start := 0; start < len(source); {
		end := len(source)
		if i := bytes.IndexAny(source[start:], "\r\n"); i >= 0 {
			end = start + i
		}
		// Walk the parts of the line outside ignored regions. Only the first
		// tag of a line counts, as its value runs to the end.
		for at := start; at <= end; {
			if ignored {
				i := bytes.Index(source[at:end], []byte(licenceIgnoreEnd))
				if i < 0 {
					break
				}
				ignored, at = false, at+i+len(licenceIgnoreEnd)
				continue
			}
			stop := end
			if i := bytes.Index(source[at:end], []byte(licenceIgnoreStart)); i >= 0 {
				stop = at + i
			}
			if i := bytes.Index(source[at:stop], []byte(licenceTag)); i >= 0 {
				from := at + i + len(licenceTag)
				value := strings.TrimLeft(string(source[from:stop]), " \t")
				from = stop - len(value)
				expression, length := readLicenceValue(value)
				found := LicenceExpression{Expression: expression, State: LicenceListed}
				if expression == "" {
					found.State = LicenceCustom
				}
				found.Range, _ = index.Range(from, from+length)
				out.State = LicenceWritten
				out.Expressions = append(out.Expressions, found)
				// Look on for an ignored region that opens on this line.
				at = stop
			}
			if stop == end {
				break
			}
			ignored, at = true, stop+len(licenceIgnoreStart)
		}
		start = end + 1
	}
	return out
}

// licenceClosers end a comment or a markup block after an expression.
var licenceClosers = []string{
	"*/", "-->", "--}}", "--%>", "%>", "#}", "-}", "*)", "]::", "--", `\n`, `\r`, `\t`,
	"*", "#", "|", "}", "]", ">", `\`, "/", "=", "!",
}

// readLicenceValue returns the canonical expression written in value, or ""
// when it does not parse or names an id off the list, and the length of the
// written part without comment closers and string delimiters.
func readLicenceValue(value string) (string, int) {
	text := strings.TrimRight(value, " \t")
	if i := strings.IndexAny(text, "\"'`"); i >= 0 {
		tail := strings.NewReplacer(`\n`, "", `\r`, "", `\t`, "").Replace(text[i:])
		if strings.ContainsFunc(tail, isASCIIAlnum) {
			return "", len(text)
		}
		text = strings.TrimRight(text[:i], " \t")
	}
	for trimmed := true; trimmed; {
		trimmed = false
		for _, closer := range licenceClosers {
			if strings.HasSuffix(text, closer) {
				text, trimmed = strings.TrimRight(text[:len(text)-len(closer)], " \t"), true
			}
		}
		if strings.HasSuffix(text, ")") && strings.Count(text, ")") > strings.Count(text, "(") {
			text, trimmed = strings.TrimRight(text[:len(text)-1], " \t"), true
		}
	}
	if len(text) > maxLicenceValue {
		return "", len(text)
	}
	return canonicalLicence(text), len(text)
}

func isASCIIAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// Binding strength of an expression's outermost operator.
const (
	licenceOr = iota + 1
	licenceAnd
	licenceAtom
)

var spdxIDs = sync.OnceValues(func() (map[string]string, map[string]string) {
	table := func(list string) map[string]string {
		out := map[string]string{}
		for _, id := range strings.Fields(list) {
			out[strings.ToLower(id)] = id
		}
		return out
	}
	return table(spdxLicenceIDs), table(spdxExceptionIDs)
})

type licenceParser struct{ tokens []string }

func (p *licenceParser) take(word string) bool {
	// SPDX reads an operator in upper case or in lower case, never mixed.
	if len(p.tokens) == 0 || p.tokens[0] != word && p.tokens[0] != strings.ToLower(word) {
		return false
	}
	p.tokens = p.tokens[1:]
	return true
}

// canonicalLicence writes the expression with the list's spelling of each id,
// upper case operators and only the parentheses that precedence needs. The
// result is built from listed ids and operators, never from other text.
func canonicalLicence(text string) string {
	p := licenceParser{strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(text))}
	out, _, ok := p.or()
	if !ok || len(p.tokens) != 0 {
		return ""
	}
	return out
}

func (p *licenceParser) or() (string, int, bool) {
	return p.chain("OR", licenceOr, p.and)
}

func (p *licenceParser) and() (string, int, bool) {
	return p.chain("AND", licenceAnd, p.with)
}

func (p *licenceParser) chain(operator string, strength int, next func() (string, int, bool)) (string, int, bool) {
	var parts []string
	var strengths []int
	for {
		part, s, ok := next()
		if !ok {
			return "", 0, false
		}
		parts, strengths = append(parts, part), append(strengths, s)
		if !p.take(operator) {
			break
		}
	}
	if len(parts) == 1 {
		return parts[0], strengths[0], true
	}
	for i := range parts {
		if strengths[i] < strength {
			parts[i] = "(" + parts[i] + ")"
		}
	}
	return strings.Join(parts, " "+operator+" "), strength, true
}

func (p *licenceParser) with() (string, int, bool) {
	if p.take("(") {
		out, strength, ok := p.or()
		return out, strength, ok && p.take(")")
	}
	if len(p.tokens) == 0 {
		return "", 0, false
	}
	licences, exceptions := spdxIDs()
	word := strings.ToLower(p.tokens[0])
	id := licences[word]
	if base, plus := strings.CutSuffix(word, "+"); id == "" && plus && licences[base] != "" {
		id = licences[base] + "+"
	}
	if id == "" {
		return "", 0, false
	}
	p.tokens = p.tokens[1:]
	if p.take("WITH") {
		if len(p.tokens) == 0 || exceptions[strings.ToLower(p.tokens[0])] == "" {
			return "", 0, false
		}
		id += " WITH " + exceptions[strings.ToLower(p.tokens[0])]
		p.tokens = p.tokens[1:]
	}
	return id, licenceAtom, true
}
