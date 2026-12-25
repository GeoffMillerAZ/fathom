package compose

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Arc kinds of the build feeders. A name match is a candidate: an equal name
// does not prove which build made the image.
const (
	arcBuildContext = "build-context"
	arcImageName    = "image-name"
)

// Build is one Compose build or Skaffold artifact read for the build-context
// feeder. Compose is the path of the declaring file. Reason says why its inputs
// are unknown. Read is empty then.
type Build struct {
	Compose, Service, Dockerfile string
	Line                         int
	Reason                       string
	Read                         deps.BuildContext
}

// readBuilds reads every Compose build of the tree against its own context, so
// one Dockerfile built under two contexts is read twice.
func readBuilds(ctx context.Context, fsys fs.FS, results []view.FileResult, reader *deps.Reader) []Build {
	contexts := map[[2]string]string{}
	defaulted, extends := map[[2]string]bool{}, map[[2]string]bool{}
	var out []Build
	for _, fr := range results {
		if fr.Result.Dialect != "docker-compose" {
			continue
		}
		for _, f := range fr.Result.Facts {
			// extends is not resolved, so what a child inherits is unknown.
			if k := [2]string{fr.Path, f.Entity}; strings.HasPrefix(f.Key, "compose.extends.") && !extends[k] {
				extends[k] = true
				out = append(out, Build{Compose: fr.Path, Service: f.Entity, Line: f.Line, Reason: "inherited-build"})
			}
			switch {
			case f.Key == "compose.build.context_class" && f.Value == "defaulted":
				defaulted[[2]string{fr.Path, f.Entity}] = true
			case f.Key == "compose.build.context":
				contexts[[2]string{fr.Path, f.Entity}] = f.Value
			case f.Key == "compose.build.dockerfile_class" && f.Value == "inline":
				out = append(out, Build{Compose: fr.Path, Service: f.Entity, Line: f.Line, Reason: "inline-dockerfile"})
			}
		}
	}
	for _, l := range view.TreeLinks(results) {
		if l.Family != "docker-compose" || l.Edge != "build_dockerfile" {
			continue
		}
		// A child that writes no context may inherit one.
		if k := [2]string{l.From.Path, l.From.Key}; extends[k] && defaulted[k] {
			continue
		}
		b := Build{Compose: l.From.Path, Service: l.From.Key, Line: l.Line, Reason: l.Reason}
		if l.To != nil {
			b.Dockerfile = l.To.Path
			dir := path.Join(path.Dir(b.Compose), contexts[[2]string{b.Compose, b.Service}])
			b.readContext(ctx, fsys, dir, reader)
		}
		out = append(out, b)
	}
	return out
}

// readSkaffoldBuilds reads every Skaffold artifact of the tree. An artifact is
// a service named by its position. A gap of a file has no service.
func readSkaffoldBuilds(ctx context.Context, fsys fs.FS, results []view.FileResult, reader *deps.Reader) []Build {
	var out []Build
	for _, fr := range results {
		if base := path.Base(fr.Path); base != "skaffold.yaml" && base != "skaffold.yml" || fr.Result.Skipped != "" {
			continue
		}
		src, err := fs.ReadFile(fsys, fr.Path)
		if err != nil {
			out = append(out, Build{Compose: fr.Path, Reason: "incomplete-read"})
			continue
		}
		skaffold := view.ReadSkaffold(fr.Path, src)
		for _, gap := range skaffold.Gaps {
			out = append(out, Build{Compose: fr.Path, Line: gap.Line, Reason: gap.Reason})
		}
		for _, a := range skaffold.Artifacts {
			b := Build{Compose: fr.Path, Service: a.Key, Line: a.Line, Reason: a.Reason}
			if b.Reason == "" {
				b.Dockerfile = a.Dockerfile
				b.readContext(ctx, fsys, a.Context, reader)
			}
			out = append(out, b)
		}
	}
	return out
}

