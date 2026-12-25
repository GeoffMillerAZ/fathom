package view

import (
	"io/fs"
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func composeLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	out = composeIncludeLinks(file, byPath, out)
	out = inFileNameLinks(file, byPath, out)
	merged := make(map[string]map[string]bool)
	for _, u := range file.Result.Unresolved {
		if u.Reason != "merged-configuration" {
			continue
		}
		if merged[u.From] == nil {
			merged[u.From] = make(map[string]bool)
		}
		merged[u.From][u.Edge] = true
	}
	services := make(map[string]map[string]lang.Fact)
	for _, fact := range file.Result.Facts {
		if strings.HasPrefix(fact.Key, "compose.build.") || strings.HasPrefix(fact.Key, "compose.extends.") {
			evidence := services[fact.Entity]
			if evidence == nil {
				evidence = make(map[string]lang.Fact)
				services[fact.Entity] = evidence
			}
			evidence[fact.Key] = fact
		}
	}
	for service, facts := range services {
		if context, ok := facts["compose.build.context_class"]; ok {
			dockerfile := facts["compose.build.dockerfile_class"]
			if dockerfile.Value != "inline" {
				link := composeSourceLink(file, service, "build_dockerfile", "build-context", dockerfile.Line)
				if link.Line == 0 {
					link.Line = context.Line
				}
				base := facts["compose.build.context"].Value
				name := facts["compose.build.dockerfile"].Value
				target := path.Join(path.Dir(file.Path), base, name)
				// Compose deep-merges an auto-loaded override file over its base
				// file, so a value the override leaves defaulted comes from there.
				overridden := composeOverrideFile(file.Path) && (context.Value == "defaulted" || dockerfile.Value == "defaulted")
				link.Reason = composeSourceReason(file, base, name, context.Value, dockerfile.Value, target,
					overridden || merged[service]["compose.build.context"] || merged[service]["compose.build.dockerfile"])
				// Only a build context takes this prefix as a Git repository.
				if link.Reason == "" && strings.HasPrefix(base, "github.com/") {
					link.Reason = "remote"
				}
				if link.Reason == "" {
					link.To, link.Reason = composeBuildTarget(byPath, target)
				}
				if link.To != nil {
					link.Status = "linked"
				}
				link.missingIfAbsent(byPath, target)
				if link.Reason != "remote" {
					_, hasExtends := facts["compose.extends.service_class"]
					link.Operands = composeOperands(facts, !composeOverrideFile(file.Path) && !hasExtends, "context", "compose.build.context", "dockerfile", "compose.build.dockerfile")
				}
				out = append(out, link)
			}
		}
		if targetService, ok := facts["compose.extends.service_class"]; ok {
			targetFile := facts["compose.extends.file"]
			targetClass := facts["compose.extends.file_class"]
			link := composeSourceLink(file, service, "extends", "repo-path", targetFile.Line)
			if link.Line == 0 {
				link.Line = targetService.Line
			}
			name := facts["compose.extends.service"].Value
			target := file.Path
			if targetFile.Value != "" {
				target = path.Join(path.Dir(file.Path), targetFile.Value)
			}
			link.Reason = composeSourceReason(file, targetFile.Value, "", targetClass.Value, targetService.Value, target,
				merged[service]["compose.extends.file"] || merged[service]["compose.extends.service"])
			if link.Reason == "" {
				link.To, link.Reason = composeExtendsTarget(byPath, target, name)
			}
			if link.To != nil {
				link.Status = "linked"
			}
			link.missingIfAbsent(byPath, target)
			if link.Reason != "remote" {
				link.Operands = composeOperands(facts, false, "path", "compose.extends.file")
			}
			out = append(out, link)
		}
	}
	return out
}

// composeOperands reads each role's operand from its facts, given as role
// and fact key pairs in the order the reader combines them: the value
// fact's range or withheld reason, else the class fact's withheld reason,
// else not-written where the default applies. A role with no written value and
// no default (an extends with no file, a value of another type) has none.
func composeOperands(facts map[string]lang.Fact, defaultsApply bool, pairs ...string) []LinkOperand {
	var ops []LinkOperand
	for i := 0; i+1 < len(pairs); i += 2 {
		role, key := pairs[i], pairs[i+1]
		value, class := facts[key], facts[key+"_class"]
		if op, ok := linkOperand(role, value.Range, value.RangeWithheld); ok {
			ops = append(ops, op)
		} else if op, ok := linkOperand(role, nil, class.RangeWithheld); ok {
			ops = append(ops, op)
		} else if defaultsApply && class.Value == "defaulted" {
			ops = append(ops, LinkOperand{Role: role, Withheld: lang.RangeNotWritten})
		}
	}
	return ops
}

// composeOverrideFile reports Compose's auto-loaded override file names
// (compose-go cli.DefaultOverrideFileNames).
func composeOverrideFile(name string) bool {
	switch path.Base(name) {
	case "compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml":
		return true
	}
	return false
}

func composeSourceLink(file FileResult, owner, edge, strategy string, line int) Link {
	return Link{
		Family: "docker-compose", Edge: edge, From: LinkEnd{Path: file.Path, Key: owner},
		Strategy: strategy, Line: line, Status: "unknown",
	}
}

func composeSourceReason(file FileResult, base, value, baseClass, valueClass, target string, merge bool) string {
	switch {
	case unreadableLinkFile(file):
		return "unreadable"
	case merge || baseClass == "expression" || valueClass == "expression":
		return "needs-render"
	case baseClass == "unknown" || valueClass == "unknown":
		return "unreadable"
	case rootedComposeInclude(base) || rootedComposeInclude(value) || !fs.ValidPath(target):
		return "outside-tree"
	case strings.Contains(base, "://") || strings.HasPrefix(base, "git@"):
		return "remote"
	}
	return ""
}

func composeBuildTarget(byPath map[string][]FileResult, target string) (*LinkEnd, string) {
	matches := byPath[target]
	switch {
	case len(matches) > 1:
		return nil, "ambiguous"
	case len(matches) == 0 && unreadableLinkParent(byPath, target):
		return nil, "unreadable"
	case len(matches) == 0:
		return nil, "target-not-in-tree"
	}
	file := matches[0]
	skip := file.Result.Skipped
	if file.Err != "" || file.Result.Incomplete || (skip != "" && skip != lang.SkipUnclassified) {
		return nil, "unreadable"
	}
	// The declaration establishes the candidate path even if the file
	// has a custom basename and was not claimed by a dialect.
	return &LinkEnd{Path: file.Path}, ""
}

func composeExtendsTarget(byPath map[string][]FileResult, target, name string) (*LinkEnd, string) {
	matches := byPath[target]
	switch {
	case len(matches) > 1:
		return nil, "ambiguous"
	case len(matches) == 0 && unreadableLinkParent(byPath, target):
		return nil, "unreadable"
	case len(matches) == 0:
		return nil, "target-not-in-tree"
	}
	file := matches[0]
	if unreadableLinkFile(file) || file.Result.Dialect != "docker-compose" {
		return nil, "unreadable"
	}
	var end *LinkEnd
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind == "ComposeService" && symbol.Name == name {
			if end != nil {
				return nil, "ambiguous"
			}
			end = &LinkEnd{Path: file.Path, Key: symbol.Key}
		}
	}
	if end == nil {
		return nil, "target-not-in-tree"
	}
	return end, ""
}
