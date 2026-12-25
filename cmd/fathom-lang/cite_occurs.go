package main

import (
	"bytes"
	"context"
	"errors"
	"go/parser"
	goscanner "go/scanner"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/claim"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// lexicalSpans are the byte spans of one whole read.
type lexicalSpans struct {
	names, other [][2]int // identifiers, then comments and strings
}

// readLexical reads one file for the names claimed of it. A file that was not read whole says why.
func readLexical(ctx context.Context, repo *os.Root, rootAbs, name string, claimed []string) *claim.Lexical {
	out := &claim.Lexical{}
	switch path.Ext(name) {
	case ".go":
		out.Dialect = "go"
	case ".py", ".pyi":
		out.Dialect = "python"
	default:
		return out
	}
	found, dir := findExact(repo, name)
	if !found {
		// Only a tree that was read whole can say that a file is not there.
		out.Missing = dir != "" && !sparseCheckout(filepath.Join(rootAbs, filepath.FromSlash(dir)))
		if !out.Missing {
			out.Skipped = coverage.CodeUnrecognized
		}
		return out
	}
	src, reason := readCitedSource(repo, name)
	var spans lexicalSpans
	if reason == "" {
		if out.Dialect == "go" {
			spans, reason = goSpans(src)
		} else {
			spans, reason = pythonSpans(ctx, src)
		}
	}
	if reason != "" {
		out.Skipped = reason
		return out
	}
	out.Lines = bytes.Count(src, []byte("\n"))
	if len(src) > 0 && src[len(src)-1] != '\n' {
		out.Lines++
	}
	index := lang.NewSourceIndex(src)
	slices.Sort(claimed)
	written := map[string]*claim.Written{}
	claimed = slices.Compact(claimed)
	for _, n := range claimed {
		written[n] = &claim.Written{Name: n}
	}
	for _, span := range spans.names {
		if w := written[string(src[span[0]:span[1]])]; w != nil {
			at, _ := index.Range(span[0], span[1])
			w.Ranges = append(w.Ranges, at)
		}
	}
	for _, span := range spans.other {
		at, _ := index.Range(span[0], span[1])
		text := string(src[span[0]:span[1]])
		// A Go interpreted string is read in its value, as occurrences reads it. It is one line.
		if out.Dialect == "go" && strings.HasPrefix(text, `"`) {
			if value, err := strconv.Unquote(text); err == nil {
				text = strings.ReplaceAll(value, "\n", " ")
			}
		}
		for i, line := range strings.Split(text, "\n") {
			for _, word := range strings.FieldsFunc(line, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
				if w := written[word]; w != nil {
					w.OtherLines = append(w.OtherLines, int(at.Line)+i)
				}
			}
		}
	}
	for _, n := range claimed {
		out.Names = append(out.Names, *written[n])
	}
	return out
}

// findExact looks a path up name by name, so that a file system that folds case does not answer for another name.
// When the path is not there, dir is the deepest directory that was listed. It is empty when absence is not shown:
// a directory that cannot be listed, a name the file system resolves anyway, or an empty directory below the root,
// which may be a submodule that was not fetched.
func findExact(repo *os.Root, name string) (found bool, dir string) {
	dir = "."
	parts := strings.Split(name, "/")
	for i, part := range parts {
		entries, err := fs.ReadDir(repo.FS(), dir)
		if err != nil {
			// A file where the path wants a directory holds nothing.
			if info, statErr := repo.Stat(filepath.FromSlash(dir)); statErr == nil && info.Mode().IsRegular() {
				return false, path.Dir(dir)
			}
			return false, ""
		}
		next := path.Join(dir, part)
		if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == part }) {
			if _, err := repo.Lstat(filepath.FromSlash(next)); !errors.Is(err, fs.ErrNotExist) || len(entries) == 0 && i > 0 {
				return false, ""
			}
			return false, dir
		}
		dir = next
	}
	return true, ""
}

// sparseCheckout reports whether git may have left tracked files out of the tree that holds dir.
func sparseCheckout(dir string) bool {
	for {
		git := filepath.Join(dir, ".git")
		info, err := os.Stat(git)
		switch {
		case err == nil:
			if !info.IsDir() {
				pointer, err := os.ReadFile(git)
				target, ok := strings.CutPrefix(strings.TrimSpace(string(pointer)), "gitdir: ")
				if err != nil || !ok {
					return true
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(dir, target)
				}
				git = target
			}
			_, err := os.Stat(filepath.Join(git, "info", "sparse-checkout"))
			return !errors.Is(err, fs.ErrNotExist)
		case !errors.Is(err, fs.ErrNotExist):
			return true
		case filepath.Dir(dir) == dir:
			return false
		}
		dir = filepath.Dir(dir)
	}
}

func readCitedSource(repo *os.Root, name string) ([]byte, coverage.Code) {
	// The stat follows links, refuses one that leaves the root and never opens a FIFO.
	info, err := repo.Stat(filepath.FromSlash(name))
	if err != nil || !info.Mode().IsRegular() {
		return nil, coverage.CodeUnrecognized
	}
	file, err := repo.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, coverage.CodeUnrecognized
	}
	defer file.Close()
	src, err := io.ReadAll(io.LimitReader(file, int64(lang.DefaultMaxFileBytes)+1))
	if err != nil || len(src) > int(lang.DefaultMaxFileBytes) {
		return nil, coverage.CodeIncomplete
	}
	return src, ""
}

func pythonSpans(ctx context.Context, src []byte) (lexicalSpans, coverage.Code) {
	// Python also ends a line at a lone carriage return, which the line numbers here do not count.
	if bytes.Count(src, []byte("\r")) != bytes.Count(src, []byte("\r\n")) {
		return lexicalSpans{}, coverage.CodeUnrecognized
	}
	ctx, cancel := context.WithTimeout(ctx, lang.DefaultReadDeadline)
	defer cancel()
	read, reason := extractor.ScanPythonLexical(ctx, src)
	switch reason {
	case "":
		return lexicalSpans{names: read.Names, other: append(read.Comments, read.Strings...)}, ""
	case extractor.PythonSyntaxError:
		return lexicalSpans{}, coverage.CodeSyntaxError
	}
	return lexicalSpans{}, coverage.CodeUnrecognized
}

// goSpans parses the file to refuse a syntax error, then lists its tokens.
func goSpans(src []byte) (lexicalSpans, coverage.Code) {
	if _, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution); err != nil {
		return lexicalSpans{}, coverage.CodeSyntaxError
	}
	file := token.NewFileSet().AddFile("", -1, len(src))
	var lex goscanner.Scanner
	lex.Init(file, src, nil, goscanner.ScanComments)
	var out lexicalSpans
	for {
		pos, kind, written := lex.Scan()
		if kind == token.EOF {
			return out, ""
		}
		if kind != token.IDENT && kind != token.COMMENT && kind != token.STRING {
			continue
		}
		start := file.Offset(pos)
		end := start + len(written)
		// The scanner drops carriage returns from comments and raw strings, so their ends are found in the source.
		switch rest := src[start:]; {
		case bytes.HasPrefix(rest, []byte("//")):
			if end = start + bytes.IndexByte(rest, '\n'); end < start {
				end = len(src)
			}
		case bytes.HasPrefix(rest, []byte("/*")):
			end = start + bytes.Index(rest[2:], []byte("*/")) + 4
		case rest[0] == '`':
			end = start + bytes.IndexByte(rest[1:], '`') + 2
		}
		if kind == token.IDENT {
			out.names = append(out.names, [2]int{start, end})
		} else {
			out.other = append(out.other, [2]int{start, end})
		}
	}
}
