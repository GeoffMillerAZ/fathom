package view

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The config key check (LP2-59a) says whether the key a pod asks for is written
// in the ConfigMap or Secret it names. A missing key stops the container from
// starting.
const (
	configKeyRefPrefix = "k8s.configkey.ref."
	configKeyDeclared  = "k8s.configkey.declared."
	configKeyOpaque    = "k8s.configkey.opaque"
	configKeyDirective = "k8s.configkey.directive"
	configKeyFacts     = kustomizeFactPrefix + "keys."
)

// configKeyLiteralName is a patch selector that names one object. Any other
// selector is a pattern.
var configKeyLiteralName = regexp.MustCompile(`^[-._a-zA-Z0-9]{1,253}$`)

type configKeyRef struct {
	entity, kind, name, key string
	optional, mount         bool
	line                    int
}

// configKeyObject is one declaration of a ConfigMap or Secret: a written
// object, or a kustomize generator, whose path is its kustomization.
type configKeyObject struct {
	path, kind, name, namespace string
	keys                        map[string]bool
	unknown                     bool
}

type configKeyPatch struct {
	target     string // the patch file, "" for a selector or an inline body
	unresolved bool
	kind, name string
}

type configKeyKustomization struct {
	resources  []string
	patches    []configKeyPatch
	rewrites   bool
	unresolved bool // a component that was not read
}

type configKeyIndex struct {
	objects        []configKeyObject
	kustomizations map[string]configKeyKustomization
	// roots lists, for each file, the kustomizations that reach it.
	roots  map[string]map[string]bool
	broken []string // directories of unread kustomizations
	byPath map[string][]FileResult
}

func configKeyRefs(file FileResult) []configKeyRef {
	type id struct{ entity, at string }
	refs := map[id]configKeyRef{}
	for _, fact := range file.Result.Facts {
		rest, ok := strings.CutPrefix(fact.Key, configKeyRefPrefix)
		if !ok {
			continue
		}
		at, field, _ := strings.Cut(rest, ".")
		ref := refs[id{fact.Entity, at}]
		ref.entity, ref.line = fact.Entity, fact.Line
		switch field {
		case "kind":
			ref.kind = fact.Value
		case "name":
			ref.name = fact.Value
		case "key":
			ref.key = fact.Value
		case "mount":
			ref.mount = true
		case "optional":
			ref.optional = fact.Value == "true"
		}
		refs[id{fact.Entity, at}] = ref
	}
	out := slices.Collect(maps.Values(refs))
	slices.SortFunc(out, func(a, b configKeyRef) int {
		return cmp.Or(cmp.Compare(a.entity, b.entity), cmp.Compare(a.line, b.line), cmp.Compare(a.kind, b.kind),
			cmp.Compare(a.name, b.name), cmp.Compare(a.key, b.key))
	})
	return out
}

