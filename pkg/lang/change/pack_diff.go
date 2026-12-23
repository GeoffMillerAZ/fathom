package change

import (
	"bytes"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Limits of one diff.
const (
	PackDiffMaxBytes = 16 << 20
	packDiffMaxFile  = 16 << 20
)

// PackRefusal is why a diff gave no anchors. It names a diff line, never text.
// Provisional.
type PackRefusal struct {
	Reason string // "malformed", "not-in-tree", "too-large"
	Line   int    // 1-based diff line, 0 for the diff as a whole
}

func (r *PackRefusal) Error() string {
	return fmt.Sprintf("diff refused: %s (diff line %d)", r.Reason, r.Line)
}

// DiffAnchors reads the new side of a unified diff whose new side is tree: the
// lines each hunk adds, and the two lines around what it only removes. Every
// context and added line must be in tree where the hunk says, or the whole diff
// is refused with a *PackRefusal. A file entry that gives no new lines to read,
// a deletion, a binary change, a rename or a mode change alone, is returned as a
// gap with its reason. Provisional.
func DiffAnchors(tree fs.FS, diff []byte) ([]PackAnchor, []PackGap, error) {
	if len(diff) > PackDiffMaxBytes {
		return nil, nil, &PackRefusal{Reason: "too-large"}
	}
	lines := bytes.SplitAfter(diff, []byte("\n"))
	out := []PackAnchor{}
	name, deleted := "", false
	var file [][]byte
	files := 0
	gaps := []PackGap{}
	var entry diffEntry
	closeEntry := func() {
		if g, ok := entry.gap(); ok {
			gaps = append(gaps, g)
		}
		entry = diffEntry{}
	}
	for i := 0; i < len(lines); i++ {
		line := string(bytes.TrimRight(lines[i], "\n"))
		refuse := func(reason string) ([]PackAnchor, []PackGap, error) {
			return nil, nil, &PackRefusal{Reason: reason, Line: i + 1}
		}
		header := strings.TrimRight(line, "\r")
		if rest, ok := strings.CutPrefix(header, "diff --git "); ok {
			closeEntry()
			entry = diffEntry{open: true, path: gitEntryPath(rest)}
			continue
		}
		// A combined diff has no single old side to read.
		if strings.HasPrefix(header, "diff --cc ") || strings.HasPrefix(header, "diff --combined ") || strings.HasPrefix(header, "@@@") {
			return refuse("malformed")
		}
		if rest, ok := strings.CutPrefix(header, "--- "); ok {
			if entry.done {
				closeEntry()
			}
			if p := diffPath(rest, "a/"); p != "" && p != "/dev/null" {
				entry.old = p
			}
			continue
		}
		if rest, ok := strings.CutPrefix(header, "rename to "); ok {
			entry.path, entry.renamed = diffPath(rest, ""), true
			continue
		}
		if rest, ok := strings.CutPrefix(header, "copy to "); ok {
			entry.path, entry.renamed = diffPath(rest, ""), true
			continue
		}
		if strings.HasPrefix(header, "deleted file mode ") {
			entry.deleted = true
			continue
		}
		binary := strings.HasPrefix(header, "Binary files ") && strings.HasSuffix(header, " differ")
		if binary || header == "GIT binary patch" {
			if !entry.open {
				_, to, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(header, "Binary files "), " differ"), " and ")
				closeEntry()
				entry = diffEntry{open: true, done: true, path: diffPath(to, "b/")}
				files++
			}
			entry.binary = true
			continue
		}
		if rest, ok := strings.CutPrefix(line, "+++ "); ok {
			written, _, _ := strings.Cut(strings.TrimRight(rest, "\r"), "\t")
			if strings.HasPrefix(written, `"`) {
				unquoted, err := strconv.Unquote(written)
				if err != nil {
					return refuse("malformed")
				}
				written = unquoted
			}
			deleted, file, name = written == "/dev/null", nil, ""
			files++
			if deleted {
				entry.open, entry.deleted, entry.done = true, true, true
				if entry.old != "" {
					entry.path = entry.old
				}
				continue
			}
			// This entry has new lines, so it is no gap.
			entry = diffEntry{}
			var found bool
			if name, found = strings.CutPrefix(written, "b/"); !found {
				name = written
			}
			if !fs.ValidPath(name) {
				return refuse("malformed")
			}
			info, err := fs.Lstat(tree, name)
			if err != nil || !info.Mode().IsRegular() {
				return refuse("not-in-tree")
			}
			if info.Size() > packDiffMaxFile {
				return refuse("too-large")
			}
			src, err := fs.ReadFile(tree, name)
			if err != nil {
				return refuse("not-in-tree")
			}
			file = bytes.SplitAfter(src, []byte("\n"))
			if len(file[len(file)-1]) == 0 {
				file = file[:len(file)-1]
			}
			if len(file) == 0 {
				gaps = append(gaps, PackGap{Path: name, Reason: packNoDeclaration})
			}
			continue
		}
		if !strings.HasPrefix(line, "@@ ") {
			continue
		}
		oldCount, newStart, newCount, ok := hunkCounts(line)
		if !ok || name == "" && !deleted {
			return refuse("malformed")
		}
		// A side with no lines states the line before the hunk.
		at := newStart
		if newCount == 0 {
			at++
		}
		removed := false
		mark := func(from, to int) {
			from, to = max(from, 1), min(to, len(file))
			if to < from {
				return
			}
			if n := len(out); n > 0 && out[n-1].Path == name && from <= out[n-1].EndLine+1 && from >= out[n-1].Line {
				out[n-1].EndLine = max(out[n-1].EndLine, to)
				return
			}
			out = append(out, PackAnchor{Path: name, Line: from, EndLine: to})
		}
		// A removal with no added line beside it marks the lines around it.
		flush := func() {
			if removed && !deleted {
				switch {
				case at == 1:
					mark(1, 1)
				case at > len(file):
					mark(len(file), len(file))
				default:
					mark(at-1, at)
				}
			}
			removed = false
		}
		for oldCount > 0 || newCount > 0 {
			i++
			if i >= len(lines) || len(lines[i]) == 0 {
				return refuse("malformed")
			}
			kind, text := lines[i][0], lines[i][1:]
			if kind == '\n' {
				kind, text = ' ', lines[i]
			}
			if kind == '\\' {
				continue
			}
			noEOL := i+1 < len(lines) && bytes.HasPrefix(lines[i+1], []byte(`\`))
			if noEOL {
				text = bytes.TrimSuffix(text, []byte("\n"))
			}
			switch kind {
			case '-':
				oldCount--
				removed = true
				continue
			case ' ':
				oldCount--
				flush()
			case '+':
				newCount--
				if !deleted {
					mark(at, at)
				}
				removed = false
			default:
				return refuse("malformed")
			}
			if kind == ' ' {
				newCount--
			}
			if deleted || at < 1 || at > len(file) || !bytes.Equal(file[at-1], text) {
				return refuse("not-in-tree")
			}
			at++
		}
		flush()
	}
	closeEntry()
	if files == 0 && len(gaps) == 0 && len(bytes.TrimSpace(diff)) != 0 {
		return nil, nil, &PackRefusal{Reason: "malformed"}
	}
	for _, g := range gaps {
		if !fs.ValidPath(g.Path) {
			return nil, nil, &PackRefusal{Reason: "malformed"}
		}
	}
	return out, gaps, nil
}

// diffEntry is one file entry of a diff that has given no new lines so far.
type diffEntry struct {
	open, deleted, renamed, binary bool
	// done says that the next "--- " line starts another entry.
	done      bool
	path, old string
}

func (e diffEntry) gap() (PackGap, bool) {
	reason := "no-hunk"
	switch {
	case !e.open:
		return PackGap{}, false
	case e.deleted:
		reason = "deleted"
	case e.binary:
		reason = "binary"
	case e.renamed:
		reason = "renamed-only"
	}
	return PackGap{Path: e.path, Reason: reason}, true
}

// diffPath is the file name a header line writes, without prefix, and empty
// when its quoting cannot be read.
func diffPath(written, prefix string) string {
	written, _, _ = strings.Cut(written, "\t")
	if strings.HasPrefix(written, `"`) {
		unquoted, err := strconv.Unquote(written)
		if err != nil {
			return ""
		}
		written = unquoted
	}
	return strings.TrimPrefix(written, prefix)
}

// gitEntryPath is the name of "a/NAME b/NAME", and of the new side when the two
// differ. A rename states its name again on its own line.
func gitEntryPath(rest string) string {
	if n := len(rest) / 2; len(rest)%2 == 1 && rest[n] == ' ' {
		if a := diffPath(rest[:n], "a/"); a == diffPath(rest[n+1:], "b/") {
			return a
		}
	}
	if i := strings.LastIndex(rest, ` "b/`); i >= 0 {
		return diffPath(rest[i+1:], "b/")
	}
	if i := strings.LastIndex(rest, " b/"); i >= 0 {
		return rest[i+3:]
	}
	return ""
}

// hunkCounts reads "@@ -a[,b] +c[,d] @@".
func hunkCounts(line string) (oldCount, newStart, newCount int, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[3] != "@@" {
		return 0, 0, 0, false
	}
	side := func(s, sign string) (int, int, bool) {
		s, found := strings.CutPrefix(s, sign)
		if !found {
			return 0, 0, false
		}
		start, count, hasCount := strings.Cut(s, ",")
		a, err := strconv.Atoi(start)
		b := 1
		if hasCount && err == nil {
			b, err = strconv.Atoi(count)
		}
		return a, b, err == nil && a >= 0 && b >= 0
	}
	_, oldCount, oldOK := side(fields[1], "-")
	newStart, newCount, newOK := side(fields[2], "+")
	return oldCount, newStart, newCount, oldOK && newOK
}
