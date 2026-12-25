package view

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Dockerfile stages, the build arguments above the first stage, Compose services, Taskfile tasks, workflow jobs,
// Kubernetes resources and Terraform blocks have no structural fingerprint. Delta compares the whole lines of each, comments included and line ends read as LF. No digest and
// no text of those lines reaches the document.

var (
	// deltaBlockMerge matches what takes part of a service's definition from somewhere else. It may match inside
	// a string, which only reads an unchanged service as unknown.
	deltaBlockMerge = regexp.MustCompile(`(^|[\s\[{,:])\*[^\s,\[\]{}]|<<\s*:|\bextends["']?\s*:`)
	// deltaBlockNext matches the lines that may follow a service: a mapping key or a document marker.
	// deltaEntriesLine matches the key that holds tasks or jobs, and deltaEntryKey takes the key of an entry.
	deltaEntriesLine = regexp.MustCompile(`^["']?(tasks|jobs)["']?\s*:`)
	deltaEntryKey    = regexp.MustCompile(`^\s*(?:"([^"]*)"|'([^']*)'|([^\s"'#].*?))\s*:(\s|$)`)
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
	admitted := func(dialect string) bool {
		return dialect == "dockerfile" || dialect == "docker-compose" || dialect == "taskfile" || dialect == "github-actions" ||
			dialect == "kubernetes" || dialect == "terraform"
	}
	return admitted(before) && (after == before || after == "") || before == "" && admitted(after)
}

func (doc *DeltaDoc) compareBlocks(before, after lang.Result, src Sources) {
	// Dockerfile blocks come from the instruction scanner, which reports its own failures as an incomplete read,
	// so a grammar error does not refuse them. The others come from the syntax tree.
	broken := func(r lang.Result) bool { return r.Dialect != "dockerfile" && r.SyntaxErrorCount > 0 }
	if broken(before) || broken(after) {
		doc.residual("symbol", "syntax-errors", len(before.Symbols), len(after.Symbols))
		return
	}
	differ := !bytes.Equal(src.Before, src.After)
	old, new := deltaReadBlocks(before, src.Before, differ), deltaReadBlocks(after, src.After, differ)
	doc.compare(old, new)
	// A Dockerfile's residual is not measured here.
	if before.Dialect != "dockerfile" && after.Dialect != "dockerfile" &&
		!slices.Equal(deltaOutside(old, new), deltaOutside(new, old)) {
		doc.Residuals = append(doc.Residuals, DeltaDocResidual{
			Record: "<document>", Reason: "outside-blocks",
			Before: deltaSourcePresent(src.Before), After: deltaSourcePresent(src.After),
		})
	}
}

// deltaRepeatedIdentity is the reason of two manifest blocks with one kind and name, which order cannot match.
const deltaRepeatedIdentity = "repeated-identity"

// deltaOutside returns the lines no compared block holds. A block both sides have leaves its name, so a line that
// moves across it still counts. The lines of a repeated identity are inside a block on both sides.
func deltaOutside(side, other deltaSnapshot) []string {
	held := map[int]DeltaIdentity{}
	for id, rows := range side.groups {
		for _, row := range rows {
			if row.reason == "" || row.reason == deltaRepeatedIdentity {
				for line := row.span.start; line < row.span.end; line++ {
					held[line] = id
				}
			}
		}
	}
	var out []string
	for i, text := range side.lines {
		id, inside := held[i+1]
		if !inside {
			out = append(out, text)
		} else if side.repeated(id) || other.repeated(id) {
			continue
		} else if _, both := other.groups[id]; both && (i == 0 || held[i] != id) {
			out = append(out, "\x00"+id.Name)
		}
	}
	return out
}

func (s deltaSnapshot) repeated(id DeltaIdentity) bool {
	rows := s.groups[id]
	return len(rows) != 0 && rows[0].reason == deltaRepeatedIdentity
}

