package extractor

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// ComposeDocExtractor preserves the product's established document result.
// The standalone document route also reads Compose source declarations.
type ComposeDocExtractor struct{ *DocExtractor }

func (*ComposeDocExtractor) DispatchLabel() string { return "doc dialect `docker-compose`" }

func (*ComposeDocExtractor) DoorEngine() string { return "doc" }

func (x *ComposeDocExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	result, err := x.DocExtractor.ExtractDoc(service, relPath, src)
	if err == nil && result.Incomplete == "" {
		addComposeFacts(&result, relPath, src)
		suppressNonlocalComposeContexts(&result)
	}
	return result, err
}

// The incumbent reference selector accepts any YAML scalar as a path.
// A standalone repository path requires a local context.
func suppressNonlocalComposeContexts(result *DocResult) {
	nonlocal := make(map[string]bool)
	for _, fact := range result.Facts {
		switch {
		case fact.Key == "compose.build.context_class" && (fact.Value == "unknown" || fact.Value == "expression"):
			nonlocal[fact.Entity] = true
		case fact.Key == "compose.build.context" && (composeRootedPath(fact.Value) || composeRemoteBuild(fact.Value)):
			nonlocal[fact.Entity] = true
		}
	}
	result.CrossFile = slices.DeleteFunc(result.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "build" && nonlocal[ref.From]
	})
}

func addComposeFacts(result *DocResult, relPath string, src []byte) {
	var document yaml.Node
	if err := yaml.Unmarshal(src, &document); err != nil || len(document.Content) != 1 {
		return
	}
	root := document.Content[0]
	ranges := newYAMLRanger(src)
	result.CrossFile = slices.DeleteFunc(result.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "build_dockerfile"
	})
	var owner string
	for _, n := range result.Nodes {
		if string(n.Kind) == "ComposeFile" {
			owner = n.Name
			break
		}
	}
	if merge := composeField(root, "<<"); merge != nil {
		composeUnknown(result, owner, "compose.merge", "merged-configuration", merge.Line)
	}
	if include := composeField(root, "include"); include != nil {
		composeUnknown(result, owner, "compose.merge", "merged-configuration", include.Line)
		composeIncludeOperands(result, ranges, composeRawField(root, "include"))
	}
	readComposeVariables(result, owner, root)
	services := composeField(root, "services")
	if services == nil || services.Kind != yaml.MappingNode {
		if merge := composeInherits(root, "services"); merge != nil {
			composeMergedImage(result, owner, merge.Line)
		}
		return
	}
	if merge := composeField(services, "<<"); merge != nil {
		composeUnknown(result, owner, "compose.merge", "merged-configuration", merge.Line)
		composeMergedImage(result, owner, merge.Line)
	}
	servicesAliased := yamlIsAlias(composeRawField(root, "services"))
	env := &composeEnvReader{out: result}
	lines := strings.Split(string(src), "\n")
	for i := 0; i+1 < len(services.Content); i += 2 {
		key := services.Content[i]
		if key.Value == "<<" {
			continue
		}
		name := key.Value
		rawService := services.Content[i+1]
		aliased := servicesAliased || yamlIsAlias(rawService)
		c := composeNode(rawService, key.Line)
		if c == nil || c.Kind != yaml.MappingNode {
			continue
		}
		extendComposeSpan(result, lines, name, key)
		if merge := composeField(c, "<<"); merge != nil {
			composeUnknown(result, name, "compose.merge", "merged-configuration", merge.Line)
		}
		if extends := composeField(c, "extends"); extends != nil {
			readComposeExtends(result, ranges, name, extends, aliased || yamlIsAlias(composeRawField(c, "extends")))
		}
		if image := composeField(c, "image"); image != nil {
			readComposeImage(result, name, image)
		} else if merge := composeInherits(c, "image"); merge != nil {
			composeMergedImage(result, name, merge.Line)
		}
		if build := composeField(c, "build"); build != nil {
			readComposeBuild(result, ranges, relPath, name, build, composeRawField(c, "build"), aliased)
		} else if composeMergedField(c, "build") {
			merge := composeMergeKey(c)
			composeFact(result, name, "compose.build.context_class", "unknown", merge.Line)
			composeUnknown(result, name, "compose.build.context", "merged-configuration", merge.Line)
		}
		if depends := composeField(c, "depends_on"); depends != nil {
			readComposeDepends(result, name, depends)
		}
		env.readComposeEnvironment(name, c, aliased)
	}
}

