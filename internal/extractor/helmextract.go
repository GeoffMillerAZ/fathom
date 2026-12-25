package extractor

import (
	"bytes"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/template/parse"

	"github.com/geoffmilleraz/fathom/internal/core"
	"gopkg.in/yaml.v3"
)

// ─── HelmChartExtractor ──────────────────────────────────────────────────────

// HelmChartExtractor implements Extractor for Helm Chart.yaml files.
//
// Output:
//   - KindHelmChart      — one node; Name = chart name, Signature = version.
//   - KindHelmDependency — one per entry in `dependencies:`; Name = dep name,
//     Signature = "<version> <repository>".
//
// Tier is TierVerified (real YAML parse). Line numbers are taken from the
// yaml.Node document line where available.
type HelmChartExtractor struct{}

// NewHelmChartExtractor returns a new HelmChartExtractor.
func NewHelmChartExtractor() *HelmChartExtractor { return &HelmChartExtractor{} }

// Extract parses a Helm Chart.yaml and returns SymbolNodes.
// It never returns a non-nil error.
func (h *HelmChartExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	nodes, _, err := h.ExtractReport(service, relPath, src)
	return nodes, err
}

// ExtractReport is Extract and, when the file could not be decoded, the reason
// (ReportingExtractor).
func (h *HelmChartExtractor) ExtractReport(service, relPath string, src []byte) ([]core.SymbolNode, string, error) {
	return h.extractReport(service, relPath, src, nil)
}

// ExtractDoorDoc includes the written inputs alongside the incumbent chart symbols.
func (h *HelmChartExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	var facts []DocFact
	nodes, incomplete, err := h.extractReport(service, relPath, src, &facts)
	return DocResult{Nodes: nodes, Incomplete: incomplete, Facts: facts}, err
}

func (h *HelmChartExtractor) extractReport(service, relPath string, src []byte, facts *[]DocFact) ([]core.SymbolNode, string, error) {
	pkg := pkgFromPath(relPath)

	// Parse into a yaml.Node so we can obtain line numbers.
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(src)).Decode(&doc); err != nil {
		if err == io.EOF {
			return nil, "", nil
		}
		return nil, incompleteReason("yaml decode", err), nil
	} else if len(doc.Content) == 0 {
		return nil, "", nil
	}
	root := doc.Content[0] // mapping node

	// Extract typed values.
	type helmChart struct {
		Name         string `yaml:"name"`
		Version      string `yaml:"version"`
		Dependencies []struct {
			Name       string `yaml:"name"`
			Version    string `yaml:"version"`
			Repository string `yaml:"repository"`
		} `yaml:"dependencies"`
	}
	var chart helmChart
	// yaml.v3's decode is quadratic in a mapping's keys (maxDecodeMapKeys): the
	// mappings it would decode are the root, each dependency, and every mapping an
	// alias or a merge brings in, wherever the anchor is written.
	safe := yamlMapDecodeSafe(root) && yamlAliasesDecodeSafe(root) && helmFieldsDecodeSafe(root)
	err := errYAMLDecodeUnsafe
	if safe {
		err = root.Decode(&chart)
	}
	if err != nil {
		return nil, incompleteReason("chart decode", err), nil
	}
	if chart.Name == "" {
		return nil, "", nil
	}
	var incomplete string
	if facts != nil {
		_, dependencies := yamlLookup(root, "dependencies", false, 0)
		if list := yamlResolve(dependencies); list != nil && list.Kind == yaml.SequenceNode {
			for i, dep := range list.Content {
				if node := yamlResolve(dep); node == nil || node.Kind != yaml.MappingNode {
					incomplete = "chart dependency entry is not a mapping"
					continue
				}
				*facts = appendHelmDependencyInputs(*facts, dep, i)
			}
		}
	}

	// Line of the document root (fallback to 1).
	docLine := root.Line
	if docLine == 0 {
		docLine = 1
	}

	var nodes []core.SymbolNode
	ends := helmValueExtents(src, root)

	// Chart node.
	nodes = append(nodes, core.SymbolNode{
		Service:   service,
		Package:   pkg,
		Name:      chart.Name,
		Kind:      core.KindHelmChart,
		FilePath:  relPath,
		Line:      docLine,
		EndLine:   ends[root],
		Signature: chart.Version,
		Tier:      core.TierVerified,
	})

	// Find the line of the `dependencies:` key so we can give each dep a
	// better line number. Walk the root mapping's key-value pairs.
	depsLine := 0
	for i := 0; i+1 < len(root.Content); i += 2 {
		kn := root.Content[i]
		vn := yamlResolve(root.Content[i+1])
		if kn.Value == "dependencies" {
			depsLine = kn.Line
			// Try to get per-dep lines from the sequence.
			if vn != nil && vn.Kind == yaml.SequenceNode {
				for di, depNode := range vn.Content {
					if di < len(chart.Dependencies) {
						dep := chart.Dependencies[di]
						if dep.Name == "" {
							continue
						}
						sig := dep.Version
						if dep.Repository != "" {
							sig = dep.Version + " " + dep.Repository
						}
						line := depNode.Line
						if line == 0 {
							line = depsLine
						}
						nodes = append(nodes, core.SymbolNode{
							Service:   service,
							Package:   pkg,
							Name:      dep.Name,
							Kind:      core.KindHelmDependency,
							FilePath:  relPath,
							Line:      line,
							EndLine:   ends[depNode],
							Signature: sig,
							Tier:      core.TierVerified,
						})
					}
				}
			}
			break
		}
	}

	// Fallback: if we didn't emit deps via the node walk (e.g. deps key not found
	// in content), emit them at depsLine or docLine.
	if depsLine == 0 {
		for _, dep := range chart.Dependencies {
			if dep.Name == "" {
				continue
			}
			sig := dep.Version
			if dep.Repository != "" {
				sig = dep.Version + " " + dep.Repository
			}
			nodes = append(nodes, core.SymbolNode{
				Service:   service,
				Package:   pkg,
				Name:      dep.Name,
				Kind:      core.KindHelmDependency,
				FilePath:  relPath,
				Line:      docLine,
				Signature: sig,
				Tier:      core.TierVerified,
			})
		}
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Line != nodes[j].Line {
			return nodes[i].Line < nodes[j].Line
		}
		return nodes[i].Name < nodes[j].Name
	})
	return nodes, incomplete, nil
}

