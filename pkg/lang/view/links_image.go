package view

import (
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const containerImageFamily = "container-image"

// imageName is the written parts of an image reference.
type imageName struct{ registry, repository, tag, digest string }

// withDefaults applies Docker's defaults, as distribution/reference does with
// ParseNormalizedNamed and TagNameOnly.
func (n imageName) withDefaults() imageName {
	switch n.registry {
	case "", "docker.io", "index.docker.io":
		n.registry = "docker.io"
		if !strings.Contains(n.repository, "/") {
			n.repository = "library/" + n.repository
		}
	}
	if n.tag == "" && n.digest == "" {
		n.tag = "latest"
	}
	return n
}

// imageSite is one producer or consumer. A reason means its name is unknown.
type imageSite struct {
	end    LinkEnd
	line   int
	name   imageName
	reason string
	// anyTag marks a producer whose builder replaces its name under any tag.
	anyTag bool
}

// bare is a name as written, without its tag and digest.
func (n imageName) bare() imageName { return imageName{registry: n.registry, repository: n.repository} }

func (s imageSite) link(edge string) Link {
	return Link{
		Family: containerImageFamily, Edge: edge, From: s.end, Strategy: "written-name",
		Line: s.line, Status: "unknown", Reason: s.reason,
	}
}

// containerImageLinks joins the image name of a Compose build or a Skaffold
// artifact to the places in the tree that run it. A Skaffold name is matched as
// written, whatever the tag. A match is a candidate: an equal name does not
// prove which build made the image.
func containerImageLinks(files []FileResult, _ map[string][]FileResult, out []Link) []Link {
	var producers, consumers []imageSite
	for _, file := range files {
		producers = skaffoldImageSites(file, ReadSkaffold(file.Path, file.Src), producers)
		switch file.Result.Dialect {
		case "docker-compose":
			producers, consumers = composeImageSites(file, producers, consumers)
		case "kubernetes":
			consumers = append(consumers, imageSites(file, "")...)
		case "github-actions":
			consumers = append(consumers, imageSites(file, "GHAJob")...)
		}
	}
	named, tagless := make(map[imageName][]imageSite), make(map[imageName][]imageSite)
	for _, p := range producers {
		if p.reason != "" {
			out = append(out, p.link("builds"))
			continue
		}
		if p.anyTag {
			tagless[p.name.bare()] = append(tagless[p.name.bare()], p)
			continue
		}
		key := p.name.withDefaults()
		named[key] = append(named[key], p)
	}
	for _, c := range consumers {
		if c.reason != "" {
			out = append(out, c.link("runs"))
			continue
		}
		for _, p := range slices.Concat(named[c.name.withDefaults()], tagless[c.name.bare()]) {
			link := c.link("runs")
			to := p.end
			link.To, link.Status = &to, "candidate"
			if !p.anyTag && p.name != c.name {
				link.Strategy = "default-registry"
			}
			out = append(out, link)
		}
	}
	return out
}

// imageSites reads one site for each entity and line that carries image facts.
// kind limits the entities to symbols of that kind when it is not empty. An
// incomplete file still yields the sites it read. The tree read reports the gap.
func imageSites(file FileResult, kind string) []imageSite {
	type at struct {
		entity string
		line   int
	}
	kinds := make(map[string]bool)
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind == kind {
			kinds[symbol.Key] = true
		}
	}
	facts := make(map[at]map[string]string)
	mixed := make(map[at]bool)
	var order []at
	for _, fact := range file.Result.Facts {
		if !strings.HasPrefix(fact.Key, "image.") || (kind != "" && !kinds[fact.Entity]) {
			continue
		}
		key := at{fact.Entity, fact.Line}
		if facts[key] == nil {
			facts[key] = make(map[string]string)
			order = append(order, key)
		}
		if old, ok := facts[key][fact.Key]; ok && old != fact.Value {
			mixed[key] = true
		}
		facts[key][fact.Key] = fact.Value
	}
	sites := make([]imageSite, 0, len(order))
	for _, key := range order {
		f := facts[key]
		site := imageSite{
			end: LinkEnd{Path: file.Path, Key: key.entity}, line: key.line,
			name: imageName{f["image.registry"], f["image.repository"], f["image.tag"], f["image.digest"]},
		}
		switch {
		case mixed[key]:
			// Two images written on one line cannot be told apart.
			site.reason = "ambiguous"
		case f["image.value_class"] == "expression":
			site.reason = "needs-render"
		case f["image.value_class"] != "literal" || site.name.repository == "":
			site.reason = "invalid-image-reference"
		}
		sites = append(sites, site)
	}
	return sites
}

// composeImageSites splits the services of one file. A service with build is a
// producer. A service without build is a consumer of its image.
func composeImageSites(file FileResult, producers, consumers []imageSite) ([]imageSite, []imageSite) {
	builds := make(map[string]lang.Fact)
	for _, fact := range file.Result.Facts {
		if strings.HasPrefix(fact.Key, "compose.build.") {
			builds[fact.Entity] = fact
		}
	}
	merged := make(map[string]int)
	for _, u := range file.Result.Unresolved {
		if u.Edge == "compose.merge" {
			merged[u.From] = u.Line
		}
	}
	images := make(map[string]imageSite)
	for _, site := range imageSites(file, "ComposeService") {
		images[site.end.Key] = site
	}
	override := composeOverrideFile(file.Path)
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind != "ComposeService" {
			continue
		}
		site, hasImage := images[symbol.Key]
		build, hasBuild := builds[symbol.Key]
		mergeLine, isMerged := merged[symbol.Key]
		if !hasImage {
			site = imageSite{end: LinkEnd{Path: file.Path, Key: symbol.Key}}
		}
		switch {
		case hasBuild:
			if !hasImage {
				site.line, site.reason = build.Line, "unnamed-build"
				// The name may be written in the part that is merged in.
				if isMerged || override {
					site.reason = "merged-configuration"
				}
			}
			producers = append(producers, site)
		case isMerged || (override && hasImage):
			// The merged part may declare a build.
			if !hasImage {
				site.line = mergeLine
				if override {
					site.line = symbol.Line
				}
			}
			site.reason = "merged-configuration"
			consumers = append(consumers, site)
		case hasImage:
			consumers = append(consumers, site)
		}
	}
	return producers, consumers
}
