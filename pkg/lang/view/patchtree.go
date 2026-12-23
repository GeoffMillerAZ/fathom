package view

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Reasons PatchTree refuses a diff, provisional.
const (
	PatchMalformed     = "malformed"
	PatchBinary        = "binary"
	PatchOutsideRoot   = "outside-root"
	PatchBeyondSymlink = "beyond-symlink"
	PatchNamedTwice    = "named-twice"
	PatchContext       = "context-mismatch"
	PatchMissing       = "missing"
	PatchExists        = "exists"
	PatchModeMismatch  = "mode-mismatch"
	PatchUnsupported   = "unsupported"
	PatchUnreadable    = "unreadable"
	PatchTooLarge      = "too-large"
)

// Limits of one patch.
const (
	PatchMaxBytes     = 16 << 20
	patchMaxFiles     = 5000
	patchMaxHunks     = 20000
	patchMaxFileBytes = 16 << 20
	patchMaxTotal     = 256 << 20
)

// PatchRefusal is why a diff was not applied. It names a position, never
// text of the diff or of the tree.
type PatchRefusal struct {
	Reason string
	File   int // 1-based file section, 0 for the diff as a whole
	Line   int // 1-based diff line, 0 when no line applies
}

func (r *PatchRefusal) Error() string {
	return fmt.Sprintf("patch refused: %s (file %d, diff line %d)", r.Reason, r.File, r.Line)
}

type patchHunk struct {
	line               int
	oldStart, newStart int
	oldCount, newCount int
	old, new           [][]byte
}

type patchSection struct {
	line             int
	oldName, newName string // empty for the side that does not exist
	oldMode, newMode string
	rename           bool
	hunks            []patchHunk
}

// PatchTree applies a unified diff to base in memory and returns the result,
// provisional. It reads git's extended headers for new, deleted, renamed and
// mode-changed files. A hunk applies only at its stated line with its exact
// context. Any refusal refuses the whole diff with a *PatchRefusal. Nothing
// is written. The result reads unchanged files from base, so base must not
// change while the result is in use.
func PatchTree(base fs.FS, diff []byte) (fs.FS, error) {
	if len(diff) > PatchMaxBytes {
		return nil, &PatchRefusal{Reason: PatchTooLarge}
	}
	sections, err := parsePatch(diff)
	if err != nil {
		return nil, err
	}
	return applyPatch(base, sections)
}

type patchParser struct {
	lines [][]byte
	at    int
	file  int
	hunks int
}

func (p *patchParser) refuse(reason string) error {
	return &PatchRefusal{Reason: reason, File: p.file, Line: min(p.at+1, len(p.lines))}
}

func (p *patchParser) has(prefix string) bool {
	return p.at < len(p.lines) && bytes.HasPrefix(p.lines[p.at], []byte(prefix))
}

// header is the current line without its newline.
func (p *patchParser) header() string { return strings.TrimSuffix(string(p.lines[p.at]), "\n") }

func (p *patchParser) plainStart() bool {
	return p.has("--- ") && p.at+1 < len(p.lines) && bytes.HasPrefix(p.lines[p.at+1], []byte("+++ "))
}

// parsePatch reads every file section. Text before the first section and
// between sections is skipped, except a line that reads as part of a hunk.
func parsePatch(diff []byte) ([]patchSection, error) {
	p := &patchParser{lines: bytes.SplitAfter(diff, []byte("\n"))}
	if len(p.lines[len(p.lines)-1]) == 0 {
		p.lines = p.lines[:len(p.lines)-1]
	}
	var out []patchSection
	for p.at < len(p.lines) {
		git := p.has("diff --git ")
		if !git && !p.plainStart() {
			switch {
			case p.has("@@ ") || p.has("Binary files ") || p.has("diff --cc ") || p.has("diff --combined "):
				reason := PatchMalformed
				if p.has("Binary files ") {
					reason = PatchBinary
				}
				p.file = len(out) + 1
				return nil, p.refuse(reason)
			case len(out) > 0 && (p.has("+") || p.has(" ") || p.has("-") && p.header() != "-- "):
				p.file = len(out)
				return nil, p.refuse(PatchMalformed)
			}
			p.at++
			continue
		}
		p.file = len(out) + 1
		if p.file > patchMaxFiles {
			return nil, p.refuse(PatchTooLarge)
		}
		s, err := p.section(git)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, &PatchRefusal{Reason: PatchMalformed}
	}
	return out, nil
}

