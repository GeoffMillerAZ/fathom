package extractor

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"gopkg.in/yaml.v3"
)

// GitHubActionsDocExtractor retains the incumbent product read and adds
// declaration facts to the standalone document route.
type GitHubActionsDocExtractor struct{ *DocExtractor }

func (*GitHubActionsDocExtractor) DispatchLabel() string { return "doc dialect `github-actions`" }

func (*GitHubActionsDocExtractor) DoorEngine() string { return "doc" }

func NewGitHubActionsDocExtractor() (*GitHubActionsDocExtractor, error) {
	doc, err := NewDocDialectExtractor("github-actions")
	if err != nil {
		return nil, err
	}
	return &GitHubActionsDocExtractor{DocExtractor: doc}, nil
}

func (x *GitHubActionsDocExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	result, err := x.DocExtractor.extractDoc(service, relPath, src, "needs")
	if err == nil {
		uses := addGitHubActionsFacts(&result, src)
		discloseGHAReferenceShapes(&result, uses)
		addGHAOperandRanges(&result, src)
	}
	return result, err
}

// ghaOperandSite is one written uses value: its owner (the job, or the
// composite action), its edge, the line of its key, and its raw node.
type ghaOperandSite struct {
	owner, edge string
	keyLine     int
	raw         *yaml.Node
	value       string
	used        bool
	aliased     bool
}

// ghaLocalOperand reports whether a uses value is a written local path
// operand (LX-55b R1): a local spelling, or an expression the reader marks.
// A remote value names no local path.
func ghaLocalOperand(value string) bool {
	if strings.HasPrefix(value, "./") || strings.HasPrefix(value, "$/") || strings.HasPrefix(value, ".\\") {
		return true
	}
	// A fully written owner/repository stays remote when the version is
	// an expression. Keep the reader's existing reference classification.
	repo, _, hasRef := strings.Cut(value, "@")
	return strings.Contains(value, "${{") && !strings.HasPrefix(value, "docker://") &&
		!(hasRef && ghaRemotePattern.MatchString(repo+"@ref"))
}

func ghaFollow(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode; depth++ {
		if depth >= 64 {
			return nil
		}
		n = n.Alias
	}
	return n
}

