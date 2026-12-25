// Command lp2-88 records what the pinned tools themselves say. It reaches no
// network, and it prints positions and names only.
//
//	go run . roots TREE [DIR...]   kustomize build of each kustomization directory
//	go run . values CHARTDIR       where Helm takes each value of each subchart
//	go run . render CHARTDIR...    whether Helm renders each chart
//	go run . grade ROOTS LINKS     the link rows of one tree against its roots
package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/chart/common/util"
	"helm.sh/helm/v4/pkg/chart/v2/loader"
	chartutil "helm.sh/helm/v4/pkg/chart/v2/util"
	"helm.sh/helm/v4/pkg/engine"
	"sigs.k8s.io/kustomize/api/krusty"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/yaml"
)

type ref struct {
	From          string `json:"from"`
	Object        string `json:"object"`
	Edge          string `json:"edge"`
	Name          string `json:"name"`
	Kustomization string `json:"kustomization"`
}

type root struct {
	Root    string `json:"root"`
	Outcome string `json:"outcome"` // built, refused or not-judged
	Class   string `json:"class,omitempty"`
	Refs    []ref  `json:"refs,omitempty"`
}

// traced asks the build of one root to say where each object came from.
type traced struct {
	filesys.FileSystem
	dir string
}

func (t traced) ReadFile(name string) ([]byte, error) {
	data, err := t.FileSystem.ReadFile(name)
	if err == nil && filepath.Dir(name) == t.dir && kustomization(filepath.Base(name)) &&
		!strings.Contains(string(data), "buildMetadata") {
		data = append(data, "\nbuildMetadata: [originAnnotations]\n"...)
	}
	return data, err
}

func kustomization(name string) bool {
	return name == "kustomization.yaml" || name == "kustomization.yml" || name == "Kustomization"
}

// classes maps a fragment of kustomize's own error to why it refused. The
// error text is not recorded.
var classes = []struct{ text, outcome, class string }{
	{"is empty", "refused", "empty"},
	{"invalid Kustomization", "refused", "invalid"},
	// A component built on its own has nothing to patch.
	{"no resource matches", "not-judged", "component"},
	{"is not in or below", "refused", "outside-root"},
	{"multiple kustomization files", "refused", "two-files"},
	{"cycle detected", "refused", "cycle"},
	{"git", "not-judged", "remote"},
	{"http", "not-judged", "remote"},
	{"enable-helm", "not-judged", "helm"},
	{"must specify --helm", "not-judged", "helm"},
	{"no such file", "refused", "missing"},
	{"doesn't exist", "refused", "missing"},
}

var holders = map[string][3]string{
	"configMapRef": {"ConfigMap", "name", "config_map_ref"}, "configMapKeyRef": {"ConfigMap", "name", "config_map_ref"},
	"configMap": {"ConfigMap", "name", "config_map_ref"}, "secretRef": {"Secret", "name", "secret_ref"},
	"secretKeyRef": {"Secret", "name", "secret_ref"}, "secret": {"Secret", "secretName", "secret_ref"},
}

func walk(v any, found func(kind, name, edge string)) {
	switch x := v.(type) {
	case map[string]any:
		for key, item := range x {
			if holder, ok := holders[key]; ok {
				if m, ok := item.(map[string]any); ok {
					name, ok := m[holder[1]].(string)
					if !ok {
						name, ok = m["name"].(string) // a projected volume source
					}
					if ok {
						found(holder[0], name, holder[2])
					}
				}
			}
			walk(item, found)
		}
	case []any:
		for _, item := range x {
			walk(item, found)
		}
	}
}