func (p *patchParser) section(git bool) (patchSection, error) {
	s := patchSection{line: p.at + 1}
	var added, deleted bool
	var from, to, names string
	if git {
		names = strings.TrimPrefix(p.header(), "diff --git ")
		p.at++
	}
	for git && p.at < len(p.lines) {
		line := p.header()
		key, value := "", ""
		for _, k := range []string{"old mode ", "new mode ", "deleted file mode ", "new file mode ", "rename from ",
			"rename to ", "copy from ", "copy to ", "index ", "similarity index ", "dissimilarity index "} {
			if v, ok := strings.CutPrefix(line, k); ok {
				key, value = k, v
				break
			}
		}
		if key == "" {
			break
		}
		switch key {
		case "old mode ":
			s.oldMode = value
		case "new mode ":
			s.newMode = value
		case "deleted file mode ":
			deleted, s.oldMode = true, value
		case "new file mode ":
			added, s.newMode = true, value
		case "rename from ", "rename to ":
			name, ok := patchName(value, "")
			if !ok {
				return s, p.refuse(PatchMalformed)
			}
			if key == "rename from " {
				from = name
			} else {
				to = name
			}
		case "copy from ", "copy to ":
			return s, p.refuse(PatchUnsupported)
		case "index ":
			if _, mode, ok := strings.Cut(value, " "); ok {
				s.oldMode = mode
			}
		}
		p.at++
	}
	for _, mode := range []string{s.oldMode, s.newMode} {
		if mode != "" && mode != "100644" && mode != "100755" && mode != "120000" {
			return s, p.refuse(PatchUnsupported)
		}
	}
	if p.has("Binary files ") || p.has("GIT binary patch") {
		return s, p.refuse(PatchBinary)
	}
	var oldName, newName string
	text := p.plainStart()
	if text {
		var ok1, ok2 bool
		oldName, ok1 = patchSideName(strings.TrimPrefix(p.header(), "--- "))
		p.at++
		newName, ok2 = patchSideName(strings.TrimPrefix(p.header(), "+++ "))
		if !ok1 || !ok2 || oldName == "" && newName == "" {
			return s, p.refuse(PatchMalformed)
		}
		p.at++
		added = added || oldName == ""
		deleted = deleted || newName == ""
		if err := p.readHunks(&s); err != nil {
			return s, err
		}
		if len(s.hunks) == 0 {
			return s, p.refuse(PatchMalformed)
		}
	}
	s.rename = from != "" || to != ""
	switch {
	case s.rename:
		if from == "" || to == "" || added || deleted || text && (oldName != from || newName != to) {
			return s, p.refuse(PatchMalformed)
		}
		s.oldName, s.newName = from, to
	case text:
		if added != (oldName == "") || deleted != (newName == "") || !added && !deleted && oldName != newName {
			return s, p.refuse(PatchMalformed)
		}
		s.oldName, s.newName = oldName, newName
	default:
		name, ok := patchGitName(names)
		if !ok || !added && !deleted && (s.oldMode == "" || s.newMode == "") {
			return s, p.refuse(PatchMalformed)
		}
		s.oldName, s.newName = name, name
		if added {
			s.oldName = ""
		}
		if deleted {
			s.newName = ""
		}
	}
	for _, name := range []string{s.oldName, s.newName} {
		if name == "" {
			continue
		}
		if !fs.ValidPath(name) || name == "." || strings.ContainsRune(name, 0) ||
			slices.ContainsFunc(strings.Split(name, "/"), func(e string) bool { return strings.EqualFold(e, ".git") }) {
			return s, &PatchRefusal{Reason: PatchOutsideRoot, File: p.file, Line: s.line}
		}
	}
	return s, nil
}

