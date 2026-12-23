package view

import (
	"bytes"
	"cmp"
	"context"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The closed set of Mention.Status values. No answer is a proven binding.
const (
	// MentionCandidate: the span spells the name of each listed symbol.
	MentionCandidate = "candidate"
	// MentionUnknown: no symbol is listed, for the reason given.
	MentionUnknown = "unknown"
)

// The closed set of Mention.Reason values.
const (
	// MentionNotAName: the span is not a name or a dotted owner and name.
	MentionNotAName = "not-a-name"
	// MentionNoSymbol: every code file was read and lists no symbol of that name.
	MentionNoSymbol = "no-symbol"
	// MentionUnreadCode: a code file was not read. On a candidate it means that the list may be short.
	MentionUnreadCode = "unread-code"
)

// MentionSymbol is one symbol a span may name. Address is spelled by lang.FormatSymbolAddress.
type MentionSymbol struct {
	Address string `json:"address"`
	Line    int    `json:"line"`
}

// Mention is one inline code span. Range covers the text between the backticks. Candidates is never null.
type Mention struct {
	Path       string           `json:"path"`
	Range      lang.SourceRange `json:"range"`
	Status     string           `json:"status"`
	Reason     string           `json:"reason,omitempty"`
	Candidates []MentionSymbol  `json:"candidates"`
}

// MentionResult lists the inline code spans of a tree in path and position order, and the files that were not read.
type MentionResult struct {
	Mentions  []Mention  `json:"mentions"`
	FilesRead int        `json:"files_read"`
	Skipped   []TreeSkip `json:"skipped"`
}

// mentionFile is one read: the spans of a Markdown file or the symbols of a code file. A partial code file has
// syntax errors, so it may declare more than names lists.
type mentionFile struct {
	spans   []mentionSpan
	names   map[string][]MentionSymbol
	partial bool
}

type mentionSpan struct {
	at   lang.SourceRange
	name string
}

// ResolveMentions joins each inline code span of the .md and .markdown files of a bounded tree to the Go, Python,
// TypeScript and JavaScript symbols it may name. A span matches when its whole text, less one trailing call, is a symbol's
// name or a dotted owner and name, where the owner is the type, the class or the package or module. Every match
// is listed and none is chosen. The tree uses the same inventory, time and data bounds as ReadTree.
func ResolveMentions(ctx context.Context, fsys fs.FS, opts TreeOptions) MentionResult {
	skipFile := func(name string) string {
		if !mentionDocument(name) && !mentionCode(name) {
			return SkipUnmeasuredDialect
		}
		return ""
	}
	scanned := scanTree(ctx, fsys, opts, skipFile, func() (treeReader[mentionFile], func(), error) {
		read, closeReader, err := openLanguageReader(opts.Read)
		if err != nil {
			return nil, nil, err
		}
		return func(ctx context.Context, file lang.File) (*mentionFile, string) {
			if mentionDocument(file.Path) {
				if bytes.IndexByte(file.Src, 0) >= 0 {
					return nil, lang.SkipBinary
				}
				return &mentionFile{spans: codeSpans(file.Src)}, ""
			}
			result, reason := read(ctx, file)
			if reason != "" {
				return nil, reason
			}
			partial := result.SyntaxErrorCount > 0 && (result.Dialect == "typescript" || result.Dialect == "javascript")
			return &mentionFile{names: mentionNames(file.Path, result.Symbols), partial: partial}, ""
		}, closeReader, nil
	})
	out := MentionResult{Mentions: []Mention{}, FilesRead: scanned.filesRead, Skipped: scanned.skipped}
	unread := slices.ContainsFunc(scanned.skipped, func(skip TreeSkip) bool { return mentionCodeUnread(fsys, skip) })
	names := map[string][]MentionSymbol{}
	for _, file := range scanned.files {
		if file.result != nil {
			unread = unread || file.result.partial
			for name, symbols := range file.result.names {
				names[name] = append(names[name], symbols...)
			}
		}
	}
	for _, file := range scanned.files {
		if file.result == nil {
			continue
		}
		for _, span := range file.result.spans {
			m := Mention{Path: file.path, Range: span.at, Status: MentionUnknown, Candidates: []MentionSymbol{}}
			if found := names[span.name]; len(found) != 0 {
				m.Status, m.Candidates = MentionCandidate, slices.Clone(found)
			}
			switch {
			case span.name == "":
				m.Reason = MentionNotAName
			case unread:
				m.Reason = MentionUnreadCode
			case m.Status == MentionUnknown:
				m.Reason = MentionNoSymbol
			}
			out.Mentions = append(out.Mentions, m)
		}
	}
	return out
}

func mentionDocument(name string) bool {
	ext := path.Ext(name)
	return ext == ".md" || ext == ".markdown"
}

func mentionCode(name string) bool {
	switch occurrenceDialect(name) {
	case "go", "python", "typescript", "javascript":
		return true
	}
	return false
}

// mentionUnreadDialect says whether name is a file of a programming language that ResolveMentions does not read.
func mentionUnreadDialect(name string) bool {
	return strings.EqualFold(path.Ext(name), ".pyw") || uncomparedName(name) && !mentionCode(name)
}

// mentionCodeUnread says whether a skip may hide a code file. The walk does not follow a link, so an entry that is
// not a regular file counts unless its target is known not to be a directory.
func mentionCodeUnread(fsys fs.FS, skip TreeSkip) bool {
	switch {
	case skip.Reason == "vcs-metadata":
		return false
	case mentionUnreadDialect(skip.Path):
		return true
	case skip.Reason == SkipUnmeasuredDialect:
		return false
	case skip.Subtree || mentionCode(skip.Path):
		return true
	case skip.Reason == "not-regular":
		target, err := fs.Stat(fsys, skip.Path)
		return err != nil || target.IsDir()
	}
	return false
}

// mentionNames maps each spelling a span may use to the symbols of one file, in line order.
func mentionNames(name string, symbols []lang.Symbol) map[string][]MentionSymbol {
	out := map[string][]MentionSymbol{}
	addresses := lang.SymbolAddresses(name, symbols)
	for i, s := range symbols {
		if addresses[i] == "" {
			continue
		}
		symbol := MentionSymbol{Address: addresses[i], Line: s.Line}
		owner, last := "", s.Name
		if dot := strings.LastIndexByte(s.Name, '.'); dot >= 0 {
			owner, last = s.Name[:dot], s.Name[dot+1:]
		} else {
			owner = s.Package
		}
		owner = owner[strings.LastIndexAny(owner, "./")+1:]
		out[last] = append(out[last], symbol)
		if owner != "" {
			out[owner+"."+last] = append(out[owner+"."+last], symbol)
		}
	}
	for _, found := range out {
		slices.SortFunc(found, func(a, b MentionSymbol) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Address, b.Address))
		})
	}
	return out
}