// addGHAOperandRanges records, on each uses_action and calls_workflow row
// the read produced, the authored range of its local uses value or the
// reason it is withheld (LX-55b). It parses the file itself, so a file whose
// declarations are unreadable still carries its operands; it changes no
// other field and adds no row.
func addGHAOperandRanges(result *DocResult, src []byte) {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil || len(root.Content) != 1 {
		return
	}
	doc := root.Content[0]
	var action string
	for _, node := range result.Nodes {
		if string(node.Kind) == "GHAActionDef" {
			action = node.Name
		}
	}
	var sites []*ghaOperandSite
	field := func(n *yaml.Node, name string) (key, value *yaml.Node) {
		n = ghaFollow(n)
		if n == nil || n.Kind != yaml.MappingNode {
			return nil, nil
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == name {
				return n.Content[i], n.Content[i+1]
			}
		}
		return nil, nil
	}
	add := func(owner, edge string, key, raw *yaml.Node, aliased bool) {
		if value := ghaFollow(raw); value != nil && value.Kind == yaml.ScalarNode && ghaLocalOperand(value.Value) {
			sites = append(sites, &ghaOperandSite{owner: owner, edge: edge, keyLine: key.Line, raw: raw, value: value.Value, aliased: aliased})
		}
	}
	var steps func(owner string, seq *yaml.Node, depth int, aliased bool)
	steps = func(owner string, seq *yaml.Node, depth int, aliased bool) {
		aliased = aliased || yamlIsAlias(seq)
		seq = ghaFollow(seq)
		if seq == nil || seq.Kind != yaml.SequenceNode || depth > 64 {
			return
		}
		for _, step := range seq.Content {
			stepAlias := aliased || yamlIsAlias(step)
			if key, use := field(step, "uses"); use != nil {
				add(owner, "uses_action", key, use, stepAlias)
			}
			_, parallel := field(step, "parallel")
			steps(owner, parallel, depth+1, stepAlias)
		}
	}
	if _, jobs := field(doc, "jobs"); jobs != nil {
		jobsAlias := yamlIsAlias(doc) || yamlIsAlias(jobs)
		if jobs = ghaFollow(jobs); jobs != nil && jobs.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(jobs.Content); i += 2 {
				name, job := jobs.Content[i].Value, jobs.Content[i+1]
				jobAlias := jobsAlias || yamlIsAlias(job)
				if key, use := field(job, "uses"); use != nil {
					add(name, "calls_workflow", key, use, jobAlias)
				}
				_, s := field(job, "steps")
				steps(name, s, 0, jobAlias)
			}
		}
	}
	if _, runs := field(doc, "runs"); runs != nil && action != "" {
		_, s := field(runs, "steps")
		steps(action, s, 0, yamlIsAlias(doc) || yamlIsAlias(runs))
	}
	if len(sites) == 0 {
		return
	}
	ranges := newYAMLRanger(src)
	match := func(from, edge, raw string, line int) (r *core.SourceRange, withheld string) {
		for _, s := range sites {
			if s.used || s.owner != from || s.edge != edge || (line != s.keyLine && line != s.raw.Line) ||
				(raw != "" && raw != s.value) {
				continue
			}
			s.used = true
			if s.aliased {
				return nil, RangeAlias
			}
			if strings.Contains(s.value, "${{") {
				return nil, RangeInterpolation
			}
			got, reason := ranges.scalar(s.raw)
			if reason != "" {
				return nil, reason
			}
			return &got, ""
		}
		return nil, ""
	}
	for i := range result.CrossFile {
		ref := &result.CrossFile[i]
		if ref.Edge == "calls_workflow" || ref.Edge == "uses_action" {
			raw := ref.Raw
			if raw == "" {
				raw = ref.Target
			}
			ref.Range, ref.RangeWithheld = match(ref.From, ref.Edge, raw, ref.Line)
		}
	}
	for i := range result.Unresolved {
		u := &result.Unresolved[i]
		if u.Edge == "calls_workflow" || u.Edge == "uses_action" {
			u.Range, u.RangeWithheld = match(u.From, u.Edge, u.Raw, u.Line)
		}
	}
}

// addGitHubActionsFacts reads declarations for the standalone document route.
// The caller supplies the incumbent read, which owns the symbols and edges.
func addGitHubActionsFacts(result *DocResult, src []byte) ghaUseOccurrences {
	if result.Incomplete != "" {
		return nil
	}
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil || len(root.Content) != 1 {
		return nil
	}
	doc := root.Content[0]
	var workflow, action string
	jobs := make(map[string]bool)
	for _, node := range result.Nodes {
		switch string(node.Kind) {
		case "GHAWorkflow":
			workflow = node.Name
		case "GHAActionDef":
			action = node.Name
		case "GHAJob":
			jobs[node.Name] = true
		}
	}
	// Scripts stay readable where anchors make the other declarations ambiguous.
	readGHAScriptExpressions(result, doc, src, workflow, action)
	readGHATriggers(result, doc, workflow, action)
	if !unambiguousPathFilterYAML(doc, 0) {
		result.Incomplete = "unsupported Actions declaration shape"
		if action != "" {
			preserveGHAUnreadableActionUses(result, action, doc)
		}
		return nil
	}
	uses := make(ghaUseOccurrences)
	slots := &ghaSlotReader{out: result}
	if workflow != "" {
		readGHASlots(slots, workflow, "gha.workflow.env", ghaField(doc, "env"))
		readGHAPermissions(result, workflow, "gha.workflow.permissions", ghaField(doc, "permissions"))
		if !readGHACall(result, workflow, ghaField(doc, "on")) {
			result.Incomplete = "unsupported reusable workflow declaration shape"
		}
		for key, job := range ghaMappings(ghaField(doc, "jobs")) {
			if jobs[key.Value] {
				readGHAJob(result, key.Value, job, uses, slots)
			}
		}
	}
	if action != "" {
		readGHAAction(result, action, doc, uses, slots)
	}
	return uses
}