// patchName reads a header path: C-quoted as git writes it, or plain. strip
// is the one-letter prefix directory to remove, "" for none and "*" for any.
func patchName(text, strip string) (string, bool) {
	if strings.HasPrefix(text, `"`) {
		// Git's C quoting is a subset of Go's string syntax.
		unquoted, err := strconv.Unquote(text)
		if err != nil {
			return "", false
		}
		text = unquoted
	}
	if strip == "" {
		return text, text != ""
	}
	_, rest, ok := strings.Cut(text, "/")
	return rest, ok && rest != ""
}

// patchSideName reads a ---/+++ path. /dev/null is the empty name. A tab
// ends a plain name, as git and diff -u write it.
func patchSideName(text string) (string, bool) {
	if !strings.HasPrefix(text, `"`) {
		text, _, _ = strings.Cut(text, "\t")
	} else if end := strings.LastIndexByte(text, '"'); end > 0 {
		text = text[:end+1]
	}
	if text == "/dev/null" {
		return "", true
	}
	return patchName(text, "*")
}

// patchGitName reads the one name of a "diff --git" line whose two sides are
// the same path, the only case where no other header names it.
func patchGitName(names string) (string, bool) {
	for i := 0; i < len(names); i++ {
		if names[i] != ' ' {
			continue
		}
		a, ok1 := patchName(names[:i], "*")
		b, ok2 := patchName(names[i+1:], "*")
		if ok1 && ok2 && a == b {
			return a, true
		}
	}
	return "", false
}