func build(tree, dir string) root {
	out := root{Root: dir, Outcome: "built"}
	full := filepath.Join(tree, dir)
	run := func(disk filesys.FileSystem) ([]map[string]any, []ref, error) {
		built, err := krusty.MakeKustomizer(krusty.MakeDefaultOptions()).Run(disk, full)
		if err != nil {
			return nil, nil, err
		}
		var objects []map[string]any
		var from []string
		generated := map[string]string{}
		for _, resource := range built.Resources() {
			data, err := resource.AsYAML()
			check(err)
			var object map[string]any
			check(yaml.Unmarshal(data, &object))
			objects = append(objects, object)
			origin, err := resource.GetOrigin()
			check(err)
			file := ""
			if origin != nil && origin.Repo == "" {
				if origin.ConfiguredIn != "" {
					generated[resource.GetKind()+"/"+resource.GetName()] = path.Join(dir, origin.ConfiguredIn)
				} else if origin.Path != "" {
					file = path.Join(dir, origin.Path)
				}
			}
			from = append(from, file)
		}
		var refs []ref
		for i, object := range objects {
			meta, _ := object["metadata"].(map[string]any)
			name, _ := meta["name"].(string)
			kind, _ := object["kind"].(string)
			walk(object, func(target, targetName, edge string) {
				if made := generated[target+"/"+targetName]; made != "" && from[i] != "" {
					if at := strings.LastIndex(targetName, "-"); at > 0 && len(targetName)-at == 11 {
						targetName = targetName[:at] // the content hash
					}
					refs = append(refs, ref{from[i], kind + "/" + name, edge, targetName, made})
				}
			})
		}
		return objects, refs, nil
	}
	_, refs, err := run(traced{filesys.MakeFsOnDisk(), full})
	if err != nil {
		// The tracing line must not be what the tool refused.
		_, _, err = run(filesys.MakeFsOnDisk())
		if err == nil {
			out.Class = "untraced"
			return out
		}
		out.Outcome, out.Class = "refused", "other"
		for _, c := range classes {
			if strings.Contains(err.Error(), c.text) {
				out.Outcome, out.Class = c.outcome, c.class
				break
			}
		}
		return out
	}
	slices.SortFunc(refs, func(a, b ref) int {
		return strings.Compare(strings.Join([]string{a.From, a.Object, a.Edge, a.Name, a.Kustomization}, " "),
			strings.Join([]string{b.From, b.Object, b.Edge, b.Name, b.Kustomization}, " "))
	})
	out.Refs = slices.Compact(refs)
	return out
}

func roots(tree string, only []string) []root {
	tree, err := filepath.Abs(tree)
	check(err)
	tree, err = filepath.EvalSymlinks(tree)
	check(err)
	dirs := only
	if len(dirs) == 0 {
		check(fs.WalkDir(os.DirFS(tree), ".", func(name string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && kustomization(d.Name()) {
				dirs = append(dirs, path.Dir(name))
			}
			return err
		}))
	}
	slices.Sort(dirs)
	out := []root{}
	for _, dir := range slices.Compact(dirs) {
		out = append(out, build(tree, dir))
	}
	return out
}

type read struct {
	Chart  string `json:"chart"`
	Key    string `json:"key"`
	File   string `json:"file"`
	Source string `json:"source"`
}

func leaves(prefix string, v any, out map[string]string) {
	switch m := v.(type) {
	case map[string]any:
		for k, item := range m {
			leaves(strings.TrimPrefix(prefix+"."+k, "."), item, out)
		}
	case common.Values:
		leaves(prefix, map[string]any(m), out)
	case string:
		out[prefix] = m
	}
}

// values reads a fixture whose leaf values name their own file and key.
func values(dir string) []read {
	chart, err := loader.LoadDir(dir)
	check(err)
	check(chartutil.ProcessDependencies(chart, map[string]any{}))
	merged, err := util.CoalesceValues(chart, map[string]any{})
	check(err)
	reads := []read{}
	for _, sub := range chart.Dependencies() {
		found := map[string]string{}
		leaves("", merged[sub.Name()], found)
		for key, value := range found {
			file, source, _ := strings.Cut(value, " ")
			reads = append(reads, read{sub.Name(), key, file, source})
		}
	}
	slices.SortFunc(reads, func(a, b read) int { return strings.Compare(a.Chart+" "+a.Key, b.Chart+" "+b.Key) })
	return reads
}

func renders(dir string) (outcome string) {
	defer func() {
		if recover() != nil {
			outcome = "refused"
		}
	}()
	chart, err := loader.LoadDir(dir)
	if err != nil {
		return "refused"
	}
	if chart.Metadata.Type == "library" {
		return "library"
	}
	if chartutil.ProcessDependencies(chart, map[string]any{}) != nil {
		return "refused"
	}
	if req := chart.Metadata.Dependencies; len(req) > len(chart.Dependencies()) {
		return "not-judged" // a dependency is not in the tree
	}
	merged, err := util.ToRenderValues(chart, map[string]any{}, common.ReleaseOptions{Name: "r", Namespace: "default", IsInstall: true}, nil)
	if err != nil {
		return "refused"
	}
	if _, err := engine.Render(chart, merged); err != nil {
		return "refused"
	}
	return "built"
}

func main() {
	// No remote base is fetched.
	check(os.Setenv("PATH", ""))
	check(os.Setenv("HTTPS_PROXY", "http://127.0.0.1:9"))
	check(os.Setenv("HTTP_PROXY", "http://127.0.0.1:9"))
	var out any
	switch os.Args[1] {
	case "roots":
		out = roots(os.Args[2], os.Args[3:])
	case "grade":
		out = grade(os.Args[2], os.Args[3])
	case "values":
		out = values(os.Args[2])
	case "render":
		rendered := map[string]string{}
		for _, dir := range os.Args[2:] {
			rendered[dir] = renders(dir)
		}
		out = rendered
	}
	data, err := json.MarshalIndent(out, "", " ")
	check(err)
	_, err = os.Stdout.Write(append(data, '\n'))
	check(err)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
