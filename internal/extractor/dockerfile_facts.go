package extractor

import (
	"encoding/csv"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// DockerfileExtractor keeps the calibrated tags path for ingestion and adds
// sequential, source-local evidence for the library door.
type DockerfileExtractor struct {
	*TSExtractor
}

func NewDockerfileExtractor() (*DockerfileExtractor, error) {
	tags, err := NewTSExtractor("dockerfile")
	if err != nil {
		return nil, err
	}
	return &DockerfileExtractor{tags}, nil
}

// Close allows the router to release the wrapped tags engine.
func (x *DockerfileExtractor) Close() error {
	x.TSExtractor.Close()
	return nil
}

// DoorEngine is the calibrated engine the wrapper delegates to.
func (*DockerfileExtractor) DoorEngine() string { return "tags" }

// DispatchLabel preserves the calibrated tags label in the generated tracker.
func (x *DockerfileExtractor) DispatchLabel() string {
	return "tags dialect `" + x.Name() + "`"
}

// ExtractDoorDoc adds the semantic pass without changing the product's document route.
func (x *DockerfileExtractor) ExtractDoorDoc(service, name string, src []byte) (DocResult, error) {
	nodes, incomplete, err := x.ExtractReport(service, name, src)
	doc := DocResult{Nodes: nodes, Incomplete: incomplete}
	if err != nil {
		return doc, err
	}
	for _, node := range nodes {
		for _, to := range node.Calls {
			doc.Refs = append(doc.Refs, DocLocalRef{From: node.Name, To: to, Edge: "call"})
		}
	}
	readDockerfileFacts(service, name, src, &doc)
	return doc, nil
}

type dockerScope struct {
	name string
	node int
	args map[string]string
	env  map[string]dockerBinding
}

type dockerBinding struct {
	text  string
	known bool
}

const (
	maxDockerDefaultWordBytes = 16 << 10
	maxDockerDefaultFileBytes = 2 << 20
)

type dockerFacts struct {
	service, path         string
	out                   *DocResult
	stages                []dockerScope
	aliases               map[string]int
	globals               map[string]string
	globalDecls           map[string]bool
	stageNodes            map[int]int
	nodeNames             map[string]int
	defaultBytesRemaining int
}

func readDockerfileFacts(service, path string, src []byte, out *DocResult) {
	d := dockerFacts{
		service: service, path: path, out: out, aliases: map[string]int{},
		globals: map[string]string{}, globalDecls: map[string]bool{},
		stageNodes: map[int]int{}, nodeNames: map[string]int{},
		defaultBytesRemaining: maxDockerDefaultFileBytes,
	}
	for i, node := range out.Nodes {
		d.nodeNames[node.Name]++
		if node.Kind == core.KindDockerStage {
			d.stageNodes[node.Line] = i
		}
	}
	p := NewDockerParser(src)
	for p.Next() {
		in := p.Instruction
		switch in.Name {
		case "FROM":
			d.from(in)
		case "ARG", "ENV":
			d.variables(in)
		case "COPY":
			for _, flag := range in.Flags {
				if flag.Key == "from" {
					d.sourceLink("docker.copy_from", flag.Value, in.Line)
				}
			}
		case "RUN":
			for _, flag := range in.Flags {
				if flag.Key == "mount" {
					d.mount(flag.Value, in.Line)
				}
			}
		case "ONBUILD":
			d.unknown(d.owner(), "docker.onbuild", "", "deferred-instruction", in.Line)
		}
		for i, file := range in.Heredocs {
			if in.Name != "ONBUILD" {
				d.inline(file, in, i)
			}
		}
	}
	if p.Failed != 0 || len(d.stages) == 0 {
		d.out.Incomplete = "Dockerfile instruction scan failed"
		d.unknown(d.owner(), "docker.parse", "", "parse-error", p.Failed)
	}
	if p.Frontend != "" {
		d.unknown("", "docker.frontend", "", "explicit-frontend", p.FrontendLine)
	}
}

func (d *dockerFacts) owner() string {
	if len(d.stages) == 0 {
		return ""
	}
	return d.stages[len(d.stages)-1].name
}

func (d *dockerFacts) from(in DockerInstruction) {
	fields := strings.Fields(in.Args)
	if len(fields) != 1 && (len(fields) != 3 || !strings.EqualFold(fields[1], "AS")) {
		d.out.Incomplete = "Dockerfile FROM could not be read"
		d.unknown("", "docker.from", "", "parse-error", in.Line)
		return
	}
	raw := fields[0]
	index := len(d.stages)
	node, found := d.stageNodes[in.Line]
	if !found || d.nodeNames[d.out.Nodes[node].Name] != 1 {
		name := "stage[" + strconv.Itoa(index) + "]"
		node = len(d.out.Nodes)
		d.out.Nodes = append(d.out.Nodes, core.SymbolNode{
			Service: d.service, FilePath: d.path, Name: name, Kind: core.KindDockerStage,
			Line: in.Line, EndLine: in.Line, Tier: core.TierVerified,
		})
	}
	name := d.out.Nodes[node].Name
	stage := dockerScope{name: name, node: node, args: map[string]string{}, env: map[string]dockerBinding{}}
	d.fact(name, "docker.stage.index", strconv.Itoa(index), in.Line)
	if len(fields) == 3 {
		d.fact(name, "docker.stage.alias", strings.ToLower(fields[2]), in.Line)
	}

	base, class, reason := d.wordValue(raw, in.Escape, d.globals, nil)
	var image containerImage
	if class == "expression" {
		image.pin = "unknown"
		if reason != "expansion-limit" {
			reason = "build-arg-value"
		}
		d.unknown(name, "docker.from", "", reason, in.Line)
	} else if parent, ok := d.aliases[strings.ToLower(base)]; ok && parent < 0 {
		image.pin, class = "unknown", "unknown"
		d.unknown(name, "docker.from", "", "ambiguous-stage", in.Line)
	} else if ok {
		image.pin = "none"
		d.edge(node, d.stages[parent].name, "docker.from_stage", in.Line)
		for key, value := range d.stages[parent].args {
			stage.args[key] = value
		}
		for key, value := range d.stages[parent].env {
			stage.env[key] = value
		}
	} else if base == "scratch" {
		image.pin = "none"
	} else {
		image = splitContainerImage(base)
		if image.pin == "unknown" {
			class = "unknown"
			d.unknown(name, "docker.from", "", "invalid-image-reference", in.Line)
		} else {
			d.edge(node, raw, "docker.base_image", in.Line)
		}
	}
	appendContainerImageFacts(d.out, name, image, class, in.Line)
	d.stages = append(d.stages, stage)
	if len(fields) == 3 {
		alias := strings.ToLower(fields[2])
		if _, exists := d.aliases[alias]; exists {
			d.aliases[alias] = -1
			d.unknown(name, "docker.from", "", "ambiguous-stage", in.Line)
		} else {
			d.aliases[alias] = index
		}
	}
}

func (d *dockerFacts) edge(node int, to, edge string, line int) {
	from := &d.out.Nodes[node]
	if !slices.Contains(from.Calls, to) {
		from.Calls = append(from.Calls, to)
	}
	d.out.Refs = append(d.out.Refs, DocLocalRef{From: from.Name, To: to, Edge: edge, Line: line})
}

func (d *dockerFacts) sourceLink(edge, raw string, line int) {
	if len(d.stages) == 0 || raw == "" {
		d.unknown(d.owner(), edge, "", "parse-error", line)
		return
	}
	if strings.Contains(raw, "$") {
		d.unknown(d.owner(), edge, "", "expression", line)
		return
	}
	parent, named := d.aliases[strings.ToLower(raw)]
	if index, err := strconv.Atoi(raw); err == nil {
		parent, named = index, true
	}
	if named && parent < 0 {
		d.unknown(d.owner(), edge, "", "ambiguous-stage", line)
		return
	}
	if !named || parent >= len(d.stages)-1 {
		d.unknown(d.owner(), edge, "", "stage-image-or-context", line)
		return
	}
	d.edge(d.stages[len(d.stages)-1].node, d.stages[parent].name, edge, line)
}

func (d *dockerFacts) mount(raw string, line int) {
	fields, err := csv.NewReader(strings.NewReader(raw)).Read()
	if err != nil {
		d.unknown(d.owner(), "docker.mount_from", "", "parse-error", line)
		return
	}
	for _, field := range fields {
		key, from, _ := strings.Cut(field, "=")
		if strings.EqualFold(key, "from") {
			d.sourceLink("docker.mount_from", from, line)
		}
	}
}

func (d *dockerFacts) fact(owner, key, value string, line int) {
	d.out.Facts = append(d.out.Facts, DocFact{Entity: owner, Key: key, Value: value, Line: line})
}

func (d *dockerFacts) unknown(owner, edge, raw, reason string, line int) {
	d.out.Unresolved = append(d.out.Unresolved, DocUnresolved{From: owner, Edge: edge, Raw: raw, Reason: reason, Line: line})
}

func (d *dockerFacts) inline(file DockerInlineFile, in DockerInstruction, index int) {
	owner := d.owner()
	key := "docker.heredoc." + strconv.Itoa(index) + "."
	d.fact(owner, key+"name", file.Name, in.Line)
	d.fact(owner, key+"instruction", strings.ToLower(in.Name), in.Line)
	d.fact(owner, key+"start_line", strconv.Itoa(file.StartLine), in.Line)
	d.fact(owner, key+"end_line", strconv.Itoa(file.EndLine), in.Line)
	d.fact(owner, key+"strip_tabs", strconv.FormatBool(file.StripTabs), in.Line)
	d.fact(owner, key+"expand", strconv.FormatBool(file.Expand), in.Line)
}

var dockerVariableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)
var dockerVariableUse = regexp.MustCompile(`\$(?:\{([A-Za-z_][A-Za-z_0-9]*)\}|([A-Za-z_][A-Za-z_0-9]*))`)

