package extractor

import (
	"bytes"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// documentStructure judges a workflow's shape, apart from the YAML check: a
// structure error is no syntax error. It is false for action metadata files and
// YAML below a folder of .github/workflows, which are not judged.
func (x *GitHubActionsDocExtractor) documentStructure(relPath string, src []byte) (SyntaxReport, bool) {
	if !strings.HasSuffix("/"+path.Dir(relPath), "/.github/workflows") {
		return SyntaxReport{}, false
	}
	return workflowStructure(src), true
}

// ReadNativeStructure reports the places a parsed file's shape breaks what its
// reader requires. It is false for a file no reader judges. A report with nil
// positions is a check that did not finish.
func ReadNativeStructure(e Extractor, relPath string, src []byte) (SyntaxReport, bool) {
	if x, ok := e.(interface {
		documentStructure(string, []byte) (SyntaxReport, bool)
	}); ok {
		return x.documentStructure(relPath, src)
	}
	return SyntaxReport{}, false
}

// ghaVisitLimit bounds the nodes one check visits, since aliases can repeat a
// subtree without end.
const ghaVisitLimit = 100_000

type ghaStructure struct {
	report SyntaxReport
	visits int
}

type ghaRule func(*ghaStructure, *yaml.Node)

// workflowStructure reports the places a workflow's shape breaks the workflow
// syntax. A position carries a key name of the syntax, never text of the file.
// The report is empty of positions (nil) when the check did not finish.
func workflowStructure(src []byte) SyntaxReport {
	s := &ghaStructure{report: cleanSyntax()}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(src)).Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return SyntaxReport{}
	}
	if len(doc.Content) == 0 {
		s.missing(&yaml.Node{Line: 1, Column: 1}, "jobs")
		return s.report
	}
	root := doc.Content[0]
	seen := s.section(root, ghaNonEmpty, ghaExact, map[string]ghaRule{
		"name": ghaText, "run-name": ghaString, "on": (*ghaStructure).events,
		"permissions": (*ghaStructure).permissions, "env": (*ghaStructure).env,
		"defaults": (*ghaStructure).defaults, "concurrency": (*ghaStructure).concurrency,
		"jobs":       func(s *ghaStructure, n *yaml.Node) { s.each(n, ghaNonEmpty, ghaFold, (*ghaStructure).job) },
		"cache-mode": ghaAny,
	}, nil)
	if root.Kind == yaml.MappingNode {
		s.require(root, seen, "on", "jobs")
	}
	if s.visits > ghaVisitLimit {
		return SyntaxReport{}
	}
	return s.report
}

const (
	ghaNonEmpty = false
	ghaMayEmpty = true
	ghaExact    = false
	ghaFold     = true
)

func (s *ghaStructure) bad(n *yaml.Node) {
	s.report.add(SyntaxPosition{Line: n.Line, Column: n.Column, EndLine: n.Line, Kind: "error"})
}

func (s *ghaStructure) missing(n *yaml.Node, key string) {
	s.report.add(SyntaxPosition{Line: n.Line, Column: n.Column, EndLine: n.Line, Kind: "missing", Expected: key})
}

func (s *ghaStructure) require(at *yaml.Node, seen map[string]*yaml.Node, keys ...string) {
	for _, key := range keys {
		if seen[key] == nil {
			s.missing(at, key)
		}
	}
}

// follow resolves aliases and counts the visit. It returns nil past the limit
// and for an alias of a node that holds it.
func (s *ghaStructure) follow(n *yaml.Node) *yaml.Node {
	s.visits++
	if s.visits > ghaVisitLimit {
		return nil
	}
	return ghaFollow(n)
}

// pairs walks a mapping's entries, refusing other shapes, merge keys,
// duplicates and, unless it may be, emptiness.
func (s *ghaStructure) pairs(n *yaml.Node, mayEmpty, fold bool, visit func(id string, key, value *yaml.Node)) {
	if n = s.follow(n); n == nil {
		return
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		if !mayEmpty {
			s.bad(n)
		}
		return
	}
	if n.Kind != yaml.MappingNode {
		s.bad(n)
		return
	}
	if !mayEmpty && len(n.Content) == 0 {
		s.bad(n)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := s.follow(n.Content[i])
		if key == nil {
			return
		}
		id := key.Value
		if fold {
			id = strings.ToLower(id)
		}
		if key.Kind != yaml.ScalarNode || id == "" || id == "<<" || seen[id] {
			s.bad(n.Content[i])
			continue
		}
		seen[id] = true
		visit(id, n.Content[i], n.Content[i+1])
	}
}

