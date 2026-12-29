package lang_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type composeRecord struct {
	file, owner, kind, key, value string
}

type composeFixtureService struct {
	Image, Restart string
	Build          *struct{ Context, Dockerfile string }
	Depends        map[string]struct {
		Condition         string
		Required, Restart bool
	} `json:"depends_on"`
}

func TestLX22ComposeMatchesPinnedConfig(t *testing.T) {
	dir := filepath.Join("..", "..", "internal", "extractor", "dialects", "docker-compose", "testdata", "lx-22")
	reader := newReader(t)
	for _, root := range []string{"stack/compose.yaml", "stack/compose.layered.yaml"} {
		t.Run(root, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, root+".oracle.json"))
			if err != nil {
				t.Fatal(err)
			}
			var native struct {
				Services map[string]composeFixtureService
			}
			if err := json.Unmarshal(data, &native); err != nil {
				t.Fatal(err)
			}
			layered := root == "stack/compose.layered.yaml"
			files := []string{root}
			if layered {
				files = append(files, "stack/layers/compose.include.yaml")
				if native.Services["worker"].Restart != "unless-stopped" {
					t.Fatalf("native receipt does not contain the effective extends restart: %+v", native.Services["worker"])
				}
			}

			source := make(map[composeRecord]int)
			references := make(map[string][]lang.Reference)
			for _, file := range files {
				raw, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil {
					t.Fatal(err)
				}
				result, err := reader.Extract(context.Background(), lang.File{Path: file, Src: raw, Siblings: files})
				if err != nil || result.Incomplete || result.Dialect != "docker-compose" {
					t.Fatalf("read: %+v (%v)", result, err)
				}
				for _, symbol := range result.Symbols {
					if symbol.Kind == "ComposeService" {
						source[composeRecord{file, symbol.Key, "service", "", symbol.Name}]++
					}
				}
				for _, fact := range result.Facts {
					// The pinned record is the configuration with every variable already substituted, so the facts that
					// name the variables have no counterpart in it.
					if strings.HasPrefix(fact.Key, "image.") ||
						strings.HasPrefix(fact.Key, "compose.") && !strings.HasPrefix(fact.Key, "compose.variable.") {
						source[composeRecord{file, fact.Entity, "fact", fact.Key, fact.Value}]++
					}
				}
				references[file] = result.References
				for _, site := range result.Unresolved {
					if site.Reason == "interpolation" || site.Reason == "merged-configuration" {
						source[composeRecord{file, site.From, "unknown", site.Edge, site.Reason}]++
					}
				}
			}
			actual := composeFixtureRecords(source, references)

			expected := make(map[composeRecord]int)
			for name, service := range native.Services {
				file := root
				if layered && name == "queue" {
					file = "stack/layers/compose.include.yaml"
				}
				owner := strings.TrimSuffix(path.Base(file), ".yaml") + "." + name
				expected[composeRecord{file, owner, "service", "", name}]++
				expectedComposeService(t, expected, file, owner, name, service, layered)
			}
			if layered {
				for _, row := range []composeRecord{
					{root, "", "reference", "includes", "stack/layers/compose.include.yaml"},
					{root, "compose.layered.compose.layered.yaml", "unknown", "compose.merge", "merged-configuration"},
					{root, "compose.layered.compose.layered.yaml", "unknown", "compose.env", "merged-configuration"},
					{root, "compose.layered.compose.layered.yaml", "unknown", "compose.envfile", "merged-configuration"},
					{root, "compose.layered.worker", "reference", "extends", "stack/layers/compose.base.yaml"},
					{root, "compose.layered.worker", "unknown", "compose.merge", "merged-configuration"},
					{root, "compose.layered.worker", "unknown", "compose.env", "merged-configuration"},
					{root, "compose.layered.worker", "unknown", "compose.envfile", "merged-configuration"},
					{root, "compose.layered.worker", "fact", "compose.extends.file", "./layers/compose.base.yaml"},
					{root, "compose.layered.worker", "fact", "compose.extends.file_class", "literal"},
					{root, "compose.layered.worker", "fact", "compose.extends.service", "template"},
					{root, "compose.layered.worker", "fact", "compose.extends.service_class", "literal"},
				} {
					expected[row]++
				}
			}
			for row, count := range expected {
				if actual[row] < count {
					t.Errorf("missing %d of %+v", count-actual[row], row)
				}
			}
			for row, count := range actual {
				if expected[row] < count {
					t.Errorf("extra %d of %+v", count-expected[row], row)
				}
			}
			if !layered {
				worker := func(ref lang.Reference) bool {
					return ref.Edge == "depends_on" && ref.From == "compose.worker" && ref.To == "api"
				}
				refs := references[root]
				index := slices.IndexFunc(refs, worker)
				if index < 0 {
					t.Fatal("worker must have a written depends_on reference to api")
				}
				omitted := slices.Delete(slices.Clone(refs), index, index+1)
				duplicated := append(slices.Clone(refs), refs[index])
				for _, control := range []struct {
					name string
					refs []lang.Reference
				}{{"omitted", omitted}, {"duplicated", duplicated}} {
					t.Run(control.name, func(t *testing.T) {
						references[root] = control.refs
						if maps.Equal(composeFixtureRecords(source, references), expected) {
							t.Errorf("native comparison accepted a %s worker → api reference", control.name)
						}
					})
				}
			}
		})
	}
}