func deltaReadBlocks(result lang.Result, src []byte, differ bool) deltaSnapshot {
	snapshot := deltaSnapshot{groups: map[DeltaIdentity][]deltaObservation{}, names: map[deltaName]bool{}}
	if len(src) == 0 {
		return snapshot
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n"), "\n")
	snapshot.lines = lines
	var blocks []deltaBlock
	switch result.Dialect {
	case "dockerfile":
		blocks = dockerDeltaBlocks(result, lines)
	case "docker-compose":
		blocks = composeDeltaBlocks(result, lines)
	case "kubernetes", "terraform":
		blocks = manifestDeltaBlocks(result)
	default:
		blocks = entryDeltaBlocks(result, lines)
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
			block: text, merged: differ && result.Dialect != "dockerfile" && result.Dialect != "terraform" && deltaBlockMerge.MatchString(text),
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

// entryDeltaBlocks takes each Taskfile task and workflow job from the lines of its symbol. A step is part of its
// job's block.
func entryDeltaBlocks(result lang.Result, lines []string) []deltaBlock {
	var blocks []deltaBlock
	for _, s := range result.Symbols {
		if s.Kind == "TaskfileTask" || s.Kind == "GHAJob" {
			blocks = append(blocks, deltaBlock{symbol: s})
		}
	}
	slices.SortStableFunc(blocks, func(a, b deltaBlock) int { return a.symbol.Line - b.symbol.Line })
	last := 0
	for i := range blocks {
		s := blocks[i].symbol
		if s.Line < 1 || s.Line > len(lines) {
			continue
		}
		switch {
		case s.Line <= last || i+1 < len(blocks) && blocks[i+1].symbol.Line <= s.EndLine ||
			deltaEntriesLine.MatchString(lines[s.Line-1]):
			blocks[i].reason = "shared-lines"
		case deltaRepeatedEntry(lines, s):
			blocks[i].reason = "repeated-name"
		}
		last = max(last, s.EndLine)
	}
	return blocks
}

// deltaRepeatedEntry reports a second key of the entry's name beside it. The reader keeps one symbol for both.
func deltaRepeatedEntry(lines []string, s lang.Symbol) bool {
	indent := func(text string) int { return len(text) - len(strings.TrimLeft(text, " ")) }
	top := func(text string) bool {
		return strings.TrimSpace(text) != "" && indent(text) == 0 && !strings.HasPrefix(text, "#")
	}
	first := s.Line - 1
	for first > 0 && !top(lines[first]) {
		first--
	}
	key, count := indent(lines[s.Line-1]), 0
	for i := first; i < len(lines) && (i == first || !top(lines[i])); i++ {
		if m := deltaEntryKey.FindStringSubmatch(lines[i]); m != nil && indent(lines[i]) == key && m[1]+m[2]+m[3] == s.Name {
			count++
		}
	}
	return count > 1
}

// manifestDeltaBlocks takes each Kubernetes resource and each Terraform resource, data, module, variable, output
// and local from the lines of its symbol. A container is part of its resource's block.
func manifestDeltaBlocks(result lang.Result) []deltaBlock {
	var blocks []deltaBlock
	count := map[[2]string]int{}
	for _, s := range result.Symbols {
		switch s.Kind {
		case "K8sWorkload", "TerraformResource", "TerraformData", "TerraformModule", "TerraformVariable",
			"TerraformOutput", "TerraformLocal":
			blocks = append(blocks, deltaBlock{symbol: s})
			count[[2]string{s.Kind, s.Name}]++
		}
	}
	slices.SortStableFunc(blocks, func(a, b deltaBlock) int { return a.symbol.Line - b.symbol.Line })
	last := 0
	for i := range blocks {
		s := blocks[i].symbol
		switch {
		case count[[2]string{s.Kind, s.Name}] > 1:
			blocks[i].reason = deltaRepeatedIdentity
		case s.Line <= last || i+1 < len(blocks) && blocks[i+1].symbol.Line <= s.EndLine:
			blocks[i].reason = "shared-lines"
		}
		last = max(last, s.EndLine)
	}
	return blocks
}
