package change

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const reasonCompositeSteps = "composite-steps-not-read"

// Pinned is the predicate "this workflow step or base image is pinned to a
// commit or a digest". It reads workflow files, action files and Dockerfiles.
// A local use and a stage built from scratch or an earlier stage are not
// sites. Provisional.
func Pinned() Predicate {
	return Predicate{Name: "pinned", Match: pinCarrier, As: pinReadAs, Read: readPinned}
}

func pinCarrier(name string) bool {
	return suffixedDockerfile(name) || hazardClasses(name, &view.ReviewRead{}) != nil
}

// suffixedDockerfile is a name such as Dockerfile.dev or Dockerfile-alpine.
func suffixedDockerfile(name string) bool {
	base := path.Base(name)
	return (strings.HasPrefix(base, "Dockerfile.") || strings.HasPrefix(base, "Dockerfile-")) && path.Ext(base) != ".md"
}

func pinReadAs(name string) string {
	if suffixedDockerfile(name) {
		return path.Join(path.Dir(name), "Dockerfile")
	}
	return name
}

func readPinned(name string, r view.ReviewRead) ([]Reading, string) {
	if reason := unread(&r); reason != "" {
		return nil, reason
	}
	// Each entity is read apart, so each site keeps the entity that wrote it.
	parts := map[string]*view.ReviewRead{}
	part := func(entity string) *view.ReviewRead {
		if parts[entity] == nil {
			parts[entity] = &view.ReviewRead{}
		}
		return parts[entity]
	}
	for _, f := range r.Result.Facts {
		p := part(f.Entity)
		p.Result.Facts = append(p.Result.Facts, f)
	}
	for _, u := range r.Result.Unresolved {
		p := part(u.From)
		p.Result.Unresolved = append(p.Result.Unresolved, u)
	}
	var out []Reading
	for entity, p := range parts {
		entity = stageEntity(entity, p.Result.Facts)
		for _, pin := range readSide(p).pins {
			reading := Reading{Entity: entity, Line: pin.line, Answer: No}
			reading.Name = strings.TrimPrefix(strings.TrimPrefix(pin.id, "image:"), "/")
			switch {
			case pin.reason != "":
				reading.Answer, reading.Reason = Unknown, pin.reason
			// A local use pins nothing. A container use is read as its image.
			case pin.id == "":
				continue
			case pin.class == "commit", pin.class == "digest":
				reading.Answer = Yes
			}
			out = append(out, reading)
		}
	}
	slices.SortFunc(out, func(a, b Reading) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Entity, b.Entity), cmp.Compare(a.Name, b.Name))
	})
	return out, compositeGap(name, r.Result.Symbols)
}

// stageEntity names a build stage by its alias, else by its index. The fact
// entity of a stage with no alias is its written ref, which a flip changes.
func stageEntity(entity string, facts []lang.Fact) string {
	alias, index := "", ""
	for _, f := range facts {
		switch f.Key {
		case "docker.stage.alias":
			alias = f.Value
		case "docker.stage.index":
			index = f.Value
		}
	}
	switch {
	case alias != "":
		return alias
	case index != "":
		return "stage[" + index + "]"
	}
	return entity
}

// compositeGap states the steps of a composite action, which the reader names
// but states no pin for.
func compositeGap(name string, symbols []lang.Symbol) string {
	if base := path.Base(name); base != "action.yml" && base != "action.yaml" {
		return ""
	}
	for _, s := range symbols {
		if strings.Contains(s.Name, "@") {
			return reasonCompositeSteps
		}
	}
	return ""
}
