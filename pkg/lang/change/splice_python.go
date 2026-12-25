package change

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// pyLine is one logical line: its bytes with the newline, its indent and its
// code without comments, with each string as "". A blank or comment line has no
// code.
type pyLine struct {
	start, end   int
	indent, code string
	comment      bool
}

// pyFile is one side as the Python merge reads it.
type pyFile struct {
	src   []byte
	lines []pyLine
	// unit is the indent of the first indented statement, "" with none.
	unit  string
	mixed bool // tabs and spaces both indent
}

var (
	pyDef      = regexp.MustCompile(`^(?:async\s+)?(def|class)\s+([^\s(:\[]+)`)
	pyClause   = regexp.MustCompile(`^(?:else|elif|except|finally)\b`)
	pyImport   = regexp.MustCompile(`^(?:import\s+(.+)|from\s+[\w.]+\s+import\s+(.+))$`)
	pyCompound = regexp.MustCompile(`^(?:if|elif|else|while|for|with|try|except|finally|async)\b`)
	pyMatch    = regexp.MustCompile(`^(?:match|case)\b\s*[^\s=.,)\]].*:$`)
	pyType     = regexp.MustCompile(`^type\s+([\pL_][\pL\pN_]*)\s*(?:\[.*\])?\s*=`)
	pyWalrus   = regexp.MustCompile(`([\pL_][\pL\pN_]*)\s*:=`)
	pyFor      = regexp.MustCompile(`^(?:async\s+)?for\s+(.+?)\s+in\b`)
	pyWith     = regexp.MustCompile(`^(?:async\s+)?(?:with|except)\b`)
	pyAs       = regexp.MustCompile(`\bas\s+`)
	pyWord     = regexp.MustCompile(`^[\pL_][\pL\pN_]*$`)
	pyName     = regexp.MustCompile(`[\pL_][\pL\pN_]*`)
	pyPrefix   = regexp.MustCompile(`^(?i:[rubft]{1,3})$`)
	pyAllNames = regexp.MustCompile(`\b__all__\b`)
)

// readPython cuts src into logical lines. ok is false when a string or a
// bracket does not end.
func readPython(src []byte) (*pyFile, bool) {
	f := &pyFile{src: src}
	tabs, spaces := false, false
	for at := 0; at < len(src); {
		line := pyLine{start: at}
		for at < len(src) && (src[at] == ' ' || src[at] == '\t' || src[at] == '\f') {
			at++
		}
		line.indent = string(src[line.start:at])
		var code strings.Builder
		depth := 0
	scan:
		for at < len(src) {
			switch c := src[at]; c {
			case '\n':
				at++
				if depth == 0 {
					break scan
				}
				code.WriteByte(' ')
			case '\r':
				at++
			case '\\':
				at++
				for at < len(src) && (src[at] == '\r' || src[at] == '\n') {
					at++
					if src[at-1] == '\n' {
						break
					}
				}
				code.WriteByte(' ')
			case '#':
				line.comment = true
				for at < len(src) && src[at] != '\n' {
					at++
				}
			case '\'', '"':
				quote := []byte{c}
				if bytes.HasPrefix(src[at:], []byte{c, c, c}) {
					quote = []byte{c, c, c}
				}
				text := code.String()
				word := len(text)
				for word > 0 && strings.ContainsRune("rRuUbBfFtT", rune(text[word-1])) {
					word--
				}
				format := pyPrefix.MatchString(text[word:]) && strings.ContainsAny(text[word:], "fFtT")
				start := at + len(quote)
				for at = start; at < len(src) && !bytes.HasPrefix(src[at:], quote); at++ {
					if src[at] == '\\' {
						at++
					} else if src[at] == '\n' && len(quote) == 1 {
						return nil, false
					}
				}
				if at >= len(src) {
					return nil, false
				}
				code.WriteString(`""`)
				// The names a format string reads are uses.
				if format {
					code.WriteString("(" + strings.Join(pyName.FindAllString(string(src[start:at]), -1), " ") + ")")
				}
				at += len(quote)
			default:
				switch c {
				case '(', '[', '{':
					depth++
				case ')', ']', '}':
					depth--
				}
				code.WriteByte(c)
				at++
			}
		}
		if depth != 0 {
			return nil, false
		}
		line.end, line.code = at, strings.TrimSpace(code.String())
		if line.code != "" && line.indent != "" {
			tabs = tabs || strings.Contains(line.indent, "\t")
			spaces = spaces || strings.Contains(line.indent, " ")
			f.unit = cmp.Or(f.unit, line.indent)
		}
		f.lines = append(f.lines, line)
	}
	f.mixed = tabs && spaces
	return f, true
}

