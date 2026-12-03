package repofacts

// The exact fileclass fact (LX-44, design note on issue #356): one fact per
// file naming each class an exact rule decided and the rule that decided it.
// It is narrower than the refused RF-1 role facet: it reads only what the
// tree declares (Go's generated-code line, in-tree linguist attributes, Go's
// own test and vendor definitions) and revives no refused basis. A file no
// exact rule decides reads undecided, never a guess; a failed read reads
// unknown with its reason.
//
//	E1 generated  a `//` line before a .go file's package clause matching
//	              `^// Code generated .* DO NOT EDIT\.$`
//	E2 generated  an in-tree .gitattributes sets linguist-generated
//	E3 vendored   an in-tree .gitattributes sets linguist-vendored
//	E4 vendored   a regular file under vendor/ at the tree root, where go.mod
//	              and vendor/modules.txt both exist
//	E5 test       a base name ending _test.go, not starting _ or ., in no
//	              testdata directory
//	E6 admission  of attribute lines (see parseAttributes)
//
// E6 splits attribute lines the way git does and is closed: a line form it
// does not read exactly is an unread form, and a file whose class could
// depend on one reads unknown with the form named, never a class. The
// unread forms are a pattern outside the admitted grammar (quoted, a
// leading !, a trailing /, any other /, any glob but *.ext), an [attr]
// macro line anywhere in the tree, and a value other than true or false.
// The generated git conformance set (testdata/fileclass_gitconf.golden,
// every pair of lines from a fixed form list) holds the evidence.
//
// Only in-tree .gitattributes files are read. .git/info/attributes,
// core.attributesFile and the user's global attributes file are never read,
// so undecided does not cover them (FileClassUnreadSources). Nor is
// core.ignorecase: patterns match case-sensitively, so where git folds case
// (`*.GO` matching a.go, a later `A.GO -linguist-generated` overriding
// `a.go linguist-generated`) both undecided and a class from an attribute
// are stated without case folding.

import (
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
)

// The fileclass classes and read value (D1). unknown is a read status, not
// a class: it is carried in FileClass.Unknown.
const (
	ClassTest      = "test"
	ClassGenerated = "generated"
	ClassVendored  = "vendored"
	ClassUndecided = "undecided"
)

// FileClassUnreadSources names the attribute sources and settings the fact
// never reads: undecided, and a class from an attribute, hold only as if
// none of them applied (core.ignorecase: case folding was not applied).
var FileClassUnreadSources = []string{".git/info/attributes", "core.attributesFile", "core.ignorecase", "global attributes file"}

// Read bounds. A Go head is read to its package clause within goHeadLimit;
// an attribute file over attrFileLimit reads unknown.
const (
	goHeadLimit   = 64 << 10
	attrFileLimit = 1 << 20
)

// FileClassMatch is one exact rule's verdict on a file.
type FileClassMatch struct {
	Rule  string `json:"rule"`  // E1 .. E5
	Class string `json:"class"` // test, generated or vendored
}

// FileClass is the fileclass fact for one file (E7, E8).
type FileClass struct {
	// Matches lists every rule that decided a class, in rule order.
	Matches []FileClassMatch `json:"matches,omitempty"`
	// Negations lists explicit attribute negations (-linguist-generated,
	// linguist-vendored=false): not a class, listed beside any match of
	// the same class as a conflict.
	Negations []FileClassMatch `json:"negations,omitempty"`
	// Primary is the first matched class in the order E2, E3, E1, E4, E5;
	// undecided when no rule matched and every read completed. It is empty
	// when a rule ahead of the first matched rule in that order read
	// unknown (that rule could outrank the match), and when no rule matched
	// and a read failed; Unknown says why.
	Primary string `json:"primary,omitempty"`
	// Conflict is set when the matches name more than one class, or a
	// negation names a matched class.
	Conflict bool `json:"conflict,omitempty"`
	// ConflictUnknown is set when Conflict is false and a rule read
	// unknown: that rule could add a class or a negation, so the absence
	// of a conflict is not stated.
	ConflictUnknown bool `json:"conflict_unknown,omitempty"`
	// Unknown lists each failed read with its rule and reason.
	Unknown []string `json:"unknown,omitempty"`
}