// helmFieldsDecodeSafe reports whether the values the chart struct reads can be
// decoded in linear time: the decode walks a mapping that sits where a string is
// expected (a `name:` holding 16,000 lines of `z: 1` held 2.2 GB, and failed with
// a type error after), so each value it reads is checked as deeply as a document
// is. A mapping it does not read (annotations, a dependency's other fields) is
// never decoded and is not checked.
func helmFieldsDecodeSafe(root *yaml.Node) bool {
	value := func(m *yaml.Node, key string) bool {
		_, v := k8sYEntry(m, key)
		if v == nil {
			return true
		}
		v = yamlResolve(v)
		return v != nil && yamlDecodeSafe(v)
	}
	if !value(root, "name") || !value(root, "version") {
		return false
	}
	_, deps := k8sYEntry(root, "dependencies")
	if deps == nil {
		return true
	}
	list := yamlResolve(deps)
	if list == nil {
		return false
	}
	if list.Kind != yaml.SequenceNode {
		return yamlDecodeSafe(list) // a mapping where the list belongs
	}
	for _, d := range list.Content {
		d = yamlResolve(d)
		if d == nil || !yamlMapDecodeSafe(d) {
			return false
		}
		if d.Kind != yaml.MappingNode {
			if !yamlDecodeSafe(d) {
				return false
			}
			continue
		}
		for _, f := range []string{"name", "version", "repository"} {
			if !value(d, f) {
				return false
			}
		}
	}
	return true
}

// ─── HelmValuesExtractor ─────────────────────────────────────────────────────