// Compose needs the YAML scalar type and written merge keys. A field's
// position is its local key, including when its value names an alias.
func composeField(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		name := node.Content[i]
		if name.Value == key {
			return composeNode(node.Content[i+1], name.Line)
		}
	}
	return nil
}

// composeRawField returns the value node of key as written: an alias is not
// followed and no line is rewritten (LX-55b R3a). It reads only a mapping's
// own entries.
func composeRawField(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func yamlIsAlias(node *yaml.Node) bool {
	return node != nil && node.Kind == yaml.AliasNode
}

// composeMergeKey reads a YAML merge key, excluding a quoted ordinary key.
func composeMergeKey(mapping *yaml.Node) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if key := mapping.Content[i]; key.Value == "<<" && key.Tag == "!!merge" {
			return mapping.Content[i+1]
		}
	}
	return nil
}

// composeInherits returns the merge value that gives mapping its field, or nil
// when mapping writes the field itself, even as an empty value.
func composeInherits(mapping *yaml.Node, field string) *yaml.Node {
	if mapping == nil || composeRawField(mapping, field) != nil {
		return nil
	}
	if merge := composeMergeKey(mapping); merge != nil && composeMergedField(merge, field) {
		return merge
	}
	return nil
}

// composeMergedField checks only inherited mappings. The depth and revisits
// are bounded even when aliases form cycles or share a large subtree.
func composeMergedField(root *yaml.Node, field string) bool {
	type visitKey struct {
		node          *yaml.Node
		allowSequence bool
	}
	seen := make(map[visitKey]int)
	var hasField func(*yaml.Node, int, bool) bool
	hasField = func(node *yaml.Node, depth int, allowSequence bool) bool {
		if node == nil || depth >= 64 {
			return false
		}
		key := visitKey{node, allowSequence}
		if previous, ok := seen[key]; ok && previous <= depth {
			return false
		}
		seen[key] = depth
		switch node.Kind {
		case yaml.AliasNode:
			return hasField(node.Alias, depth+1, allowSequence)
		case yaml.MappingNode:
			return composeRawField(node, field) != nil ||
				hasField(composeMergeKey(node), depth+1, true)
		case yaml.SequenceNode:
			if allowSequence {
				for _, entry := range node.Content {
					if hasField(entry, depth+1, false) {
						return true
					}
				}
			}
		}
		return false
	}
	return hasField(root, 0, true)
}

func composeNode(node *yaml.Node, line int) *yaml.Node {
	for depth := 0; node != nil && node.Kind == yaml.AliasNode; depth++ {
		if depth >= 64 {
			return nil
		}
		node = node.Alias
	}
	if node == nil || line == 0 || line == node.Line {
		return node
	}
	local := *node
	local.Line = line
	return &local
}

func composeString(node *yaml.Node) bool {
	return node != nil && node.Kind == yaml.ScalarNode && node.Tag == "!!str" && node.Value != ""
}

func readComposeExtends(result *DocResult, ranges *yamlRanger, owner string, extends *yaml.Node, aliased bool) {
	composeUnknown(result, owner, "compose.merge", "merged-configuration", extends.Line)
	if extends.Kind != yaml.MappingNode {
		readComposePath(result, owner, "compose.extends.service", extends, "", 0, nil, nil)
		return
	}
	merge := composeField(extends, "<<")
	readComposePath(result, owner, "compose.extends.file", composeField(extends, "file"), "", 0, merge,
		&composeOperand{ranges: ranges, raw: composeRawField(extends, "file"), merge: composeMergeKey(extends), aliased: aliased})
	if target := composeField(extends, "service"); target != nil || merge != nil {
		readComposePath(result, owner, "compose.extends.service", target, "", 0, merge, nil)
	} else {
		composeFact(result, owner, "compose.extends.service_class", "unknown", extends.Line)
		composeUnknown(result, owner, "compose.extends.service", "missing-service", extends.Line)
	}
}

