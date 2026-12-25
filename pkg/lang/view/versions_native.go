package view

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"slices"
	"strings"
)

const (
	composerPart = versionPart + `(@[A-Za-z]+)?`
	rubyPart     = `[\^~<>=!]*\s*[0-9]+(\.[0-9A-Za-z]+)*(-[0-9A-Za-z.]+)?`
)

var (
	composerLiteral = regexp.MustCompile(`^` + composerPart + `(\s*(\|\|?|,|-|\s)\s*` + composerPart + `)*$`)
	rubyLiteral     = regexp.MustCompile(`^` + rubyPart + `$`)
	rubyFileLiteral = regexp.MustCompile(`^((j|truffle|m)?ruby(\+graalvm)?-)?[0-9]+(\.[0-9A-Za-z]+)*(-[0-9A-Za-z.]+)?$`)
	monikerLiteral  = regexp.MustCompile(`(?i)^(net|netstandard|netcoreapp|netcore|netmf|uap|sl|wp|wpa|win|monoandroid|monotouch|xamarin\.?(ios|mac|tvos|watchos))[0-9]+(\.[0-9]+)*(-[a-z]+([0-9]+(\.[0-9]+)*)?)?$`)
	langLiteral     = regexp.MustCompile(`(?i)^(latest|latestmajor|preview|default|[0-9]+(\.[0-9]+)?)$`)
)

// msbuild reads the framework and language properties of a project file. A
// property under a condition is named and not read.
func (r *versionRead) msbuild() {
	type element struct {
		name        string
		conditional bool
	}
	dec := xml.NewDecoder(bytes.NewReader(r.file.Src))
	stack := []element{}
	imports := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			r.out = nil
			r.gap("", "parse-error", 0, 0)
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			e := element{name: t.Name.Local}
			// A Target runs during a build, and Otherwise when no When holds.
			e.conditional = e.name == "When" || e.name == "Otherwise" || e.name == "Target" ||
				len(stack) > 0 && stack[len(stack)-1].conditional ||
				slices.ContainsFunc(t.Attr, func(a xml.Attr) bool { return a.Name.Local == "Condition" })
			imports = imports || e.name == "Import"
			stack = append(stack, e)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) < 2 || stack[len(stack)-2].name != "PropertyGroup" || len(bytes.TrimSpace(t)) == 0 {
				continue
			}
			property := stack[len(stack)-1]
			shape := monikerLiteral
			switch property.name {
			case "TargetFramework", "TargetFrameworks":
			case "TargetFrameworkVersion":
				shape = versionLiteral
			case "LangVersion":
				shape = langLiteral
			default:
				continue
			}
			end := int(dec.InputOffset())
			// Entities and line endings are decoded, so look for the text from
			// where the raw run of characters starts.
			at := bytes.LastIndexByte(r.file.Src[:end], '>') + 1
			parts := []string{string(t)}
			if property.name == "TargetFrameworks" {
				parts = strings.Split(string(t), ";")
			}
			for _, part := range parts {
				value := strings.TrimSpace(part)
				if value == "" {
					continue
				}
				i := bytes.Index(r.file.Src[at:end], []byte(value))
				if i < 0 {
					r.gap(property.name, "unread-form", 0, 0)
					continue
				}
				start := at + i
				at = start + len(value)
				if property.conditional {
					r.gap(property.name, "conditional", start, at)
					continue
				}
				r.add(property.name, value, shape, start, at)
			}
		}
	}
	// An imported file may declare what this one does not.
	if imports && len(r.out) == 0 {
		r.gap("", "inherited-config", 0, 0)
	}
}

var (
	rubyOpens    = regexp.MustCompile(`^\s*(if|unless|case|while|until|for|begin|def|class|module)\b|=\s*(if|unless|case|begin)\b|\bdo(\s*\|[^|]*\|)?\s*$`)
	rubyCloses   = regexp.MustCompile(`(^|;)\s*end\b`)
	rubyHeredoc  = regexp.MustCompile(`<<[-~]?["']?([A-Z_][A-Z0-9_]*)`)
	gemspecKey   = regexp.MustCompile(`\.(required_ruby_version)\s*=($|[^=~])`)
	gemfileKey   = regexp.MustCompile(`^\s*(ruby)(\s+|\s*\()["':A-Za-z_\[]`)
	rubyModifier = regexp.MustCompile(`\s(if|unless)\s|\?\s`)
	rubyString   = regexp.MustCompile(`^\s*(?:"([^"\\]*)"|'([^'\\]*)')(?:\.freeze)?\s*`)
)

