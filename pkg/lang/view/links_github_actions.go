package view

import (
	"io/fs"
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func githubActionsLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	out = inFileNameLinks(file, byPath, out)
	out = workflowRunSites(file, byPath, out)
	for _, ref := range file.Result.References {
		if ref.Edge == "calls_workflow" || ref.Edge == "uses_action" {
			out = append(out, withPathOperand(ghaSourceLink(file, byPath, ref, ""), ref.Range, ref.RangeWithheld))
		}
	}
	for _, u := range file.Result.Unresolved {
		if u.Edge != "calls_workflow" && u.Edge != "uses_action" {
			continue
		}
		switch u.Reason {
		case "no-target", "invalid-uses", "uses-expression", "local-path-spelling":
			ref := lang.Reference{From: u.From, Edge: u.Edge, Raw: u.Raw, Strategy: "repo-root", Line: u.Line}
			out = append(out, withPathOperand(ghaSourceLink(file, byPath, ref, u.Reason), u.Range, u.RangeWithheld))
		}
	}
	return out
}

func ghaSourceLink(file FileResult, byPath map[string][]FileResult, ref lang.Reference, disclosure string) Link {
	raw := ref.Raw
	if raw == "" {
		raw = ref.To
	}
	link := Link{
		Family: "github-actions", Edge: ref.Edge, From: LinkEnd{Path: file.Path, Key: ref.From},
		Strategy: ref.Strategy, Line: ref.Line, Status: "unknown",
	}
	workflow := ref.Edge == "calls_workflow"
	switch {
	case unreadableLinkFile(file), disclosure == "invalid-uses":
		link.Reason = "unreadable"
	case disclosure == "local-path-spelling":
		link.Strategy, link.Reason = "action-metadata", "unreadable"
	case disclosure == "uses-expression", strings.Contains(raw, "${{"):
		link.Reason = "needs-render"
	case !strings.HasPrefix(raw, "./") && !strings.HasPrefix(raw, "$/"):
		link.Reason = "remote"
	case !workflow:
		link.Strategy = "action-metadata"
		link.To, link.Reason = ghaActionTarget(raw, byPath)
		if link.Reason == reasonAbsent && !nestedWorkflowTree(file.Path) {
			ghaMissingAction(&link, path.Clean(raw[2:]), byPath)
		}
	default:
		target := raw[2:]
		if !fs.ValidPath(target) || path.Dir(target) != ".github/workflows" {
			link.Reason = reasonAbsent
			if escapesTree(".", target) || path.IsAbs(target) {
				link.Reason = "outside-tree"
			}
			return link
		}
		link.To, link.Reason = ghaWorkflowTarget(byPath[target])
		if len(byPath[target]) == 0 && unreadableLinkParent(byPath, target) {
			link.Reason = "unreadable"
		}
		if !nestedWorkflowTree(file.Path) {
			link.missingIfAbsent(byPath, target)
		}
	}
	if link.To != nil {
		link.Status = "linked"
		if ref.Edge == "calls_workflow" {
			link.Checks = ghaContractChecks(file.Result.Facts, ref.From, byPath[link.To.Path][0].Result.Facts, link.To.Key)
		}
	}
	return link
}

func ghaActionTarget(raw string, byPath map[string][]FileResult) (*LinkEnd, string) {
	if strings.Contains(raw, "\\") {
		return nil, "unreadable"
	}
	if path.IsAbs(raw[2:]) {
		return nil, "outside-tree"
	}
	dir := path.Clean(raw[2:])
	if !fs.ValidPath(dir) {
		return nil, "outside-tree"
	}
	paths := []string{path.Join(dir, "action.yml"), path.Join(dir, "action.yaml")}
	// The runner loads action.yml, and action.yaml only when action.yml is absent.
	match := byPath[paths[0]]
	if len(match) == 0 {
		match = byPath[paths[1]]
	}
	switch len(match) {
	case 0:
		if unreadableLinkParent(byPath, paths[0]) {
			return nil, "unreadable"
		}
		return nil, "target-not-in-tree"
	case 1:
		f := match[0]
		if unreadableLinkFile(f) || f.Result.Dialect != "github-actions" {
			return nil, "unreadable"
		}
		var end *LinkEnd
		for _, symbol := range f.Result.Symbols {
			if symbol.Kind == "GHAActionDef" {
				if end != nil {
					return nil, "ambiguous"
				}
				end = &LinkEnd{Path: f.Path, Key: symbol.Key}
			}
		}
		if end != nil {
			return end, ""
		}
		return nil, "target-not-in-tree"
	default:
		return nil, "ambiguous"
	}
}

// nestedWorkflowTree reports a file under a .github directory below the root.
// GitHub does not run it here, so the root its local paths start at is unknown.
func nestedWorkflowTree(name string) bool { return strings.Contains(name, "/.github/") }