func readComposeImage(result *DocResult, owner string, image *yaml.Node) {
	parts, class := containerImage{pin: "unknown"}, "unknown"
	switch {
	case !composeString(image):
		composeUnknown(result, owner, "runs", "unsupported-image", image.Line)
	case strings.Contains(image.Value, "$"):
		class = "expression"
		composeUnknown(result, owner, "runs", "interpolation", image.Line)
	default:
		parts = splitContainerImage(image.Value)
		if parts.pin == "unknown" {
			composeUnknown(result, owner, "runs", "invalid-image-reference", image.Line)
		} else {
			class = "literal"
		}
	}
	appendContainerImageFacts(result, owner, parts, class, image.Line)
}

// composeMergedImage records an image a merge key brings in. It is not read,
// so it is listed with everything about it unknown.
func composeMergedImage(result *DocResult, owner string, line int) {
	composeUnknown(result, owner, "runs", "merged-configuration", line)
	appendContainerImageFacts(result, owner, containerImage{pin: "unknown"}, "unknown", line)
}

func readComposeBuild(result *DocResult, ranges *yamlRanger, relPath, owner string, build, raw *yaml.Node, aliased bool) {
	const contextKey = "compose.build.context"
	const dockerfileKey = "compose.build.dockerfile"
	var context, dockerfile string
	line := build.Line
	switch {
	case composeString(build):
		context = readComposePath(result, owner, contextKey, build, "", 0, nil, &composeOperand{ranges: ranges, raw: raw, aliased: aliased})
		dockerfile = readComposePath(result, owner, dockerfileKey, nil, "Dockerfile", build.Line, nil, nil)
	case build.Kind == yaml.MappingNode:
		aliased = aliased || yamlIsAlias(raw)
		rawMerge := composeMergeKey(build)
		merge := composeField(build, "<<")
		context = readComposePath(result, owner, contextKey, composeField(build, "context"), ".", build.Line, merge,
			&composeOperand{ranges: ranges, raw: composeRawField(build, "context"), merge: rawMerge, aliased: aliased})
		if inline := composeField(build, "dockerfile_inline"); inline != nil {
			class := "inline"
			if inline.Kind != yaml.ScalarNode || inline.Tag != "!!str" {
				class = "unknown"
				composeUnknown(result, owner, "compose.build.dockerfile_inline", "unsupported-source-shape", inline.Line)
			}
			composeFact(result, owner, dockerfileKey+"_class", class, inline.Line)
			return
		}
		declared := composeField(build, "dockerfile")
		if declared != nil {
			line = declared.Line
		}
		dockerfile = readComposePath(result, owner, dockerfileKey, declared, "Dockerfile", build.Line, merge,
			&composeOperand{ranges: ranges, raw: composeRawField(build, "dockerfile"), merge: rawMerge, aliased: aliased})
	default:
		composeFact(result, owner, contextKey+"_class", "unknown", build.Line)
		composeUnknown(result, owner, "compose.build", "unsupported-build-shape", build.Line)
	}
	if context == "" || dockerfile == "" || composeRemoteBuild(context) ||
		composeRootedPath(context) || composeRootedPath(dockerfile) {
		return
	}
	target := path.Join(path.Dir(relPath), context, dockerfile)
	if fs.ValidPath(target) && target != "." {
		result.CrossFile = append(result.CrossFile, DocCrossFileRef{
			From: owner, Edge: "build_dockerfile", Raw: dockerfile, Target: target, Strategy: "repo-path", Line: line,
		})
	}
}

func composeRemoteContext(value string) bool {
	return strings.Contains(value, "://") || strings.HasPrefix(value, "git@")
}

// composeRemoteBuild also reads a github.com/ prefix as a Git build context.
// ./github.com/ is local.
func composeRemoteBuild(value string) bool {
	return composeRemoteContext(value) || strings.HasPrefix(value, "github.com/")
}

func composeRootedPath(value string) bool {
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, "\\") {
		return true
	}
	if len(value) >= 3 && value[1] == ':' && (value[2] == '/' || value[2] == '\\') {
		drive := value[0] | 0x20
		return drive >= 'a' && drive <= 'z'
	}
	return false
}

// composeOperand is a written local path operand (LX-55b R1): the raw value
// node the reader reads the path from, and the file's ranges.
type composeOperand struct {
	ranges  *yamlRanger
	raw     *yaml.Node
	merge   *yaml.Node
	aliased bool
}

