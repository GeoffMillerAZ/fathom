package view

import (
	"cmp"
	"io/fs"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// InputKind identifies the declaration recorded by an inventory entry.
type InputKind string

const (
	InputImage             InputKind = "image"
	InputGitHubActionsUse  InputKind = "github-actions-use"
	InputTerraformModule   InputKind = "terraform-module"
	InputTerraformProvider InputKind = "terraform-provider"
	InputHelmChart         InputKind = "helm-chart"
	// InputCloudFormationTemplate is a nonlocal or unresolved nested
	// stack or serverless application. Its location is withheld.
	InputCloudFormationTemplate InputKind = "cloudformation-template"
	// InputKustomizeRemote is a remote base, component, generator or
	// transformer of a kustomization. Its written URL is withheld.
	InputKustomizeRemote InputKind = "kustomize-remote"
	// InputOCIArtifact is the artifact a Flux OCIRepository pins.
	InputOCIArtifact InputKind = "oci-artifact"
	// InputGitSource is the Git revision a Flux GitRepository or an Argo CD
	// source pins.
	InputGitSource InputKind = "git-source"
)

// InputSite identifies the fact that anchors one written input occurrence.
type InputSite struct {
	Path   string `json:"path"`
	Entity string `json:"entity"`
	Fact   string `json:"fact"`
	Line   int    `json:"line"`
}

// InventoryEntry is one declared external input. PinClass describes the
// written evidence. An empty Reference means the reference was withheld or
// not read.
type InventoryEntry struct {
	Kind       InputKind `json:"kind"`
	Reference  string    `json:"reference"`
	PinClass   string    `json:"pin_class"`
	ValueClass string    `json:"value_class,omitempty"`
	Registry   string    `json:"registry,omitempty"`
	Repository string    `json:"repository,omitempty"`
	Constraint string    `json:"constraint,omitempty"`
	// Group is the dependency list that declares a package.
	Group string `json:"group,omitempty"`
	// Reason says why an entry with value class unknown was not read.
	Reason string    `json:"reason,omitempty"`
	Source InputSite `json:"source"`
}

const (
	imagePinFact         = "image.pin_class"
	actionsPinFact       = "gha.uses.pin_class"
	actionsReferenceFact = "gha.uses.reference"
)

type inputPoint struct {
	entity string
	line   int
}

type inputFacts map[string][]string

func (facts inputFacts) one(key string) string {
	if values := facts[key]; len(values) == 1 {
		return values[0]
	}
	return ""
}

// Inventory projects written external inputs from standalone file results.
// It preserves occurrence multiplicity and the source of every entry. When
// facts on the same source line cannot be paired, each entry reads unknown.
func Inventory(files []FileResult) []InventoryEntry {
	out := []InventoryEntry{}
	byPath := map[string][]FileResult{}
	for _, file := range files {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	for _, file := range files {
		if file.Result.Dialect == "helm" && helmManifest(file.Path, byPath) {
			out = appendHelmLiterals(out, file)
		}
		if fs.ValidPath(file.Path) && file.Path != "." {
			out = appendReleasePins(appendInventory(out, file), file)
		}
	}
	sortInventory(out)
	return out
}

func sortInventory(out []InventoryEntry) {
	slices.SortFunc(out, func(a, b InventoryEntry) int {
		return cmp.Or(cmp.Compare(a.Source.Path, b.Source.Path), cmp.Compare(a.Source.Line, b.Source.Line),
			cmp.Compare(a.Source.Entity, b.Source.Entity), cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Reference, b.Reference), cmp.Compare(a.PinClass, b.PinClass),
			cmp.Compare(a.ValueClass, b.ValueClass), cmp.Compare(a.Registry, b.Registry),
			cmp.Compare(a.Repository, b.Repository), cmp.Compare(a.Constraint, b.Constraint),
			cmp.Compare(a.Source.Fact, b.Source.Fact),
			cmp.Compare(a.Group, b.Group), cmp.Compare(a.Reason, b.Reason))
	})
}

func appendInventory(out []InventoryEntry, file FileResult) []InventoryEntry {
	switch file.Result.Dialect {
	case "cloudformation":
		return appendTemplateInputs(out, file)
	case "dockerfile":
		out = appendDockerUnknowns(out, file)
	case "docker-compose", "kubernetes", "github-actions":
	case "terraform":
		return appendProviderBlocks(appendConstraintInventory(out, file), file)
	case "helm":
		return appendConstraintInventory(out, file)
	case "kustomize":
		return appendKustomizeInventory(out, file)
	default:
		return out
	}
	points := map[inputPoint]inputFacts{}
	for _, fact := range file.Result.Facts {
		if fact.Line <= 0 || !inventoryImageOrActionFact(fact.Key) {
			continue
		}
		point := inputPoint{entity: fact.Entity, line: fact.Line}
		facts := points[point]
		if facts == nil {
			facts = inputFacts{}
			points[point] = facts
		}
		facts[fact.Key] = append(facts[fact.Key], fact.Value)
	}
	for point, facts := range points {
		for _, pin := range facts[imagePinFact] {
			if pin != "none" {
				site := InputSite{Path: file.Path, Entity: point.entity, Fact: imagePinFact, Line: point.line}
				out = append(out, inventoryImage(site, facts))
			}
		}
		if file.Result.Dialect == "github-actions" {
			for _, pin := range facts[actionsPinFact] {
				if pin != "local" && pin != "container" && !invalidLocalCall(file.Result, point) {
					site := InputSite{Path: file.Path, Entity: point.entity, Fact: actionsPinFact, Line: point.line}
					out = append(out, inventoryAction(site, facts))
				}
			}
		}
	}
	return out
}

// invalidLocalCall reports a job's call of a local path that names no
// workflow file. It is no external input, and unresolved keeps the site.
func invalidLocalCall(r lang.Result, at inputPoint) bool {
	return slices.ContainsFunc(r.Unresolved, func(u lang.Unresolved) bool {
		return u.Edge == "calls_workflow" && u.Reason == "invalid-uses" && strings.HasPrefix(u.Raw, "./") &&
			u.From == at.entity && u.Line == at.line
	})
}

// appendDockerUnknowns lists the images the reader saw named but did not read:
// an external frontend, and a from= that names no earlier stage.
func appendDockerUnknowns(out []InventoryEntry, file FileResult) []InventoryEntry {
	for _, open := range file.Result.Unresolved {
		switch open.Edge {
		case "docker.copy_from", "docker.mount_from":
			if open.Reason == "ambiguous-stage" || open.Reason == "stage-index" || open.Reason == "builtin-scratch" {
				continue
			}
		case "docker.frontend":
		default:
			continue
		}
		out = append(out, InventoryEntry{Kind: InputImage, PinClass: "unknown",
			Source: InputSite{Path: file.Path, Entity: open.From, Fact: open.Edge, Line: open.Line}})
	}
	return out
}

// appendProviderBlocks lists a configured provider that this file does not
// require. Another file of the module may require it, so it reads unknown.
func appendProviderBlocks(out []InventoryEntry, file FileResult) []InventoryEntry {
	seen := map[string]bool{"provider.terraform": true}
	for _, fact := range file.Result.Facts {
		if fact.Key == "terraform.provider.source" {
			// The entity can carry the file's scope ahead of "provider.".
			seen[fact.Entity[max(0, strings.LastIndex(fact.Entity, "provider.")):]] = true
		}
	}
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind != "TerraformProvider" || seen[symbol.Name] {
			continue
		}
		seen[symbol.Name] = true
		out = append(out, InventoryEntry{Kind: InputTerraformProvider, PinClass: "unknown",
			Source: InputSite{Path: file.Path, Entity: symbol.Name, Fact: "terraform.provider", Line: symbol.Line}})
	}
	return out
}

