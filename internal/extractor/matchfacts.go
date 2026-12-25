package extractor

import (
	"slices"
	"strings"
)

// matchReaders read what an admission policy matches into field -> node
// pairs. A field is the fact key's last segment. The "computed" field holds
// why the written targets are not the whole answer: the match is unknown.
var matchReaders = map[string]func(doc, n *docNode, add matchAdd){
	"kyverno":    kyvernoMatch,
	"gatekeeper": func(_, n *docNode, add matchAdd) { gatekeeperMatch(n, add) },
}

type matchAdd func(field, value string, line int)

// literal adds each scalar of list under field, or the reason it is computed.
func (add matchAdd) literal(field string, list *docNode) {
	if list == nil {
		return
	}
	items := []*docNode{list}
	if list.kind == docSeq {
		items = list.items
	}
	for _, n := range items {
		switch {
		case n.kind != docScalar:
			add("computed", "unsupported", n.line)
		case strings.Contains(n.scalar, "{{") || strings.Contains(n.scalar, "$("):
			add("computed", "variable", n.line)
		case strings.ContainsAny(n.scalar, "*?"):
			add("computed", "wildcard", n.line)
		default:
			add(field, n.scalar, n.line)
		}
	}
}

// flag marks reason for each of keys that m writes.
func (add matchAdd) flag(m *docNode, reason string, keys ...string) {
	for _, k := range keys {
		if v := m.get(k); v != nil {
			add("computed", reason, v.line)
		}
	}
}

// bound adds the namespace a namespaced Kyverno policy applies in.
func (add matchAdd) bound(doc, n *docNode) {
	kind := doc.get("kind")
	if kind == nil || kind.scalar != "Policy" && kind.scalar != "CleanupPolicy" && !strings.HasPrefix(kind.scalar, "Namespaced") {
		return
	}
	ns := doc.get("metadata").get("namespace")
	if ns == nil {
		add("computed", "unsupported", kind.line)
		return
	}
	add.literal("namespaces", ns)
	m := n.get("match")
	filters := []*docNode{m}
	for _, k := range []string{"any", "all"} {
		if list := m.get(k); list != nil && list.kind == docSeq {
			filters = append(filters, list.items...)
		}
	}
	for _, f := range filters {
		add.flag(f.get("resources"), "conjunction", "namespaces")
	}
}

