package extractor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ghaTriggerKey = "gha.workflow.trigger"
	ghaPersistKey = "gha.checkout.persist"
	ghaRefKey     = "gha.checkout.ref"
)

var ghaEventName = regexp.MustCompile(`^[a-z_]+$`)

// readGHATriggers states each event that starts a workflow and, for each
// actions/checkout step, the class of persist-credentials and of the ref. It
// never joins the two. No input text leaves the reader, only event names.
func readGHATriggers(result *DocResult, doc *yaml.Node, workflow, action string) {
	// An alias repeats its anchor's steps. The budget stops a document that
	// expands without end.
	budget := 100_000
	var steps func(owner string, nodes *yaml.Node)
	steps = func(owner string, nodes *yaml.Node) {
		if nodes == nil {
			return
		}
		line := nodes.Line
		if nodes = ghaFollow(nodes); nodes == nil || nodes.Kind != yaml.SequenceNode {
			ghaCheckoutUnknown(result, owner, "unreadable-steps", line)
			return
		}
		for i, node := range nodes.Content {
			if budget--; budget < 0 {
				ghaCheckoutUnknown(result, owner, "expansion-limit", nodes.Line)
				return
			}
			entity := owner + "[" + strconv.Itoa(i) + "]"
			step := ghaFollow(node)
			if step == nil || step.Kind != yaml.MappingNode {
				ghaCheckoutUnknown(result, entity, "unreadable-step", node.Line)
				continue
			}
			readGHACheckout(result, entity, step)
			steps(entity+"/parallel", ghaField(step, "parallel"))
		}
	}
	if workflow != "" {
		readGHAEvents(result, workflow, doc)
		if jobs := ghaField(doc, "jobs"); jobs != nil {
			if followed := ghaFollow(jobs); followed == nil || followed.Kind != yaml.MappingNode {
				ghaCheckoutUnknown(result, workflow, "unreadable-jobs", jobs.Line)
			}
			for key, node := range ghaMappings(ghaFollow(jobs)) {
				job := ghaFollow(node)
				switch {
				case key.Value == "<<" || job == nil || job.Kind != yaml.MappingNode:
					ghaCheckoutUnknown(result, key.Value, "unreadable-job", key.Line)
				case ghaMergedOnly(job, "steps"):
					ghaCheckoutUnknown(result, key.Value+"/steps", "merge-key", job.Line)
				default:
					steps(key.Value+"/steps", ghaField(job, "steps"))
				}
			}
		}
	}
	if action != "" {
		if node := ghaField(doc, "runs"); node != nil {
			switch runs := ghaFollow(node); {
			case runs == nil || runs.Kind != yaml.MappingNode:
				ghaCheckoutUnknown(result, action+"/steps", "unreadable-runs", node.Line)
			case ghaMergedOnly(runs, "steps"):
				ghaCheckoutUnknown(result, action+"/steps", "merge-key", runs.Line)
			default:
				steps(action+"/steps", ghaField(runs, "steps"))
			}
		}
	}
}

// ghaMergedOnly reports that field is not written and a merge key, which is not
// expanded, may supply it.
func ghaMergedOnly(node *yaml.Node, field string) bool {
	written, _ := ghaEntry(node, field)
	merge, _ := ghaEntry(node, "<<")
	return written == nil && merge != nil
}

func ghaCheckoutUnknown(result *DocResult, owner, reason string, line int) {
	ghaUnknown(result, owner, ghaPersistKey, reason, line)
	ghaUnknown(result, owner, ghaRefKey, reason, line)
}

func readGHAEvents(result *DocResult, workflow string, doc *yaml.Node) {
	var keys, values []*yaml.Node
	for key, value := range ghaMappings(doc) {
		if key.Value == "on" {
			keys, values = append(keys, key), append(values, value)
		}
	}
	if len(keys) != 1 {
		reason := "missing-on"
		if len(keys) > 1 {
			reason = "ambiguous-on"
		}
		ghaUnknown(result, workflow, ghaTriggerKey, reason, doc.Line)
		return
	}
	on := ghaFollow(values[0])
	var events []*yaml.Node
	switch {
	case on == nil:
		ghaUnknown(result, workflow, ghaTriggerKey, "unreadable-event", keys[0].Line)
		return
	case on.Kind == yaml.SequenceNode:
		events = on.Content
	case on.Kind == yaml.MappingNode:
		for key := range ghaMappings(on) {
			events = append(events, key)
		}
	case on.Tag != "!!null":
		events = []*yaml.Node{on}
	}
	if len(events) == 0 {
		ghaUnknown(result, workflow, ghaTriggerKey, "empty-on", keys[0].Line)
		return
	}
	var seen []string
	for _, node := range events {
		event := ghaFollow(node)
		if event == nil || event.Kind != yaml.ScalarNode || event.Tag != "!!str" ||
			!ghaEventName.MatchString(event.Value) || slices.Contains(seen, event.Value) {
			ghaUnknown(result, workflow, ghaTriggerKey, "unreadable-event", node.Line)
			continue
		}
		seen = append(seen, event.Value)
		addGHAFact(result, workflow, ghaTriggerKey, event.Value, node.Line)
	}
}

// ghaInput is one checkout input. A reason means it could not be read.
type ghaInput struct {
	node   *yaml.Node
	line   int
	reason string
}