// section checks a mapping of known keys. An unknown key goes to other, and is
// an error when other is nil. It returns the keys written, by name.
func (s *ghaStructure) section(n *yaml.Node, mayEmpty, fold bool, rules map[string]ghaRule, other ghaRule) map[string]*yaml.Node {
	seen := map[string]*yaml.Node{}
	s.pairs(n, mayEmpty, fold, func(id string, key, value *yaml.Node) {
		rule := rules[id]
		if rule == nil {
			rule = other
		}
		if rule == nil {
			s.bad(key)
			return
		}
		seen[id] = key
		if value = s.follow(value); value != nil {
			rule(s, value)
		}
	})
	return seen
}

// each checks a mapping whose keys are names the author chose.
func (s *ghaStructure) each(n *yaml.Node, mayEmpty, fold bool, rule ghaRule) {
	s.section(n, mayEmpty, fold, nil, rule)
}

func ghaAny(*ghaStructure, *yaml.Node) {}

// ghaString is a non-empty scalar, ghaText a scalar that may be empty.
func ghaString(s *ghaStructure, n *yaml.Node) {
	if n.Kind != yaml.ScalarNode || n.Value == "" {
		s.bad(n)
	}
}

func ghaText(s *ghaStructure, n *yaml.Node) {
	if n.Kind != yaml.ScalarNode {
		s.bad(n)
	}
}

func ghaExpr(n *yaml.Node) bool {
	v := strings.TrimSpace(n.Value)
	return n.Kind == yaml.ScalarNode && strings.HasPrefix(v, "${{") && strings.HasSuffix(v, "}}") && strings.Count(v, "${{") == 1
}

// ghaTextExpr is an expression written as a string, which stands for a whole
// section.
func ghaTextExpr(n *yaml.Node) bool { return n.Tag == "!!str" && ghaExpr(n) }

func (s *ghaStructure) expression(n *yaml.Node) {
	if !ghaExpr(n) {
		s.bad(n)
	}
}

func ghaBool(s *ghaStructure, n *yaml.Node) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" && !ghaTextExpr(n) {
		s.bad(n)
	}
}

func ghaPositive(integer bool) ghaRule {
	return func(s *ghaStructure, n *yaml.Node) {
		if n.Kind == yaml.ScalarNode && ghaTextExpr(n) {
			return
		}
		ok := n.Kind == yaml.ScalarNode && (n.Tag == "!!int" || n.Tag == "!!float" && !integer)
		if ok {
			v, err := strconv.ParseFloat(n.Value, 64)
			ok = err == nil && v > 0
		}
		if !ok {
			s.bad(n)
		}
	}
}

func (s *ghaStructure) list(n *yaml.Node, mayEmpty bool, rule ghaRule) {
	if n.Kind != yaml.SequenceNode || !mayEmpty && len(n.Content) == 0 {
		s.bad(n)
		return
	}
	for _, item := range n.Content {
		if item = s.follow(item); item != nil {
			rule(s, item)
		}
	}
}

func ghaStrings(s *ghaStructure, n *yaml.Node) { s.list(n, false, ghaString) }

// ghaNeeds is one job name or a list of them. GitHub's workflow schema accepts
// an empty list, which actionlint rejects.
func ghaNeeds(s *ghaStructure, n *yaml.Node) {
	if n.Kind == yaml.SequenceNode && len(n.Content) == 0 {
		return
	}
	ghaStringOrStrings(s, n)
}

func ghaStringOrStrings(s *ghaStructure, n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		ghaString(s, n)
		return
	}
	s.list(n, false, ghaString)
}

func ghaOneOf(values ...string) ghaRule {
	return func(s *ghaStructure, n *yaml.Node) {
		if n.Kind != yaml.ScalarNode || !slices.Contains(values, n.Value) {
			s.bad(n)
		}
	}
}

func (s *ghaStructure) events(n *yaml.Node) {
	bare := func(s *ghaStructure, n *yaml.Node) {
		if n.Kind != yaml.ScalarNode || n.Value == "" || n.Value == "schedule" {
			s.bad(n)
		}
	}
	switch n.Kind {
	case yaml.ScalarNode:
		bare(s, n)
	case yaml.SequenceNode:
		s.list(n, false, bare)
	case yaml.MappingNode:
		s.pairs(n, ghaNonEmpty, ghaExact, func(id string, _, value *yaml.Node) {
			if value = s.follow(value); value != nil {
				s.event(id, value)
			}
		})
	default:
		s.bad(n)
	}
}