// pyStatement is one statement of a scope: the lines first to last, excluded.
// head is the line that says what it is, past any decorator.
type pyStatement struct {
	first, head, last int
}

// statements are the statements of the lines lo to hi at one indent. A def or
// class starts at the comment lines that touch it.
func (f *pyFile) statements(lo, hi int, indent string) []pyStatement {
	var out []pyStatement
	decorated := false
	for i := lo; i < hi; i++ {
		l := f.lines[i]
		if l.code == "" {
			// A comment indented under a body ends that body.
			if n := len(out); n > 0 && l.comment && len(l.indent) > len(indent) && !decorated {
				out[n-1].last = i + 1
			}
			continue
		}
		n := len(out)
		switch {
		case n > 0 && (len(l.indent) > len(indent) || l.indent == indent && pyClause.MatchString(l.code)):
			out[n-1].last = i + 1
		case decorated:
			out[n-1].head, out[n-1].last = i, i+1
			decorated = strings.HasPrefix(l.code, "@")
		default:
			decorated = strings.HasPrefix(l.code, "@")
			out = append(out, pyStatement{i, i, i + 1})
		}
	}
	for n := range out {
		if !pyDef.MatchString(f.lines[out[n].head].code) {
			continue
		}
		floor := lo
		if n > 0 {
			floor = out[n-1].last
		}
		for at := out[n].first; at > floor && f.lines[at-1].code == "" && f.lines[at-1].comment && f.lines[at-1].indent == indent; at-- {
			out[n].first = at - 1
		}
	}
	return out
}

// text is the bytes of the lines lo to hi.
func (f *pyFile) text(lo, hi int) string {
	if lo >= hi {
		return ""
	}
	return string(f.src[f.lines[lo].start:f.lines[hi-1].end])
}

// pyScope is a module or class body: its parts for spliceMerge, and the
// statements of its classes by name.
type pyScope struct {
	parts   []splicePart
	classes map[string]pyStatement
}

func (f *pyFile) scope(lo, hi int, indent string) pyScope {
	s := pyScope{classes: map[string]pyStatement{}}
	last := lo
	for _, st := range f.statements(lo, hi, indent) {
		m := pyDef.FindStringSubmatch(f.lines[st.head].code)
		if m == nil {
			continue
		}
		s.parts = append(s.parts, splicePart{"", f.text(last, st.first)}, splicePart{m[2], f.text(st.first, st.last)})
		if m[1] == "class" {
			s.classes[m[2]] = st
		}
		last = st.last
	}
	s.parts = append(s.parts, splicePart{"", f.text(last, hi)})
	return s
}

// pyNames are what the checks on names read from one side.
type pyNames struct {
	// bound are the names the module and class bodies bind, as Class.name in a
	// class. twice is the first one two statements bind. unread says that a
	// match statement may bind names that are not read.
	bound   map[string]bool
	twice   string
	unread  bool
	headers map[string]string // the decorators and header of each def and class
	free    map[string]int    // uses of a name, but not as an attribute
	attr    map[string]int    // uses as .name
}