var mentionName = regexp.MustCompile(`^[\pL_$][\pL\pN_$]*(\.[\pL_$][\pL\pN_$]*)?$`)

// spanName returns the name a span spells, or "" when the span is not one name.
func spanName(span string) string {
	if open := strings.IndexByte(span, '('); open > 0 && strings.HasSuffix(span, ")") {
		depth := 0
		for i := open; i < len(span); i++ {
			switch span[i] {
			case '(':
				depth++
			case ')':
				depth--
			}
			if depth == 0 && i != len(span)-1 {
				return ""
			}
		}
		if depth != 0 {
			return ""
		}
		span = span[:open]
	}
	if !mentionName.MatchString(span) {
		return ""
	}
	return span
}

// codeSpans returns the inline code spans of one CommonMark document in source order.
func codeSpans(source []byte) []mentionSpan {
	index := lang.NewSourceIndex(source)
	base := frontMatterEnd(source)
	body := source[base:]
	var out []mentionSpan
	_ = ast.Walk(goldmark.New().Parser().Parse(text.NewReader(body)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if _, ok := n.(*ast.CodeSpan); !ok || !entering {
			return ast.WalkContinue, nil
		}
		first, firstOK := n.FirstChild().(*ast.Text)
		last, lastOK := n.LastChild().(*ast.Text)
		if !firstOK || !lastOK {
			return ast.WalkSkipChildren, nil
		}
		start, end := base+first.Segment.Start, base+last.Segment.Stop
		if at, ok := index.Range(start, end); ok {
			out = append(out, mentionSpan{at: at, name: spanName(string(source[start:end]))})
		}
		return ast.WalkSkipChildren, nil
	})
	return out
}

var frontMatterKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+\s*[:=]`)

// frontMatterEnd returns where the text after a leading YAML or TOML block starts, by the rule the Markdown
// extractor uses: the block closes within 200 lines and holds a key.
func frontMatterEnd(source []byte) int {
	end, fence, hasKey := 0, "", false
	for i := 0; i <= 200 && end < len(source); i++ {
		line := source[end:]
		if n := bytes.IndexByte(line, '\n'); n >= 0 {
			line = line[:n+1]
		}
		end += len(line)
		t := strings.TrimSpace(string(line))
		switch {
		case i == 0:
			if fence = t; !bytes.HasPrefix(source, []byte(t)) || t != "---" && t != "+++" {
				return 0
			}
		case t == fence || fence == "---" && t == "...":
			if !hasKey {
				return 0
			}
			return end
		default:
			hasKey = hasKey || frontMatterKey.MatchString(t)
		}
	}
	return 0
}
