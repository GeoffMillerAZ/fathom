package extractor

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/imagepin"
)

// KustomizeExtractor keeps the existing document extractor for ingestion and
// publishes source declarations through the standalone door.
type KustomizeExtractor struct {
	*DocExtractor
}

func NewKustomizeExtractor() (*KustomizeExtractor, error) {
	x, err := NewDocDialectExtractor("kustomize")
	if err != nil {
		return nil, err
	}
	return &KustomizeExtractor{x}, nil
}

// DoorEngine is the engine of the existing Kustomize dialect.
func (*KustomizeExtractor) DoorEngine() string { return "doc" }

// DispatchLabel keeps the existing document engine label in the generated tracker.
func (*KustomizeExtractor) DispatchLabel() string { return "doc dialect `kustomize`" }

// ExtractDoorDoc adds source facts without applying overlays or opening other files.
func (x *KustomizeExtractor) ExtractDoorDoc(service, file string, src []byte) (DocResult, error) {
	doc, err := x.ExtractDoc(service, file, src)
	if err == nil && len(doc.Roots) == 1 {
		readKustomizeDeclarations(src, &doc)
		if doc.Incomplete == "" {
			doc.CrossFile = slices.DeleteFunc(doc.CrossFile, func(ref DocCrossFileRef) bool {
				return kustomizeRemote.MatchString(ref.Raw)
			})
		}
	}
	return doc, err
}

type kustomizeDeclarations struct {
	owner string
	out   *DocResult
}

func readKustomizeDeclarations(src []byte, out *DocResult) {
	roots, reason, err := decodeYAMLDocReport(src, false, "")
	if err != nil || len(roots) != 1 {
		if out.Incomplete == "" {
			out.Incomplete = "Kustomize declarations could not decode"
		}
		return
	}
	m := kustomizeDeclarations{owner: out.Roots[0], out: out}
	root := roots[0]
	if reason != "" || out.Incomplete != "" {
		// The document route retains the first document on a partial read.
		// Scrub its inline patches before returning those retained rows.
		m.strategicPatches(root, true)
		return
	}
	if kind := root.get("kind"); kind != nil && kind.scalar == "Component" {
		m.fact("component", "true", kind.line)
	}
	for _, field := range []string{"configurations", "crds", "openapi", "vars", "helmChartInflationGenerator"} {
		if node := root.get(field); node != nil && node.kind != docNull {
			m.unknown("graph", node.line, "needs-render")
		}
	}
	for _, field := range []string{"resources", "bases", "components", "transformers", "generators"} {
		m.list(root, field, func(key string, node *docNode) {
			if m.sourcePath(key, key, node) == "" && (field == "generators" || field == "transformers") {
				m.unknown(key, node.line, "needs-render")
			}
		})
	}
	for _, field := range []string{"configMapGenerator", "secretGenerator"} {
		m.list(root, field, func(key string, node *docNode) {
			if node.kind != docMap {
				m.unknown(key, node.line, "unreadable")
				return
			}
			m.unknown(key, node.line, "needs-render")
		})
	}
	m.imagePins(root)
	m.list(root, "helmCharts", func(key string, node *docNode) {
		m.scalar(key+".name", node.get("name"))
		m.unknown(key, node.line, "needs-render")
	})
	// The graph row above stays for links. These rows name each chart.
	m.list(root, "helmChartInflationGenerator", func(key string, node *docNode) {
		m.scalar(key+".chartName", node.get("chartName"))
		m.unknown(key, node.line, "needs-render")
	})
	for _, field := range []string{"namePrefix", "nameSuffix", "namespace"} {
		m.scalar("transform."+field, root.get(field))
	}
	m.labelPairs("transform.commonLabels", root.get("commonLabels"))
	m.list(root, "labels", func(key string, node *docNode) {
		m.labelPairs(key+".pairs", node.get("pairs"))
		m.scalar(key+".includeSelectors", node.get("includeSelectors"))
		m.scalar(key+".includeTemplates", node.get("includeTemplates"))
	})
	for _, field := range []string{"patches", "patchesJson6902"} {
		m.list(root, field, m.patch)
	}
	m.strategicPatches(root, false)
	m.list(root, "replacements", m.replacement)
	m.configKeys(root)
}