// configKeyChecks compares each key reference of one file and returns the
// checks by link site. A reference the document reader gave no site gets one.
func configKeyChecks(file FileResult, byPath map[string][]FileResult, sites map[k8sSiteKey]k8sLinkSite) map[k8sSiteKey][]LinkCheck {
	refs := configKeyRefs(file)
	if len(refs) == 0 {
		return nil
	}
	index := newConfigKeyIndex(byPath)
	owners := k8sLinkObjects(file)
	ids := slices.SortedFunc(maps.Keys(sites), func(a, b k8sSiteKey) int {
		return cmp.Or(cmp.Compare(a.entity, b.entity), cmp.Compare(a.field, b.field))
	})
	checks := map[k8sSiteKey][]LinkCheck{}
	for _, ref := range refs {
		if ref.mount {
			continue
		}
		edge, subject := "config_map_ref", "configmap-key"
		if ref.kind == "Secret" {
			edge, subject = "secret_ref", "secret-key"
		}
		at := slices.IndexFunc(ids, func(id k8sSiteKey) bool {
			site := sites[id]
			return id.entity == ref.entity && site.edge == edge && site.line == ref.line &&
				(ref.name == "" || site.target["name"] == ref.name)
		})
		var id k8sSiteKey
		if at >= 0 {
			id = ids[at]
		} else {
			id = k8sSiteKey{ref.entity, "configkey." + strconv.Itoa(ref.line) + "." + edge + "." + ref.name}
			sites[id] = k8sLinkSite{edge: edge, line: ref.line, target: map[string]string{"name": ref.name}}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		outcome := "unknown"
		if ref.name != "" && ref.key != "" && !unreadableLinkFile(file) {
			outcome = index.outcome(file.Path, owners[ref.entity].fields["namespace"], ref)
		}
		checks[id] = append(checks[id], LinkCheck{Subject: subject, Name: ref.key, Outcome: outcome})
	}
	for id := range checks {
		slices.SortFunc(checks[id], compareLinkChecks)
		checks[id] = slices.Compact(checks[id])
	}
	return checks
}

func newConfigKeyIndex(byPath map[string][]FileResult) configKeyIndex {
	index := configKeyIndex{kustomizations: map[string]configKeyKustomization{}, roots: map[string]map[string]bool{}, byPath: byPath}
	patched := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(byPath)) {
		for _, file := range byPath[name] {
			switch base := path.Base(file.Path); {
			case base == "kustomization.yaml" || base == "kustomization.yml" || base == "Kustomization":
				if unreadableLinkFile(file) || file.Result.Dialect != "kustomize" {
					index.broken = append(index.broken, path.Dir(file.Path))
					continue
				}
				index.addKustomization(file)
				for _, patch := range index.kustomizations[file.Path].patches {
					patched[patch.target] = true
				}
			case file.Result.Dialect == "kubernetes":
				index.addObjects(file)
			}
		}
	}
	// A patch file is a change to an object and not a declaration of one.
	index.objects = slices.DeleteFunc(index.objects, func(o configKeyObject) bool { return patched[o.path] })
	for root := range index.kustomizations {
		seen := map[string]bool{}
		var visit func(string)
		visit = func(member string) {
			if seen[member] {
				return
			}
			seen[member] = true
			if index.roots[member] == nil {
				index.roots[member] = map[string]bool{}
			}
			index.roots[member][root] = true
			kustomization := index.kustomizations[member]
			for _, next := range kustomization.resources {
				visit(next)
			}
			// A patch may add a reference, so its file is a member too.
			for _, patch := range kustomization.patches {
				if patch.target != "" {
					visit(patch.target)
				}
			}
		}
		visit(root)
	}
	return index
}

func (index *configKeyIndex) addObjects(file FileResult) {
	keys, opaque := map[string]map[string]bool{}, map[string]bool{}
	for _, fact := range file.Result.Facts {
		switch {
		case strings.HasPrefix(fact.Key, configKeyDeclared):
			if keys[fact.Entity] == nil {
				keys[fact.Entity] = map[string]bool{}
			}
			keys[fact.Entity][fact.Value] = true
		case fact.Key == configKeyOpaque:
			opaque[fact.Entity] = true
		}
	}
	objects := k8sLinkObjects(file)
	for _, entity := range slices.Sorted(maps.Keys(objects)) {
		object := objects[entity]
		if !object.coreKind("ConfigMap") && !object.coreKind("Secret") {
			continue
		}
		index.objects = append(index.objects, configKeyObject{
			path: file.Path, kind: object.fields["kind"], name: object.fields["name"], namespace: object.fields["namespace"],
			keys: keys[entity], unknown: object.unreadable || opaque[entity],
		})
	}
}