func composeFixtureRecords(source map[composeRecord]int, references map[string][]lang.Reference) map[composeRecord]int {
	out := maps.Clone(source)
	for file, refs := range references {
		for _, ref := range refs {
			switch ref.Edge {
			case "runs", "build", "build_dockerfile", "includes", "extends", "depends_on":
				out[composeRecord{file, ref.From, "reference", ref.Edge, ref.To}]++
			}
		}
	}
	return out
}

func expectedComposeService(t *testing.T, out map[composeRecord]int, file, owner, name string, service composeFixtureService, layered bool) {
	t.Helper()
	fact := func(key, value string) { out[composeRecord{file, owner, "fact", key, value}]++ }
	unknown := func(edge string) { out[composeRecord{file, owner, "unknown", edge, "interpolation"}]++ }
	reference := func(edge, target string) { out[composeRecord{file, owner, "reference", edge, target}]++ }
	if service.Image != "" {
		const digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		type parts struct{ registry, repository, tag, digest, pin, class string }
		expected := map[string]parts{
			"registry.example.test:5000/team/api:2.0@" + digest: {"registry.example.test:5000", "team/api", "2.0", digest, "digest", "literal"},
			"example/database:2":                {"", "example/database", "2", "", "tag", "literal"},
			"example/cache":                     {"", "example/cache", "", "", "untagged", "literal"},
			"example/queue:1":                   {"", "example/queue", "1", "", "tag", "literal"},
			"${WORKER_IMAGE:-example/worker:1}": {"", "", "", "", "unknown", "expression"},
		}
		image, ok := expected[service.Image]
		if !ok {
			t.Fatalf("no pinned image expectation for %q", service.Image)
		}
		reference("runs", service.Image)
		for key, value := range map[string]string{
			"registry": image.registry, "repository": image.repository, "tag": image.tag, "digest": image.digest,
			"pin_class": image.pin, "value_class": image.class,
		} {
			fact("image."+key, value)
		}
		if image.class == "expression" {
			unknown("runs")
		}
	}
	if service.Build != nil {
		if layered {
			fact("compose.build.context_class", "expression")
			unknown("compose.build.context")
		} else {
			fact("compose.build.context", service.Build.Context)
			fact("compose.build.context_class", "literal")
			reference("build", path.Join(path.Dir(file), service.Build.Context))
			reference("build_dockerfile", path.Join(path.Dir(file), service.Build.Context, service.Build.Dockerfile))
		}
		fact("compose.build.dockerfile", service.Build.Dockerfile)
		class := "literal"
		if name == "worker" {
			class = "defaulted"
		}
		fact("compose.build.dockerfile_class", class)
	}
	for dependency, d := range service.Depends {
		reference("depends_on", dependency)
		key := "compose.depends_on." + dependency
		fact(key, "declared")
		class := "literal"
		if name == "worker" {
			class = "defaulted"
		}
		for prop, value := range map[string]string{
			"condition": d.Condition, "required": strconv.FormatBool(d.Required), "restart": strconv.FormatBool(d.Restart),
		} {
			fact(key+"."+prop, value)
			fact(key+"."+prop+"_class", class)
		}
	}
}