// ruby reads the required_ruby_version of a gemspec and the ruby line of a
// Gemfile from their text. Neither file is run.
func (r *versionRead) ruby() {
	gemfile := strings.HasSuffix(r.file.Path, "Gemfile")
	key := gemspecKey
	if gemfile {
		key = gemfileKey
	}
	// blocks holds, for each open block, whether it may not run.
	blocks := []bool{}
	heredoc, comment := "", false
	at := 0
	for _, line := range strings.SplitAfter(string(r.file.Src), "\n") {
		start := at
		at += len(line)
		switch trimmed := strings.TrimSpace(line); {
		case heredoc != "":
			if trimmed == heredoc {
				heredoc = ""
			}
			continue
		case comment:
			comment = !strings.HasPrefix(line, "=end")
			continue
		case strings.HasPrefix(line, "=begin"):
			comment = true
			continue
		case trimmed == "__END__":
			return
		}
		code := strings.TrimRight(beforeHash(line), " \t\r\n")
		if m := key.FindStringSubmatchIndex(code); m != nil {
			name := code[m[2]:m[3]]
			from := m[3]
			if !gemfile {
				from += strings.IndexByte(code[from:], '=') + 1
			}
			switch {
			case slices.Contains(blocks, true) || rubyModifier.MatchString(code):
				r.gap(name, "conditional", start+m[2], start+m[3])
			default:
				r.rubyValues(name, code[from:], start+from, gemfile)
			}
		}
		if h := rubyHeredoc.FindStringSubmatch(code); h != nil {
			heredoc = h[1]
		}
		opens := rubyOpens.FindString(code)
		closes := len(rubyCloses.FindAllString(code, -1))
		if opens != "" && closes == 0 {
			// The block of Gem::Specification.new always runs.
			blocks = append(blocks, !strings.Contains(code, "Gem::Specification.new"))
		} else if opens == "" {
			blocks = blocks[:max(0, len(blocks)-closes)]
		}
	}
}

// rubyValues reads the literal strings of one requirement written on one line:
// strings, an array of them, or Gem::Requirement.new of either. A Gemfile ruby
// line may end in named options.
func (r *versionRead) rubyValues(key, text string, base int, gemfile bool) {
	at := len(text) - len(strings.TrimLeft(text, " \t"))
	take := func(prefix string) bool {
		rest := strings.TrimLeft(text[at:], " \t")
		if !strings.HasPrefix(rest, prefix) {
			return false
		}
		at = len(text) - len(rest) + len(prefix)
		return true
	}
	paren := gemfile && take("(")
	wrapped := !gemfile && take("Gem::Requirement.new(")
	array := !gemfile && take("[")
	found := [][2]int{}
	for {
		m := rubyString.FindStringSubmatchIndex(text[at:])
		if m == nil {
			break
		}
		g := 2
		if m[g] < 0 {
			g = 4
		}
		found = append(found, [2]int{at + m[g], at + m[g+1]})
		at += m[1]
		if !take(",") {
			break
		}
	}
	ok := len(found) > 0 && (!array || take("]")) && (!wrapped || take(")")) && (!paren || take(")") || gemfile)
	rest := strings.TrimSpace(text[at:])
	// After a comma a Gemfile line goes on with engine: and patchlevel: options.
	options := gemfile && len(found) > 0 && strings.HasSuffix(strings.TrimSpace(text[:at]), ",") &&
		(strings.HasPrefix(rest, "engine") || strings.HasPrefix(rest, "patchlevel") || strings.HasPrefix(rest, ":"))
	if !ok || rest != "" && !options {
		r.gap(key, "not-a-version-literal", base, base+len(text))
		return
	}
	for _, span := range found {
		r.add(key, text[span[0]:span[1]], rubyLiteral, base+span[0], base+span[1])
	}
}

type cmakeArg struct {
	text       string
	start, end int
}