// imagePins keeps the written pin class, never the replacement text.
// Only an existing image symbol can own an images fact. The deprecated
// imageTags list has no symbol of its own, so the file owns each row.
func (m kustomizeDeclarations) imagePins(root *docNode) {
	if root.get("images") == nil && root.get("imageTags") == nil {
		return
	}
	type site struct {
		name string
		line int
	}
	images := map[site]bool{}
	for _, n := range m.out.Nodes {
		if n.Kind == core.KindKustomizeImage {
			images[site{n.Name, n.Line}] = true
		}
	}
	m.list(root, "images", func(key string, item *docNode) {
		name := item.get("name")
		if name == nil || !images[site{name.scalar, item.line}] {
			m.unknown(key, item.line, "unreadable")
			return
		}
		m.out.Facts = append(m.out.Facts, DocFact{Entity: name.scalar, Key: "kustomize.images.pin_class",
			Value: kustomizeImagePin(item), Line: item.line})
	})
	m.list(root, "imageTags", func(key string, item *docNode) {
		m.fact(key+".pin_class", kustomizeImagePin(item), item.line)
	})
}

// A rename alone inherits a version. A suffix needs the old tag. Neither
// is evidence for a written tag or digest. Validate components separately
// so punctuation in one field cannot invent a second field.
func kustomizeImagePin(item *docNode) string {
	for _, field := range []string{"name", "newName"} {
		n := item.get(field)
		if field == "newName" && n == nil {
			continue
		}
		if n == nil || n.kind != docScalar || imagepin.SplitKubernetesReference(n.scalar).Pin != "untagged" {
			return "unknown"
		}
	}
	if item.get("tagSuffix") != nil {
		return "unknown"
	}
	pin := "unknown"
	if tag := item.get("newTag"); tag != nil {
		if tag.kind != docScalar || imagepin.SplitKubernetesReference("image:"+tag.scalar).Pin != "tag" {
			return "unknown"
		}
		pin = "tag"
	}
	if digest := item.get("digest"); digest != nil {
		if digest.kind != docScalar || imagepin.SplitKubernetesReference("image@"+digest.scalar).Pin != "digest" {
			return "unknown"
		}
		pin = "digest"
	}
	return pin
}

func (m kustomizeDeclarations) list(root *docNode, field string, apply func(string, *docNode)) {
	node := root.get(field)
	if node == nil || node.kind == docNull {
		return
	}
	if node.kind != docSeq {
		m.unknown(field, node.line, "unreadable")
		return
	}
	for i, item := range node.items {
		key := field + "." + strconv.Itoa(i)
		if item == nil || item.kind == docNull {
			m.unknown(key, node.line, "unreadable")
			continue
		}
		apply(key, item)
	}
}

func (m kustomizeDeclarations) labelPairs(key string, node *docNode) {
	if node == nil {
		return
	}
	if node.kind != docMap {
		m.unknown(key, node.line, "unreadable")
		return
	}
	for i, label := range node.keys {
		m.scalar(key+"."+label, node.vals[i])
	}
}

// Match the pinned oracle's remote-source classification. Absolute paths are
// outside the caller's tree and remain unknown as well.
var kustomizeRemote = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9+.-]*::|[a-z][a-z0-9+.-]*://|[^/@:]+@[^/:]+:|git@|github\.com[/:]|gitlab\.com[/:]|bitbucket\.org[/:])`)

// The fallback covers literal path characters that YAML can treat as
// syntax, such as an initial @, brackets in a basename or an inline #.
// A leading bracket group must have a filename tail. Collection punctuation
// such as an opening brace, colon, or quote is outside this fallback.
var kustomizeLiteralPatchPath = regexp.MustCompile(`^(?:\[[\pL\pN_@#.+, -]+\][\pL\pN_@#.+/,-]|[\pL\pN_@+./-])[\pL\pN_@#.+/, -]*$`)

func (m kustomizeDeclarations) sourcePath(key, unknownKey string, node *docNode) string {
	reason := ""
	switch {
	case node.kind != docScalar || node.scalar == "":
		reason = "unreadable"
	case kustomizeRemote.MatchString(node.scalar):
		reason = "remote"
	case strings.HasPrefix(node.scalar, "/"), strings.ContainsAny(node.scalar, "\\\n\r\x00"):
		reason = "unreadable"
	case kustomizeExpression(node.scalar):
		reason = "needs-render"
	default:
		m.fact(key+".path", node.scalar, node.line)
	}
	if reason != "" {
		m.unknown(unknownKey, node.line, reason)
	}
	return reason
}

func (m kustomizeDeclarations) fileObjectTarget(key string, node *docNode) {
	reason := m.sourcePath(key, key+".path", node)
	if reason == "" {
		reason = "needs-render"
	}
	m.unknown(key+".target", node.line, reason)
}

func (m kustomizeDeclarations) strategicPatches(root *docNode, partial bool) {
	const field = "patchesStrategicMerge"
	if node := root.get(field); node != nil && node.kind == docScalar {
		// The incumbent wildcard exposes a nonsequence scalar as the
		// first item. Withhold it even though the declaration is invalid.
		m.withholdStrategicBody(field+".0", node)
		m.unknown(field, node.line, "unreadable")
		return
	}
	m.list(root, field, func(key string, node *docNode) {
		if node.kind == docScalar {
			if !m.readInlineStrategicPatch(key, node) && !partial {
				m.fileObjectTarget(key, node)
			}
		} else if !partial {
			m.patch(key, node)
		}
	})
}

