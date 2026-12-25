package extractor

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// dockerfileInstructions reads every instruction. It returns false where the scan failed, so the list is not whole.
func dockerfileInstructions(src []byte) ([]DockerInstruction, bool) {
	var out []DockerInstruction
	p := NewDockerParser(src)
	for p.Next() {
		out = append(out, p.Instruction)
	}
	return out, p.Failed == 0
}

// dockerDeclarable is a name this pass writes. Anything else may be a piece of a value.
var dockerDeclarable = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9.-]*$`)

var dockerUnquote = strings.NewReplacer(`"`, "", `'`, "")

// dockerDeclaredNames returns the names an ARG or ENV instruction declares, in order. It returns false where a
// word cannot be told from a value: BuildKit rejects the instruction, or a default was split at its space.
func dockerDeclaredNames(in DockerInstruction) ([]string, bool) {
	words, ok := dockerVariableWords(in)
	names := make([]string, 0, len(words))
	for _, word := range words {
		written, _, assigned := strings.Cut(word, "=")
		name := dockerUnquote.Replace(written)
		if !dockerDeclarable.MatchString(name) || in.Name == "ENV" && !assigned ||
			in.Name == "ARG" && strings.Count(word, "{") != strings.Count(word, "}") {
			return nil, false
		}
		names = append(names, name)
	}
	return names, ok
}

// nameDockerVariables leaves one symbol for each name an ARG or ENV instruction declares, on the line its word
// starts on, or on the instruction's lines for an ARG with one name. The grammar loses names after text it cannot read and past the first name of an ARG, so the
// instruction scanner decides which there are. An ARG or ENV under ONBUILD declares nothing in this build. It
// returns false where an instruction's names cannot be read. A failed scan leaves the symbols as the grammar read
// them, and the fact reader marks that read incomplete.
func nameDockerVariables(service, path string, src []byte, nodes []core.SymbolNode) ([]core.SymbolNode, bool) {
	instructions, whole := dockerfileInstructions(src)
	if !whole {
		return nodes, true
	}
	out := slices.DeleteFunc(slices.Clone(nodes), func(n core.SymbolNode) bool {
		return n.Kind == "DockerfileArg" || n.Kind == "DockerfileEnv"
	})
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	kinds := map[string]core.SourceKind{"ARG": "DockerfileArg", "ENV": "DockerfileEnv"}
	read := true
	for _, in := range instructions {
		kind, declaring := kinds[in.Name]
		if !declaring {
			continue
		}
		names, ok := dockerDeclaredNames(in)
		if !ok {
			read = false
			continue
		}
		starts := dockerWordLines(lines, in)
		for index, name := range names {
			line := in.Line
			if index < len(starts) {
				line = starts[index]
			}
			end := line
			// An ARG with one name is its whole instruction. Several names have only their own lines.
			if in.Name == "ARG" && len(names) == 1 {
				line, end = in.Line, in.EndLine
			}
			out = append(out, core.SymbolNode{
				Service: service, FilePath: path, Package: pkgFromPath(path), Name: name, Kind: kind,
				Line: line, EndLine: end, Tier: core.TierVerified,
			})
		}
	}
	return out, read
}

// dockerWordLines joins an instruction's lines as the scanner does and returns the line each word after the
// keyword starts on.
func dockerWordLines(lines []string, in DockerInstruction) []int {
	var text strings.Builder
	type part struct{ offset, line int }
	var parts []part
	for line := in.Line; line <= in.EndLine && line <= len(lines); line++ {
		raw := lines[line-1]
		if line == in.Line {
			raw = strings.TrimLeftFunc(strings.TrimPrefix(raw, "\ufeff"), unicode.IsSpace)
		} else if trimmed := strings.TrimSpace(raw); trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		joined, _ := dockerContinuation(raw, in.Escape)
		parts = append(parts, part{text.Len(), line})
		text.WriteString(joined)
	}
	all := strings.TrimRightFunc(text.String(), unicode.IsSpace)
	keyword := strings.IndexFunc(all, unicode.IsSpace)
	if keyword < 0 {
		return nil
	}
	var out []int
	for tail := strings.TrimLeftFunc(all[keyword:], unicode.IsSpace); tail != ""; {
		offset := len(all) - len(tail)
		_, rest, ok := takeDockerWord(tail, in.Escape, true)
		if !ok {
			break
		}
		line := in.Line
		for _, p := range parts {
			if p.offset <= offset {
				line = p.line
			}
		}
		out = append(out, line)
		tail = strings.TrimLeftFunc(rest, unicode.IsSpace)
	}
	return out
}