func assertComposeFact(t *testing.T, result lang.Result, owner, key, want string) {
	t.Helper()
	if !slices.ContainsFunc(result.Facts, func(fact lang.Fact) bool {
		return fact.Entity == owner && fact.Key == key && fact.Value == want && fact.Line > 0
	}) {
		t.Errorf("missing %s=%q for %s", key, want, owner)
	}
}

func TestLX22ComposeTreeUsesDeclaredBuildAndLayerPaths(t *testing.T) {
	base := filepath.Join("..", "..", "internal", "extractor", "dialects", "docker-compose", "testdata", "lx-22")
	files := []string{
		"stack/compose.yaml",
		"stack/compose.layered.yaml",
		"stack/layers/compose.base.yaml",
		"stack/layers/compose.include.yaml",
		"stack/containers/api/defs/Servicefile",
		"stack/containers/worker/Dockerfile",
	}
	reader := newReader(t)
	input := make([]view.FileResult, 0, len(files))
	for _, name := range files {
		source, err := os.ReadFile(filepath.Join(base, name))
		if err != nil {
			t.Fatal(err)
		}
		result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: source, Siblings: files})
		if err != nil {
			t.Fatal(err)
		}
		if name == "stack/compose.layered.yaml" {
			for _, disclosure := range []struct{ edge, reason string }{
				{"compose.merge", "merged-configuration"},
				{"compose.build.context", "interpolation"},
				{"runs", "interpolation"},
			} {
				if !slices.ContainsFunc(result.Unresolved, func(site lang.Unresolved) bool {
					return site.Edge == disclosure.edge && site.Reason == disclosure.reason && site.Line > 0
				}) {
					t.Errorf("missing %s / %s in %+v", disclosure.edge, disclosure.reason, result.Unresolved)
				}
			}
		}
		input = append(input, view.FileResult{Path: name, Result: result})
	}
	wantTargets := map[string]string{
		"stack/compose.yaml|build_dockerfile|api":                  "stack/containers/api/defs/Servicefile",
		"stack/compose.yaml|build_dockerfile|worker":               "stack/containers/worker/Dockerfile",
		"stack/compose.layered.yaml|extends|worker":                "stack/layers/compose.base.yaml",
		"stack/compose.layered.yaml|includes|compose.layered.yaml": "stack/layers/compose.include.yaml",
	}
	unknown := 0
	links := view.Links(input)
	for _, link := range links {
		if link.Family != "docker-compose" {
			continue
		}
		if link.Status != "linked" {
			unknown++
			if link.From.Path != "stack/compose.layered.yaml" || link.Edge != "build_dockerfile" ||
				!strings.HasSuffix(link.From.Key, ".dynamic") || link.Reason != "needs-render" || link.Line == 0 {
				t.Errorf("unexpected outcome: %+v", link)
			}
			continue
		}
		matched := false
		for id, target := range wantTargets {
			file, rest, _ := strings.Cut(id, "|")
			edge, suffix, _ := strings.Cut(rest, "|")
			if link.From.Path == file && link.Edge == edge && strings.HasSuffix(link.From.Key, suffix) &&
				link.To != nil && link.To.Path == target && link.Line > 0 {
				matched = true
				delete(wantTargets, id)
				break
			}
		}
		if !matched {
			t.Errorf("unexpected linked target: %+v", link)
		}
	}
	if len(wantTargets) != 0 || unknown != 1 {
		t.Errorf("missing targets %v, unknown sites %d, want 1", wantTargets, unknown)
	}
}