// FileClassTree is the bounded read view the rules use. Head returns at
// most limit bytes from the start of the regular file rel and whether the
// file holds more; a missing file returns an error wrapping fs.ErrNotExist.
// It must never resolve outside the tree root.
type FileClassTree interface {
	Head(rel string, limit int) (data []byte, more bool, err error)
}

// RootTree reads through an os.Root, which refuses any name or symlink that
// resolves outside the root. Head refuses a non-regular file (a symlink,
// a device, a directory) itself.
func RootTree(root *os.Root) FileClassTree { return rootTree{root} }

type rootTree struct{ r *os.Root }

func (t rootTree) Head(rel string, limit int) ([]byte, bool, error) {
	fi, err := t.r.Lstat(rel)
	if err != nil {
		return nil, false, err
	}
	if !fi.Mode().IsRegular() {
		return nil, false, errors.New("not a regular file")
	}
	f, err := t.r.Open(rel)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, false, err
	}
	if len(buf) > limit {
		return buf[:limit], true, nil
	}
	return buf, false, nil
}

// attrRule is one admitted linguist line of one .gitattributes file.
type attrRule struct {
	literal string // exact base name, or
	ext     string // "*.ext" suffix (".ext")
	attr    string // linguist-generated or linguist-vendored
	state   string // attrSet, attrUnset, attrUnspecified or attrValue
	value   string // the text after '=' when state is attrValue
}

// Attribute states, kept apart from the value text the way git keeps them:
// `name=unset` is a value, not the unset state.
const (
	attrSet         = "set"
	attrUnset       = "unset"
	attrUnspecified = "unspecified"
	attrValue       = "value"
)

// attrSource is one in-tree .gitattributes file.
type attrSource struct {
	dir     string // "" at the root
	rules   []attrRule
	unknown string // why the source cannot be read exactly
}

// FileClasser answers the fileclass fact over one tree.
type FileClasser struct {
	tree          FileClassTree
	sources       map[string]*attrSource // by directory
	macro         bool
	ignored       int
	goVendorRoot  bool
	attrReadError bool
}

// NewFileClasser reads every in-tree .gitattributes file among paths (the
// tree's slash-separated, root-relative file paths) under E6.
func NewFileClasser(tree FileClassTree, paths []string) *FileClasser {
	c := &FileClasser{tree: tree, sources: map[string]*attrSource{}}
	have := map[string]bool{}
	var attrs []string
	for _, p := range paths {
		p = strings.TrimPrefix(p, "./")
		have[p] = true
		if path.Base(p) == ".gitattributes" {
			attrs = append(attrs, p)
		}
	}
	sort.Strings(attrs)
	c.goVendorRoot = have["go.mod"] && have["vendor/modules.txt"]
	for _, a := range attrs {
		dir := path.Dir(a)
		if dir == "." {
			dir = ""
		}
		src := &attrSource{dir: dir}
		c.sources[dir] = src
		data, more, err := tree.Head(a, attrFileLimit)
		switch {
		case err != nil:
			src.unknown = fmt.Sprintf("%s: read failed: %v", a, err)
			continue
		case more:
			src.unknown = fmt.Sprintf("%s: over the %d byte bound", a, attrFileLimit)
			continue
		}
		macro, ignored, why := parseAttributes(data, src)
		c.macro = c.macro || macro
		c.ignored += ignored
		if why != "" {
			src.unknown = a + ": " + why
		}
	}
	return c
}

// IgnoredAttributeLines is the number of attribute lines E6 ignored: lines
// that name neither linguist-generated nor linguist-vendored, and lines git
// drops for a token with an invalid attribute name.
func (c *FileClasser) IgnoredAttributeLines() int { return c.ignored }

// MacroLine reports whether any in-tree .gitattributes file holds an
// [attr] macro line, which makes every attribute source unknown (E6).
func (c *FileClasser) MacroLine() bool { return c.macro }

var admittedExt = regexp.MustCompile(`^\*\.[A-Za-z0-9_-]+$`)