func (d *dockerFacts) variables(in DockerInstruction) {
	if len(d.stages) == 0 && in.Name == "ENV" {
		d.unknown("", "docker.env", "", "outside-stage", in.Line)
		return
	}
	words, ok := dockerVariableWords(in)
	if !ok {
		d.unknown(d.owner(), "docker."+strings.ToLower(in.Name), "", "parse-error", in.Line)
		return
	}
	args, env := d.globals, map[string]dockerBinding(nil)
	if len(d.stages) != 0 {
		stage := d.stages[len(d.stages)-1]
		args, env = stage.args, stage.env
	}
	type value struct{ text, class, reason string }
	pending := make(map[string]value, len(words))
	for _, word := range words {
		name, raw, hasValue := strings.Cut(word, "=")
		if !dockerVariableName.MatchString(name) || in.Name == "ENV" && !hasValue {
			d.unknown(d.owner(), "docker."+strings.ToLower(in.Name), "", "parse-error", in.Line)
			continue
		}
		if len(d.stages) == 0 {
			d.globalDecls[name] = true
		}
		v := value{class: "unknown"}
		if hasValue {
			v.text, v.class, v.reason = d.wordValue(raw, in.Escape, args, env)
			if in.Name == "ARG" && v.class == "literal" {
				v.class = "defaulted"
			}
		} else if text, ok := args[name]; ok {
			v = value{text: text, class: "defaulted"}
		} else if len(d.stages) != 0 && d.globalDecls[name] {
			if text, ok := d.globals[name]; ok {
				v = value{text: text, class: "defaulted"}
			}
		}
		key := "docker." + strings.ToLower(in.Name) + "." + name
		d.fact(d.owner(), key+".value_class", v.class, in.Line)
		if v.class == "unknown" || v.class == "expression" {
			reason := v.reason
			if reason == "" {
				reason = "value-unavailable"
			}
			d.unknown(d.owner(), key, "", reason, in.Line)
		}
		if in.Name == "ARG" {
			if v.class == "defaulted" {
				args[name] = v.text
			} else {
				delete(args, name)
			}
		} else {
			pending[name] = v
		}
	}
	for name, v := range pending {
		// Even an expression is an ENV binding and shadows a same-name ARG.
		env[name] = dockerBinding{text: v.text, known: v.class == "literal" || v.class == "defaulted"}
	}
}