func (m kustomizeDeclarations) patch(key string, node *docNode) {
	if node.kind != docMap {
		m.unknown(key, node.line, "unreadable")
		return
	}
	path := node.get("path")
	if path != nil {
		m.fileObjectTarget(key, path)
	}
	target, patch := node.get("target"), node.get("patch")
	if target != nil {
		m.selector(key+".target", target)
		if patch != nil && patch.kind == docScalar && patch.scalar != "" {
			m.fact(key+".inline", "true", patch.line)
			if kustomizePatchPreservesIdentity(patch.scalar) {
				m.fact(key+".identity-preserving", "true", patch.line)
			}
		}
	} else if patch != nil {
		m.inlinePatch(key, patch, decodeKustomizePatch(patch.scalar))
	} else if path == nil {
		m.unknown(key+".target", node.line, "needs-render")
	}
	if options := node.get("options"); options != nil {
		for _, field := range []string{"allowNameChange", "allowKindChange"} {
			m.scalar(key+".options."+field, options.get(field))
		}
	}
}

func (m kustomizeDeclarations) readInlineStrategicPatch(key string, node *docNode) bool {
	// Match the native loader's order. Decode potential YAML collections,
	// then recognize literal file paths when the body is not a collection.
	body := decodeKustomizePatch(node.scalar)
	scalar := body != nil && body.kind == docScalar
	if scalar && body.scalar == node.scalar ||
		(body == nil || scalar) && kustomizeLiteralPatchPath.MatchString(node.scalar) {
		return false
	}
	m.withholdStrategicBody(key, node)
	m.inlinePatch(key, node, body)
	return true
}

// The incumbent document spec treats a legacy scalar as a path. Replace its
// body-derived symbol name and remove its mistaken path reference in the door.
// The declaration pass publishes the patch's selector fields separately.
func (m kustomizeDeclarations) withholdStrategicBody(key string, node *docNode) {
	body, line := node.scalar, node.line
	// Equal names on the same line retain the document spec's order:
	// legacy strategic declarations precede modern patch declarations.
	for i := range m.out.Nodes {
		symbol := &m.out.Nodes[i]
		if symbol.Kind == "KustomizePatch" && symbol.Line == line && symbol.Name == body {
			symbol.Name = key
			break
		}
	}
	at := slices.IndexFunc(m.out.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "patch" && ref.Line == line && ref.Raw == body
	})
	if at < 0 {
		return
	}
	m.out.CrossFile = slices.Delete(m.out.CrossFile, at, at+1)
	m.withholdStrategicReference(body, key, line)
}

func (m kustomizeDeclarations) withholdStrategicReference(body, key string, line int) {
	at := slices.IndexFunc(m.out.Refs, func(ref DocLocalRef) bool {
		return ref.From == m.owner && ref.Edge == "patch" && ref.To == body
	})
	if at < 0 {
		return
	}
	safe := DocLocalRef{From: m.owner, To: key, Edge: "patch", Line: line}
	// The local reference coalesces equal targets. The file references
	// retain each occurrence, so preserve the remaining first line.
	remaining := slices.IndexFunc(m.out.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "patch" && ref.Raw == body
	})
	if remaining < 0 {
		m.out.Refs = slices.Delete(m.out.Refs, at, at+1)
	} else {
		m.out.Refs[at].Line = m.out.CrossFile[remaining].Line
	}
	if !slices.ContainsFunc(m.out.Refs, func(ref DocLocalRef) bool {
		return ref.From == safe.From && ref.To == safe.To && ref.Edge == safe.Edge
	}) {
		m.out.Refs = append(m.out.Refs, safe)
	}
	calls := map[string]bool{}
	for _, ref := range m.out.Refs {
		if ref.From == m.owner {
			calls[ref.To] = true
		}
	}
	for i := range m.out.Nodes {
		symbol := &m.out.Nodes[i]
		if symbol.Kind == "Kustomization" && symbol.Name == m.owner {
			symbol.Calls = sortedSet(calls)
			break
		}
	}
}

// Kustomize's JSON patch operations rooted below spec cannot alter resource
// identity. Keep the body withheld and refuse other forms and operations.
func kustomizePatchPreservesIdentity(source string) bool {
	docs, reason, err := decodeYAMLDocReport([]byte(source), true, "")
	if err != nil || reason != "" || len(docs) != 1 || docs[0].kind != docSeq || len(docs[0].items) == 0 {
		return false
	}
	for _, item := range docs[0].items {
		op, pointer := item.get("op"), item.get("path")
		if op == nil || pointer == nil || !strings.HasPrefix(pointer.scalar, "/spec/") {
			return false
		}
		switch op.scalar {
		case "add", "remove", "replace", "test":
		default:
			return false
		}
	}
	return true
}