// parseAttributes reads one .gitattributes body under E6, splitting it the
// way git's read_attr_from_file and parse_attr_line do: a UTF-8 BOM on the
// first line is dropped, a line ends at its first NUL byte, a line of
// attrLineLimit bytes or more is dropped, and a pattern opening with '"' is
// C-unquoted with the attribute tokens starting right after the closing
// quote. A line holding a token with an invalid attribute name is dropped
// whole, as git drops it, and counted ignored. Only lines naming
// linguist-generated or linguist-vendored (set, unset, negated or valued)
// are read. Such a line is admitted when its pattern is unquoted, has no /
// and is a literal base name or *.ext; any other pattern makes the source
// unknown.
func parseAttributes(data []byte, src *attrSource) (macro bool, ignored int, unknown string) {
	lines := bytes.Split(data, []byte("\n"))
	for n, raw := range lines {
		line := string(raw)
		if n == 0 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		if i := strings.IndexByte(line, 0); i >= 0 {
			line = line[:i]
		} else if n < len(lines)-1 {
			// strbuf_getline drops the CR of a CRLF line ending.
			line = strings.TrimSuffix(line, "\r")
		}
		cp := strings.TrimLeft(line, attrBlank)
		if cp == "" || cp[0] == '#' {
			continue
		}
		if len(line) >= attrLineLimit {
			ignored++
			continue
		}
		pat, states, quoted := cp, "", false
		if cp[0] == '"' {
			if u, rest, ok := unquoteC(cp); ok {
				pat, states, quoted = u, rest, true
			}
		}
		if !quoted {
			i := strings.IndexAny(cp, attrBlank)
			if i < 0 {
				i = len(cp)
			}
			pat, states = cp[:i], cp[i:]
		}
		if len(pat) > len("[attr]") && strings.HasPrefix(pat, "[attr]") {
			macro = true
			continue
		}
		var lings []attrRule
		valid := true
		for _, f := range strings.FieldsFunc(states, func(r rune) bool { return strings.ContainsRune(attrBlank, r) }) {
			if !attrTokenValid(f) {
				valid = false
				break
			}
			if r, ok := linguistAttr(f); ok {
				lings = append(lings, r)
			}
		}
		if !valid || len(lings) == 0 {
			// git's parse_attr_line drops the whole line when any token
			// names an invalid attribute: its linguist tokens never apply,
			// and its pattern is never read.
			ignored++
			continue
		}
		var lit, ext string
		switch {
		case quoted:
		case admittedExt.MatchString(pat):
			ext = pat[1:]
		case !strings.ContainsAny(pat, `/*?[\"!`):
			lit = pat
		}
		if lit == "" && ext == "" {
			if unknown == "" {
				form := "pattern"
				if quoted {
					form = "quoted pattern"
				}
				unknown = fmt.Sprintf("%s %q is outside the admitted grammar", form, pat)
			}
			continue
		}
		for _, r := range lings {
			r.literal, r.ext = lit, ext
			src.rules = append(src.rules, r)
		}
	}
	return macro, ignored, unknown
}

// attrBlank is git's attribute-line separator set; attrLineLimit is its
// ATTR_MAX_LINE_LENGTH: a line that long or longer is ignored.
const (
	attrBlank     = " \t\r\n"
	attrLineLimit = 2048
)

// unquoteC is git's unquote_c_style: s opens with '"'; it returns the
// unquoted text and what follows the closing quote, or ok false when the
// quoting is malformed (git then reads the pattern unquoted).
func unquoteC(s string) (text, rest string, ok bool) {
	var b strings.Builder
	for i := 1; i < len(s); {
		switch c := s[i]; c {
		case '"':
			return b.String(), s[i+1:], true
		case '\\':
			if i+1 >= len(s) {
				return "", "", false
			}
			e := s[i+1]
			i += 2
			switch e {
			case 'a':
				b.WriteByte('\a')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'v':
				b.WriteByte('\v')
			case '\\', '"':
				b.WriteByte(e)
			case '0', '1', '2', '3':
				if i+1 >= len(s) || s[i] < '0' || s[i] > '7' || s[i+1] < '0' || s[i+1] > '7' {
					return "", "", false
				}
				b.WriteByte((e-'0')<<6 | (s[i]-'0')<<3 | (s[i+1] - '0'))
				i += 2
			default:
				return "", "", false
			}
		default:
			b.WriteByte(c)
			i++
		}
	}
	return "", "", false
}

