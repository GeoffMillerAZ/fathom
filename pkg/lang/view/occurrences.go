package view

import (
	"bytes"
	"context"
	"errors"
	"go/scanner"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// OccurrenceResult gives authored ranges of a written identifier and
// separate counts of that spelling in comments and strings.
type OccurrenceResult struct {
	Ranges         []lang.SourceRange `json:"ranges"`
	CommentMatches int                `json:"comment_matches"`
	StringMatches  int                `json:"string_matches"`
	// Unknown lists places that may read the name and whose text does not say.
	Unknown []OccurrenceUnknown `json:"unknown,omitempty"`
}

// OccurrenceUnknown is one such place and why it cannot be decided.
type OccurrenceUnknown struct {
	Range  lang.SourceRange `json:"range"`
	Reason string           `json:"reason"`
}

// OccurrenceFile holds one complete lexical read and its logical path.
type OccurrenceFile struct {
	Path    string `json:"path"`
	Dialect string `json:"dialect"`
	OccurrenceResult
}

// OccurrenceTreeResult lists completed lexical reads and the admitted files
// that could not be read.
type OccurrenceTreeResult struct {
	Files     []OccurrenceFile `json:"files"`
	FilesRead int              `json:"files_read"`
	Skipped   []TreeSkip       `json:"skipped"`
}

// SkipUnmeasuredDialect identifies files outside the admitted lexical scope.
const SkipUnmeasuredDialect = "unmeasured-dialect"

// SkipDottedName identifies files whose identifiers hold no dot, so a dotted name cannot be searched there.
const SkipDottedName = "dotted-name"

// ReadOccurrences finds exact identifier spellings in a bounded tree of Go,
// CUE, Python, Rust, Java, C#, C, C++, TypeScript, JavaScript, bash, Terraform and PostgreSQL sources and reports files outside its
// lexical scope as skips. In Terraform a dotted name such as var.x or module.m.out matches the
// references of expressions, and a name is scoped to the directory of its file. A context name such
// as secrets.X or needs.J.outputs.O also matches the expressions of GitHub Actions workflows and
// action files, without case.
// Go, CUE, Python, Rust, Java, C#, C, C++, TypeScript and JavaScript files are skipped for a dotted name, which no
// identifier of theirs can equal, with reason dotted-name. CUE files are read only when the program links pkg/lang/cue.
// C and C++ files are read with their directives and the blocks the preprocessor would skip. A .h file reads as C.
// In SQL files an unquoted word matches without case and a quoted one exactly, a dotted name matches words joined
// by dots, and a spelling in a dollar quoted body or written as a keyword is unknown.
// The tree uses the same inventory, time and data bounds as ReadTree.
func ReadOccurrences(ctx context.Context, fsys fs.FS, name string, opts TreeOptions) OccurrenceTreeResult {
	asContext := actionsName(name)
	dotted := strings.Contains(name, ".")
	skipFile := func(file string) string {
		// An identifier of these dialects holds no dot, so a dotted name cannot be searched there.
		dialect := searchedDialect(file, asContext)
		if dotted && slices.Contains([]string{"go", "cue", "python", "rust", "java", "csharp", "c", "cpp", "typescript", "javascript"}, dialect) {
			return SkipDottedName
		}
		if dialect == "" || dialect == "cue" && cueOccurrences() == nil {
			return SkipUnmeasuredDialect
		}
		return ""
	}
	scanned := scanTree(ctx, fsys, opts, skipFile, func() (treeReader[OccurrenceResult], func(), error) {
		return func(ctx context.Context, file lang.File) (*OccurrenceResult, string) {
			switch searchedDialect(file.Path, asContext) {
			case "cue":
				return readCUEOccurrences(file.Path, file.Src, name)
			case "github-actions":
				return readActionsOccurrences(file.Src, name)
			case "bash":
				return readBashOccurrences(ctx, file.Src, name)
			case "python":
				return readPythonOccurrences(ctx, file.Src, name)
			case "sql":
				return readSQLOccurrences(file.Src, name)
			case "rust":
				return readRustOccurrences(file.Src, name)
			case "java":
				return readJavaOccurrences(ctx, file.Src, name)
			case "csharp":
				return readCSharpOccurrences(ctx, file.Src, name)
			case "c", "cpp":
				return readCFamilyOccurrences(ctx, file.Src, name)
			case "typescript", "javascript":
				return readScriptOccurrences(ctx, file, name)
			case "terraform":
				return readTerraformOccurrences(file.Src, name)
			}
			result, err := readGoOccurrences(file.Src, name)
			if err != nil {
				return nil, "unreadable"
			}
			return &result, ""
		}, func() {}, nil
	})
	result := OccurrenceTreeResult{
		Files: make([]OccurrenceFile, 0, scanned.filesRead), FilesRead: scanned.filesRead, Skipped: scanned.skipped,
	}
	for _, file := range scanned.files {
		if file.result != nil {
			result.Files = append(result.Files, OccurrenceFile{Path: file.path, Dialect: searchedDialect(file.path, asContext), OccurrenceResult: *file.result})
		}
	}
	return result
}

// searchedDialect is the dialect that reads a path for one search. Workflow and action files answer only a context
// name such as secrets.X.
func searchedDialect(name string, asContext []string) string {
	if asContext != nil && actionsFile(name) {
		return "github-actions"
	}
	return occurrenceDialect(name)
}

func occurrenceDialect(name string) string {
	switch path.Ext(name) {
	case ".go":
		return "go"
	case ".cue":
		return "cue"
	case ".py", ".pyi":
		return "python"
	case ".java":
		return "java"
	case ".cs":
		return "csharp"
	case ".c", ".h":
		return "c"
	case ".cc", ".cpp", ".cxx", ".hpp":
		return "cpp"
	case ".rs":
		return "rust"
	case ".sql":
		return "sql"
	case ".sh", ".bash":
		return "bash"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".tf", ".tofu":
		return "terraform"
	}
	return ""
}

func readGoOccurrences(source []byte, name string) (OccurrenceResult, error) {
	out := OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(source)
	err := scanGoTokens(source, func(kind token.Token, start, end int) {
		text := source[start:end]
		switch kind {
		case token.IDENT:
			if string(text) == name {
				span, _ := index.Range(start, end)
				out.Ranges = append(out.Ranges, span)
			}
		case token.COMMENT:
			out.CommentMatches += spellingCount(string(text), name)
		case token.STRING:
			literal := string(text)
			// An interpreted string is counted in its value, where an escape
			// is the character it encodes. A raw string is counted as written.
			if literal[0] == '"' {
				if value, err := strconv.Unquote(literal); err == nil {
					literal = value
				}
			}
			out.StringMatches += spellingCount(literal, name)
		}
	})
	if err != nil {
		return OccurrenceResult{}, err
	}
	return out, nil
}

func scanGoTokens(source []byte, visit func(token.Token, int, int)) error {
	set := token.NewFileSet()
	file := set.AddFile("", -1, len(source))
	var lex scanner.Scanner
	invalidTokens := false
	lex.Init(file, source, func(pos token.Position, message string) {
		// An invalid encoding occupies one authored byte. The lexer can
		// still recognize other tokens without changing their offsets.
		if message == "illegal UTF-8 encoding" {
			return
		}
		// The scanner also reports an illegal replacement rune when the
		// invalid byte is outside a comment or literal.
		if message == "illegal character U+FFFD '�'" && pos.Offset < len(source) {
			if char, width := utf8.DecodeRune(source[pos.Offset:]); char == utf8.RuneError && width == 1 {
				return
			}
		}
		invalidTokens = true
	}, scanner.ScanComments)
	for {
		pos, kind, written := lex.Scan()
		switch kind {
		case token.EOF:
			if invalidTokens {
				return errors.New("Go source could not be lexed")
			}
			return nil
		case token.IDENT, token.COMMENT, token.STRING, token.CHAR:
			start := file.Offset(pos)
			end := start + goTokenLength(source[start:], kind, written)
			if end > start && end <= len(source) {
				visit(kind, start, end)
			}
		}
	}
}

func goTokenLength(source []byte, kind token.Token, written string) int {
	switch {
	case kind == token.COMMENT && bytes.HasPrefix(source, []byte("//")):
		if i := bytes.IndexByte(source, '\n'); i >= 0 {
			return i
		}
		return len(source)
	case kind == token.COMMENT && bytes.HasPrefix(source, []byte("/*")):
		if i := bytes.Index(source[2:], []byte("*/")); i >= 0 {
			return i + 4
		}
	case kind == token.STRING && len(source) != 0 && source[0] == '`':
		if i := bytes.IndexByte(source[1:], '`'); i >= 0 {
			return i + 2
		}
	}
	return len(written)
}

func spellingCount(text, name string) int {
	count, start := 0, -1
	for i, r := range text {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 && text[start:i] == name {
			count++
		}
		start = -1
	}
	if start >= 0 && text[start:] == name {
		count++
	}
	return count
}