// HelmValuesExtractor implements Extractor for Helm values.yaml files.
//
// Output:
//   - KindHelmValue — one per key in the YAML mapping, recursing into nested
//     mappings and building dotted names (parent.child), same convention as
//     the CUE extractor's nested-field recursion (ADR-021 §1 / LT-4). Name =
//     dotted key path, e.g. "image.repository". Line = key node line number.
//
// Recursion is capped at helmValuesMaxDepth (see its doc comment) and only
// descends into a genuine YAML mapping value — a scalar, sequence, or empty
// mapping ("resources: {}") is a leaf. Tier = TierVerified throughout (real
// YAML parse).
//
// Nested dotted names give the values-key ↔ template-usage cross-ref
// (ADR-021 §2 / TI-7) an exact join: a template referencing `.Values.image.
// repository` and this extractor's "image.repository" node share the same
// Name, so both surface together via the `references` tool without any
// explicit link at ingest time.
type HelmValuesExtractor struct{}

// NewHelmValuesExtractor returns a new HelmValuesExtractor.
func NewHelmValuesExtractor() *HelmValuesExtractor { return &HelmValuesExtractor{} }

// helmValuesMaxDepth caps nested-mapping recursion in values.yaml. Real
// charts rarely nest beyond 3-4 levels; this bounds a pathological or
// self-referential document the same way cueMaxDepth does for CUE.
const helmValuesMaxDepth = 8

// Extract parses a Helm values.yaml and returns SymbolNodes for every key,
// recursing into nested mappings (dotted names). It never returns a non-nil
// error.
func (h *HelmValuesExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	nodes, _, err := h.ExtractReport(service, relPath, src)
	return nodes, err
}

// ExtractReport is Extract and, when the file could not be decoded, the reason
// (ReportingExtractor).
func (h *HelmValuesExtractor) ExtractReport(service, relPath string, src []byte) ([]core.SymbolNode, string, error) {
	pkg := pkgFromPath(relPath)

	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(src)).Decode(&doc); err != nil {
		if err == io.EOF {
			return nil, "", nil
		}
		return nil, incompleteReason("yaml decode", err), nil
	} else if len(doc.Content) == 0 {
		return nil, "", nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, "", nil
	}

	var nodes []core.SymbolNode
	walkHelmValuesMapping(root, service, pkg, relPath, "", 1, helmValueExtents(src, root), &nodes)

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Line != nodes[j].Line {
			return nodes[i].Line < nodes[j].Line
		}
		return nodes[i].Name < nodes[j].Name
	})
	return nodes, "", nil
}

// helmValueExtents maps every node under root to the last line of its text, or returns nil when the ranger
// cannot read src. An alias is not followed, so each node is read once however often it is merged.
func helmValueExtents(src []byte, root *yaml.Node) map[*yaml.Node]int {
	r := newYAMLRanger(src)
	if !r.valid {
		return nil
	}
	ends := map[*yaml.Node]int{}
	helmValueExtent(r, root, root.Column, false, ends)
	return ends
}

// helmValueExtent returns the last line of the text of n and records it, and that of all it holds, in ends. column
// is that of the key or the dash that holds n. A block collection ends with its last value, a flow collection at
// its closing mark. An empty value is marked at the next token, so it has no extent and returns 0.
func helmValueExtent(r *yamlRanger, n *yaml.Node, column int, inFlow bool, ends map[*yaml.Node]int) int {
	if n.Kind == yaml.ScalarNode && n.Value == "" && n.Style == 0 {
		return 0
	}
	own := yamlValueEnd(r, n, column, inFlow)
	end := max(n.Line, own)
	collection := n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode
	inFlow = inFlow || collection && n.Style&yaml.FlowStyle != 0
	for i, child := range n.Content {
		at := n.Column
		if n.Kind == yaml.MappingNode && i%2 == 1 {
			at = n.Content[i-1].Column
		}
		last := helmValueExtent(r, child, at, inFlow, ends)
		if own == 0 || !collection {
			end = max(end, last)
		}
	}
	ends[n] = end
	return end
}