func (s *ghaStructure) event(name string, n *yaml.Node) {
	rules := map[string]ghaRule{}
	switch name {
	case "schedule":
		s.list(n, false, func(s *ghaStructure, n *yaml.Node) {
			s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"cron": ghaString, "timezone": ghaString}, nil)
		})
		return
	case "workflow_dispatch":
		rules["inputs"] = func(s *ghaStructure, n *yaml.Node) {
			s.each(n, ghaMayEmpty, ghaFold, (*ghaStructure).dispatchInput)
		}
	case "repository_dispatch":
		rules["types"] = ghaStringOrStrings
	case "workflow_call":
		rules["inputs"] = func(s *ghaStructure, n *yaml.Node) {
			s.each(n, ghaMayEmpty, ghaFold, (*ghaStructure).callInput)
		}
		rules["secrets"] = func(s *ghaStructure, n *yaml.Node) {
			s.each(n, ghaMayEmpty, ghaFold, func(s *ghaStructure, n *yaml.Node) {
				s.section(n, ghaMayEmpty, ghaExact, map[string]ghaRule{"description": ghaText, "required": ghaBool}, nil)
			})
		}
		rules["outputs"] = func(s *ghaStructure, n *yaml.Node) {
			s.each(n, ghaMayEmpty, ghaFold, func(s *ghaStructure, n *yaml.Node) {
				seen := s.section(n, ghaMayEmpty, ghaExact, map[string]ghaRule{"description": ghaText, "value": ghaString}, nil)
				s.require(n, seen, "value")
			})
		}
	case "image_version":
		rules["names"], rules["versions"] = ghaStrings, ghaStrings
	default:
		for _, key := range []string{"types", "branches", "branches-ignore", "tags", "tags-ignore", "paths", "paths-ignore", "workflows"} {
			rules[key] = ghaStringOrStrings
		}
	}
	s.section(n, ghaMayEmpty, ghaExact, rules, nil)
}

func (s *ghaStructure) dispatchInput(n *yaml.Node) {
	s.section(n, ghaMayEmpty, ghaExact, map[string]ghaRule{
		"description": ghaText, "required": ghaBool, "default": ghaText, "options": ghaStrings,
		"type": ghaOneOf("string", "number", "boolean", "choice", "environment"),
	}, nil)
}

func (s *ghaStructure) callInput(n *yaml.Node) {
	seen := s.section(n, ghaMayEmpty, ghaExact, map[string]ghaRule{
		"description": ghaText, "required": ghaBool, "default": ghaText,
		"type": ghaOneOf("boolean", "number", "string"),
	}, nil)
	s.require(n, seen, "type")
}

func (s *ghaStructure) permissions(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		ghaString(s, n)
		return
	}
	s.each(n, ghaMayEmpty, ghaFold, ghaString)
}

func (s *ghaStructure) env(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		s.expression(n)
		return
	}
	s.each(n, ghaNonEmpty, ghaFold, ghaText)
}

func (s *ghaStructure) defaults(n *yaml.Node) {
	seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"run": func(s *ghaStructure, n *yaml.Node) {
		s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"shell": ghaString, "working-directory": ghaString}, nil)
	}}, nil)
	s.require(n, seen, "run")
}

func (s *ghaStructure) concurrency(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		ghaString(s, n)
		return
	}
	seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{
		"group": ghaString, "cancel-in-progress": ghaBool, "queue": ghaAny,
	}, nil)
	s.require(n, seen, "group")
}

func (s *ghaStructure) environment(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		ghaString(s, n)
		return
	}
	seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"name": ghaString, "url": ghaString, "deployment": ghaBool}, nil)
	s.require(n, seen, "name")
}

func (s *ghaStructure) runsOn(n *yaml.Node) {
	if ghaTextExpr(n) {
		return
	}
	if n.Kind != yaml.MappingNode {
		ghaStringOrStrings(s, n)
		return
	}
	s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"group": ghaString, "labels": func(s *ghaStructure, n *yaml.Node) {
		if !ghaTextExpr(n) {
			ghaStringOrStrings(s, n)
		}
	}}, nil)
}

func (s *ghaStructure) strategy(n *yaml.Node) {
	combinations := func(s *ghaStructure, n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			s.expression(n)
			return
		}
		s.list(n, false, func(s *ghaStructure, n *yaml.Node) {
			if n.Kind == yaml.ScalarNode {
				s.expression(n)
				return
			}
			s.each(n, ghaNonEmpty, ghaFold, ghaAny)
		})
	}
	s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{
		"fail-fast": ghaBool, "max-parallel": ghaPositive(true),
		"matrix": func(s *ghaStructure, n *yaml.Node) {
			if n.Kind == yaml.ScalarNode {
				s.expression(n)
				return
			}
			s.section(n, ghaNonEmpty, ghaFold, map[string]ghaRule{"include": combinations, "exclude": combinations},
				func(s *ghaStructure, n *yaml.Node) {
					if n.Kind == yaml.ScalarNode {
						s.expression(n)
					} else if n.Kind != yaml.SequenceNode || len(n.Content) == 0 {
						s.bad(n)
					}
				})
		},
	}, nil)
}