func TestLX22ComposeUsesDirectTypedDeclarations(t *testing.T) {
	const source = `x-build: &build {context: ./images, dockerfile: Prodfile}
x-dependency: &dependency {condition: service_healthy, required: false}
services:
  base: {image: example/base:1}
  inherited: {extends: base}
  merged:
    build: {<<: *build}
    depends_on:
      base: {<<: *dependency, restart: true}
  explicit:
    build: {<<: *build, context: ./written, dockerfile: Servicefile}
  number: {build: 42}
  boolean: {build: {dockerfile: false}}
  quoted: {build: {dockerfile: "false"}}
  colon: {build: {context: ./containers/api, dockerfile: "1:prod"}}
  inline: {build: {dockerfile_inline: 42}}
  inline-empty: {build: {dockerfile_inline: ""}}
  number-map: {build: {context: 42}}
`
	const filename = "stack/compose.yaml"
	reader := newReader(t)
	got, err := reader.Extract(context.Background(), lang.File{Path: filename, Src: []byte(source)})
	if err != nil || got.Incomplete || got.Dialect != "docker-compose" {
		t.Fatalf("read: %+v (%v)", got, err)
	}
	for _, f := range got.Facts {
		if f.Entity == "compose.merged" && (f.Key == "compose.build.context" || f.Key == "compose.build.dockerfile" ||
			f.Key == "compose.depends_on.base.condition" || f.Key == "compose.depends_on.base.required") {
			t.Errorf("asserted effective merge value: %+v", f)
		}
	}
	for _, key := range []string{"compose.build.context_class", "compose.build.dockerfile_class",
		"compose.depends_on.base.condition_class", "compose.depends_on.base.required_class"} {
		assertComposeFact(t, got, "compose.merged", key, "unknown")
	}
	assertComposeFact(t, got, "compose.merged", "compose.depends_on.base.restart", "true")
	assertComposeFact(t, got, "compose.inline-empty", "compose.build.dockerfile_class", "inline")
	if !slices.ContainsFunc(got.References, func(r lang.Reference) bool {
		return r.From == "compose.explicit" && r.Edge == "build_dockerfile" && r.To == "stack/written/Servicefile"
	}) {
		t.Errorf("no context-relative source reference: %+v", got.References)
	}
	if !slices.ContainsFunc(got.References, func(r lang.Reference) bool {
		return r.From == "compose.colon" && r.Edge == "build_dockerfile" && r.To == "stack/containers/api/1:prod"
	}) {
		t.Errorf("no source reference for relative Dockerfile name containing a colon: %+v", got.References)
	}
	for _, ref := range got.References {
		if (ref.From == "compose.number" || ref.From == "compose.number-map" || ref.From == "compose.merged") &&
			(ref.Edge == "build" || ref.Edge == "build_dockerfile") {
			t.Errorf("unresolved context produced a definite reference: %+v", ref)
		}
	}
	hasFile := func(path string) view.FileResult {
		return view.FileResult{Path: path, Result: lang.Result{Skipped: lang.SkipUnclassified}}
	}
	links := view.Links([]view.FileResult{
		{Path: filename, Result: got}, hasFile("stack/written/Servicefile"), hasFile("stack/false"), hasFile("stack/42/Dockerfile"),
		hasFile("stack/containers/api/1:prod"),
	})
	want := map[string]string{
		"compose.inherited":  "stack/compose.yaml|compose.base",
		"compose.explicit":   "stack/written/Servicefile|",
		"compose.quoted":     "stack/false|",
		"compose.colon":      "stack/containers/api/1:prod|",
		"compose.merged":     "needs-render",
		"compose.number":     "unreadable",
		"compose.boolean":    "unreadable",
		"compose.inline":     "unreadable",
		"compose.number-map": "unreadable",
	}
	for _, link := range links {
		if link.Family != "docker-compose" { // the image family reports the same services
			continue
		}
		outcome := link.Reason
		if link.To != nil {
			outcome = link.To.Path + "|" + link.To.Key
		}
		if expected := want[link.From.Key]; expected != outcome {
			t.Errorf("site %+v resolved as %q, want %q", link, outcome, expected)
		}
		delete(want, link.From.Key)
	}
	if len(want) != 0 {
		t.Errorf("missing sites: %+v", want)
	}
}

