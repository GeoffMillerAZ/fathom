package view

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Dockerfile stages, the build arguments above the first stage and Compose services have no structural
// fingerprint. Delta compares the whole lines of each, comments included and line ends read as LF. No digest and
// no text of those lines reaches the document.

var (
	// deltaBlockMerge matches what takes part of a service's definition from somewhere else. It may match inside
	// a string, which only reads an unchanged service as unknown.
	deltaBlockMerge = regexp.MustCompile(`(^|[\s\[{,:])\*[^\s,\[\]{}]|<<\s*:|\bextends["']?\s*:`)
	// deltaBlockNext matches the lines that may follow a service: a mapping key or a document marker.
	// deltaOneArg matches an ARG instruction that declares one name.
	deltaOneArg       = regexp.MustCompile(`(?i)^\s*ARG\s+[^\s=]+(=("[^"]*"|'[^']*'|[^\s"']*))?\s*$`)
	deltaServicesLine = regexp.MustCompile(`^\s*["']?services["']?\s*:`)
	deltaBlockNext    = regexp.MustCompile(`^\s*("[^"]*"|'[^']*'|[^\s"'#\[\]{}][^:]*):(\s|$)|^(---|\.\.\.)`)
)

type deltaBlock struct {
	symbol lang.Symbol
	reason string
}

func blockDeltaDocument(before, after string) bool {
	admitted := func(dialect string) bool { return dialect == "dockerfile" || dialect == "docker-compose" }
	return admitted(before) && (after == before || after == "") || before == "" && admitted(after)
}

func (doc *DeltaDoc) compareBlocks(before, after lang.Result, src Sources) {
	// Dockerfile blocks come from the instruction scanner, which reports its own failures as an incomplete read,
	// so a grammar error does not refuse them. Compose services come from the syntax tree.
	if (before.Dialect == "docker-compose" && before.SyntaxErrorCount > 0) ||
		(after.Dialect == "docker-compose" && after.SyntaxErrorCount > 0) {
		doc.residual("symbol", "syntax-errors", len(before.Symbols), len(after.Symbols))
		return
	}
	differ := !bytes.Equal(src.Before, src.After)
	doc.compare(deltaReadBlocks(before, src.Before, differ), deltaReadBlocks(after, src.After, differ))
}