func readGHACheckout(result *DocResult, entity string, step *yaml.Node) {
	var uses, with []*yaml.Node
	merged := false
	for key, value := range ghaMappings(step) {
		switch key.Value {
		case "uses":
			uses = append(uses, value)
		case "with":
			with = append(with, value)
		case "<<":
			merged = true
		}
	}
	if len(uses) == 0 {
		if merged {
			ghaCheckoutUnknown(result, entity, "merge-key", step.Line)
		}
		return
	}
	use := ghaFollow(uses[0])
	if len(uses) > 1 || use == nil || use.Kind != yaml.ScalarNode {
		ghaCheckoutUnknown(result, entity, "unreadable-uses", uses[0].Line)
		return
	}
	// A subpath is another action.
	name, _, ok := strings.Cut(use.Value, "@")
	if !ok || !strings.EqualFold(name, "actions/checkout") {
		return
	}
	line := uses[0].Line
	switch {
	case merged:
		ghaCheckoutUnknown(result, entity, "merge-key", line)
		return
	case len(with) > 1:
		ghaCheckoutUnknown(result, entity, "ambiguous-input", line)
		return
	}
	inputs := map[string]ghaInput{}
	if len(with) == 1 {
		block := ghaFollow(with[0])
		if block == nil || block.Kind != yaml.MappingNode && block.Tag != "!!null" {
			ghaCheckoutUnknown(result, entity, "unreadable-with", with[0].Line)
			return
		}
		for key, value := range ghaMappings(block) {
			if key.Value == "<<" {
				ghaCheckoutUnknown(result, entity, "merge-key", key.Line)
				return
			}
			// Action input names do not depend on case.
			name := strings.ToLower(key.Value)
			input := ghaInput{node: ghaFollow(value), line: value.Line}
			if _, twice := inputs[name]; twice {
				input.reason = "ambiguous-input"
			} else if input.node == nil || input.node.Kind != yaml.ScalarNode {
				input.reason = "unreadable-input"
			}
			inputs[name] = input
		}
	}

	persist, set := inputs["persist-credentials"]
	switch {
	case !set:
		addGHAFact(result, entity, ghaPersistKey, "not-set", line)
	case persist.reason != "":
		ghaUnknown(result, entity, ghaPersistKey, persist.reason, persist.line)
	case strings.Contains(persist.node.Value, "${{"):
		addGHAFact(result, entity, ghaPersistKey, "expression", persist.line)
	default:
		switch strings.ToLower(strings.TrimSpace(persist.node.Value)) {
		case "true":
			addGHAFact(result, entity, ghaPersistKey, "on", persist.line)
		case "false":
			addGHAFact(result, entity, ghaPersistKey, "off", persist.line)
		default:
			ghaUnknown(result, entity, ghaPersistKey, "unsupported-value", persist.line)
		}
	}

	// A repository that names the fork reads its head, whatever the ref says.
	ref, set := inputs["ref"]
	class, reason, at := "not-set", "", line
	if set {
		at = ref.line
		if reason = ref.reason; reason == "" {
			class, reason = classifyGHARef(ref.node.Value)
		}
	}
	if repository, ok := inputs["repository"]; ok && class != "fork-head" {
		other, why := "", repository.reason
		if why == "" {
			other, why = classifyGHARef(repository.node.Value)
		}
		switch {
		case other == "fork-head":
			class, reason = other, ""
			if !set {
				at = repository.line
			}
		case why != "" && reason == "":
			reason, at = why, repository.line
		}
	}
	if reason != "" {
		ghaUnknown(result, entity, ghaRefKey, reason, at)
		return
	}
	addGHAFact(result, entity, ghaRefKey, class, at)
}

var (
	ghaPullRef     = regexp.MustCompile(`(?i)^\s*(refs/)?pull/([^/]+|\$\{\{[^}]*\}\})/(head|merge)\s*$`)
	ghaPullFormat  = regexp.MustCompile(`(?i)^'(refs/)?pull/[^/]+/(head|merge)'$`)
	ghaForkContext = regexp.MustCompile(`^github\.(head_ref$|event\.(pull_request\.(head(\.|$)|merge_commit_sha$)|workflow_run\.(head_|pull_requests(\.\*)?\.head(\.|$))))`)
)

// classifyGHARef is literal, expression or fork-head. A reason means unknown.
func classifyGHARef(value string) (class, reason string) {
	if ghaPullRef.MatchString(value) {
		return "fork-head", ""
	}
	class = "literal"
	for rest := value; ; {
		_, body, found := strings.Cut(rest, "${{")
		if !found {
			return class, reason
		}
		end := ghaExpressionEnd(body)
		if end < 0 {
			return "", "unterminated-expression"
		}
		rest, class = body[end+2:], "expression"
		tokens, ok := ghaStepTokens(body[:end])
		if !ok {
			reason = "expression-parse"
		} else if readsGHAForkHead(tokens) {
			return "fork-head", ""
		}
	}
}

// readsGHAForkHead walks each context chain that starts at github.
func readsGHAForkHead(tokens []string) bool {
	for i := 0; i < len(tokens); i++ {
		if ghaPullFormat.MatchString(tokens[i]) {
			return true
		}
		if !strings.EqualFold(tokens[i], "github") || i > 0 && tokens[i-1] == "." {
			continue
		}
		path := "github"
		for j := i + 1; j+1 < len(tokens); {
			if tokens[j] == "." {
				path += "." + strings.ToLower(tokens[j+1])
				j += 2
				continue
			}
			if tokens[j] != "[" || j+2 >= len(tokens) || tokens[j+2] != "]" {
				break
			}
			switch index := tokens[j+1]; {
			case strings.HasPrefix(index, "'"):
				path += "." + strings.ToLower(strings.Trim(index, "'"))
			case index == "*" || index[0] >= '0' && index[0] <= '9':
				path += ".*"
			default:
				path += ".?"
			}
			j += 3
		}
		if ghaForkContext.MatchString(path) {
			return true
		}
	}
	return false
}