// attrTokenValid reports whether git's parse_attr accepts tok's attribute
// name: the text after one leading '-' or '!' and before the first '='.
// The name is invalid when it is empty, starts with '-', holds a character
// outside A-Z a-z 0-9 - . _, or starts with builtin_ (attr_name_valid and
// attr_name_reserved).
func attrTokenValid(tok string) bool {
	if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "!") {
		tok = tok[1:]
	}
	if i := strings.IndexByte(tok, '='); i >= 0 {
		tok = tok[:i]
	}
	if tok == "" || tok[0] == '-' || strings.HasPrefix(tok, "builtin_") {
		return false
	}
	for i := 0; i < len(tok); i++ {
		ch := tok[i]
		if !(ch == '-' || ch == '.' || ch == '_' || ('0' <= ch && ch <= '9') || ('a' <= ch && ch <= 'z') || ('A' <= ch && ch <= 'Z')) {
			return false
		}
	}
	return true
}

// linguistAttr parses one attribute token naming linguist-generated or
// linguist-vendored the way git's parse_attr does: the name ends at the
// first '='; a leading '-' means unset and a leading '!' unspecified,
// whatever value follows; otherwise name=value carries a value and a bare
// name means set. The caller has already dropped any line holding a token
// attrTokenValid refuses, as git's parse_attr_line does.
func linguistAttr(tok string) (attrRule, bool) {
	state, value := attrSet, ""
	switch {
	case strings.HasPrefix(tok, "-"):
		state, tok = attrUnset, tok[1:]
	case strings.HasPrefix(tok, "!"):
		state, tok = attrUnspecified, tok[1:]
	}
	name := tok
	if i := strings.IndexByte(tok, '='); i >= 0 {
		name = tok[:i]
		if state == attrSet {
			state, value = attrValue, tok[i+1:]
		}
	}
	if name != "linguist-generated" && name != "linguist-vendored" {
		return attrRule{}, false
	}
	return attrRule{attr: name, state: state, value: value}, true
}

// attribute resolves one linguist attribute for rel the way git does for
// the admitted grammar: deeper files override shallower ones, later lines
// override earlier ones. It returns the final state (attrUnspecified when
// no line names attr) with its value, or an unknown reason.
func (c *FileClasser) attribute(rel, attr string) (state, value, unknown string) {
	dirs := []string{""}
	for i := 0; i < len(rel); i++ {
		if rel[i] == '/' {
			dirs = append(dirs, rel[:i])
		}
	}
	base := path.Base(rel)
	state = attrUnspecified
	for _, d := range dirs {
		src := c.sources[d]
		if src == nil {
			continue
		}
		if src.unknown != "" {
			return "", "", src.unknown
		}
		for _, r := range src.rules {
			if r.attr != attr {
				continue
			}
			if (r.literal != "" && r.literal == base) || (r.ext != "" && strings.HasSuffix(base, r.ext)) {
				state, value = r.state, r.value
			}
		}
	}
	return state, value, ""
}

var goGeneratedLine = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// goGenerated applies E1 to the head of a .go file: the `//` comments
// before its package clause, read with go/parser, so block comments never
// match. A parse error before the clause, or no clause in the first
// goHeadLimit bytes, is unknown.
func goGenerated(head []byte, more bool) (bool, string) {
	f, err := parser.ParseFile(token.NewFileSet(), "", head, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil || f == nil || !f.Package.IsValid() {
		if more {
			return false, fmt.Sprintf("no package clause in the first %d bytes", goHeadLimit)
		}
		return false, "parse error before the package clause"
	}
	for _, g := range f.Comments {
		for _, cm := range g.List {
			if cm.Pos() > f.Package {
				return false, ""
			}
			if strings.HasPrefix(cm.Text, "//") && goGeneratedLine.MatchString(cm.Text) {
				return true, ""
			}
		}
	}
	return false, ""
}

// GoGenerated applies E1 to src, the content of a .go file or at least its
// first 64 KiB. unknown is the reason when the head did not parse to its
// package clause; generated is then false.
func GoGenerated(src []byte) (generated bool, unknown string) {
	head, more := src, false
	if len(head) > goHeadLimit {
		head, more = head[:goHeadLimit], true
	}
	return goGenerated(head, more)
}

// goTestName applies E5 to a root-relative path.
func goTestName(rel string) bool {
	base := path.Base(rel)
	if !strings.HasSuffix(base, "_test.go") || strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".") {
		return false
	}
	for _, s := range dirSegments(rel) {
		if s == "testdata" {
			return false
		}
	}
	return true
}