// readComposePath reads one path field. A non-nil op is a local path
// operand: its value fact carries the authored range, or the class fact the
// reason it is withheld (merge, interpolation). A defaulted value carries
// neither; the links view states it not written.
func readComposePath(result *DocResult, owner, key string, node *yaml.Node, defaultValue string, defaultLine int, merge *yaml.Node, op *composeOperand) string {
	switch {
	case node == nil:
		if merge != nil {
			composeFact(result, owner, key+"_class", "unknown", merge.Line)
			if op != nil && composeMergedField(op.merge, key[strings.LastIndexByte(key, '.')+1:]) {
				reason := RangeMerge
				if op.aliased {
					reason = RangeAlias
				}
				result.Facts[len(result.Facts)-1].RangeWithheld = reason
			}
			composeUnknown(result, owner, key, "merged-configuration", merge.Line)
		} else if defaultLine > 0 {
			composeFact(result, owner, key, defaultValue, defaultLine)
			composeFact(result, owner, key+"_class", "defaulted", defaultLine)
			return defaultValue
		}
	case !composeString(node):
		composeFact(result, owner, key+"_class", "unknown", node.Line)
		composeUnknown(result, owner, key, "unsupported-source-shape", node.Line)
	case strings.Contains(node.Value, "$"):
		composeFact(result, owner, key+"_class", "expression", node.Line)
		if op != nil {
			reason := RangeInterpolation
			if op.aliased {
				reason = RangeAlias
			}
			result.Facts[len(result.Facts)-1].RangeWithheld = reason
		}
		composeUnknown(result, owner, key, "interpolation", node.Line)
	default:
		composeFact(result, owner, key, node.Value, node.Line)
		if op != nil && !(strings.HasSuffix(key, ".context") && composeRemoteBuild(node.Value)) {
			fact := &result.Facts[len(result.Facts)-1]
			if op.aliased {
				fact.RangeWithheld = RangeAlias
			} else if r, withheld := op.ranges.scalar(op.raw); withheld != "" {
				fact.RangeWithheld = withheld
			} else {
				fact.Range = &r
			}
		}
		composeFact(result, owner, key+"_class", "literal", node.Line)
		return node.Value
	}
	return ""
}

// composeIncludeOperands records the authored range of each include path on
// the reference the document engine read from it. A site is matched by its
// value and by a line the engine may have recorded for it: the item's, the
// path key's or the value's own.
func composeIncludeOperands(result *DocResult, ranges *yamlRanger, include *yaml.Node) {
	type site struct {
		raw     *yaml.Node
		value   string
		lines   []int
		used    bool
		aliased bool
	}
	var sites []*site
	add := func(raw *yaml.Node, aliased bool, lines ...int) {
		if value := composeNode(raw, 0); value != nil && value.Kind == yaml.ScalarNode {
			sites = append(sites, &site{raw: raw, value: value.Value, lines: append(lines, raw.Line, value.Line), aliased: aliased})
		}
	}
	seq := composeNode(include, 0)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return
	}
	for _, item := range seq.Content {
		aliased := yamlIsAlias(include) || yamlIsAlias(item)
		entry := composeNode(item, 0)
		if entry == nil || entry.Kind != yaml.MappingNode {
			add(item, yamlIsAlias(include))
			continue
		}
		for i := 0; i+1 < len(entry.Content); i += 2 {
			if entry.Content[i].Value != "path" {
				continue
			}
			keyLine, paths := entry.Content[i].Line, composeNode(entry.Content[i+1], 0)
			if paths != nil && paths.Kind == yaml.SequenceNode {
				for _, p := range paths.Content {
					add(p, aliased || yamlIsAlias(entry.Content[i+1]), item.Line, keyLine)
				}
			} else {
				add(entry.Content[i+1], aliased, item.Line, keyLine)
			}
		}
	}
	for i := range result.CrossFile {
		ref := &result.CrossFile[i]
		if ref.Edge != "includes" {
			continue
		}
		raw := ref.Raw
		if raw == "" {
			raw = ref.Target
		}
		for _, s := range sites {
			if s.used || s.value != raw || !slices.Contains(s.lines, ref.Line) {
				continue
			}
			s.used = true
			switch {
			case s.aliased && !composeRemoteContext(raw):
				ref.RangeWithheld = RangeAlias
			case strings.Contains(raw, "$"):
				ref.RangeWithheld = RangeInterpolation
			case composeRemoteContext(raw):
			default:
				if r, withheld := ranges.scalar(s.raw); withheld != "" {
					ref.RangeWithheld = withheld
				} else {
					ref.Range = &r
				}
			}
			break
		}
	}
}

