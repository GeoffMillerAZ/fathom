package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type annotationRow struct {
	SchemaVersion int          `json:"schema_version"`
	Path          string       `json:"path"`
	Line          int          `json:"line"`
	Text          string       `json:"text"`
	Status        view.Status  `json:"status"`
	Enclosing     *lang.Symbol `json:"enclosing"`
	Error         string       `json:"error,omitempty"`
	InputBytes    []byte       `json:"input_bytes,omitempty"`
}

type annotationRead struct {
	index  *view.Index
	reason string
}

func cmdAnnotate(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("annotate", flag.ContinueOnError)
	bounds := treeBoundFlags(flags, "max-files", "max-bytes")
	root := flags.String("root", ".", "directory that contains the hit paths")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("annotate takes PATH:LINE[:TEXT] records on stdin")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	sup := newTreeSupervisor(ctx, memory, nil)
	defer sup.kill()
	rootIdentity, _ := repo.Stat(".")
	rootPrefix := absoluteRootPrefix(repo.Name())
	limits := treeLimits(ctx)
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	reads := make(map[string]annotationRead)

	input := bufio.NewReader(in)
	writer := json.NewEncoder(out)
	unresolved := false
	for {
		readCtx, stop := supervisedInterrupt(ctx)
		record, readErr := readCommandInput(readCtx, func() (string, error) { return input.ReadString('\n') })
		hasRecord := len(record) != 0
		var row annotationRow
		if hasRecord {
			if strings.HasSuffix(record, "\n") {
				record = strings.TrimSuffix(strings.TrimSuffix(record, "\n"), "\r")
			}
			row = parseAnnotation(readCtx, repo, rootIdentity, rootPrefix, record, readErr == nil || readErr == io.EOF)
			if row.Error == "" {
				read, known := reads[row.Path]
				switch {
				case known:
				case len(reads) >= limits.files:
					read.reason = "file-limit"
				case budget.remaining == 0:
					read.reason = "byte-limit"
				default:
					result, _, reason := readLinkResult(readCtx, repo, row.Path, &budget, &sup)
					sup.stop()
					read.reason = reason
					if result != nil && reason == "" {
						read.index = view.NewIndex(*result)
					}
					reads[row.Path] = read
				}
				row.Error = read.reason
				if read.index != nil {
					symbol, state := read.index.Enclosing(row.Line)
					row.Status = state
					switch state {
					case view.StatusFound:
						row.Enclosing = &symbol
					case view.StatusUnknown:
						row.Error = "span-unavailable"
					}
				}
				if row.Error != "" {
					row.Text = record
				}
			}
		}
		if readErr == nil {
			readErr = readCtx.Err()
		}
		stop()
		if hasRecord {
			unresolved = unresolved || row.Error != ""
			if err := writer.Encode(row); err != nil {
				return err
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return fmt.Errorf("reading annotation records: %w", readErr)
			}
			break
		}
	}
	if unresolved {
		return errors.New("some annotation records were unresolved; see error fields")
	}
	return nil
}

func parseAnnotation(ctx context.Context, repo *os.Root, rootIdentity fs.FileInfo, rootPrefix, record string, complete bool) annotationRow {
	unresolved := annotationRow{SchemaVersion: schemaVersion, Text: record, Status: view.StatusUnknown}
	if !utf8.ValidString(record) {
		unresolved.Text = strconv.Quote(record)
		unresolved.InputBytes = []byte(record)
		unresolved.Error = "invalid-utf8"
		return unresolved
	}
	if !complete {
		unresolved.Error = "unreadable"
		return unresolved
	}

	unresolved.Error = "invalid-record"
	var hit annotationRow
	for offset := 0; offset < len(record); {
		if ctx.Err() != nil {
			unresolved.Error = treeContextReason(ctx)
			return unresolved
		}
		next := strings.IndexByte(record[offset:], ':')
		if next < 0 {
			break
		}
		separator := offset + next
		offset = separator + 1
		lineField, text, _ := strings.Cut(record[offset:], ":")
		line, err := strconv.Atoi(lineField)
		if err != nil || line < 1 || strings.IndexFunc(lineField, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			if unresolved.Error == "invalid-record" {
				unresolved.Error = "invalid-line"
			}
			continue
		}
		unresolved.Error = "unwitnessed-path"
		path, ok := annotationPath(repo, rootIdentity, rootPrefix, record[:separator])
		if !ok {
			continue
		}
		if hit.Path != "" {
			unresolved.Error = "ambiguous-record"
			return unresolved
		}
		hit = annotationRow{SchemaVersion: schemaVersion, Path: path, Line: line, Text: text, Status: view.StatusUnknown}
	}
	if hit.Path != "" {
		return hit
	}
	return unresolved
}

// Keep the acquisition spelling, including any aliases or parent components.
func absoluteRootPrefix(written string) string {
	if !filepath.IsAbs(written) {
		cwd, err := os.Getwd()
		if err != nil {
			return ""
		}
		written = cwd + string(filepath.Separator) + written
	}
	return strings.TrimRight(filepath.ToSlash(written), "/") + "/"
}

// Recognize the spelling used to acquire the root before trying directory
// identities. File reads use the suffix relative to the acquired root.
func absoluteAnnotationSuffix(rootIdentity fs.FileInfo, rootPrefix, written string) (string, bool) {
	if rootPrefix != "" {
		if suffix, ok := strings.CutPrefix(filepath.ToSlash(written), rootPrefix); ok {
			return suffix, true
		}
	}
	if rootIdentity == nil {
		return "", false
	}
	start := len(filepath.VolumeName(written))
	for i := start; i < len(written); i++ {
		if !os.IsPathSeparator(written[i]) {
			continue
		}
		prefix := written[:i]
		if i == start {
			prefix = written[:i+1]
		}
		info, err := os.Stat(prefix)
		if err != nil || !info.IsDir() {
			return "", false
		}
		if os.SameFile(rootIdentity, info) {
			return written[i+1:], true
		}
	}
	return "", false
}

// annotationPath follows direct written components under the acquired root.
// Parent steps, symlinks, and special entries are refused in this suffix.
func annotationPath(repo *os.Root, rootIdentity fs.FileInfo, rootPrefix, written string) (string, bool) {
	if written == "" || strings.IndexFunc(written, unicode.IsControl) >= 0 {
		return "", false
	}
	if filepath.IsAbs(written) {
		var witnessed bool
		written, witnessed = absoluteAnnotationSuffix(rootIdentity, rootPrefix, written)
		if !witnessed {
			return "", false
		}
	}
	var components []string
	parts := strings.Split(filepath.ToSlash(written), "/")
	for i, part := range parts {
		last := i == len(parts)-1
		switch part {
		case "", ".":
		case "..":
			return "", false
		default:
			if pathFilterVCSPath(part) {
				return "", false
			}
			components = append(components, part)
			path := strings.Join(components, "/")
			info, err := repo.Lstat(path)
			if err != nil {
				return "", false
			}
			if last {
				return path, info.Mode().IsRegular()
			}
			if !info.IsDir() {
				return "", false
			}
		}
	}
	return "", false
}