func (f *pyFile) names() pyNames {
	n := pyNames{bound: map[string]bool{}, headers: map[string]string{}, free: map[string]int{}, attr: map[string]int{}}
	var walk func(lo, hi int, indent, owner string)
	walk = func(lo, hi int, indent, owner string) {
		bind := func(names map[string]bool) {
			for _, name := range slices.Sorted(maps.Keys(names)) {
				if n.bound[owner+name] && n.twice == "" {
					n.twice = owner + name
				}
				n.bound[owner+name] = true
			}
		}
		for _, st := range f.statements(lo, hi, indent) {
			code := f.lines[st.head].code
			if m := pyDef.FindStringSubmatch(code); m != nil {
				bind(map[string]bool{m[2]: true})
				n.headers[owner+m[2]] = f.text(st.first, st.head+1)
				if m[1] == "class" && st.head+1 < st.last {
					walk(st.head+1, st.last, f.bodyIndent(st), owner+m[2]+".")
				}
				continue
			}
			// A compound statement binds each of its names once, so that a
			// fallback under try or else is one binding.
			if pyCompound.MatchString(code) || pyMatch.MatchString(code) {
				names := map[string]bool{}
				body := -1 // the indent of a def or class whose body is skipped
				for _, l := range f.lines[st.head:st.last] {
					if l.code == "" || body >= 0 && len(l.indent) > body {
						continue
					}
					body = -1
					if m := pyDef.FindStringSubmatch(l.code); m != nil {
						names[m[2]], body = true, len(l.indent)
						continue
					}
					n.unread = n.unread || pyMatch.MatchString(l.code)
					for _, part := range pyCut(l.code, ';') {
						pyBinds(part, names)
					}
				}
				bind(names)
				continue
			}
			for _, part := range pyCut(code, ';') {
				names := map[string]bool{}
				pyBinds(part, names)
				bind(names)
			}
		}
	}
	walk(0, len(f.lines), "", "")
	for _, l := range f.lines {
		previous := ""
		for _, at := range pyName.FindAllStringIndex(l.code, -1) {
			name := l.code[at[0]:at[1]]
			switch {
			case previous == "def" || previous == "class":
			case strings.HasSuffix(strings.TrimSpace(l.code[:at[0]]), "."):
				n.attr[name]++
			default:
				n.free[name]++
			}
			previous = name
		}
	}
	return n
}

// pyCut splits code at each sep that no bracket holds.
func pyCut(code string, sep byte) []string {
	var out []string
	depth, from := 0, 0
	for i := range len(code) {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, code[from:i])
				from = i + 1
			}
		}
	}
	return append(out, code[from:])
}

// pyBinds adds the names that one simple statement, or the header of a
// compound one with what follows it, binds.
func pyBinds(code string, names map[string]bool) {
	code = strings.TrimSpace(code)
	for _, m := range pyWalrus.FindAllStringSubmatch(code, -1) {
		names[m[1]] = true
	}
	if m := pyImport.FindStringSubmatch(code); m != nil {
		for name := range strings.SplitSeq(strings.Trim(m[1]+m[2], "() "), ",") {
			if words := strings.Fields(name); len(words) > 0 && words[0] != "*" {
				names[words[len(words)-1]] = true
			}
		}
		return
	}
	if m := pyType.FindStringSubmatch(code); m != nil {
		names[m[1]] = true
		return
	}
	if pyCompound.MatchString(code) {
		if m := pyFor.FindStringSubmatch(code); m != nil {
			pyTarget(m[1], names)
		}
		parts := pyCut(code, ':')
		if pyWith.MatchString(code) {
			for _, at := range pyAs.FindAllStringIndex(parts[0], -1) {
				// The target ends at a comma or at the bracket around the items.
				rest, end, depth := parts[0][at[1]:], 0, 0
			target:
				for ; end < len(rest); end++ {
					switch rest[end] {
					case '(', '[':
						depth++
					case ')', ']':
						if depth == 0 {
							break target
						}
						depth--
					case ',':
						if depth == 0 {
							break target
						}
					}
				}
				pyTarget(rest[:end], names)
			}
		}
		if len(parts) > 1 {
			pyBinds(strings.Join(parts[1:], ":"), names)
		}
		return
	}
	// Each part before an "=" that assigns is a target.
	depth, from := 0, 0
	for i := range len(code) {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '=':
			if depth != 0 || i+1 < len(code) && code[i+1] == '=' || i > 0 && strings.IndexByte("=!:+-*/%&|^@", code[i-1]) >= 0 {
				continue
			}
			// <= and >= compare, <<= and >>= change a name that is bound.
			if i > 0 && (code[i-1] == '<' || code[i-1] == '>') {
				continue
			}
			pyTarget(pyCut(code[from:i], ':')[0], names)
			from = i + 1
		}
	}
}