func (p *patchParser) readHunks(s *patchSection) error {
	for p.has("@@ ") {
		p.hunks++
		if p.hunks > patchMaxHunks {
			return p.refuse(PatchTooLarge)
		}
		h := patchHunk{line: p.at + 1}
		fields := strings.Fields(p.header())
		if len(fields) < 4 || fields[3] != "@@" {
			return p.refuse(PatchMalformed)
		}
		var ok1, ok2 bool
		h.oldStart, h.oldCount, ok1 = patchRange(fields[1], "-")
		h.newStart, h.newCount, ok2 = patchRange(fields[2], "+")
		if !ok1 || !ok2 {
			return p.refuse(PatchMalformed)
		}
		p.at++
		oldLeft, newLeft := h.oldCount, h.newCount
		for oldLeft > 0 || newLeft > 0 {
			if p.at >= len(p.lines) {
				return p.refuse(PatchMalformed)
			}
			line := p.lines[p.at]
			kind, body := line[0], line[1:]
			if kind == '\n' { // an empty context line with its space stripped
				kind, body = ' ', line
			}
			p.at++
			if p.has(`\`) { // no newline at end of file
				body = bytes.TrimSuffix(body, []byte("\n"))
				p.at++
			}
			if kind == ' ' || kind == '-' {
				h.old = append(h.old, body)
				oldLeft--
			}
			if kind == ' ' || kind == '+' {
				h.new = append(h.new, body)
				newLeft--
			}
			if kind != ' ' && kind != '-' && kind != '+' || oldLeft < 0 || newLeft < 0 {
				p.at--
				return p.refuse(PatchMalformed)
			}
		}
		s.hunks = append(s.hunks, h)
	}
	return nil
}

func patchRange(field, sign string) (start, count int, ok bool) {
	field, ok = strings.CutPrefix(field, sign)
	if !ok {
		return 0, 0, false
	}
	first, second, has := strings.Cut(field, ",")
	count = 1
	start, err := strconv.Atoi(first)
	if err == nil && has {
		count, err = strconv.Atoi(second)
	}
	return start, count, err == nil && start >= 0 && count >= 0 && start <= patchMaxFileBytes &&
		count <= patchMaxFileBytes && (start > 0 || count == 0)
}

// applyHunks returns old with every hunk applied, or the diff line of the
// first hunk that does not match at its stated position.
func applyHunks(old []byte, hunks []patchHunk) ([]byte, int) {
	lines := bytes.SplitAfter(old, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	var out [][]byte
	done := 0
	for _, h := range hunks {
		// A range with no lines names the line before it.
		at, newAt := h.oldStart-1, h.newStart-1
		if h.oldCount == 0 {
			at++
		}
		if h.newCount == 0 {
			newAt++
		}
		if at < done || at+len(h.old) > len(lines) || !slices.EqualFunc(lines[at:at+len(h.old)], h.old, bytes.Equal) {
			return nil, h.line
		}
		out = append(out, lines[done:at]...)
		if newAt != len(out) {
			return nil, h.line
		}
		out = append(out, h.new...)
		done = at + len(h.old)
	}
	out = append(out, lines[done:]...)
	// Only the last line may lack its newline.
	for i := 0; i+1 < len(out); i++ {
		if !bytes.HasSuffix(out[i], []byte("\n")) {
			return nil, hunks[len(hunks)-1].line
		}
	}
	return bytes.Join(out, nil), 0
}

// patchMode is the git mode name of a file in base.
func patchMode(mode fs.FileMode) string {
	switch {
	case mode.Type() == fs.ModeSymlink:
		return "120000"
	case mode.Type() != 0:
		return ""
	case mode.Perm()&0o100 != 0:
		return "100755"
	}
	return "100644"
}

// patchRead reads a preimage: a regular file's bytes or a symlink's target,
// never through a symlink.
func patchRead(base fs.FS, name string) (data []byte, mode, reason string) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		info, err := fs.Lstat(base, dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			// A parent that is a file makes its children unreadable; the
			// walk up finds it.
			continue
		case info.Mode().Type() == fs.ModeSymlink:
			return nil, "", PatchBeyondSymlink
		}
	}
	info, err := fs.Lstat(base, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", PatchMissing
	case err != nil:
		return nil, "", PatchUnreadable
	}
	switch mode = patchMode(info.Mode()); mode {
	case "":
		return nil, "", PatchUnsupported
	case "120000":
		target, err := fs.ReadLink(base, name)
		if err != nil {
			return nil, "", PatchUnreadable
		}
		return []byte(target), mode, ""
	}
	f, err := base.Open(name)
	if err != nil {
		return nil, "", PatchUnreadable
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, patchMaxFileBytes+1))
	switch {
	case err != nil:
		return nil, "", PatchUnreadable
	case len(data) > patchMaxFileBytes:
		return nil, "", PatchTooLarge
	}
	return data, mode, ""
}

func applyPatch(base fs.FS, sections []patchSection) (fs.FS, error) {
	out := &patchFS{base: base, files: map[string]patchFile{}, gone: map[string]bool{}, dirs: map[string]bool{".": true}}
	refuse := func(i, line int, reason string) (fs.FS, error) {
		return nil, &PatchRefusal{Reason: reason, File: i + 1, Line: line}
	}
	// A name is used once as a preimage and once as a result. Both uses by
	// two sections are git's form of a type change: delete, then create.
	olds, news := map[string]int{}, map[string]int{}
	for i, s := range sections {
		_, oldTwice := olds[s.oldName]
		_, newTwice := news[s.newName]
		if s.oldName != "" && oldTwice || s.newName != "" && newTwice {
			return refuse(i, s.line, PatchNamedTwice)
		}
		if s.oldName != "" {
			olds[s.oldName] = i
		}
		if s.newName != "" {
			news[s.newName] = i
		}
	}
	for name, i := range news {
		j, ok := olds[name]
		if !ok || i == j || sections[i].rename || sections[j].rename {
			continue
		}
		made, dropped := sections[i], sections[j]
		if made.oldName != "" || dropped.newName != "" || (made.newMode == "120000") == (dropped.oldMode == "120000") {
			return refuse(max(i, j), sections[max(i, j)].line, PatchNamedTwice)
		}
	}
	total := 0
	for i, s := range sections {
		var data []byte
		var mode string
		if s.oldName != "" {
			var reason string
			if data, mode, reason = patchRead(base, s.oldName); reason != "" {
				return refuse(i, s.line, reason)
			}
			if s.oldMode != "" && s.oldMode != mode {
				return refuse(i, s.line, PatchModeMismatch)
			}
		}
		if len(s.hunks) > 0 {
			var line int
			if data, line = applyHunks(data, s.hunks); line != 0 {
				return refuse(i, line, PatchContext)
			}
		}
		if s.oldName != "" && s.oldName != s.newName {
			out.gone[s.oldName] = true
		}
		if s.newName == "" {
			if len(data) != 0 {
				return refuse(i, s.line, PatchContext)
			}
			continue
		}
		if s.newMode != "" {
			if mode != "" && (mode == "120000") != (s.newMode == "120000") {
				return refuse(i, s.line, PatchModeMismatch)
			}
			mode = s.newMode
		}
		if total += len(data); total > patchMaxTotal || len(data) > patchMaxFileBytes {
			return refuse(i, s.line, PatchTooLarge)
		}
		out.files[s.newName] = patchFile{data: data, mode: mode}
	}
	for i, s := range sections {
		if s.newName == "" || s.oldName == s.newName {
			continue
		}
		if reason := out.free(s.newName); reason != "" {
			return refuse(i, s.line, reason)
		}
	}
	for name := range out.files {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			out.dirs[dir] = true
		}
	}
	if err := out.prune(); err != nil {
		return nil, &PatchRefusal{Reason: PatchUnreadable}
	}
	return out, nil
}

// free says why a new path cannot be created: something that survives the
// patch is there, or stands where a parent directory must.
func (p *patchFS) free(name string) string {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if _, ok := p.files[dir]; ok {
			return PatchExists
		}
		info, err := fs.Lstat(p.base, dir)
		switch {
		case err != nil || p.gone[dir] || info.IsDir():
		case info.Mode().Type() == fs.ModeSymlink:
			return PatchBeyondSymlink
		default:
			return PatchExists
		}
	}
	info, err := fs.Lstat(p.base, name)
	switch {
	case err != nil || p.gone[name]:
		// A path under a file reads as an error, and the loop above has
		// judged that file.
		return ""
	case !info.IsDir():
		if p.gone[p.caseAlias(name)] {
			return ""
		}
		return PatchExists
	}
	reason := ""
	if err := fs.WalkDir(p.base, name, func(child string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !p.gone[child] {
			reason = PatchExists
			return fs.SkipAll
		}
		return nil
	}); err != nil {
		return PatchUnreadable
	}
	return reason
}

// caseAlias is the name base lists for a file found as name, when only the
// file name differs in case: a file system that ignores case finds Foo.py as
// foo.py. A directory spelled differently is not followed, because the
// overlay would read it under both spellings.
func (p *patchFS) caseAlias(name string) string {
	dir, file := path.Dir(name), path.Base(name)
	for d := dir; d != "."; d = path.Dir(d) {
		entries, err := fs.ReadDir(p.base, path.Dir(d))
		if err != nil || !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == path.Base(d) }) {
			return name
		}
	}
	entries, err := fs.ReadDir(p.base, dir)
	if err != nil {
		return name
	}
	alias := name
	for _, e := range entries {
		if e.Name() == file {
			return name
		}
		if strings.EqualFold(e.Name(), file) {
			alias = path.Join(dir, e.Name())
		}
	}
	return alias
}

// prune hides each directory the patch emptied, as git apply removes it.
func (p *patchFS) prune() error {
	for name := range p.gone {
		for dir := path.Dir(name); dir != "." && !p.dirs[dir]; dir = path.Dir(dir) {
			// A directory a new file replaced, or one below it, is already gone.
			if _, err := p.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if _, ok := p.files[dir]; ok || p.gone[dir] {
				continue
			}
			entries, err := p.ReadDir(dir)
			if err != nil {
				return err
			}
			if len(entries) > 0 {
				break
			}
			p.gone[dir] = true
		}
	}
	return nil
}