func ghaField(node *yaml.Node, field string) *yaml.Node {
	if node == nil {
		return nil
	}
	return pathFilterYAMLField(node, field)
}

func ghaEntry(node *yaml.Node, field string) (key, value *yaml.Node) {
	for key, value := range ghaMappings(node) {
		if key.Value == field {
			return key, value
		}
	}
	return nil, nil
}

// A duplicate outside a site's YAML path can invalidate the metadata while
// leaving the written action name and step occurrence unambiguous.
func preserveGHAUnreadableActionUses(result *DocResult, owner string, doc *yaml.Node) {
	result.CrossFile = slices.DeleteFunc(result.CrossFile, func(ref DocCrossFileRef) bool { return ref.Edge == "uses_action" })
	result.Unresolved = slices.DeleteFunc(result.Unresolved, func(site DocUnresolved) bool { return site.Edge == "uses_action" })
	name := ghaUniqueField(doc, "name")
	if !ghaNonemptyString(name) || name.Value != owner {
		return
	}
	runs := ghaUniqueField(doc, "runs")
	using := ghaUniqueField(runs, "using")
	steps := ghaUniqueField(runs, "steps")
	if !ghaNonemptyString(using) || using.Value != "composite" || steps == nil || steps.Kind != yaml.SequenceNode {
		return
	}
	for _, step := range steps.Content {
		if use := ghaUniqueField(step, "uses"); use != nil {
			ghaUnknown(result, owner, "uses_action", "no-target", use.Line)
		}
	}
}

func ghaUniqueField(node *yaml.Node, field string) *yaml.Node {
	if node == nil || node.Style&yaml.TaggedStyle != 0 {
		return nil
	}
	var match *yaml.Node
	for key, value := range ghaMappings(node) {
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Style&yaml.TaggedStyle != 0 || key.Value == "<<" {
			return nil
		}
		if key.Value == field {
			if match != nil {
				return nil
			}
			match = value
		}
	}
	return match
}

func ghaMappings(node *yaml.Node) func(func(*yaml.Node, *yaml.Node) bool) {
	return func(yield func(*yaml.Node, *yaml.Node) bool) {
		if node == nil || node.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i < len(node.Content); i += 2 {
			if !yield(node.Content[i], node.Content[i+1]) {
				return
			}
		}
	}
}

func addGHAFact(result *DocResult, entity, key, value string, line int) {
	result.Facts = append(result.Facts, DocFact{Entity: entity, Key: key, Value: value, Line: line})
}

func ghaUnknown(result *DocResult, from, edge, reason string, line int) {
	result.Unresolved = append(result.Unresolved, DocUnresolved{From: from, Edge: edge, Reason: reason, Line: line})
}

func readGHAPermissions(result *DocResult, owner, key string, permissions *yaml.Node) {
	if permissions == nil {
		return
	}
	switch {
	case permissions.Kind == yaml.MappingNode:
		addGHAFact(result, owner, key, "map", permissions.Line)
		for name, grant := range ghaMappings(permissions) {
			switch grant.Value {
			case "read", "write", "none":
				addGHAFact(result, owner, key+"."+name.Value+".grant", grant.Value, name.Line)
			default:
				ghaUnknown(result, owner, key, "unsupported-permission-grant", grant.Line)
			}
		}
	case permissions.Value == "read-all", permissions.Value == "write-all":
		addGHAFact(result, owner, key, permissions.Value, permissions.Line)
	default:
		ghaUnknown(result, owner, key, "unsupported-permission-grant", permissions.Line)
	}
}