// pyTarget adds the names an assignment target binds. An attribute or a
// subscript binds none.
func pyTarget(target string, names map[string]bool) {
	target = strings.TrimPrefix(strings.TrimSpace(target), "*")
	if parts := pyCut(target, ','); len(parts) > 1 {
		for _, part := range parts {
			pyTarget(part, names)
		}
		return
	}
	switch {
	case pyWord.MatchString(target):
		names[target] = true
	case len(target) > 1 && (target[0] == '(' && target[len(target)-1] == ')' || target[0] == '[' && target[len(target)-1] == ']'):
		pyTarget(target[1:len(target)-1], names)
	}
}

// bodyIndent is the indent of the first body line of a class, "" when the body
// stands on the header line.
func (f *pyFile) bodyIndent(st pyStatement) string {
	for _, l := range f.lines[st.head+1 : st.last] {
		if l.code != "" {
			return l.indent
		}
	}
	return ""
}

// pyMerge merges three scopes. A class both sides changed is first merged by
// its members, when both kept its header and its indent.
func pyMerge(files [3]*pyFile, scopes [3]pyScope, address func(string) string, owner string) (string, string, string) {
	held := [3]map[string]string{}
	for i := range scopes {
		held[i] = spliceIndex(scopes[i].parts)
		if len(held[i]) != len(scopes[i].parts)/2 {
			return "", SpliceBoundTwice, owner
		}
	}
	for _, name := range slices.Sorted(maps.Keys(scopes[0].classes)) {
		var st [3]pyStatement
		var header, indent [3]string
		all := true
		for i := range scopes {
			var ok bool
			if st[i], ok = scopes[i].classes[name]; !ok {
				all = false
				break
			}
			header[i] = files[i].text(st[i].first, st[i].head+1)
			indent[i] = files[i].bodyIndent(st[i])
		}
		if !all || header[1] != header[0] || header[2] != header[0] || indent[0] == "" || indent[1] != indent[0] || indent[2] != indent[0] {
			continue
		}
		if _, ok := pick(held[0][name], held[1][name], held[2][name]); ok {
			continue
		}
		var bodies [3]pyScope
		for i := range bodies {
			bodies[i] = files[i].scope(st[i].head+1, st[i].last, indent[i])
		}
		body, reason, at := pyMerge(files, bodies, address, owner+name+".")
		if reason != "" {
			return "", reason, at
		}
		for i := 1; i < 3; i++ {
			for at := 1; at < len(scopes[i].parts); at += 2 {
				if scopes[i].parts[at].key == name {
					scopes[i].parts[at].text = header[0] + body
				}
			}
		}
	}
	if name, ok := pyRenamedAway(held); ok {
		return "", SpliceRemovedChanged, address(owner + name)
	}
	merged, _, reason, at := spliceMerge(nil, [3][]splicePart{scopes[0].parts, scopes[1].parts, scopes[2].parts}, joinImports)
	if reason != "" {
		if at != "" {
			at = address(owner + at)
		} else if owner != "" {
			at = address(strings.TrimSuffix(owner, "."))
		}
		return "", reason, at
	}
	return merged, "", ""
}