func decodeKustomizePatch(source string) *docNode {
	docs, reason, err := decodeYAMLDocReport([]byte(source), true, "")
	if err != nil || reason != "" || len(docs) != 1 {
		return nil
	}
	return docs[0]
}

func (m kustomizeDeclarations) inlinePatch(key string, node, patch *docNode) {
	if node.kind != docScalar || node.scalar == "" {
		m.unknown(key, node.line, "unreadable")
		return
	}
	m.fact(key+".inline", "true", node.line)
	// A strategic patch's YAML body may carry values. Read just its identity.
	// A JSON patch needs the separately declared target.
	if patch == nil || patch.kind != docMap {
		m.unknown(key+".target", node.line, "needs-render")
		return
	}
	groupVersion := patch.get("apiVersion")
	kind := patch.get("kind")
	meta := patch.get("metadata")
	name := meta.get("name")
	if name == nil || name.kind != docScalar || kind == nil || kind.kind != docScalar {
		m.unknown(key+".target", node.line, "needs-render")
		return
	}
	m.fact(key+".target.kind", kind.scalar, node.line)
	m.fact(key+".target.name", name.scalar, node.line)
	if namespace := meta.get("namespace"); namespace != nil && namespace.kind == docScalar {
		m.fact(key+".target.namespace", namespace.scalar, node.line)
	}
	if groupVersion != nil && groupVersion.kind == docScalar {
		group, version, namespaced := strings.Cut(groupVersion.scalar, "/")
		if namespaced {
			m.fact(key+".target.group", group, node.line)
		} else {
			version = group
		}
		m.fact(key+".target.version", version, node.line)
	}
}

func (m kustomizeDeclarations) replacement(key string, node *docNode) {
	if node.kind != docMap {
		m.unknown(key, node.line, "unreadable")
		return
	}
	if path := node.get("path"); path != nil {
		m.fileObjectTarget(key, path)
	}
	if source := node.get("source"); source != nil {
		m.selector(key+".source", source)
		m.scalar(key+".source.fieldPath", source.get("fieldPath"))
		m.fieldOptions(key+".source.options", source.get("options"))
	}
	if value := node.get("sourceValue"); value != nil && value.kind != docNull {
		m.fact(key+".hasSourceValue", "true", value.line)
	}
	m.list(node, "targets", func(target string, targetNode *docNode) {
		target = key + "." + target
		m.selector(target+".select", targetNode.get("select"))
		m.fieldOptions(target+".options", targetNode.get("options"))
		m.list(targetNode, "reject", func(reject string, selector *docNode) {
			m.selector(target+"."+reject, selector)
		})
		m.list(targetNode, "fieldPaths", func(field string, node *docNode) {
			m.scalar(target+"."+field, node)
		})
	})
}

func (m kustomizeDeclarations) fieldOptions(key string, node *docNode) {
	if node != nil {
		for _, field := range []string{"delimiter", "index", "encoding", "create"} {
			m.scalar(key+"."+field, node.get(field))
		}
	}
}

func (m kustomizeDeclarations) selector(key string, node *docNode) {
	if node == nil {
		return
	}
	if node.kind != docMap {
		m.unknown(key, node.line, "unreadable")
		return
	}
	var observed bool
	for _, field := range []string{"group", "version", "kind", "name", "namespace", "labelSelector", "annotationSelector"} {
		if value := node.get(field); value != nil {
			observed = true
			m.scalar(key+"."+field, value)
		}
	}
	if !observed {
		m.unknown(key, node.line, "needs-render")
	}
}

func kustomizeExpression(value string) bool {
	return strings.Contains(value, "{{") || strings.Contains(value, "${") || strings.Contains(value, "$(")
}

func (m kustomizeDeclarations) scalar(key string, node *docNode) bool {
	if node == nil {
		return false
	}
	if node.kind != docScalar {
		m.unknown(key, node.line, "unreadable")
		return false
	}
	if kustomizeExpression(node.scalar) {
		m.unknown(key, node.line, "needs-render")
		return false
	}
	m.fact(key, node.scalar, node.line)
	return true
}

func (m kustomizeDeclarations) fact(key, value string, line int) {
	m.out.Facts = append(m.out.Facts, DocFact{Entity: m.owner, Key: "kustomize." + key, Value: value, Line: line})
}

func (m kustomizeDeclarations) unknown(key string, line int, reason string) {
	m.out.Unresolved = append(m.out.Unresolved, DocUnresolved{From: m.owner, Edge: "kustomize." + key, Reason: reason, Line: line})
}