func ghaWorkflowCall(on *yaml.Node) *yaml.Node {
	switch {
	case on == nil:
		return nil
	case on.Kind == yaml.ScalarNode && on.Value == "workflow_call":
		return on
	case on.Kind == yaml.SequenceNode:
		for _, event := range on.Content {
			if event.Value == "workflow_call" {
				return event
			}
		}
		return nil
	default:
		return ghaField(on, "workflow_call")
	}
}

func readGHAAction(result *DocResult, owner string, doc *yaml.Node, uses ghaUseOccurrences, slots *ghaSlotReader) {
	runs := ghaField(doc, "runs")
	using := ghaField(runs, "using")
	description := ghaField(doc, "description")
	steps := ghaField(runs, "steps")
	// A malformed action cannot serve as a target. Its written source
	// occurrences are still part of the standalone inventory.
	readGHASteps(result, owner, steps, uses, slots)
	valid := ghaNonemptyString(using) && description != nil && description.Tag == "!!str"
	if valid {
		switch using.Value {
		case "composite":
			valid = validGHACompositeSteps(steps)
		case "docker":
			image := ghaField(runs, "image")
			valid = ghaNonemptyString(image)
			if valid && strings.HasPrefix(image.Value, "docker://") {
				readGHAImage(result, owner, image, len("docker://"))
			}
		case "node12", "node16", "node20", "node24":
			valid = ghaNonemptyString(ghaField(runs, "main"))
		default:
			valid = false
		}
	}
	if !valid {
		result.Incomplete = "unsupported action metadata declaration shape"
	}
}

func validGHACompositeSteps(steps *yaml.Node) bool {
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return false
	}
	for _, step := range steps.Content {
		if step.Kind != yaml.MappingNode {
			return false
		}
		use, run := ghaField(step, "uses"), ghaField(step, "run")
		switch {
		case use != nil && run == nil && ghaNonemptyString(use):
		case run != nil && use == nil && ghaNonemptyString(run) && ghaNonemptyString(ghaField(step, "shell")):
		default:
			return false
		}
		if !validGHACompositeFields(step, use != nil) {
			return false
		}
	}
	return true
}