// walkHelmValuesMapping emits one KindHelmValue node per key in mapping and
// recurses into any value that is itself a non-empty mapping, building a
// dotted name at each level. depth is 1 for a top-level key; recursion stops
// once depth would exceed helmValuesMaxDepth.
func walkHelmValuesMapping(mapping *yaml.Node, service, pkg, relPath, parent string, depth int, ends map[*yaml.Node]int, nodes *[]core.SymbolNode) {
	if depth > helmValuesMaxDepth || mapping.Kind != yaml.MappingNode {
		return
	}
	for _, kv := range helmValuesEntries(mapping, depth) {
		kn, vn := kv[0], kv[1]
		if kn.Value == "" {
			continue
		}
		dotted := kn.Value
		if parent != "" {
			dotted = parent + "." + kn.Value
		}
		line := kn.Line
		if line == 0 {
			line = 1
		}
		end := 0
		if ends != nil {
			end = max(line, ends[vn]) // an empty value has no extent of its own
		}
		*nodes = append(*nodes, core.SymbolNode{
			Service:  service,
			Package:  pkg,
			Name:     dotted,
			Kind:     core.KindHelmValue,
			FilePath: relPath,
			Line:     line,
			EndLine:  end,
			Tier:     core.TierVerified,
		})
		if vn.Kind == yaml.MappingNode && len(vn.Content) > 0 {
			walkHelmValuesMapping(vn, service, pkg, relPath, dotted, depth+1, ends, nodes)
		}
	}
}

// helmValuesEntries is the mapping's effective key/value pairs. Helm reads
// values with sigs.k8s.io/yaml (goyaml.v2), which applies the YAML merge key:
// "<<" is no key, and the keys of the merged mapping (or of each mapping of a
// merged sequence, earlier ones first) join the mapping unless it sets them
// itself. A merged key keeps the line it is declared on.
func helmValuesEntries(mapping *yaml.Node, depth int) [][2]*yaml.Node {
	var entries, merged [][2]*yaml.Node
	seen := map[string]bool{}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		kn, vn := mapping.Content[i], mapping.Content[i+1]
		if kn.Kind != yaml.ScalarNode || kn.Tag != "!!merge" {
			entries = append(entries, [2]*yaml.Node{kn, vn})
			seen[kn.Value] = true
			continue
		}
		if depth > helmValuesMaxDepth {
			continue
		}
		sources := []*yaml.Node{vn}
		if helmValuesAlias(vn).Kind == yaml.SequenceNode {
			sources = helmValuesAlias(vn).Content
		}
		for _, src := range sources {
			if src = helmValuesAlias(src); src.Kind == yaml.MappingNode {
				merged = append(merged, helmValuesEntries(src, depth+1)...)
			}
		}
	}
	for _, kv := range merged {
		if !seen[kv[0].Value] {
			entries = append(entries, kv)
			seen[kv[0].Value] = true
		}
	}
	return entries
}

func helmValuesAlias(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return n.Alias
	}
	return n
}

// ─── HelmTemplateExtractor ───────────────────────────────────────────────────

// HelmTemplateExtractor implements Extractor for Helm .tpl template files.
//
// Strategy:
//  1. Try text/template/parse.Parse with a comprehensive Helm+sprig funcs map.
//     Named templates from the parse tree → KindHelmTemplate, TierVerified.
//  2. On parse failure, fall back to regex `\{\{-?\s*define\s+"([^"]+)"`.
//     Named templates from regex → KindHelmTemplate, TierPreScan.
//
// Never returns a non-nil error.
type HelmTemplateExtractor struct{}

// NewHelmTemplateExtractor returns a new HelmTemplateExtractor.
func NewHelmTemplateExtractor() *HelmTemplateExtractor { return &HelmTemplateExtractor{} }

// helmFuncs is a map of common Helm + sprig function names to dummy functions.
// text/template/parse only needs the names to exist (not callable values) so
// all entries use the same dummy closure.
var helmFuncs = func() map[string]any {
	dummy := func() string { return "" }
	names := []string{
		"include", "required", "tpl", "toYaml", "toJson", "fromYaml",
		"nindent", "indent", "trim", "trimSuffix", "trimPrefix",
		"default", "quote", "squote", "b64enc", "b64dec",
		"upper", "lower", "title", "replace", "printf",
		"hasPrefix", "hasSuffix", "contains", "split",
		"list", "dict", "get", "kindIs", "typeIs", "empty",
		"ternary", "coalesce", "semverCompare", "sha256sum",
		"lookup", "regexReplaceAll", "trunc", "repeat",
		"len", "eq", "ne", "and", "or", "not",
	}
	m := make(map[string]any, len(names))
	for _, n := range names {
		m[n] = dummy
	}
	return m
}()