// cmakeCommands splits src into commands and their arguments. It reports false
// when a command, a quote or a bracket is left open.
func cmakeCommands(src []byte, visit func(name string, args []cmakeArg)) bool {
	// bracket returns the length of the [=[ ]=] text at i and of its opener,
	// zero when none opens there and -1 when it is left open.
	bracket := func(i int) (int, int) {
		j := i + 1
		for j < len(src) && src[j] == '=' {
			j++
		}
		if i >= len(src) || src[i] != '[' || j >= len(src) || src[j] != '[' {
			return 0, 0
		}
		open := j + 1 - i
		n := bytes.Index(src[j+1:], []byte("]"+string(src[i+1:j])+"]"))
		if n < 0 {
			return -1, open
		}
		return open*2 + n, open
	}
	name, depth := "", 0
	args := []cmakeArg{}
	for i := 0; i < len(src); {
		switch c := src[i]; {
		case c == '#':
			n, _ := bracket(i + 1)
			if n < 0 {
				return false
			}
			if n > 0 {
				i += n + 1
			} else if end := bytes.IndexByte(src[i:], '\n'); end >= 0 {
				i += end
			} else {
				i = len(src)
			}
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ';':
			i++
		case c == '(':
			depth++
			i++
		case c == ')':
			if depth--; depth < 0 {
				return false
			}
			if depth == 0 {
				visit(strings.ToLower(name), args)
				name, args = "", args[:0]
			}
			i++
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) {
				return false
			}
			if depth > 0 {
				args = append(args, cmakeArg{string(src[i+1 : j]), i + 1, j})
			}
			i = j + 1
		default:
			if n, open := bracket(i); n < 0 {
				return false
			} else if n > 0 {
				args = append(args, cmakeArg{string(src[i+open : i+n-open]), i + open, i + n - open})
				i += n
				continue
			}
			j := i
			for j < len(src) && !strings.ContainsRune(" \t\r\n;()#\"", rune(src[j])) {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j, len(src))
			if depth > 0 {
				args = append(args, cmakeArg{string(src[i:j]), i, j})
			} else {
				name = string(src[i:j])
			}
			i = j
		}
	}
	return depth == 0
}

var cmakeFeature = regexp.MustCompile(`\b(c|cxx)_std_([0-9]+\b|\$\{)`)

// cmake reads the C and C++ standard settings of a CMake file. A setting inside
// a condition, a loop, a function or a generator expression is not read.
func (r *versionRead) cmake() {
	depth := 0
	add := func(dialects []string, key, value string, conditional bool, start, end int) {
		r.dialects = dialects
		if conditional {
			r.gap(key, "conditional", start, end)
			return
		}
		r.add(key, value, versionLiteral, start, end)
	}
	whole := cmakeCommands(r.file.Src, func(name string, args []cmakeArg) {
		switch name {
		case "if", "foreach", "while", "function", "macro":
			depth++
		case "endif", "endforeach", "endwhile", "endfunction", "endmacro":
			depth = max(0, depth-1)
		case "set":
			if len(args) < 2 {
				return
			}
			dialects := map[string][]string{"CMAKE_C_STANDARD": cDialects, "CMAKE_CXX_STANDARD": cppDialects}[args[0].text]
			if dialects != nil {
				add(dialects, args[0].text, args[1].text, depth > 0, args[1].start, args[1].end)
			}
		case "target_compile_features":
			for _, arg := range args {
				for _, m := range cmakeFeature.FindAllStringSubmatchIndex(arg.text, -1) {
					language, dialects := arg.text[m[2]:m[3]], cDialects
					if language == "cxx" {
						dialects = cppDialects
					}
					add(dialects, language+"_std", arg.text[m[4]:m[5]], depth > 0 || strings.Contains(arg.text, "$<"),
						arg.start+m[4], arg.start+m[5])
				}
			}
		case "set_target_properties", "set_property":
			for _, arg := range args {
				dialects := map[string][]string{"C_STANDARD": cDialects, "CXX_STANDARD": cppDialects}[arg.text]
				if dialects != nil {
					r.dialects = dialects
					r.gap(arg.text, "unread-form", arg.start, arg.end)
				}
			}
		}
	})
	r.dialects = cmakeDialects
	if !whole {
		r.out = nil
		r.gap("", "parse-error", 0, 0)
	}
}