func (index *configKeyIndex) addKustomization(file FileResult) {
	var out configKeyKustomization
	resolve := func(field, raw string) string {
		if target, _ := kustomizePathTarget(file.Path, field, raw, index.byPath); target != nil {
			return target.Path
		}
		return ""
	}
	generators := map[string]*configKeyObject{}
	patches := map[string]*configKeyPatch{}
	// declaration reads what a fact or an unknown says of the patches and of
	// anything that may add a key. It returns false for every other one.
	declaration := func(key, value string, known bool) bool {
		rest, ok := strings.CutPrefix(key, kustomizeFactPrefix)
		if !ok {
			return false
		}
		field, rest, _ := strings.Cut(rest, ".")
		switch field {
		case "replacements", "transformers", "generators", "graph":
			out.rewrites = true
		case "components":
			out.unresolved = out.unresolved || !known
			return false
		case "patches", "patchesJson6902", "patchesStrategicMerge":
			at, suffix, _ := strings.Cut(rest, ".")
			patch := patches[field+"."+at]
			if patch == nil {
				// "*" is any: a selector narrows it.
				patch = &configKeyPatch{kind: "*", name: "*"}
				patches[field+"."+at] = patch
			}
			switch {
			case suffix == "path" && known:
				patch.target = resolve("patches", value)
				patch.unresolved = patch.target == ""
			case suffix == "path":
				patch.unresolved = true
			case suffix == "target.kind" && known && configKeyLiteralName.MatchString(value):
				patch.kind = value
			case suffix == "target.name" && known && configKeyLiteralName.MatchString(value):
				patch.name = value
			}
		default:
			return false
		}
		return true
	}
	for _, item := range file.Result.Unresolved {
		declaration(item.Edge, "", false)
	}
	for _, fact := range file.Result.Facts {
		if rest, ok := strings.CutPrefix(fact.Key, configKeyFacts); ok {
			kind, rest, _ := strings.Cut(rest, ".")
			at, field, _ := strings.Cut(rest, ".")
			id := kind + "." + at
			if generators[id] == nil {
				object := "ConfigMap"
				if kind == "secret" {
					object = "Secret"
				}
				generators[id] = &configKeyObject{path: file.Path, kind: object, keys: map[string]bool{}}
			}
			switch {
			case field == "name":
				generators[id].name = fact.Value
			case field == "namespace":
				generators[id].namespace = fact.Value
			case field == "opaque":
				generators[id].unknown = true
			case strings.HasPrefix(field, "declared."):
				generators[id].keys[fact.Value] = true
			}
			continue
		}
		if declaration(fact.Key, fact.Value, true) {
			continue
		}
		field, suffix, ok := kustomizeEntry(fact.Key)
		if ok && suffix == "path" && (field == "resources" || field == "bases" || field == "components") {
			if target := resolve(field, fact.Value); target != "" {
				out.resources = append(out.resources, target)
			} else if field == "components" {
				out.unresolved = true
			}
		}
	}
	for _, at := range slices.Sorted(maps.Keys(patches)) {
		out.patches = append(out.patches, *patches[at])
	}
	for _, id := range slices.Sorted(maps.Keys(generators)) {
		index.objects = append(index.objects, *generators[id])
	}
	index.kustomizations[file.Path] = out
}

// together reports whether two files are one file or share a kustomization.
func (index configKeyIndex) together(a, b string) bool {
	if a == b {
		return true
	}
	for root := range index.roots[a] {
		if index.roots[b][root] {
			return true
		}
	}
	return false
}

// renders lists the kustomizations over an object that take part in a build of
// the reference. With no shared build, every one over the object counts.
func (index configKeyIndex) renders(from, object string) []string {
	all := slices.Sorted(maps.Keys(index.roots[object]))
	if !index.together(from, object) {
		return all
	}
	return slices.DeleteFunc(all, func(k string) bool { return !index.together(from, k) })
}

// outcome is definite only when every declaration the reference may reach
// gives the same answer. Declarations in the reference's file or
// kustomization win over others in the same written namespace.
func (index configKeyIndex) outcome(from, namespace string, ref configKeyRef) string {
	var near, far []configKeyObject
	for _, object := range index.objects {
		if object.kind != ref.kind || object.name != ref.name || object.namespace != namespace {
			continue
		}
		if index.together(from, object.path) {
			near = append(near, object)
		} else if namespace != "" {
			far = append(far, object)
		}
	}
	if len(near) == 0 {
		near = far
	}
	if len(near) == 0 || index.rewritten(from, ref) {
		return "unknown"
	}
	declared := near[0].keys[ref.key]
	for _, object := range near {
		if object.unknown || object.keys[ref.key] != declared || index.hidden(from, object) ||
			(!declared && index.mayAdd(from, object)) {
			return "unknown"
		}
	}
	switch {
	case declared:
		return "declared"
	case ref.optional:
		return "optional-undeclared"
	}
	return "undeclared"
}