func validGHACompositeFields(step *yaml.Node, uses bool) bool {
	for name, value := range ghaMappings(step) {
		switch name.Value {
		case "name", "if":
			if value.Kind != yaml.ScalarNode || !validGHAStepInterpolations(value.Value, name.Value == "if") {
				return false
			}
		case "id":
			if value.Kind != yaml.ScalarNode || value.Value == "" {
				return false
			}
		case "continue-on-error":
			if value.Kind != yaml.ScalarNode || (value.Tag != "!!bool" && !ghaWholeExpression(value)) {
				return false
			}
		case "env", "with":
			if (name.Value == "with" && !uses) || !validGHAStepMap(value) {
				return false
			}
		case "working-directory":
			if uses || value.Kind != yaml.ScalarNode || !validGHAStepInterpolations(value.Value, false) {
				return false
			}
		case "uses":
			if strings.Contains(value.Value, "${{") {
				return false
			}
		case "run", "shell":
			if (name.Value == "shell" && uses) || !validGHAStepInterpolations(value.Value, false) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func ghaWholeExpression(node *yaml.Node) bool {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return false
	}
	value := strings.TrimSpace(node.Value)
	body, opened := strings.CutPrefix(value, "${{")
	body, closed := strings.CutSuffix(body, "}}")
	return opened && closed && validGHAStepExpression(body, false)
}

func validGHAStepMap(node *yaml.Node) bool {
	if ghaWholeExpression(node) {
		return true
	}
	if node.Kind != yaml.MappingNode {
		return false
	}
	for key, value := range ghaMappings(node) {
		if key.Kind != yaml.ScalarNode || key.Value == "" || value.Kind != yaml.ScalarNode ||
			!validGHAStepInterpolations(key.Value, false) || !validGHAStepInterpolations(value.Value, false) {
			return false
		}
	}
	return true
}

func ghaNonemptyString(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!str" && n.Value != ""
}

func validGHAContract(call *yaml.Node) bool {
	for _, name := range []string{"inputs", "secrets", "outputs"} {
		decls := ghaField(call, name)
		if decls == nil {
			continue
		}
		if decls.Kind != yaml.MappingNode {
			return false
		}
		for key, spec := range ghaMappings(decls) {
			if !ghaNonemptyString(key) {
				return false
			}
			if name == "secrets" && spec.Kind == yaml.ScalarNode && spec.Tag == "!!null" {
				continue
			}
			if spec.Kind != yaml.MappingNode || (name == "outputs" && ghaField(spec, "value") == nil) {
				return false
			}
			if required := ghaField(spec, "required"); required != nil && required.Tag != "!!bool" {
				return false
			}
			if name == "inputs" {
				switch typ := ghaField(spec, "type"); {
				case !ghaNonemptyString(typ):
					return false
				case typ.Value != "boolean" && typ.Value != "number" && typ.Value != "string":
					return false
				}
				if def := ghaField(spec, "default"); def != nil {
					if def.Kind != yaml.ScalarNode {
						return false
					}
					switch def.Tag {
					case "!!str", "!!bool", "!!int", "!!float":
					default:
						return false
					}
				}
			}
		}
	}
	return true
}

func readGHACall(result *DocResult, owner string, on *yaml.Node) bool {
	call := ghaWorkflowCall(on)
	if call == nil {
		return true
	}
	if on.Kind == yaml.MappingNode &&
		!(call.Kind == yaml.ScalarNode && call.Tag == "!!null") &&
		!(call.Kind == yaml.MappingNode && validGHAContract(call)) {
		return false
	}
	const prefix = "gha.workflow_call"
	addGHAFact(result, owner, prefix, "declared", call.Line)
	for name, spec := range ghaMappings(ghaField(call, "inputs")) {
		key := prefix + ".input." + name.Value
		addGHAFact(result, owner, key+".present", "declared", name.Line)
		typ := ghaField(spec, "type")
		addGHAFact(result, owner, key+".type", typ.Value, typ.Line)
		if required := ghaField(spec, "required"); required != nil && required.Tag == "!!bool" && strings.EqualFold(required.Value, "true") {
			addGHAFact(result, owner, key+".required", "true", required.Line)
		}
		if def := ghaField(spec, "default"); def != nil {
			class := "defaulted"
			if strings.Contains(def.Value, "${{") {
				class = "expression"
			}
			addGHAFact(result, owner, key+".default", class, def.Line)
		}
	}
	for name, spec := range ghaMappings(ghaField(call, "secrets")) {
		key := prefix + ".secret." + name.Value
		addGHAFact(result, owner, key+".present", "declared", name.Line)
		if req := ghaField(spec, "required"); req != nil && req.Tag == "!!bool" && strings.EqualFold(req.Value, "true") {
			addGHAFact(result, owner, key+".required", "true", req.Line)
		}
	}
	for name := range ghaMappings(ghaField(call, "outputs")) {
		addGHAFact(result, owner, prefix+".output."+name.Value+".present", "declared", name.Line)
	}
	return true
}

func readGHAJob(result *DocResult, owner string, job *yaml.Node, uses ghaUseOccurrences, slots *ghaSlotReader) {
	readGHASlots(slots, owner, "gha.job.env", ghaField(job, "env"))
	readGHAPermissions(result, owner, "gha.job.permissions", ghaField(job, "permissions"))
	if container := ghaField(job, "container"); container != nil {
		if container.Kind == yaml.MappingNode {
			container = ghaField(container, "image")
		}
		readGHAImage(result, owner, container, 0)
	}
	for _, service := range ghaMappings(ghaField(job, "services")) {
		readGHAImage(result, owner, ghaField(service, "image"), 0)
	}
	if matrix := ghaField(ghaField(job, "strategy"), "matrix"); matrix != nil {
		ghaUnknown(result, owner, "gha.matrix", "matrix-instances", matrix.Line)
	}
	if key, ref := ghaEntry(job, "uses"); ref != nil {
		readGHAUse(result, owner, ref, key.Line, true, uses)
		for name, input := range ghaMappings(ghaField(job, "with")) {
			class := "literal"
			switch {
			case input.Kind != yaml.ScalarNode || input.Tag == "!!null":
				class = "unknown"
			case strings.Contains(input.Value, "${{"):
				class = "expression"
			}
			addGHAFact(result, owner, "gha.with."+name.Value+".class", class, name.Line)
		}
		if secrets := ghaField(job, "secrets"); secrets != nil && secrets.Kind == yaml.ScalarNode && secrets.Value == "inherit" {
			addGHAFact(result, owner, "gha.secrets.mode", "inherit", secrets.Line)
		} else {
			for name := range ghaMappings(secrets) {
				addGHAFact(result, owner, "gha.secret."+name.Value+".present", "supplied", name.Line)
			}
		}
	}
	readGHASteps(result, owner, ghaField(job, "steps"), uses, slots)
}

func readGHASteps(result *DocResult, owner string, nodes *yaml.Node, uses ghaUseOccurrences, slots *ghaSlotReader) {
	if nodes == nil || nodes.Kind != yaml.SequenceNode {
		return
	}
	for _, step := range nodes.Content {
		if key, use := ghaEntry(step, "uses"); use != nil {
			readGHAUse(result, owner, use, key.Line, false, uses)
		}
		slots.step(owner, step)
		readGHASteps(result, owner, ghaField(step, "parallel"), uses, slots)
	}
}

type ghaUseOccurrence struct {
	owner, edge, raw string
	keyLine          int
}

type ghaUseOccurrences map[ghaUseOccurrence]int

func readGHAUse(result *DocResult, owner string, ref *yaml.Node, keyLine int, workflow bool, uses ghaUseOccurrences) {
	const key = "gha.uses.pin_class"
	var raw string
	if ghaNonemptyString(ref) {
		raw = ref.Value
	}
	kind, class, reason := classifyGHAUse(raw, workflow)
	if kind == ghaContainer {
		readGHAImage(result, owner, ref, len("docker://"))
	}
	addGHAFact(result, owner, key, class, ref.Line)
	if kind == ghaRemote {
		addGHAFact(result, owner, "gha.uses.reference", raw, ref.Line)
	}
	if reason != "" {
		ghaUnknown(result, owner, key, reason, ref.Line)
	}
	if refusal := ghaUseRefusal(kind, raw); refusal != "" {
		edge := "uses_action"
		if workflow {
			edge = "calls_workflow"
		}
		uses[ghaUseOccurrence{owner, edge, ref.Value, keyLine}]++
		result.Unresolved = append(result.Unresolved, DocUnresolved{
			From: owner, Edge: edge, Raw: raw, Reason: refusal, Line: ref.Line,
		})
	}
}

// The job or composite action is the owner. Its per-site facts and this
// source reference share a line. No expression is resolved using the tree.
func readGHAImage(result *DocResult, owner string, value *yaml.Node, prefix int) {
	if value == nil {
		return
	}
	if value.Kind != yaml.ScalarNode || value.Tag != "!!str" || len(value.Value) <= prefix {
		ghaUnknown(result, owner, "runs", "unsupported-image", value.Line)
		appendContainerImageFacts(result, owner, containerImage{pin: "unknown"}, "unknown", value.Line)
		return
	}
	raw := value.Value
	result.CrossFile = append(result.CrossFile, DocCrossFileRef{
		From: owner, Edge: "runs", Raw: raw, Target: raw, Strategy: "image-ref", Line: value.Line,
	})
	image := splitContainerImage(raw[prefix:])
	class := "literal"
	switch {
	case strings.Contains(raw, "${{"):
		image, class = containerImage{pin: "unknown"}, "expression"
		ghaUnknown(result, owner, "runs", "image-expression", value.Line)
	case image.pin == "unknown":
		class = "unknown"
		ghaUnknown(result, owner, "runs", "invalid-image-reference", value.Line)
	}
	appendContainerImageFacts(result, owner, image, class, value.Line)
}

type ghaUseKind int

const (
	ghaInvalid ghaUseKind = iota
	ghaExpression
	ghaLocal
	ghaRemote
	ghaContainer
)

var (
	ghaCommitPattern = regexp.MustCompile("^[[:xdigit:]]{40}$")
	ghaRemotePattern = regexp.MustCompile("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[^@[:space:]\\\\]+)?@[^@[:space:]]+$")
)

// classifyGHAUse validates the reference shape for an action step or reusable
// workflow job, then classifies the pin as it is written.
func classifyGHAUse(raw string, workflow bool) (kind ghaUseKind, pin, reason string) {
	switch {
	case strings.Contains(raw, "${{"):
		return ghaExpression, "unknown", "expression"
	case strings.HasPrefix(raw, "./"), strings.HasPrefix(raw, "$/"):
		if !workflow || ghaWorkflowPath(raw[2:]) {
			return ghaLocal, "local", ""
		}
	case !workflow && strings.HasPrefix(raw, ".\\"):
		// The pinned parser recognizes this as local. The supplied tree has
		// normalized POSIX paths and does not resolve this spelling.
		return ghaLocal, "local", ""
	case !workflow && strings.HasPrefix(raw, "docker://") && len(raw) > len("docker://"):
		return ghaContainer, "container", ""
	case ghaRemotePattern.MatchString(raw):
		repo, version, _ := strings.Cut(raw, "@")
		parts := strings.SplitN(repo, "/", 3)
		if workflow && (len(parts) != 3 || !ghaWorkflowPath(parts[2])) {
			break
		}
		switch {
		case ghaCommitPattern.MatchString(version):
			return ghaRemote, "commit", ""
		case strings.HasPrefix(version, "refs/tags/") && len(version) > len("refs/tags/"):
			return ghaRemote, "tag", ""
		case strings.HasPrefix(version, "refs/heads/") && len(version) > len("refs/heads/"):
			return ghaRemote, "branch", ""
		default:
			return ghaRemote, "unknown", "tag-or-branch"
		}
	}
	return ghaInvalid, "unknown", "invalid-uses"
}

func ghaWorkflowPath(name string) bool {
	if !fs.ValidPath(name) || strings.Contains(name, "\\") || path.Dir(name) != ".github/workflows" {
		return false
	}
	ext := path.Ext(name)
	return ext == ".yml" || ext == ".yaml"
}

func ghaUseRefusal(kind ghaUseKind, raw string) string {
	switch {
	case kind == ghaInvalid:
		return "invalid-uses"
	case kind == ghaExpression:
		return "uses-expression"
	case kind == ghaLocal && strings.Contains(raw, "\\"):
		return "local-path-spelling"
	}
	return ""
}

// Preserve malformed occurrences even when the incumbent reader did not
// emit a reference. For the sites it did emit, pair occurrence counts
// with standalone disclosures instead of returning the same site twice.
func discloseGHAReferenceShapes(result *DocResult, uses ghaUseOccurrences) {
	refs := result.CrossFile[:0]
	for _, ref := range result.CrossFile {
		workflow := ref.Edge == "calls_workflow"
		if !workflow && ref.Edge != "uses_action" {
			refs = append(refs, ref)
			continue
		}
		raw := ref.Raw
		if raw == "" {
			raw = ref.Target
		}
		key := ghaUseOccurrence{ref.From, ref.Edge, raw, ref.Line}
		if uses[key] > 0 {
			uses[key]--
			continue
		}
		kind, _, _ := classifyGHAUse(raw, workflow)
		reason := ghaUseRefusal(kind, raw)
		if reason == "" {
			refs = append(refs, ref)
			continue
		}
		result.Unresolved = append(result.Unresolved, DocUnresolved{
			From: ref.From, Edge: ref.Edge, Raw: raw, Reason: reason, Line: ref.Line,
		})
	}
	result.CrossFile = refs
}
