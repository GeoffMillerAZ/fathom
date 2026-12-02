// Command lx21 locates Kubernetes declarations in the
// pinned YAML node stream. kubectl supplies the object and target identity.
package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type request struct {
	Path   string
	Fields []string
}

type locatedObject struct {
	APIVersion, Kind, Namespace, Name string
	Line                              int
	Fields                            map[string]int
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--pins" {
		writePins(os.Args[2])
		return
	}
	var requests []request
	if err := json.NewDecoder(os.Stdin).Decode(&requests); err != nil {
		panic(err)
	}
	results := make([][]locatedObject, 0, len(requests))
	for _, query := range requests {
		results = append(results, locate(query))
	}
	if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
		panic(err)
	}
}

func writePins(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	var corpus struct {
		Repos []struct {
			SHA     string   `yaml:"sha" json:"sha"`
			Subpath string   `yaml:"subpath" json:"subpath,omitempty"`
			Sparse  []string `yaml:"sparse" json:"scopes,omitempty"`
		}
	}
	if err := yaml.Unmarshal(raw, &corpus); err != nil {
		panic(err)
	}
	for i := range corpus.Repos {
		for j, pattern := range corpus.Repos[i].Sparse {
			scope, ok := strings.CutSuffix(pattern, "/**")
			if !ok || strings.ContainsAny(scope, "*?[]") {
				panic("expected a pinned sparse directory scope")
			}
			corpus.Repos[i].Sparse[j] = scope
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(corpus.Repos); err != nil {
		panic(err)
	}
}

func locate(query request) []locatedObject {
	stream, err := os.Open(query.Path)
	if err != nil {
		panic(err)
	}
	defer stream.Close()
	decoder := yaml.NewDecoder(stream)
	objects := []locatedObject{}
	for {
		var doc yaml.Node
		if err := decoder.Decode(&doc); err != nil {
			if !errors.Is(err, io.EOF) && len(doc.Content) != 0 {
				panic("YAML node decoder returned a partial document")
			}
			break
		}
		for _, node := range doc.Content {
			kind := scalar(field(node, "kind"))
			if strings.HasSuffix(kind, "List") && scalar(field(field(node, "metadata"), "name")) == "" {
				for _, item := range values(field(node, "items")) {
					objects = appendLocated(objects, item, query.Fields)
				}
				continue
			}
			objects = appendLocated(objects, node, query.Fields)
		}
	}
	return objects
}

func appendLocated(objects []locatedObject, node *yaml.Node, fields []string) []locatedObject {
	meta := field(node, "metadata")
	kind, name := scalar(field(node, "kind")), scalar(field(meta, "name"))
	if kind == "" || name == "" {
		return objects
	}
	object := locatedObject{
		APIVersion: scalar(field(node, "apiVersion")),
		Kind:       kind, Namespace: scalar(field(meta, "namespace")), Name: name,
		Line: node.Line, Fields: map[string]int{},
	}
	for _, name := range fields {
		if kind == "Service" && name == "spec.selector" {
			if key := mappingKey(field(node, "spec"), "selector"); key != nil {
				object.Fields[name] = key.Line
			}
			continue
		}
		at := node
		for _, part := range strings.Split(name, ".") {
			if index, err := strconv.Atoi(part); err == nil {
				list := values(at)
				at = nil
				if index >= 0 && index < len(list) {
					at = list[index]
				}
			} else {
				at = field(at, part)
			}
		}
		if at != nil {
			switch {
			case strings.HasSuffix(name, ".persistentVolumeClaim"):
				at = field(at, "claimName")
			case name == "spec.scaleTargetRef", name == "roleRef", strings.HasPrefix(name, "subjects."):
				at = field(at, "name")
			}
			if at != nil {
				object.Fields[name] = at.Line
			}
		}
	}
	return append(objects, object)
}

// Walk the native mapping nodes with Kubernetes' repeated-key last value.
func field(node *yaml.Node, name string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := len(node.Content) - 2; i >= 0; i -= 2 {
		if node.Content[i].Value == name {
			return node.Content[i+1]
		}
	}
	return nil
}

func mappingKey(node *yaml.Node, name string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := len(node.Content) - 2; i >= 0; i -= 2 {
		if node.Content[i].Value == name {
			return node.Content[i]
		}
	}
	return nil
}

func values(node *yaml.Node) []*yaml.Node {
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil
	}
	return node.Content
}

func scalar(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}
	return node.Value
}
