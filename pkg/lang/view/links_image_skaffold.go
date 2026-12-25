package view

import (
	"bytes"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SkaffoldArtifact is one build.artifacts entry of a Skaffold config,
// provisional. Key is its position in the file. Context and Dockerfile are
// tree paths. Reason says why they are unknown and ImageReason why the image
// name is.
type SkaffoldArtifact struct {
	Key, Image, Context, Dockerfile string
	Line                            int
	Reason, ImageReason             string
}

// SkaffoldGap is a part of a Skaffold file that may change what it builds,
// provisional.
type SkaffoldGap struct {
	Line   int
	Reason string
}

// Skaffold is the builds one file declares, provisional. Whole says that every
// document of the file is a Skaffold config that was decoded.
type Skaffold struct {
	Artifacts []SkaffoldArtifact
	Gaps      []SkaffoldGap
	Whole     bool
}

type skaffoldBuild struct {
	Artifacts []yaml.Node `yaml:"artifacts"`
}

type skaffoldDocument struct {
	APIVersion string        `yaml:"apiVersion"`
	Kind       string        `yaml:"kind"`
	Build      skaffoldBuild `yaml:"build"`
	Requires   []yaml.Node   `yaml:"requires"`
	Profiles   []struct {
		Build   skaffoldBuild `yaml:"build"`
		Patches []struct {
			Path string `yaml:"path"`
			From string `yaml:"from"`
		} `yaml:"patches"`
	} `yaml:"profiles"`
}

// ReadSkaffold reads the builds of the file at name, provisional. Only a
// skaffold.yaml or skaffold.yml is read, and only its documents of kind Config
// with a skaffold apiVersion.
func ReadSkaffold(name string, src []byte) Skaffold {
	var out Skaffold
	if base := path.Base(name); base != "skaffold.yaml" && base != "skaffold.yml" || src == nil {
		return out
	}
	decoder := yaml.NewDecoder(bytes.NewReader(src))
	out.Whole = true
	for position := 0; ; {
		var node yaml.Node
		err := decoder.Decode(&node)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			out.Whole = false
			out.Gaps = append(out.Gaps, SkaffoldGap{Reason: "incomplete-read"})
			return out
		}
		var doc skaffoldDocument
		err = node.Decode(&doc)
		if doc.Kind != "Config" || !strings.HasPrefix(doc.APIVersion, "skaffold/") {
			out.Whole = false
			continue
		}
		if err != nil {
			out.Whole = false
			out.Gaps = append(out.Gaps, SkaffoldGap{node.Line, "incomplete-read"})
			continue
		}
		if len(doc.Requires) > 0 {
			out.Gaps = append(out.Gaps, SkaffoldGap{doc.Requires[0].Line, "required-config"})
		}
		for _, profile := range doc.Profiles {
			changes := len(profile.Build.Artifacts) > 0
			line := node.Line
			if changes {
				line = profile.Build.Artifacts[0].Line
			}
			for _, patch := range profile.Patches {
				for _, at := range []string{patch.Path, patch.From} {
					changes = changes || at == "/build" || strings.HasPrefix(at, "/build/artifacts")
				}
			}
			if changes {
				out.Gaps = append(out.Gaps, SkaffoldGap{line, "profile"})
			}
		}
		for i := range doc.Build.Artifacts {
			artifact := skaffoldArtifact(path.Dir(name), &doc.Build.Artifacts[i])
			artifact.Key = "build.artifacts." + strconv.Itoa(position)
			position++
			out.Artifacts = append(out.Artifacts, artifact)
		}
	}
}

func skaffoldArtifact(dir string, node *yaml.Node) SkaffoldArtifact {
	out := SkaffoldArtifact{Line: node.Line}
	var written struct {
		Image   string `yaml:"image"`
		Context string `yaml:"context"`
		Docker  struct {
			Dockerfile string `yaml:"dockerfile"`
		} `yaml:"docker"`
	}
	var keys map[string]yaml.Node
	if node.Decode(&written) != nil || node.Decode(&keys) != nil {
		out.Reason, out.ImageReason = "incomplete-read", "incomplete-read"
		return out
	}
	out.Image = written.Image
	switch {
	case templated(written.Image):
		out.ImageReason = "needs-render"
	case written.Image == "":
		out.ImageReason = "unnamed-build"
	}
	for key := range keys {
		switch key {
		case "image", "context", "docker", "sync", "platforms", "hooks", "runtimeType":
		case "requires":
			if out.Reason == "" {
				out.Reason = "required-artifact"
			}
		default:
			// Another builder decides its own inputs.
			out.Reason = "unsupported-builder"
		}
	}
	dockerfile := written.Docker.Dockerfile
	if dockerfile == "" {
		dockerfile = "Dockerfile"
	}
	out.Context = path.Join(dir, written.Context)
	out.Dockerfile = path.Join(out.Context, dockerfile)
	switch {
	case out.Reason != "":
	case templated(written.Image) || templated(written.Context) || templated(dockerfile):
		out.Reason = "needs-render"
	case path.IsAbs(written.Context) || path.IsAbs(dockerfile) || outsideTree(out.Context) || outsideTree(out.Dockerfile):
		out.Reason = "outside-tree"
	}
	return out
}

func templated(s string) bool { return strings.Contains(s, "{{") || strings.Contains(s, "$") }

func outsideTree(p string) bool { return p == ".." || strings.HasPrefix(p, "../") }

// skaffoldImageSites adds each artifact of a Skaffold file as a producer. A
// gap of the file is a producer whose name is unknown.
func skaffoldImageSites(file FileResult, skaffold Skaffold, producers []imageSite) []imageSite {
	for _, gap := range skaffold.Gaps {
		producers = append(producers, imageSite{end: LinkEnd{Path: file.Path}, line: gap.Line, reason: gap.Reason})
	}
	for _, a := range skaffold.Artifacts {
		site := imageSite{end: LinkEnd{Path: file.Path, Key: a.Key}, line: a.Line, reason: a.ImageReason, anyTag: true}
		if site.reason == "" {
			site.name = writtenImage(a.Image)
		}
		producers = append(producers, site)
	}
	return producers
}

// writtenImage splits an image reference into its written parts.
func writtenImage(s string) imageName {
	var n imageName
	s, n.digest, _ = strings.Cut(s, "@")
	if colon := strings.LastIndex(s, ":"); colon > strings.LastIndex(s, "/") {
		s, n.tag = s[:colon], s[colon+1:]
	}
	if host, rest, ok := strings.Cut(s, "/"); ok && (strings.ContainsAny(host, ".:") || host == "localhost") {
		n.registry, s = host, rest
	}
	n.repository = s
	return n
}