func inventoryImageOrActionFact(key string) bool {
	switch key {
	case imagePinFact, actionsPinFact, actionsReferenceFact, "image.registry", "image.repository", "image.tag", "image.digest", "image.value_class":
		return true
	default:
		return false
	}
}

func inventoryImage(site InputSite, facts inputFacts) InventoryEntry {
	out := InventoryEntry{Kind: InputImage, Source: site, PinClass: "unknown", ValueClass: facts.one("image.value_class")}
	for _, key := range []string{"image.registry", "image.repository", "image.tag", "image.digest", "image.value_class"} {
		if len(facts[key]) > 1 {
			out.ValueClass = "unknown"
			return out
		}
	}
	registry, name := facts.one("image.registry"), facts.one("image.repository")
	tag, digest := facts.one("image.tag"), facts.one("image.digest")
	if name == "" {
		return out
	}
	switch pin := facts.one(imagePinFact); {
	case pin == "digest" && digest != "", pin == "tag" && tag != "" && digest == "", pin == "untagged" && tag == "" && digest == "":
		out.PinClass = pin
	default:
		return out
	}
	out.Registry, out.Repository = registry, name
	out.Reference = name
	if registry != "" {
		out.Reference = registry + "/" + out.Reference
	}
	if tag != "" {
		out.Reference += ":" + tag
	}
	if digest != "" {
		out.Reference += "@" + digest
	}
	return out
}

func inventoryAction(site InputSite, facts inputFacts) InventoryEntry {
	out := InventoryEntry{Kind: InputGitHubActionsUse, PinClass: "unknown", Source: site}
	if reference := facts.one(actionsReferenceFact); reference != "" {
		switch pin := facts.one(actionsPinFact); pin {
		case "commit", "tag", "branch", "unknown":
			out.PinClass, out.Reference = pin, reference
		}
	}
	return out
}