// ghaMissingAction states a missing action where its directory holds no
// metadata file and no Dockerfile. A step may use an action that an earlier
// step checked out, under a directory the tree does not hold.
func ghaMissingAction(link *Link, dir string, byPath map[string][]FileResult) {
	for _, name := range []string{"action.yml", "action.yaml", "Dockerfile"} {
		if len(byPath[path.Join(dir, name)]) > 0 {
			return
		}
	}
	first, _, _ := strings.Cut(dir, "/")
	if first != "." && !holdsFiles(byPath, first) {
		link.Reason = "runtime-path"
		return
	}
	link.missing(path.Join(dir, "action.yml"))
}

func holdsFiles(byPath map[string][]FileResult, dir string) bool {
	for name := range byPath {
		if strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return false
}

func ghaWorkflowTarget(files []FileResult) (*LinkEnd, string) {
	switch len(files) {
	case 0:
		return nil, "target-not-in-tree"
	case 1:
		file := files[0]
		if unreadableLinkFile(file) || file.Result.Dialect != "github-actions" {
			return nil, "unreadable"
		}
		var target *LinkEnd
		for _, fact := range file.Result.Facts {
			if fact.Key == "gha.workflow_call" && fact.Value == "declared" {
				if target != nil {
					return nil, "ambiguous"
				}
				target = &LinkEnd{Path: file.Path, Key: fact.Entity}
			}
		}
		if target != nil {
			return target, ""
		}
		return nil, "target-not-in-tree"
	default:
		return nil, "ambiguous"
	}
}

type ghaDeclaration struct {
	name         string
	required     bool
	defaultClass string
}

func ghaContractChecks(caller []lang.Fact, callerKey string, callee []lang.Fact, calleeKey string) []LinkCheck {
	inputs := ghaDeclarations(callee, calleeKey, "gha.workflow_call.input.")
	secrets := ghaDeclarations(callee, calleeKey, "gha.workflow_call.secret.")
	providedInputs := make(map[string]ghaSupplied)
	providedSecrets := make(map[string]ghaSupplied)
	inherited := false
	for _, fact := range caller {
		if fact.Entity != callerKey {
			continue
		}
		switch {
		case fact.Key == "gha.secrets.mode" && fact.Value == "inherit":
			inherited = true
		case strings.HasPrefix(fact.Key, "gha.with.") && strings.HasSuffix(fact.Key, ".class"):
			name := strings.TrimSuffix(strings.TrimPrefix(fact.Key, "gha.with."), ".class")
			providedInputs[strings.ToLower(name)] = ghaSupplied{name: name, class: fact.Value}
		case strings.HasPrefix(fact.Key, "gha.secret.") && strings.HasSuffix(fact.Key, ".present"):
			name := strings.TrimSuffix(strings.TrimPrefix(fact.Key, "gha.secret."), ".present")
			providedSecrets[strings.ToLower(name)] = ghaSupplied{name: name}
		}
	}
	checks := ghaChecks("input", inputs, providedInputs)
	if inherited {
		for _, secret := range secrets {
			checks = append(checks, LinkCheck{Subject: "secret", Name: secret.name, Outcome: "unknown"})
		}
		return checks
	}
	return append(checks, ghaChecks("secret", secrets, providedSecrets)...)
}

func ghaDeclarations(facts []lang.Fact, owner, prefix string) map[string]ghaDeclaration {
	out := make(map[string]ghaDeclaration)
	for _, fact := range facts {
		if fact.Entity != owner || !strings.HasPrefix(fact.Key, prefix) {
			continue
		}
		decl := strings.TrimPrefix(fact.Key, prefix)
		separator := strings.LastIndexByte(decl, '.')
		if separator < 1 {
			continue
		}
		name, prop := decl[:separator], decl[separator+1:]
		key := strings.ToLower(name)
		declaration := out[key]
		switch prop {
		case "present":
			declaration.name = name
		case "required":
			declaration.required = fact.Value == "true"
		case "default":
			declaration.defaultClass = fact.Value
		default:
			continue
		}
		out[key] = declaration
	}
	return out
}

type ghaSupplied struct{ name, class string }

func ghaChecks(subject string, declared map[string]ghaDeclaration, supplied map[string]ghaSupplied) []LinkCheck {
	var checks []LinkCheck
	for key, declaration := range declared {
		outcome := ""
		fact, present := supplied[key]
		switch {
		case present && (fact.class == "expression" || fact.class == "unknown"):
			outcome = "unknown"
		case present:
			outcome = "matched"
		case declaration.required:
			outcome = "missing-required"
		case declaration.defaultClass == "expression":
			outcome = "unknown"
		case declaration.defaultClass == "defaulted":
			outcome = "defaulted"
		}
		if outcome != "" {
			checks = append(checks, LinkCheck{Subject: subject, Name: declaration.name, Outcome: outcome})
		}
	}
	for key, fact := range supplied {
		if _, ok := declared[key]; !ok {
			checks = append(checks, LinkCheck{Subject: subject, Name: fact.name, Outcome: "undeclared"})
		}
	}
	return checks
}