// pyRenamedAway finds a def or class that one side removed and the other gave
// a new name: both lost the name, and only one holds most of its lines again.
func pyRenamedAway(held [3]map[string]string) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(held[0])) {
		if _, ok := held[1][name]; ok {
			continue
		}
		if _, ok := held[2][name]; ok {
			continue
		}
		var renamed [3]bool
		for i := 1; i < 3; i++ {
			for other, text := range held[i] {
				if _, old := held[0][other]; !old && held[3-i][other] == "" && mostLines(held[0][name], text) {
					renamed[i] = true
				}
			}
		}
		if renamed[1] != renamed[2] {
			return name, true
		}
	}
	return "", false
}

// mostLines says that text holds more than half of the lines of old, the first
// line with a name left out.
func mostLines(old, text string) bool {
	held := map[string]bool{}
	for line := range strings.Lines(text) {
		held[strings.TrimSpace(line)] = true
	}
	total, found := 0, 0
	for line := range strings.Lines(old) {
		if line = strings.TrimSpace(line); line != "" && !pyDef.MatchString(line) {
			total++
			if held[line] {
				found++
			}
		}
	}
	return 2*found > total
}

// joinImports merges a gap that both sides changed only by adding whole import
// lines to one import block. Lines both added at one place are interleaved,
// "import x" before "from x", then by module and name. Each side keeps its own order, and
// two sides that order the same lines differently are refused.
func joinImports(base, ours, theirs string) (string, bool) {
	old := slices.Collect(strings.Lines(base))
	isImport := func(line string) bool {
		f, ok := readPython([]byte(line))
		return ok && len(f.lines) == 1 && f.lines[0].indent == "" && !strings.HasSuffix(strings.TrimSpace(line), "\\") &&
			pyImport.MatchString(f.lines[0].code)
	}
	// block numbers the import block a line of base is in, 0 for none.
	block := make([]int, len(old))
	count := 0
	for i, line := range old {
		if isImport(line) {
			if i == 0 || block[i-1] == 0 {
				count++
			}
			block[i] = count
		}
	}
	var added [2]map[int][]string
	blocks := map[int]bool{}
	for i, side := range []string{ours, theirs} {
		added[i] = map[int][]string{}
		at := 0
		for line := range strings.Lines(side) {
			if at < len(old) && line == old[at] {
				at++
				continue
			}
			if !isImport(line) {
				return "", false
			}
			in := 0
			if at > 0 {
				in = block[at-1]
			}
			if in == 0 && at < len(old) {
				in = block[at]
			}
			if in == 0 {
				return "", false
			}
			blocks[in] = true
			if !slices.Contains(added[i][at], line) {
				added[i][at] = append(added[i][at], line)
			}
		}
		if at != len(old) {
			return "", false
		}
	}
	if len(blocks) != 1 {
		return "", false
	}
	key := func(line string) string {
		words := strings.Fields(line)
		if words[0] == "from" {
			return "1" + strings.Join(words[1:], " ")
		}
		return "0" + strings.Join(words[1:], " ")
	}
	var out strings.Builder
	for at := 0; at <= len(old); at++ {
		o, t := added[0][at], added[1][at]
		for len(o) > 0 && len(t) > 0 {
			// A line the other side adds further down waits for the lines before it.
			late, early := slices.Contains(t, o[0]), slices.Contains(o, t[0])
			switch {
			case o[0] == t[0]:
				out.WriteString(o[0])
				o, t = o[1:], t[1:]
			case late && early:
				return "", false
			case early || !late && key(o[0]) <= key(t[0]):
				out.WriteString(o[0])
				o = o[1:]
			default:
				out.WriteString(t[0])
				t = t[1:]
			}
		}
		out.WriteString(strings.Join(o, "") + strings.Join(t, ""))
		if at < len(old) {
			out.WriteString(old[at])
		}
	}
	return out.String(), true
}

