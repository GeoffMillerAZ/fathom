package extractor

import (
	"bufio"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// DockerInstruction is one logical instruction, with builder flags parsed and body bytes omitted.
type DockerInstruction struct {
	Name, Args string
	Line       int
	EndLine    int // the last line of the instruction, heredoc bodies left out
	Escape     byte
	Flags      []DockerFlag
	Heredocs   []DockerInlineFile
}

// DockerFlag is one instruction option and its value.
type DockerFlag struct {
	Key, Value string
}

type dockerParser struct {
	scanner      *bufio.Scanner
	Instruction  DockerInstruction
	Line, Failed int
	Escape       byte
	directives   map[string]bool
	Frontend     string
	FrontendLine int
}

// NewDockerParser scans a Dockerfile for the dependency and semantic readers.
func NewDockerParser(src []byte) *dockerParser {
	scanner := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(src), "\ufeff")))
	return &dockerParser{scanner: scanner, Escape: '\\', directives: make(map[string]bool)}
}

func (p *dockerParser) scan() bool {
	if p.scanner.Scan() {
		p.Line++
		return true
	}
	if p.scanner.Err() != nil {
		p.Failed = p.Line + 1
	}
	return false
}

// Next advances to the next instruction. Failed records the line of a scanner failure.
func (p *dockerParser) Next() bool {
	for p.Failed == 0 && p.scan() {
		raw := strings.TrimLeftFunc(p.scanner.Text(), unicode.IsSpace)
		if p.directives != nil && p.directive(raw) {
			continue
		}
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		start := p.Line
		var text strings.Builder
		for {
			part, continued := dockerContinuation(raw, p.Escape)
			text.WriteString(part)
			if !continued {
				break
			}
			for {
				if !p.scan() {
					if p.Failed != 0 {
						return false
					}
					raw = "" // the file ends inside a continued line, which BuildKit reads as it stands
					break
				}
				raw = p.scanner.Text()
				trimmed := strings.TrimSpace(raw)
				if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
					break
				}
			}
		}
		in, ok := splitDockerInstruction(text.String(), start, p.Escape)
		in.EndLine = p.Line
		if !ok || !p.heredocs(&in) {
			p.Failed = start
			return false
		}
		p.Instruction = in
		return true
	}
	return false
}

func dockerContinuation(line string, escape byte) (string, bool) {
	end := strings.TrimRight(line, " \t")
	if len(end) == 0 || end[len(end)-1] != escape || len(end) > 1 && end[len(end)-2] == escape {
		return line, false
	}
	return end[:len(end)-1], true
}

func (p *dockerParser) directive(line string) bool {
	key, value, ok := strings.Cut(strings.TrimPrefix(line, "#"), "=")
	key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
	if !ok || !strings.HasPrefix(line, "#") || value == "" || key != "escape" && key != "syntax" && key != "check" {
		p.directives = nil
		return false
	}
	if p.directives[key] {
		p.Failed = p.Line
		return true
	}
	p.directives[key] = true
	switch key {
	case "escape":
		if value != "\\" && value != "`" {
			p.Failed = p.Line
		} else {
			p.Escape = value[0]
		}
	case "syntax":
		p.Frontend, p.FrontendLine = strings.Fields(value)[0], p.Line
	}
	return true
}

func splitDockerInstruction(text string, line int, escape byte) (DockerInstruction, bool) {
	rest := strings.TrimSpace(text)
	i := strings.IndexFunc(rest, unicode.IsSpace)
	if i < 0 {
		return DockerInstruction{Name: strings.ToUpper(rest), Line: line, Escape: escape}, true
	}
	in := DockerInstruction{Name: strings.ToUpper(rest[:i]), Line: line, Escape: escape}
	rest = strings.TrimSpace(rest[i:])
	for strings.HasPrefix(rest, "--") {
		word, tail, ok := takeDockerWord(rest, escape, false)
		if !ok {
			return in, false
		}
		rest = strings.TrimSpace(tail)
		if word == "--" {
			break
		}
		key, value, _ := strings.Cut(word[2:], "=")
		in.Flags = append(in.Flags, DockerFlag{key, value})
	}
	in.Args = rest
	return in, true
}