func dockerVariableWords(in DockerInstruction) ([]string, bool) {
	var words []string
	for tail := strings.TrimSpace(in.Args); tail != ""; {
		word, rest, ok := takeDockerWord(tail, in.Escape, true)
		if !ok {
			return nil, false
		}
		words = append(words, word)
		if len(words) == 1 && in.Name == "ENV" && !strings.Contains(word, "=") {
			return []string{word + "=" + strings.TrimSpace(rest)}, strings.TrimSpace(rest) != ""
		}
		tail = strings.TrimSpace(rest)
	}
	return words, len(words) > 0
}

// wordValue resolves only simple substitutions. Both the word size and the
// file's total expanded bytes are capped before any result is materialized.
func (d *dockerFacts) wordValue(raw string, escape byte, args map[string]string, env map[string]dockerBinding) (text, class, reason string) {
	if dockerLiveDollar(raw, escape) {
		if strings.ContainsAny(raw, "'\"") || strings.ContainsRune(raw, rune(escape)) {
			return "", "expression", "value-unavailable"
		}
		word, why := dockerSubstitute(raw, args, env, min(d.defaultBytesRemaining, maxDockerDefaultWordBytes))
		if why != "" {
			return "", "expression", why
		}
		d.defaultBytesRemaining -= len(word)
		return word, "defaulted", ""
	}

	// A legacy ENV value can contain unquoted spaces and remains one value.
	if !strings.ContainsAny(raw, "'\"") && !strings.ContainsRune(raw, rune(escape)) {
		return raw, "literal", ""
	}
	word, rest, ok := takeDockerQuotedWord(raw, escape, false, true)
	if !ok || strings.TrimSpace(rest) != "" {
		return "", "expression", "value-unavailable"
	}
	return word, "literal", ""
}

