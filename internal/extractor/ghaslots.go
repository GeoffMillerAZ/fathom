package extractor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// maxGHASlots bounds one file's input slots: aliased maps multiply.
const maxGHASlots = 10_000

// ghaSlotName is a variable or input name that may be written into a fact key.
var ghaSlotName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,255}$`)

type ghaSlotReader struct {
	out   *DocResult
	slots int
	steps map[string]int
}

// readGHASlots writes the entries of one `env` or `with` map as facts under
// prefix: `<prefix>.<NAME>.value_class`, `.references` (the secret names),
// `.mixed` for a secret joined with anything else, and `.cleartext` for a
// literal under a credential-shaped name. No other text of a value is written.
func readGHASlots(r *ghaSlotReader, owner, prefix string, field *yaml.Node) {
	key, value := field, yamlResolve(field)
	if value == nil || value.Tag == "!!null" {
		return
	}
	if value.Kind != yaml.MappingNode {
		reason := "unsupported-form"
		if value.Kind == yaml.ScalarNode && strings.Contains(value.Value, "${{") {
			reason = prefix[strings.LastIndexByte(prefix, '.')+1:] + "-expression"
		}
		ghaUnknown(r.out, owner, prefix, reason, key.Line)
		return
	}
	for name, entry := range ghaMappings(value) {
		if r.slots++; r.slots > maxGHASlots {
			ghaUnknown(r.out, owner, prefix, "read-limit", name.Line)
			return
		}
		if name.Kind != yaml.ScalarNode || !ghaSlotName.MatchString(name.Value) {
			ghaUnknown(r.out, owner, prefix, "name-withheld", name.Line)
			continue
		}
		slot := prefix + "." + name.Value
		got := classifyGHASlot(yamlResolve(entry))
		addGHAFact(r.out, owner, slot+".value_class", got.class, name.Line)
		if got.reason != "" {
			ghaUnknown(r.out, owner, slot, got.reason, name.Line)
		}
		if len(got.secrets) > 0 {
			addGHAFact(r.out, owner, slot+".references", strings.Join(got.secrets, ","), name.Line)
		}
		if got.mixed {
			addGHAFact(r.out, owner, slot+".mixed", "true", name.Line)
		}
		// CredentialKey reads the last dotted segment, and here the whole name counts.
		if got.class == "literal" && got.filled && CredentialKey(strings.ReplaceAll(name.Value, ".", "_")) {
			addGHAFact(r.out, owner, slot+".cleartext", "true", name.Line)
		}
	}
}

// step reads the slots of one step. Steps are numbered per owner in written
// order, a parallel group's steps after the group.
func (r *ghaSlotReader) step(owner string, step *yaml.Node) {
	if r.steps == nil {
		r.steps = map[string]int{}
	}
	prefix := "gha.step." + strconv.Itoa(r.steps[owner])
	r.steps[owner]++
	readGHASlots(r, owner, prefix+".env", ghaField(step, "env"))
	readGHASlots(r, owner, prefix+".with", ghaField(step, "with"))
}

type ghaSlot struct {
	class, reason string
	secrets       []string
	mixed, filled bool
}

// ghaContextScan collects what the expressions of one value read.
type ghaContextScan struct {
	secrets []string
	reason  string
}

// context notes a named context and the tokens that follow it.
func (s *ghaContextScan) context(name string, rest []string) {
	at := func(i int) string {
		if i < len(rest) {
			return rest[i]
		}
		return ""
	}
	secrets, github := strings.EqualFold(name, "secrets"), strings.EqualFold(name, "github")
	if !secrets && !github {
		return
	}
	var property string
	switch {
	case at(0) == "." && at(1) != "*":
		property = at(1)
	case at(0) == "[" && at(2) == "]" && strings.HasPrefix(at(1), "'"):
		property = strings.Trim(at(1), "'")
	case at(0) == "[" && at(1) != "*":
		s.reason = "computed-secret-name"
		return
	}
	switch {
	case property == "" && secrets:
		s.reason = "whole-secrets-context"
	case property == "":
		s.reason = "whole-github-context"
	case github:
		if strings.EqualFold(property, "token") {
			s.secrets = append(s.secrets, "github.token")
		}
	case ghaIdentifier(property) && ghaSlotName.MatchString(property):
		s.secrets = append(s.secrets, property)
	default:
		s.reason = "computed-secret-name"
	}
}

// classifyGHASlot is the class of one written value.
func classifyGHASlot(value *yaml.Node) ghaSlot {
	if value == nil || value.Kind != yaml.ScalarNode {
		return ghaSlot{class: "unknown", reason: "unsupported-form"}
	}
	if value.Tag == "!!null" {
		return ghaSlot{class: "literal"}
	}
	if !strings.Contains(value.Value, "${{") {
		return ghaSlot{class: "literal", filled: value.Value != ""}
	}
	var scan ghaContextScan
	source, bare, count := value.Value, false, 0
	for {
		text, body, found := strings.Cut(source, "${{")
		if !found {
			bare = bare && strings.TrimSpace(source) == ""
			break
		}
		end, quoted := -1, false
		for i := 0; i+1 < len(body); i++ {
			if body[i] == '\'' {
				quoted = !quoted
			} else if !quoted && body[i:i+2] == "}}" {
				end = i
				break
			}
		}
		if end < 0 {
			return ghaSlot{class: "unknown", reason: "unparsed-expression"}
		}
		tokens, ok := ghaStepTokens(body[:end])
		parser := ghaStepExpression{tokens: tokens, scan: &scan}
		if !ok || !parser.expression(0) || len(parser.tokens) != 0 {
			return ghaSlot{class: "unknown", reason: "unparsed-expression"}
		}
		count++
		bare = count == 1 && strings.TrimSpace(text) == "" && ghaBareReference(tokens)
		source = body[end+2:]
	}
	if scan.reason != "" {
		return ghaSlot{class: "unknown", reason: scan.reason}
	}
	if len(scan.secrets) == 0 {
		return ghaSlot{class: "expression"}
	}
	slices.Sort(scan.secrets)
	return ghaSlot{class: "secret-reference", secrets: slices.Compact(scan.secrets), mixed: !bare}
}

// ghaBareReference reports an expression that is one secret and nothing else.
func ghaBareReference(tokens []string) bool {
	switch {
	case len(tokens) == 3 && tokens[1] == ".":
	case len(tokens) == 4 && tokens[1] == "[" && tokens[3] == "]":
	default:
		return false
	}
	return strings.EqualFold(tokens[0], "secrets") || strings.EqualFold(tokens[0], "github")
}