// Classify returns the fileclass fact for the root-relative file rel.
func (c *FileClasser) Classify(rel string) FileClass {
	rel = strings.TrimPrefix(rel, "./")
	var fc FileClass
	isGo := strings.HasSuffix(rel, ".go")
	var e1, e2, e3, e4, e5 bool
	unread := map[string]bool{} // rules that read unknown
	if isGo {
		head, more, err := c.tree.Head(rel, goHeadLimit)
		if err != nil {
			unread["E1"] = true
			fc.Unknown = append(fc.Unknown, fmt.Sprintf("E1: read failed: %v", err))
		} else if gen, why := goGenerated(head, more); why != "" {
			unread["E1"] = true
			fc.Unknown = append(fc.Unknown, "E1: "+why)
		} else {
			e1 = gen
		}
	}
	for _, a := range []struct {
		attr, rule, class string
		hit               *bool
	}{
		{"linguist-generated", "E2", ClassGenerated, &e2},
		{"linguist-vendored", "E3", ClassVendored, &e3},
	} {
		if c.macro {
			unread[a.rule] = true
			fc.Unknown = append(fc.Unknown, a.rule+": an [attr] macro line is in the tree")
			continue
		}
		state, value, why := c.attribute(rel, a.attr)
		switch {
		case why != "":
			unread[a.rule] = true
			fc.Unknown = append(fc.Unknown, a.rule+": "+why)
		case state == attrSet || (state == attrValue && value == "true"):
			*a.hit = true
		case state == attrUnset || (state == attrValue && value == "false"):
			fc.Negations = append(fc.Negations, FileClassMatch{Rule: a.rule, Class: a.class})
		case state == attrValue:
			unread[a.rule] = true
			fc.Unknown = append(fc.Unknown, fmt.Sprintf("%s: %s=%q is neither true nor false", a.rule, a.attr, value))
		}
	}
	if c.goVendorRoot && strings.HasPrefix(rel, "vendor/") {
		// E4 takes every regular file go mod vendor may have copied
		// (sources, .s, LICENSE), not only .go files; a name that is not a
		// regular file inside the root reads unknown.
		if _, _, err := c.tree.Head(rel, 0); err != nil {
			unread["E4"] = true
			fc.Unknown = append(fc.Unknown, fmt.Sprintf("E4: read failed: %v", err))
		} else {
			e4 = true
		}
	}
	e5 = goTestName(rel)
	for _, m := range []struct {
		hit   bool
		rule  string
		class string
	}{
		{e1, "E1", ClassGenerated}, {e2, "E2", ClassGenerated}, {e3, "E3", ClassVendored},
		{e4, "E4", ClassVendored}, {e5, "E5", ClassTest},
	} {
		if m.hit {
			fc.Matches = append(fc.Matches, FileClassMatch{Rule: m.rule, Class: m.class})
		}
	}
	// Primary: the first matched rule in precedence order, withheld when a
	// rule ahead of it read unknown.
primary:
	for _, r := range []string{"E2", "E3", "E1", "E4", "E5"} {
		if unread[r] {
			break
		}
		for _, m := range fc.Matches {
			if m.Rule == r {
				fc.Primary = m.Class
				break primary
			}
		}
	}
	classes := map[string]bool{}
	for _, m := range fc.Matches {
		classes[m.Class] = true
	}
	fc.Conflict = len(classes) > 1
	for _, n := range fc.Negations {
		if classes[n.Class] {
			fc.Conflict = true
		}
	}
	fc.ConflictUnknown = !fc.Conflict && len(unread) > 0
	if fc.Primary == "" && len(fc.Unknown) == 0 {
		fc.Primary = ClassUndecided
	}
	return fc
}