func TestLX22DockerfileNamesArePathsWithinTheirBuildContext(t *testing.T) {
	const source = `services:
  bare:
    build: {context: ./ctx, dockerfile: "git@prod"}
  explicit:
    build: {context: ./ctx, dockerfile: "./git@prod"}
  remote:
    build: {context: "git@github.com:example/project.git", dockerfile: "git@prod"}
  remote-url:
    build: {context: "https://github.com/example/project.git#main", dockerfile: "git@prod"}
  rooted:
    build: {context: ./ctx, dockerfile: "/outside/Dockerfile"}
  rooted-drive:
    build: {context: ./ctx, dockerfile: 'C:\outside\Dockerfile'}
  outside:
    build: {context: ./ctx, dockerfile: "../../../Dockerfile"}
`
	const file = "stack/compose.yaml"
	const dockerfile = "stack/ctx/git@prod"
	got, err := newReader(t).Extract(context.Background(), lang.File{Path: file, Src: []byte(source)})
	if err != nil || got.Incomplete || got.Dialect != "docker-compose" {
		t.Fatalf("read: %+v (%v)", got, err)
	}
	wantSource := map[string]int{"compose.bare": 3, "compose.explicit": 5}
	for _, ref := range got.References {
		if ref.Edge == "build" && (ref.From == "compose.remote" || ref.From == "compose.remote-url") {
			t.Errorf("remote context reported a repository path: %+v", ref)
		}
		if ref.Edge == "build_dockerfile" {
			if ref.To != dockerfile || wantSource[ref.From] != ref.Line || ref.Line == 0 {
				t.Errorf("unexpected Dockerfile source reference: %+v", ref)
			}
			delete(wantSource, ref.From)
		}
	}
	if len(wantSource) != 0 {
		t.Errorf("missing source references: %v", wantSource)
	}
	links := view.Links([]view.FileResult{
		{Path: file, Result: got},
		{Path: dockerfile, Result: lang.Result{Skipped: lang.SkipUnclassified}},
	})
	wantLinks := map[string]struct {
		line           int
		target, reason string
	}{
		"compose.bare":         {3, dockerfile, ""},
		"compose.explicit":     {5, dockerfile, ""},
		"compose.remote":       {7, "", "remote"},
		"compose.remote-url":   {9, "", "remote"},
		"compose.rooted":       {11, "", "outside-tree"},
		"compose.rooted-drive": {13, "", "outside-tree"},
		"compose.outside":      {15, "", "outside-tree"},
	}
	for _, link := range links {
		if link.Family != "docker-compose" { // the image family reports the same services
			continue
		}
		expected, ok := wantLinks[link.From.Key]
		target, status := "", "unknown"
		if link.To != nil {
			target, status = link.To.Path, "linked"
		}
		if !ok || link.From.Path != file || link.Line != expected.line || link.Edge != "build_dockerfile" ||
			link.Status != status || target != expected.target || link.Reason != expected.reason {
			t.Errorf("unexpected Dockerfile link: %+v", link)
		}
		delete(wantLinks, link.From.Key)
	}
	if len(wantLinks) != 0 {
		t.Errorf("missing Dockerfile links: %v", wantLinks)
	}
}