// helmDefineRe matches {{- define "..." -}} and {{ define "..." }} patterns.
var helmDefineRe = regexp.MustCompile(`\{\{-?\s*define\s+"([^"]+)"`)

// helmDefineLine is the line of the define action that opens the template
// whose body starts at byte offset body: parse.Tree keeps the body's offset,
// and the define action is the last one naming the template before it.
func helmDefineLine(src []byte, name string, body int) int {
	body = min(max(body, 0), len(src))
	at := body
	for _, m := range helmDefineRe.FindAllSubmatchIndex(src[:body], -1) {
		if string(src[m[2]:m[3]]) == name {
			at = m[0]
		}
	}
	return 1 + bytes.Count(src[:at], []byte("\n"))
}

// Extract parses a Helm .tpl file and returns SymbolNodes for each named template.
// It never returns a non-nil error.
func (h *HelmTemplateExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	pkg := pkgFromPath(relPath)

	// Try real parse first. parse.Parse is the package-level function returning
	// map[string]*parse.Tree keyed by template name.
	trees, err := parse.Parse(relPath, string(src), "{{", "}}", helmFuncs)
	if err == nil {
		var nodes []core.SymbolNode
		for name, tree := range trees {
			// Skip the root template (same name as relPath, or empty string).
			if name == relPath || name == "" {
				continue
			}
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     name,
				Kind:     core.KindHelmTemplate,
				FilePath: relPath,
				Line:     helmDefineLine(src, name, int(tree.Root.Pos)),
				Tier:     core.TierVerified,
			})
		}
		sort.Slice(nodes, func(i, j int) bool {
			if nodes[i].Line != nodes[j].Line {
				return nodes[i].Line < nodes[j].Line
			}
			return nodes[i].Name < nodes[j].Name
		})
		return nodes, nil
	}

	// Fallback: regex over raw bytes.
	var nodes []core.SymbolNode
	lines := bytes.Split(src, []byte("\n"))
	for lineIdx, line := range lines {
		matches := helmDefineRe.FindAllSubmatch(line, -1)
		for _, m := range matches {
			if len(m) < 2 {
				continue
			}
			name := strings.TrimSpace(string(m[1]))
			if name == "" {
				continue
			}
			nodes = append(nodes, core.SymbolNode{
				Service:  service,
				Package:  pkg,
				Name:     name,
				Kind:     core.KindHelmTemplate,
				FilePath: relPath,
				Line:     lineIdx + 1, // 1-based
				Tier:     core.TierPreScan,
			})
		}
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Line != nodes[j].Line {
			return nodes[i].Line < nodes[j].Line
		}
		return nodes[i].Name < nodes[j].Name
	})
	return nodes, nil
}

func appendHelmDependencyInputs(facts []DocFact, dependency *yaml.Node, index int) []DocFact {
	_, rawRepository := yamlLookup(dependency, "repository", false, 0)
	repository := yamlResolve(rawRepository)
	if repository == nil || repository.Kind != yaml.ScalarNode || repository.Tag == "!!null" ||
		strings.TrimSpace(repository.Value) == "" || strings.HasPrefix(repository.Value, "file://") {
		return facts
	}
	_, rawName := yamlLookup(dependency, "name", false, 0)
	name := yamlResolve(rawName)
	if name == nil || name.Kind != yaml.ScalarNode || name.Tag == "!!null" || name.Value == "" {
		return facts
	}
	owner := "dependencies[" + strconv.Itoa(index) + "]"
	facts = append(facts, DocFact{Entity: owner, Key: "helm.dependency.input", Value: name.Value, Line: name.Line})
	_, rawVersion := yamlLookup(dependency, "version", false, 0)
	version := yamlResolve(rawVersion)
	if version == nil {
		return facts
	}
	value := ""
	if version.Kind == yaml.ScalarNode && strings.TrimSpace(version.Value) != "" {
		switch version.Tag {
		case "!!str", "!!int", "!!float":
			value = version.Value
		}
	}
	return append(facts, DocFact{Entity: owner, Key: "input.constraint", Value: value, Line: version.Line})
}