func (b *Build) readContext(ctx context.Context, fsys fs.FS, dir string, reader *deps.Reader) {
	read, err := reader.ReadBuildContext(ctx, fsys, dir, b.Dockerfile)
	b.Read = read
	switch {
	case ctx.Err() != nil:
		b.Reason = "time-limit"
	case err != nil:
		b.Reason = "unreadable-build-context"
	}
}

// AddBuildArcs adds the arcs of the selected build feeders and freezes the
// graph again. A build-context arc goes from a Compose service to its
// Dockerfile, its ignore file and each local input. An image-name arc goes from
// a consumer to the service that builds the name. What is unresolved is a stop
// on the service or the consumer.
func AddBuildArcs(b *Graph, results []view.FileResult, builds []Build) {
	if b.kinds.BuildContext {
		for _, build := range builds {
			b.addBuild(build)
		}
	}
	if b.kinds.ImageName {
		for _, l := range view.TreeLinks(results) {
			if l.Family != "container-image" {
				continue
			}
			for _, from := range b.symbolNodes(l.From.Path, l.From.Key, l.Line) {
				if l.To == nil {
					b.stop(from, "link-unknown", l.Line, l.Reason)
					continue
				}
				for _, to := range b.symbolNodes(l.To.Path, l.To.Key, 0) {
					b.arc(from, to, arcImageName, l.Line, l.Strategy)
				}
			}
		}
	}
	// A file read in part may hide a build or a consumer.
	for _, fr := range results {
		// The Kubernetes reader cannot key a Skaffold config, which the build
		// feeders read whole.
		if fr.Result.Incomplete && b.buildDialect(fr.Result.Dialect) && !view.ReadSkaffold(fr.Path, fr.Src).Whole {
			b.stop(b.addFile(fr.Path), "link-unknown", 0, "incomplete-read")
		}
	}
	b.finish()
}

// buildDialect reports whether a selected build feeder reads a dialect.
func (b *Graph) buildDialect(dialect string) bool {
	switch dialect {
	case "docker-compose":
		return b.kinds.BuildContext || b.kinds.ImageName
	case "kubernetes", "github-actions":
		return b.kinds.ImageName
	}
	return false
}

func (b *Graph) addBuild(build Build) {
	for _, from := range b.symbolNodes(build.Compose, build.Service, build.Line) {
		// A Skaffold artifact is no declared symbol, so its file leads to it.
		if base := path.Base(build.Compose); build.Service != "" && (base == "skaffold.yaml" || base == "skaffold.yml") {
			b.arc(b.addFile(build.Compose), from, arcBuildContext, build.Line, "artifact")
		}
		if build.Reason != "" {
			// A remote context names no file of the tree.
			if build.Reason != "remote" {
				b.stop(from, "link-unknown", build.Line, build.Reason)
			}
			continue
		}
		b.arc(from, b.addFile(build.Dockerfile), arcBuildContext, build.Line, "dockerfile")
		file := build.Read.File
		certified := slices.Contains(file.CompleteKinds, deps.KindBuildInput)
		if !certified {
			for _, u := range file.Unknowns {
				b.stop(from, string(u.Code), build.Line, "build-context")
			}
			if !file.Complete && len(file.Unknowns) == 0 {
				b.stop(from, "unmeasured-reader", build.Line, "build-context")
			}
		}
		for _, e := range file.Edges {
			ignore := e.Kind == deps.KindConfigRef && e.To == build.Read.IgnoreFile
			// Version control metadata is not a tree file, as in the inventory.
			if e.Kind != deps.KindBuildInput && !ignore || slices.Contains(strings.Split(e.To, "/"), ".git") {
				continue
			}
			detail := "input"
			if ignore {
				detail = "ignore-file"
			}
			switch e.Resolution {
			case deps.ResolvedFile:
				b.arc(from, b.addFile(e.To), arcBuildContext, build.Line, detail)
			case deps.ResolvedDirectory:
				// Only an empty directory is an input of its own.
				to := b.dirRef(e.To)
				b.declare(to)
				b.arc(from, to, arcBuildContext, build.Line, detail)
			}
		}
	}
}