// dockerLiveDollar reports a $ the BuildKit shell lexer would expand: one
// outside single quotes and not escaped. Single-quoted text and an escaped $
// are literal.
func dockerLiveDollar(raw string, escape byte) bool {
	var quote byte
	for i := 0; i < len(raw); i++ {
		switch ch := raw[i]; {
		case quote == '\'':
			if ch == '\'' {
				quote = 0
			}
		case ch == escape:
			i++
		case ch == '$':
			return true
		case ch == quote:
			quote = 0
		case quote == 0 && (ch == '\'' || ch == '"'):
			quote = ch
		}
	}
	return false
}

func dockerSubstitute(raw string, args map[string]string, env map[string]dockerBinding, budget int) (string, string) {
	var parts []string
	appendPart := func(text string) string {
		if strings.Contains(text, "$") {
			return "value-unavailable"
		}
		if len(text) > budget {
			return "expansion-limit"
		}
		budget -= len(text)
		if text != "" {
			parts = append(parts, text)
		}
		return ""
	}

	for match := dockerVariableUse.FindStringIndex(raw); match != nil; match = dockerVariableUse.FindStringIndex(raw) {
		if why := appendPart(raw[:match[0]]); why != "" {
			return "", why
		}
		name := strings.Trim(raw[match[0]+1:match[1]], "{}")
		value, known := args[name]
		if binding, present := env[name]; present {
			value, known = binding.text, binding.known
		}
		if !known || CredentialKey(name) {
			return "", "value-unavailable"
		}
		if why := appendPart(value); why != "" {
			return "", why
		}
		raw = raw[match[1]:]
	}
	if why := appendPart(raw); why != "" {
		return "", why
	}
	return strings.Join(parts, ""), ""
}

// Verify the shape here before any image part is emitted. The splitter keeps
// the written name and separates a registry port from a final tag.
type containerImage struct {
	registry, repository, tag, digest, pin string
}

var (
	imageRegistry = regexp.MustCompile(`^(?:[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*|\[[0-9A-Fa-f:]+\])(?::[0-9]+)?$`)
	imageRepo     = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$`)
	imageTag      = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	imageDigest   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]*(?:[+._-][a-zA-Z][a-zA-Z0-9]*)*:[a-f0-9]{32,}$`)
)

func splitContainerImage(raw string) containerImage {
	unknown := containerImage{pin: "unknown"}
	name, digest, hasDigest := strings.Cut(raw, "@")
	if hasDigest {
		if !imageDigest.MatchString(digest) {
			return unknown
		}
		algorithm, encoded, _ := strings.Cut(digest, ":")
		expectedLength := map[string]int{"sha256": 64, "sha384": 96, "sha512": 128}[algorithm]
		if expectedLength != 0 && len(encoded) != expectedLength {
			return unknown
		}
	}
	tag := ""
	if colon := strings.LastIndexByte(name, ':'); colon > strings.LastIndexByte(name, '/') {
		tag, name = name[colon+1:], name[:colon]
		if !imageTag.MatchString(tag) {
			return unknown
		}
	}
	registry := ""
	if first, rest, slash := strings.Cut(name, "/"); slash &&
		(first == "localhost" || strings.ContainsAny(first, ".:") || strings.ToLower(first) != first) {
		if !imageRegistry.MatchString(first) {
			return unknown
		}
		registry, name = first, rest
	}
	if !imageRepo.MatchString(name) {
		return unknown
	}
	pin := "untagged"
	switch {
	case hasDigest:
		pin = "digest"
	case tag != "":
		pin = "tag"
	}
	return containerImage{registry, name, tag, digest, pin}
}

func appendContainerImageFacts(out *DocResult, owner string, image containerImage, class string, line int) {
	for _, field := range []struct{ key, value string }{
		{"registry", image.registry}, {"repository", image.repository}, {"tag", image.tag},
		{"digest", image.digest}, {"pin_class", image.pin}, {"value_class", class},
	} {
		out.Facts = append(out.Facts, DocFact{Entity: owner, Key: "image." + field.key, Value: field.value, Line: line})
	}
}