func deltaReadBlocks(result lang.Result, src []byte, differ bool) deltaSnapshot {
	snapshot := deltaSnapshot{groups: map[DeltaIdentity][]deltaObservation{}, names: map[deltaName]bool{}}
	if len(src) == 0 {
		return snapshot
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n"), "\n")
	var blocks []deltaBlock
	if result.Dialect == "dockerfile" {
		blocks = dockerDeltaBlocks(result, lines)
	} else {
		blocks = composeDeltaBlocks(result, lines)
	}
	for _, b := range blocks {
		s := b.symbol
		if s.Line < 1 || s.EndLine > len(lines) || s.EndLine < s.Line && b.reason == "" {
			snapshot.unknown++
			continue
		}
		text := ""
		if b.reason == "" {
			text = strings.Join(lines[s.Line-1:s.EndLine], "\n")
		}
		id := DeltaIdentity{Dialect: result.Dialect, Kind: s.Kind, Name: s.Name}
		snapshot.names[deltaName{id.Owner, id.Name}] = false
		snapshot.groups[id] = append(snapshot.groups[id], deltaObservation{
			symbol: s, reason: b.reason, exact: true, span: deltaSpan{s.Line, max(s.Line, s.EndLine) + 1},
			block: text, merged: differ && result.Dialect == "docker-compose" && deltaBlockMerge.MatchString(text),
		})
	}
	return snapshot
}

// dockerDeltaBlocks takes each stage from its FROM to the next, and each argument above the first stage up to the
// next one. Blank and comment lines at the end belong to what follows.
func dockerDeltaBlocks(result lang.Result, lines []string) []deltaBlock {
	type stage struct {
		line         int
		entity, name string
	}
	var stages []stage
	for _, f := range result.Facts {
		if f.Key == "docker.stage.index" {
			stages = append(stages, stage{line: f.Line, entity: f.Entity})
		}
	}
	slices.SortFunc(stages, func(a, b stage) int { return a.line - b.line })
	for i, st := range stages {
		for _, f := range result.Facts {
			if f.Key == "docker.stage.alias" && f.Line == st.line && f.Entity == st.entity {
				stages[i].name = f.Value
			}
		}
		for _, s := range result.Symbols {
			// The fact lowercases the alias. The symbol keeps the written one.
			if stages[i].name != "" && s.Kind == "DockerStage" && strings.EqualFold(s.Name, stages[i].name) {
				stages[i].name = s.Name
			}
		}
		for _, s := range result.Symbols {
			if stages[i].name == "" && s.Kind == "DockerStage" && s.Line == st.line && !strings.HasPrefix(s.Name, "stage[") {
				stages[i].name = s.Name
			}
		}
		// Stages that share an image have names by position, which move when one comes or goes. The image keeps
		// them matched by order, and unknown once their count changes.
		if stages[i].name == "" && st.line > 0 && st.line <= len(lines) {
			_, text := dockerDeltaInstruction(lines, st.line)
			if words := strings.Fields(text); len(words) > 1 {
				for _, word := range words[1:] {
					if !strings.HasPrefix(word, "--") {
						stages[i].name = word
						break
					}
				}
			}
		}
		if stages[i].name == "" {
			stages[i].name = st.entity
		}
	}
	first := len(lines) + 1
	if len(stages) > 0 {
		first = stages[0].line
	}
	pkg := ""
	for _, s := range result.Symbols {
		if s.Kind == "DockerStage" && s.Package != "" {
			pkg = s.Package
		}
	}
	key := func(name string) string {
		if pkg == "" {
			return name
		}
		return pkg + "." + name
	}
	var blocks []deltaBlock
	for _, f := range result.Facts {
		name, ok := strings.CutPrefix(f.Key, "docker.arg.")
		name, class := strings.CutSuffix(name, ".value_class")
		if ok && class && f.Entity == "" && f.Line < first {
			blocks = append(blocks, deltaBlock{symbol: lang.Symbol{
				Key: key(name), Name: name, Package: pkg, Kind: "DockerfileArg", Canonical: "variable_decl",
				Line: f.Line, Tier: "verified",
			}})
		}
	}
	slices.SortStableFunc(blocks, func(a, b deltaBlock) int { return a.symbol.Line - b.symbol.Line })
	for i := range blocks {
		line := blocks[i].symbol.Line
		if line < 1 || line > len(lines) {
			continue
		}
		end, text := dockerDeltaInstruction(lines, line)
		blocks[i].symbol.EndLine = end
		// An instruction that declares more than one name, or one the reader keeps no fact for, has no line to
		// give each.
		if !deltaOneArg.MatchString(text) || i > 0 && blocks[i-1].symbol.Line == line ||
			i+1 < len(blocks) && blocks[i+1].symbol.Line == line {
			blocks[i].reason = "shared-lines"
		}
	}
	for i, st := range stages {
		next := len(lines) + 1
		if i+1 < len(stages) {
			next = stages[i+1].line
		}
		blocks = append(blocks, deltaBlock{symbol: lang.Symbol{
			Key: key(st.name), Name: st.name, Package: pkg, Kind: "DockerStage", Canonical: "stage",
			Line: st.line, EndLine: dockerDeltaEnd(lines, st.line, next), Tier: "verified",
		}})
	}
	return blocks
}

// dockerDeltaInstruction returns the last line and the joined text of the instruction that starts at line.
func dockerDeltaInstruction(lines []string, line int) (int, string) {
	text := ""
	for end := line; ; end++ {
		part := strings.TrimRight(lines[end-1], " \t")
		if end > line && (strings.TrimSpace(part) == "" || strings.HasPrefix(strings.TrimSpace(part), "#")) && end < len(lines) {
			continue
		}
		if (strings.HasSuffix(part, "\\") || strings.HasSuffix(part, "`")) && end < len(lines) {
			text += part[:len(part)-1]
			continue
		}
		return end, text + part
	}
}

func dockerDeltaEnd(lines []string, line, next int) int {
	end := min(next-1, len(lines))
	for end > line {
		text := strings.TrimSpace(lines[end-1])
		if text != "" && !strings.HasPrefix(text, "#") {
			break
		}
		end--
	}
	return end
}

// composeDeltaBlocks takes each service from its key to the next line indented no further than the key.
func composeDeltaBlocks(result lang.Result, lines []string) []deltaBlock {
	var blocks []deltaBlock
	for _, s := range result.Symbols {
		if s.Kind == "ComposeService" {
			blocks = append(blocks, deltaBlock{symbol: s})
		}
	}
	at := map[int]int{}
	for _, b := range blocks {
		at[b.symbol.Line]++
	}
	indent := func(text string) int { return len(text) - len(strings.TrimLeft(text, " ")) }
	blank := func(text string) bool { return strings.TrimSpace(text) == "" }
	comment := func(text string) bool { return strings.HasPrefix(strings.TrimSpace(text), "#") }
	for i := range blocks {
		s := &blocks[i].symbol
		if s.Line < 1 || s.Line > len(lines) {
			continue
		}
		if at[s.Line] > 1 || deltaServicesLine.MatchString(lines[s.Line-1]) {
			blocks[i].reason = "shared-lines"
			s.EndLine = s.Line
			continue
		}
		key := indent(lines[s.Line-1])
		next := s.Line + 1
		for next <= len(lines) && (blank(lines[next-1]) || comment(lines[next-1]) || indent(lines[next-1]) > key) {
			next++
		}
		if next <= len(lines) && !deltaBlockNext.MatchString(lines[next-1]) {
			blocks[i].reason = "unbounded-block"
		}
		end := next - 1
		for end > s.Line && (blank(lines[end-1]) || comment(lines[end-1]) && indent(lines[end-1]) <= key) {
			end--
		}
		s.EndLine = end
	}
	return blocks
}