func readComposeDepends(result *DocResult, owner string, depends *yaml.Node) {
	switch depends.Kind {
	case yaml.SequenceNode:
		for _, item := range depends.Content {
			target := composeNode(item, item.Line)
			if composeString(target) {
				readComposeDependency(result, owner, target.Value, nil, item.Line)
			} else {
				composeUnknown(result, owner, "compose.depends_on", "unsupported-dependency-shape", item.Line)
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(depends.Content); i += 2 {
			key := depends.Content[i]
			if key.Value == "<<" {
				composeUnknown(result, owner, "compose.depends_on", "merged-configuration", key.Line)
				continue
			}
			spec := composeNode(depends.Content[i+1], key.Line)
			readComposeDependency(result, owner, key.Value, spec, key.Line)
		}
	default:
		composeUnknown(result, owner, "compose.depends_on", "unsupported-dependency-shape", depends.Line)
	}
}

func readComposeDependency(result *DocResult, owner, target string, spec *yaml.Node, line int) {
	if target == "" {
		composeUnknown(result, owner, "compose.depends_on", "missing-service", line)
		return
	}
	if strings.Contains(target, "$") {
		composeUnknown(result, owner, "compose.depends_on", "interpolation", line)
		return
	}
	key := "compose.depends_on." + target
	composeFact(result, owner, key, "declared", line)
	if spec != nil && spec.Kind != yaml.MappingNode {
		composeUnknown(result, owner, key, "unsupported-dependency-shape", line)
		return
	}
	merge := composeField(spec, "<<")
	for _, field := range []struct {
		name, fallback string
		valid          func(string) bool
	}{
		{"condition", "service_started", composeDependencyCondition},
		{"required", "true", composeDependencyBool},
		{"restart", "false", composeDependencyBool},
	} {
		prop := key + "." + field.name
		if value := composeField(spec, field.name); value != nil {
			switch {
			case composeString(value) && strings.Contains(value.Value, "$"):
				composeFact(result, owner, prop+"_class", "expression", value.Line)
				composeUnknown(result, owner, prop, "interpolation", value.Line)
			case value.Kind == yaml.ScalarNode && field.valid(value.Value):
				composeFact(result, owner, prop, value.Value, value.Line)
				composeFact(result, owner, prop+"_class", "literal", value.Line)
			default:
				composeFact(result, owner, prop+"_class", "unknown", value.Line)
				composeUnknown(result, owner, prop, "unsupported-dependency-value", value.Line)
			}
		} else if merge != nil {
			composeFact(result, owner, prop+"_class", "unknown", merge.Line)
			composeUnknown(result, owner, prop, "merged-configuration", merge.Line)
		} else {
			composeFact(result, owner, prop, field.fallback, line)
			composeFact(result, owner, prop+"_class", "defaulted", line)
		}
	}
}

func composeDependencyCondition(value string) bool {
	switch value {
	case "service_started", "service_healthy", "service_completed_successfully":
		return true
	}
	return false
}

func composeDependencyBool(value string) bool { return value == "true" || value == "false" }

func composeFact(result *DocResult, owner, key, value string, line int) {
	result.Facts = append(result.Facts, DocFact{Entity: owner, Key: key, Value: value, Line: line})
}

func composeUnknown(result *DocResult, owner, edge, reason string, line int) {
	result.Unresolved = append(result.Unresolved, DocUnresolved{From: owner, Edge: edge, Reason: reason, Line: line})
}

// extendComposeSpan ends a service after its last line. The decoder records where each value starts, so a block or
// multi-line scalar would otherwise be cut off. Lines indented past the service key belong to it, and comment
// lines at the end do not move the end.
func extendComposeSpan(result *DocResult, lines []string, name string, key *yaml.Node) {
	end := 0
	for i := key.Line; i < len(lines); i++ {
		text := strings.TrimSpace(lines[i])
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if len(lines[i])-len(strings.TrimLeft(lines[i], " ")) < key.Column {
			break
		}
		end = i + 1
	}
	for i := range result.Nodes {
		node := &result.Nodes[i]
		switch {
		case string(node.Kind) == "ComposeService" && node.Name == name && node.Line == key.Line:
			node.EndLine = max(node.EndLine, end)
		case string(node.Kind) == "ComposeFile":
			node.EndLine = max(node.EndLine, end)
		}
	}
}