// splicePythonFile merges one Python file by its functions and classes. Every
// other statement is part of a gap. src has one line ending and final newlines.
func splicePythonFile(ctx context.Context, reader *lang.Reader, file string, src [3][]byte) (merged []byte, reason, at string, err error) {
	parses := func(text []byte) (bool, error) {
		result, err := reader.Extract(ctx, lang.File{Path: file, Src: text})
		return err == nil && result.Skipped == "" && !result.Incomplete, err
	}
	var files [3]*pyFile
	for i, text := range src {
		ok, err := parses(text)
		if err != nil {
			return nil, "", "", err
		}
		if files[i], _ = readPython(text); !ok || files[i] == nil {
			return nil, SpliceUnread, "", nil
		}
	}
	// A file only one side changed is that side.
	if whole, ok := pick(string(src[0]), string(src[1]), string(src[2])); ok {
		return []byte(whole), "", "", nil
	}
	unit := ""
	for _, f := range files {
		if f.mixed || unit != "" && f.unit != "" && f.unit != unit {
			return nil, SpliceIndent, "", nil
		}
		unit = cmp.Or(unit, f.unit)
	}
	stem := strings.TrimSuffix(path.Base(file), ".py")
	address := func(name string) string { return lang.FormatSymbolAddress(file, stem+"."+name, "") }
	var names [3]pyNames
	var scopes [3]pyScope
	for i, f := range files {
		names[i] = f.names()
		if names[i].unread {
			return nil, SpliceUnread, "", nil
		}
		if names[i].twice != "" {
			return nil, SpliceBoundTwice, address(names[i].twice), nil
		}
		scopes[i] = f.scope(0, len(f.lines), "")
	}
	// The order of what a module exports is one list, wherever it is written.
	exports := func(f *pyFile) (out string) {
		for _, st := range f.statements(0, len(f.lines), "") {
			if !pyDef.MatchString(f.lines[st.head].code) && pyAllNames.MatchString(f.lines[st.head].code) {
				out += f.text(st.first, st.last)
			}
		}
		return out
	}
	if _, ok := pick(exports(files[0]), exports(files[1]), exports(files[2])); !ok {
		return nil, SpliceGap, address("__all__"), nil
	}
	text, reason, at := pyMerge(files, scopes, address, "")
	if reason != "" {
		return nil, reason, at, nil
	}
	ok, err := parses([]byte(text))
	if err != nil {
		return nil, "", "", err
	}
	result, read := readPython([]byte(text))
	if !ok || !read {
		return nil, SpliceUnparsed, "", nil
	}
	after := result.names()
	if after.twice != "" {
		return nil, SpliceBoundTwice, address(after.twice), nil
	}
	if reason, name := pyBroken(names, after); reason != "" {
		return nil, reason, address(name), nil
	}
	return []byte(text), "", "", nil
}

// pyBroken finds a name one side removed that the result still uses though that
// side does not, or a signature one side changed that the other added a use of.
func pyBroken(sides [3]pyNames, result pyNames) (reason, name string) {
	for _, name := range slices.Sorted(maps.Keys(sides[0].bound)) {
		short := name[strings.LastIndex(name, ".")+1:]
		method := short != name
		for i, side := range sides[1:] {
			other := sides[2-i]
			if !side.bound[name] && !result.bound[name] {
				uses := func(n pyNames) int {
					if method {
						return n.attr[short]
					}
					return n.free[short]
				}
				if uses(result) > 0 && uses(side) == 0 {
					return SpliceRemovedUsed, name
				}
				continue
			}
			header, changed := side.headers[name]
			if changed && header != sides[0].headers[name] && other.headers[name] == sides[0].headers[name] &&
				other.free[short]+other.attr[short] > sides[0].free[short]+sides[0].attr[short] {
				return SpliceSignature, name
			}
		}
	}
	return "", ""
}