func (s *ghaStructure) container(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		ghaString(s, n)
		return
	}
	ports := func(s *ghaStructure, n *yaml.Node) { s.list(n, true, ghaString) }
	seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{
		"image": ghaString, "env": (*ghaStructure).env, "ports": ports, "volumes": ports, "options": ghaText,
		"credentials": func(s *ghaStructure, n *yaml.Node) {
			if ghaTextExpr(n) {
				return
			}
			seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"username": ghaString, "password": ghaString}, nil)
			s.require(n, seen, "username", "password")
		},
	}, nil)
	s.require(n, seen, "image")
}

func (s *ghaStructure) snapshot(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode {
		ghaString(s, n)
		return
	}
	seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{"image-name": ghaString, "version": ghaString, "if": ghaString}, nil)
	s.require(n, seen, "image-name")
}

func (s *ghaStructure) job(n *yaml.Node) {
	seen := s.section(n, ghaNonEmpty, ghaExact, map[string]ghaRule{
		"name": ghaText, "needs": ghaNeeds, "runs-on": (*ghaStructure).runsOn,
		"permissions": (*ghaStructure).permissions, "environment": (*ghaStructure).environment,
		"concurrency": (*ghaStructure).concurrency, "env": (*ghaStructure).env,
		"defaults": (*ghaStructure).defaults, "if": ghaString,
		"outputs":         func(s *ghaStructure, n *yaml.Node) { s.each(n, ghaNonEmpty, ghaFold, ghaText) },
		"steps":           func(s *ghaStructure, n *yaml.Node) { s.steps(n, 0) },
		"timeout-minutes": ghaPositive(false), "strategy": (*ghaStructure).strategy,
		"continue-on-error": ghaBool, "container": (*ghaStructure).container,
		"services": func(s *ghaStructure, n *yaml.Node) {
			if !ghaTextExpr(n) {
				s.each(n, ghaNonEmpty, ghaFold, (*ghaStructure).container)
			}
		},
		"uses": ghaString,
		"with": func(s *ghaStructure, n *yaml.Node) { s.each(n, ghaNonEmpty, ghaFold, ghaText) },
		"secrets": func(s *ghaStructure, n *yaml.Node) {
			if n.Kind == yaml.ScalarNode {
				ghaOneOf("inherit")(s, n)
				return
			}
			s.each(n, ghaNonEmpty, ghaFold, ghaText)
		},
		"snapshot": (*ghaStructure).snapshot, "cache-mode": ghaAny,
	}, nil)
	n = ghaFollow(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	if seen["uses"] == nil {
		s.require(n, seen, "runs-on", "steps")
		for _, key := range []string{"with", "secrets"} {
			if seen[key] != nil {
				s.bad(seen[key])
			}
		}
		return
	}
	for _, key := range []string{"runs-on", "environment", "outputs", "env", "defaults", "steps", "timeout-minutes", "continue-on-error", "container"} {
		if seen[key] != nil {
			s.bad(seen[key])
		}
	}
}

func (s *ghaStructure) steps(n *yaml.Node, depth int) {
	if depth > 64 {
		s.visits = ghaVisitLimit + 1
		return
	}
	s.list(n, false, func(s *ghaStructure, n *yaml.Node) { s.step(n, depth) })
}

// step checks one step by what it does: run a script, use an action, or
// control background steps.
func (s *ghaStructure) step(n *yaml.Node, depth int) {
	written := map[string]*yaml.Node{}
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			written[n.Content[i].Value] = n.Content[i+1]
		}
	}
	rules := map[string]ghaRule{
		"id": ghaString, "if": ghaString, "name": ghaText, "env": (*ghaStructure).env,
		"continue-on-error": ghaBool, "timeout-minutes": ghaPositive(false), "background": ghaBool,
	}
	switch {
	case written["run"] != nil:
		rules["run"], rules["shell"], rules["working-directory"] = ghaString, ghaString, ghaString
	case written["uses"] != nil:
		rules["uses"] = ghaString
		docker := strings.HasPrefix(written["uses"].Value, "docker://")
		rules["with"] = func(s *ghaStructure, n *yaml.Node) {
			s.section(n, ghaNonEmpty, ghaFold, nil, func(s *ghaStructure, n *yaml.Node) { ghaText(s, n) })
			if _, entrypoint := ghaEntry(n, "entrypoint"); docker && entrypoint != nil {
				ghaString(s, entrypoint)
			}
		}
	case written["parallel"] != nil:
		rules["parallel"] = func(s *ghaStructure, n *yaml.Node) { s.steps(n, depth+1) }
	case written["wait"] != nil || written["wait-all"] != nil || written["cancel"] != nil:
		rules["wait"], rules["wait-all"], rules["cancel"] = ghaAny, ghaAny, ghaAny
	default:
		if n.Kind == yaml.MappingNode {
			s.missing(n, "run")
		}
	}
	s.section(n, ghaNonEmpty, ghaExact, rules, nil)
}
