package lang

import (
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// LX-30. The generic repo-path resolver treats a URL as a path and a
// mapping as no reference. Retain local references only on agreement with
// the authored scalar. Emit value-free grounds for the other declarations
// before fill records positions. Only files with nested resources need a
// typed read. It visits fixed mapping levels and never follows aliases.
func readTemplateLocations(doc *extractor.DocResult, file string, src []byte) {
	type site struct {
		name, edge, field string
		line              int
	}
	var sites []site
	for _, n := range doc.Nodes {
		if n.Kind != "CFNResource" {
			continue
		}
		switch n.Signature {
		case "AWS::CloudFormation::Stack":
			sites = append(sites, site{n.Name, "nested_stack", "TemplateURL", n.Line})
		case "AWS::Serverless::Application":
			sites = append(sites, site{n.Name, "nested_application", "Location", n.Line})
		}
	}
	refs := map[string][]extractor.DocCrossFileRef{}
	keep := doc.CrossFile[:0]
	for _, c := range doc.CrossFile {
		if c.Edge == "nested_application" || c.Edge == "nested_stack" {
			refs[c.From] = append(refs[c.From], c)
		} else {
			keep = append(keep, c)
		}
	}
	doc.CrossFile = keep
	if len(sites) == 0 {
		return
	}
	var root yaml.Node
	var resources *yaml.Node
	if yaml.Unmarshal(src, &root) == nil && len(root.Content) == 1 {
		resources, _, _ = templateField(root.Content[0], "Resources")
	}
	// Do not scan a large Resources map once per declaration.
	bodies := map[string]*yaml.Node{}
	if resources != nil && resources.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(resources.Content); i += 2 {
			key := resources.Content[i].Value
			if _, seen := bodies[key]; seen {
				bodies[key] = nil
			} else {
				bodies[key] = resources.Content[i+1]
			}
		}
	}
	for _, s := range sites {
		body, found := bodies[s.name]
		props, _, duplicateProps := templateField(body, "Properties")
		location, line, duplicate := templateField(props, s.field)
		if line == 0 {
			line = s.line
		}
		_, _, duplicateType := templateField(body, "Type")
		reason := "unreadable"
		switch {
		case found && body == nil, duplicateType, duplicateProps, duplicate:
			reason = "ambiguous"
		case location != nil:
			reason = templateLocationReason(location, s.edge == "nested_application")
			if reason == "" {
				written := location.Value
				target := path.Join(path.Dir(file), written)
				candidates := refs[s.name]
				switch {
				case !fs.ValidPath(target) || target == ".":
					reason = "outside-tree"
				case target == file:
					reason = "ambiguous"
				case len(candidates) != 1 || candidates[0].Edge != s.edge || candidates[0].Raw != written || candidates[0].Target != target:
					reason = "unreadable"
				default:
					ref := candidates[0]
					ref.Line = line
					doc.CrossFile = append(doc.CrossFile, ref)
					continue
				}
			}
		}
		// Only the classification is evidence. Never publish the operand.
		doc.Facts = append(doc.Facts, extractor.DocFact{Entity: s.name, Key: "cloudformation." + s.field, Value: reason, Line: line})
		doc.Unresolved = append(doc.Unresolved, extractor.DocUnresolved{From: s.name, Edge: s.edge, Line: line, Reason: reason})
	}
}

func templateField(n *yaml.Node, key string) (*yaml.Node, int, bool) {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, 0, false
	}
	var value *yaml.Node
	var line int
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value != key {
			continue
		}
		if value != nil {
			return nil, line, true
		}
		value, line = n.Content[i+1], n.Content[i].Line
	}
	return value, line, false
}

var templateApplication = regexp.MustCompile(`^arn:aws(-cn|-us-gov)?:serverlessrepo:[a-z]+(-[a-z]+)+-[0-9]+:[0-9]{12}:applications/[A-Za-z0-9-]+$`)
var templateVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func templateLocationReason(n *yaml.Node, app bool) string {
	if n.Kind == yaml.MappingNode && app {
		id, _, dupID := templateField(n, "ApplicationId")
		version, _, dupVersion := templateField(n, "SemanticVersion")
		if dupID || dupVersion {
			return "ambiguous"
		}
		if id != nil {
			if id.Tag == "!!str" && templateApplication.MatchString(id.Value) &&
				version != nil && version.Tag == "!!str" && templateVersion.MatchString(version.Value) && len(n.Content) == 4 {
				return "remote-version"
			}
			return "remote-unknown"
		}
	}
	switch {
	case n.Kind == yaml.MappingNode || strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!"):
		return "needs-render"
	case n.Kind != yaml.ScalarNode || n.Tag != "!!str" || n.Value == "":
		return "unreadable"
	}
	v := n.Value
	lower := strings.ToLower(v)
	switch {
	case strings.Contains(v, "${") || strings.Contains(v, "{{"):
		return "needs-render"
	case strings.HasPrefix(lower, "s3://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://"):
		u, err := url.Parse(v)
		if err != nil || u.Hostname() == "" || u.User != nil || strings.Trim(u.Path, "/") == "" || strings.ContainsAny(v, "?#@\\ \t\r\n") {
			return "remote-unknown"
		}
		return "remote"
	case strings.HasPrefix(v, "/") || strings.Contains(v, "\\") || strings.Contains(v, ":"):
		return "outside-tree"
	case strings.TrimSpace(v) != v || strings.ContainsAny(v, "@?*#%$\x00\n\r\t"):
		return "unreadable"
	}
	return ""
}