// takeDockerWord handles quoting in builder flags and heredoc markers. It
// keeps quotes when scanning potential heredocs, so a quoted shell string
// containing "<<text" is distinguishable from a heredoc redirect.
func takeDockerWord(text string, escape byte, preserve bool) (word, rest string, ok bool) {
	return takeDockerQuotedWord(text, escape, preserve, preserve)
}

// takeDockerQuotedWord is takeDockerWord with the single-quote rule chosen
// apart from preserve: builder flags escape inside single quotes, while an
// ENV or ARG value follows the BuildKit shell lexer, where single-quoted text
// (a backslash included) is literal.
func takeDockerQuotedWord(text string, escape byte, preserve, singleLiteral bool) (word, rest string, ok bool) {
	var out strings.Builder
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if quote == 0 && (ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n') {
			return out.String(), text[i:], true
		}
		if ch == escape && i+1 < len(text) && (quote != '\'' || !singleLiteral) {
			if preserve {
				out.WriteByte(ch)
			}
			i++
			out.WriteByte(text[i])
			continue
		}
		if ch == quote {
			quote = 0
		} else if quote == 0 && (ch == '\'' || ch == '"') {
			quote = ch
		} else {
			out.WriteByte(ch)
			continue
		}
		if preserve {
			out.WriteByte(ch)
		}
	}
	return out.String(), "", quote == 0
}

// DockerCopyWords reads the copy operands in shell or JSON-array form.
func DockerCopyWords(args string, escape byte) ([]string, bool) {
	var words []string
	if strings.HasPrefix(args, "[") && json.Valid([]byte(args)) {
		if json.Unmarshal([]byte(args), &words) != nil {
			return nil, false
		}
		// Unmarshal accepts null as a string element. That is not a Docker
		// operand, and an empty source is invalid in either form.
		for _, word := range words {
			if word == "" {
				return nil, false
			}
		}
		return words, true
	}
	for _, word := range strings.Fields(args) {
		if _, heredoc := DockerHeredoc(word); !heredoc {
			var rest string
			var ok bool
			word, rest, ok = takeDockerWord(word, escape, false)
			if !ok || rest != "" || word == "" {
				return nil, false
			}
		}
		words = append(words, word)
	}
	return words, true
}

var dockerHeredocMarker = regexp.MustCompile(`^[0-9]*<<(-?)\s*([^<]+)$`)

// DockerInlineFile records a heredoc's delimiter and body span without its bytes.
type DockerInlineFile struct {
	Name               string
	StartLine, EndLine int
	StripTabs, Expand  bool
}

type dockerHere struct {
	end string
	tab bool
}

// DockerHeredoc recognizes a heredoc operand.
func DockerHeredoc(word string) (dockerHere, bool) {
	match := dockerHeredocMarker.FindStringSubmatch(word)
	if match == nil {
		return dockerHere{}, false
	}
	end, rest, ok := takeDockerWord(match[2], '\\', false)
	return dockerHere{end, match[1] == "-"}, ok && end != "" && rest == ""
}

func (p *dockerParser) heredocs(in *DockerInstruction) bool {
	if !strings.Contains(in.Args, "<<") {
		return true
	}
	owner := in
	if in.Name == "ONBUILD" {
		nested, ok := splitDockerInstruction(in.Args, in.Line, in.Escape)
		if !ok {
			return false
		}
		in = &nested
	}
	switch in.Name {
	case "RUN", "COPY", "ADD":
	default:
		return true
	}
	var words []string
	if strings.HasPrefix(in.Args, "[") && json.Unmarshal([]byte(in.Args), &words) == nil {
		return true
	}
	for tail := in.Args; tail != ""; {
		word, rest, ok := takeDockerWord(strings.TrimSpace(tail), '\\', true)
		if !ok {
			return false
		}
		tail = rest
		doc, found := DockerHeredoc(word)
		if !found {
			continue
		}
		start := p.Line + 1
		terminated := false
		for p.scan() {
			line := p.scanner.Text()
			if doc.tab {
				line = strings.TrimLeft(line, "\t")
			}
			if line == doc.end {
				terminated = true
				break
			}
		}
		if !terminated {
			return false
		}
		owner.Heredocs = append(owner.Heredocs, DockerInlineFile{
			Name: doc.end, StartLine: start, EndLine: p.Line - 1,
			StripTabs: doc.tab, Expand: !strings.ContainsAny(word, "'\"\\"),
		})
	}
	return true
}