// kyvernoMatch reads a rule or a cleanup policy spec (match, exclude) and a
// CEL policy spec (matchConstraints). Autogen extends a Pod target to the pod
// controllers, except in a scheduled (cleanup, deleting) policy. A spec of
// rules holds no match of its own. Any other node that yields nothing reads
// unsupported. A namespaced policy (doc's kind) is bounded to its own
// namespace: a rule that lists namespaces too is a conjunction, and a policy
// that writes no namespace is bounded by where it is applied, not read here.
func kyvernoMatch(doc, n *docNode, emit matchAdd) {
	added := false
	add := matchAdd(func(field, value string, line int) {
		added = true
		emit(field, value, line)
		pod := field == "kinds" && (value == "Pod" || strings.HasSuffix(value, "/Pod")) ||
			field == "resources" && value == "pods"
		if pod && n.get("schedule") == nil {
			emit("computed", "autogen", line)
		}
	})
	defer func() {
		if !added && n.get("rules") == nil {
			emit("computed", "unsupported", n.line)
		}
	}()
	if n.get("match") != nil || n.get("matchConstraints") != nil {
		emit.bound(doc, n) // a bound alone is no target
	}
	add.flag(n, "exclude", "exclude")
	add.flag(n, "condition", "preconditions", "conditions", "matchConditions", "celPreconditions")
	if m := n.get("match"); m != nil {
		var filters []*docNode
		if m.get("any") == nil && m.get("all") == nil || m.get("resources") != nil {
			filters = append(filters, m)
		}
		for _, k := range []string{"any", "all"} {
			list := m.get(k)
			if list == nil {
				continue
			}
			if list.kind != docSeq {
				add("computed", "unsupported", list.line)
				continue
			}
			filters = append(filters, list.items...)
			// Flat facts lose which filter a value came from.
			if len(list.items) > 1 {
				reason := "alternatives"
				if k == "all" {
					reason = "conjunction"
				}
				add("computed", reason, list.line)
			}
		}
		for _, f := range filters {
			add.flag(f, "subject", "subjects", "roles", "clusterRoles")
			r := f.get("resources")
			if kinds := r.get("kinds"); kinds == nil || kinds.kind == docSeq && len(kinds.items) == 0 {
				add("computed", "unrestricted", f.line)
			}
			add.flag(r, "selector", "selector", "namespaceSelector", "annotations")
			for _, k := range []string{"kinds", "namespaces", "names", "operations"} {
				add.literal(k, r.get(k))
			}
			add.literal("names", r.get("name"))
		}
	}
	c := n.get("matchConstraints")
	if c == nil {
		return
	}
	add.flag(c, "exclude", "excludeResourceRules")
	add.flag(c, "selector", "objectSelector", "namespaceSelector")
	rules := c.get("resourceRules")
	if rules == nil || rules.kind != docSeq || len(rules.items) == 0 {
		add("computed", "unsupported", c.line)
		return
	}
	if len(rules.items) > 1 {
		add("computed", "alternatives", rules.line)
	}
	for _, r := range rules.items {
		add.literal("api_groups", r.get("apiGroups"))
		add.literal("api_versions", r.get("apiVersions"))
		resources := r.get("resources")
		if resources == nil || resources.kind == docSeq && len(resources.items) == 0 {
			add("computed", "unrestricted", r.line)
		}
		add.literal("resources", resources)
		add.literal("operations", r.get("operations"))
		add.literal("names", r.get("resourceNames"))
	}
}

// gatekeeperMatch reads a constraint's spec.match. A kind is written
// group/Kind, the core group as /Kind.
func gatekeeperMatch(n *docNode, add matchAdd) {
	spec := n.get("spec")
	m := spec.get("match")
	kinds := m.get("kinds")
	if kinds == nil {
		add("computed", "unrestricted", n.line)
	}
	add.flag(m, "exclude", "excludedNamespaces")
	add.flag(m, "selector", "labelSelector", "namespaceSelector", "source")
	add.literal("namespaces", m.get("namespaces"))
	add.literal("names", m.get("name"))
	if s := m.get("scope"); s != nil && s.scalar != "*" {
		add.literal("scope", s)
	}
	if kinds == nil {
		return
	}
	if kinds.kind != docSeq {
		add("computed", "unsupported", kinds.line)
		return
	}
	if len(kinds.items) == 0 {
		add("computed", "unrestricted", kinds.line)
	}
	for _, e := range kinds.items {
		groups, names := e.get("apiGroups"), e.get("kinds")
		if groups == nil || names == nil || groups.kind != docSeq || names.kind != docSeq ||
			len(groups.items) == 0 || len(names.items) == 0 {
			add("computed", "unsupported", e.line)
			continue
		}
		for _, g := range groups.items {
			for _, k := range names.items {
				pair := *k
				pair.scalar = g.scalar + "/" + k.scalar
				if g.kind != docScalar {
					pair.kind = g.kind
				}
				add.literal("kinds", &pair)
			}
		}
	}
}

// matchFacts appends the facts a match declaration reads from node: those of
// its own key's field, each value once, so each field is declared.
func addMatchFacts(res *DocResult, entity string, doc, node *docNode, reader, key string) {
	field := key[strings.LastIndexByte(key, '.')+1:]
	var seen []string
	matchReaders[reader](doc, node, func(f, value string, line int) {
		if f == field && !slices.Contains(seen, value) {
			seen = append(seen, value)
			res.Facts = append(res.Facts, DocFact{Entity: entity, Key: key, Value: value, Line: line})
		}
	})
}