func appendConstraintInventory(out []InventoryEntry, file FileResult) []InventoryEntry {
	const constraintKey = "input.constraint"
	constraints := map[string][]lang.Fact{}
	declarations := map[string]int{}
	selectors := map[string]bool{}
	for _, fact := range file.Result.Facts {
		if fact.Line <= 0 {
			continue
		}
		if fact.Key == constraintKey {
			constraints[fact.Entity] = append(constraints[fact.Entity], fact)
		}
		if fact.Key == "terraform.module.source_selector" {
			selectors[fact.Entity] = true
		}
		if constrainedInputKind(file.Result.Dialect, fact.Key) != "" {
			declarations[fact.Entity]++
		}
	}
	// A read that missed part of the file cannot show that no constraint is written.
	whole := !file.Result.Incomplete && file.Result.SyntaxErrorCount == 0
	for _, fact := range file.Result.Facts {
		kind := constrainedInputKind(file.Result.Dialect, fact.Key)
		if kind == "" || fact.Line <= 0 {
			continue
		}
		entry := InventoryEntry{Kind: kind, Reference: fact.Value, PinClass: "unknown",
			Source: InputSite{Path: file.Path, Entity: fact.Entity, Fact: fact.Key, Line: fact.Line}}
		if ranges := constraints[fact.Entity]; declarations[fact.Entity] == 1 && fact.Value != "" {
			switch {
			case len(ranges) == 0 && whole && kind != InputHelmChart && !selectors[fact.Entity]:
				entry.PinClass = "unpinned"
			case len(ranges) == 1 && ranges[0].Value != "":
				entry.PinClass, entry.Constraint = "constraint", ranges[0].Value
				entry.Source.Fact, entry.Source.Line = constraintKey, ranges[0].Line
			}
		}
		out = append(out, entry)
	}
	return out
}

func constrainedInputKind(dialect, key string) InputKind {
	switch {
	case dialect == "helm" && key == "helm.dependency.input":
		return InputHelmChart
	case dialect == "terraform" && key == "terraform.module.source":
		return InputTerraformModule
	case dialect == "terraform" && key == "terraform.provider.source":
		return InputTerraformProvider
	default:
		return ""
	}
}

// appendKustomizeInventory lists the remote sources, the Helm charts and the
// image overrides a kustomization declares. Only an image override can
// carry a pin class. Only a chart's name is kept as a reference.
func appendKustomizeInventory(out []InventoryEntry, file FileResult) []InventoryEntry {
	add := func(kind InputKind, reference, entity, fact string, line int, pin string) {
		if line <= 0 {
			return
		}
		if pin != "tag" && pin != "digest" {
			pin = "unknown"
		}
		out = append(out, InventoryEntry{Kind: kind, Reference: reference, PinClass: pin,
			Source: InputSite{Path: file.Path, Entity: entity, Fact: fact, Line: line}})
	}
	pins := map[inputPoint][]string{}
	for _, f := range file.Result.Facts {
		switch {
		case f.Key == "kustomize.images.pin_class":
			at := inputPoint{f.Entity, f.Line}
			pins[at] = append(pins[at], f.Value)
		case strings.HasPrefix(f.Key, "kustomize.imageTags.") && strings.HasSuffix(f.Key, ".pin_class"):
			add(InputImage, "", f.Entity, "kustomize.imageTags", f.Line, f.Value)
		}
	}
	entity := ""
	for _, symbol := range file.Result.Symbols {
		switch symbol.Kind {
		case "Kustomization":
			entity = symbol.Key
		case "KustomizeImage":
			pin := "unknown"
			if values := pins[inputPoint{symbol.Key, symbol.Line}]; len(values) == 1 {
				pin = values[0]
			}
			add(InputImage, "", symbol.Key, "kustomize.images", symbol.Line, pin)
		}
	}
	charts := map[string]string{}
	for _, fact := range file.Result.Facts {
		if key, ok := strings.CutSuffix(fact.Key, ".name"); ok && strings.HasPrefix(key, "kustomize.helmCharts.") {
			charts[key] = fact.Value
		}
		if key, ok := strings.CutSuffix(fact.Key, ".chartName"); ok && strings.HasPrefix(key, "kustomize.helmChartInflationGenerator.") {
			charts[key] = fact.Value
		}
	}
	for _, item := range file.Result.Unresolved {
		rest, ok := strings.CutPrefix(item.Edge, kustomizeFactPrefix)
		if !ok {
			continue
		}
		field, index, listed := strings.Cut(rest, ".")
		switch {
		case (field == "helmCharts" || field == "helmChartInflationGenerator") && (!listed || !strings.Contains(index, ".")):
			add(InputHelmChart, charts[item.Edge], entity, kustomizeFactPrefix+field, item.Line, "unknown")
		case item.Reason == "remote" && !strings.HasSuffix(item.Edge, ".target"):
			// A remote patch or replacement file is also an input. Its
			// ".target" row repeats it.
			add(InputKustomizeRemote, "", entity, kustomizeFactPrefix+field, item.Line, "unknown")
		}
	}
	return out
}