// rewritten reports whether the written reference may not be the one that
// renders: a replacement, a transformer or an unread component is over the
// file, or a patch that may target the workload is inline, unread, a list of
// operations, carries a directive or writes another object or key.
func (index configKeyIndex) rewritten(from string, ref configKeyRef) bool {
	workload := func(entity string) (string, string) {
		parts := strings.Split(entity, "/")
		// An entity is prefixed with its file's package.
		return parts[0][strings.LastIndex(parts[0], ".")+1:], parts[len(parts)-1]
	}
	kind, name := workload(ref.entity)
	for root := range index.roots[from] {
		kustomization := index.kustomizations[root]
		if kustomization.rewrites || kustomization.unresolved {
			return true
		}
		for _, patch := range kustomization.patches {
			if patch.target == from ||
				patch.kind != "*" && patch.kind != kind || patch.name != "*" && patch.name != name {
				continue
			}
			if patch.target == "" {
				return true
			}
			// A selector says what a patch file changes. Without one, the
			// objects it writes do.
			selected := patch.kind != "*" || patch.name != "*"
			for _, file := range index.byPath[patch.target] {
				if unreadableLinkFile(file) || len(k8sLinkObjects(file)) == 0 {
					return true
				}
				same := func(entity string) bool {
					k, n := workload(entity)
					return selected || k == kind && n == name
				}
				if slices.ContainsFunc(file.Result.Facts, func(fact lang.Fact) bool {
					return fact.Key == configKeyDirective && same(fact.Entity)
				}) || slices.ContainsFunc(configKeyRefs(file), func(other configKeyRef) bool {
					return same(other.entity) && other.kind == ref.kind &&
						(other.name != ref.name || !other.mount && other.key != ref.key)
				}) {
					return true
				}
			}
		}
	}
	return false
}

// hidden reports whether a patch or an unread kustomization may change the object.
func (index configKeyIndex) hidden(from string, object configKeyObject) bool {
	for _, dir := range index.broken {
		for _, file := range []string{from, object.path} {
			if dir == "." || strings.HasPrefix(file, dir+"/") {
				return true
			}
		}
	}
	for _, root := range index.renders(from, object.path) {
		for _, patch := range index.kustomizations[root].patches {
			if index.patches(patch, object) {
				return true
			}
		}
	}
	return false
}

func (index configKeyIndex) patches(patch configKeyPatch, object configKeyObject) bool {
	if patch.unresolved {
		return true
	}
	if patch.target == "" {
		return (patch.kind == "*" || patch.kind == object.kind) && (patch.name == "*" || patch.name == object.name)
	}
	for _, file := range index.byPath[patch.target] {
		targets := k8sLinkObjects(file)
		if unreadableLinkFile(file) || len(targets) == 0 {
			return true
		}
		for _, target := range targets {
			if target.fields["kind"] == object.kind && target.fields["name"] == object.name {
				return true
			}
		}
	}
	return false
}

// mayAdd reports whether something unread may give the object a key it does
// not write: a plugin, a replacement, a component or a dropped document.
func (index configKeyIndex) mayAdd(from string, object configKeyObject) bool {
	for _, root := range index.renders(from, object.path) {
		if k := index.kustomizations[root]; k.rewrites || k.unresolved {
			return true
		}
	}
	for name, files := range index.byPath {
		if !index.together(from, name) && !index.together(object.path, name) {
			continue
		}
		for _, file := range files {
			if slices.ContainsFunc(k8sDroppedDocuments(file), func(d k8sDropped) bool { return d.couldName(object.kind, object.name) }) {
				return true
			}
		}
	}
	return false
}
