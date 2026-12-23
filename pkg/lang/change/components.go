package change

import (
	"cmp"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The kinds of a component. Provisional.
const (
	ComponentGoMain     = "go-main"
	ComponentNPM        = "npm"
	ComponentCargo      = "cargo"
	ComponentCompose    = "compose-service"
	ComponentKubernetes = "kubernetes-workload"
)

var componentKinds = []string{ComponentCargo, ComponentCompose, ComponentGoMain, ComponentKubernetes, ComponentNPM}

// ComponentFolderUnread is the Err of a folder whose files are not known, so
// every kind is partial. Provisional.
const ComponentFolderUnread = "folder-unread"

// ComponentFile is one file already read. A Go file gives its Source. Any
// other file gives the Result of its read, or why there is none in Result.Err.
// Provisional.
type ComponentFile struct {
	view.FileResult
	Source []byte
}

// Component is one thing the tree declares. Name is empty when Unknown says
// why. Origin is generated or vendored, and empty for any other file.
// Provisional.
type Component struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Unknown string `json:"unknown,omitempty"`
	Folder  string `json:"folder"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Origin  string `json:"origin,omitempty"`
}

// ComponentKind counts one kind. Count leaves out generated and vendored
// components. A partial kind names the files that were not all read, and may
// lack components. Provisional.
type ComponentKind struct {
	Kind      string   `json:"kind"`
	Partial   bool     `json:"partial"`
	Count     int      `json:"count"`
	Generated int      `json:"generated"`
	Vendored  int      `json:"vendored"`
	Unread    []string `json:"unread"`
}

// ComponentMatch says that From may run what To builds. An equal image name
// does not prove it. Provisional.
type ComponentMatch struct {
	From     Component `json:"from"`
	To       Component `json:"to"`
	Strategy string    `json:"strategy"`
	Line     int       `json:"line"`
}

// Components is the list of a tree. Provisional.
type Components struct {
	SchemaVersion int              `json:"schema_version"`
	Kinds         []ComponentKind  `json:"kinds"`
	Components    []Component      `json:"components"`
	Candidates    []ComponentMatch `json:"candidates"`
}

// ListComponents lists the Go main packages, npm and Cargo packages, Compose
// services and Kubernetes workloads of files, with the container-image
// candidates between them. It reads nothing. Provisional.
func ListComponents(files []ComponentFile) Components {
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b ComponentFile) int { return cmp.Compare(a.Path, b.Path) })
	unread := map[string][]string{}
	list := []Component{}
	ends := map[view.LinkEnd]Component{}
	mains, modules := map[string]int{}, map[string]string{} // mains is the list index of a folder's main
	var results []view.FileResult
	moduleDirs, charts := map[string]bool{}, map[string]bool{}
	for _, file := range files {
		results = append(results, file.FileResult)
		switch path.Base(file.Path) {
		case "go.mod":
			moduleDirs[path.Dir(file.Path)] = true
		case "Chart.yaml":
			charts[path.Dir(file.Path)] = true
		}
		for _, s := range file.Result.Symbols {
			if s.Kind == "GoModule" && path.Base(file.Path) == "go.mod" {
				modules[path.Dir(file.Path)] = s.Name
			}
		}
	}
	for _, file := range files {
		origin := componentOrigin(file.Path)
		add := func(kind, name, unknown string, line int) Component {
			if unknown == "" && (strings.Contains(name, "${") || strings.Contains(name, "{{")) {
				unknown = "expression"
			}
			if unknown != "" {
				name = ""
			}
			c := Component{Kind: kind, Name: name, Unknown: unknown, Folder: path.Dir(file.Path), Path: file.Path,
				Line: line, Origin: origin}
			list = append(list, c)
			return c
		}
		gap := func(kinds ...string) {
			// A vendored file is counted apart, so it makes no kind partial.
			if origin == "vendored" {
				return
			}
			for _, kind := range kinds {
				unread[kind] = append(unread[kind], file.Path)
			}
		}
		base, ext := path.Base(file.Path), path.Ext(file.Path)
		r := file.Result
		failed := file.Err != "" || r.Skipped != "" && r.Skipped != lang.SkipUnclassified
		switch {
		case file.Err == ComponentFolderUnread:
			gap(componentKinds...)
		case ext == ".go":
			if goIgnored(file.Path, moduleDirs) {
				continue
			}
			main, ok := readGoMain(base, file.Source)
			switch {
			case file.Err != "" || !ok:
				gap(ComponentGoMain)
			case main.line != 0:
				if main.generated && origin == "" {
					origin = "generated"
				}
				// The first file names the folder, unless a later one is by hand and it is not.
				if i, seen := mains[path.Dir(file.Path)]; seen {
					if list[i].Origin == "generated" && origin == "" {
						list[i].Path, list[i].Line, list[i].Origin = file.Path, main.line, ""
					}
					continue
				}
				mains[path.Dir(file.Path)] = len(list)
				name, unknown := path.Base(path.Dir(file.Path)), ""
				if name == "." {
					if name = moduleName(modules["."]); name == "." {
						unknown = "no-module-path"
					}
				}
				add(ComponentGoMain, name, unknown, main.line)
			}
		case base == "package.json":
			if failed || r.Incomplete {
				gap(ComponentNPM)
				continue
			}
			name, unknown, line := "", "no-name", 1
			for _, s := range r.Symbols {
				if s.Kind == "PackageJSONPackage" {
					name, unknown, line = s.Name, "", s.Line
				}
			}
			add(ComponentNPM, name, unknown, line)
		case base == "Cargo.toml":
			if failed || r.Incomplete {
				gap(ComponentCargo)
				continue
			}
			for _, s := range r.Symbols {
				if s.Kind == "CargoPackage" {
					add(ComponentCargo, s.Name, "", s.Line)
				}
			}
		case ext == ".yaml" || ext == ".yml":
			switch {
			case failed:
				gap(ComponentCompose, ComponentKubernetes)
				continue
			case r.Dialect == "docker-compose" && r.Incomplete:
				gap(ComponentCompose)
			case r.Dialect == "helm-template":
				gap(ComponentKubernetes)
			// A file that did not parse has no known dialect: it may be either.
			case r.Incomplete && (r.Dialect == "generic-yaml" || r.SyntaxErrorCount > 0):
				gap(ComponentCompose, ComponentKubernetes)
			case r.Incomplete && slices.ContainsFunc(r.Unresolved, func(u lang.Unresolved) bool { return u.Edge == "k8s.document" }):
				gap(ComponentKubernetes)
			}
			template := ""
			if helmTemplate(file.Path, charts) {
				template = "helm-template"
				if !slices.Contains(unread[ComponentKubernetes], file.Path) {
					gap(ComponentKubernetes)
				}
			}
			for _, s := range r.Symbols {
				switch s.Kind {
				case "ComposeService":
					ends[view.LinkEnd{Path: file.Path, Key: s.Key}] = add(ComponentCompose, s.Name, "", s.Line)
				case "K8sWorkload":
					if workloadKind(s.Name) {
						ends[view.LinkEnd{Path: file.Path, Key: s.Key}] = add(ComponentKubernetes, s.Name, template, s.Line)
					}
				}
			}
			for _, u := range r.Unresolved {
				if u.Edge == "k8s.document" && workloadKind(u.Raw) {
					add(ComponentKubernetes, "", "templated", u.Line)
				}
			}
		}
	}
	out := Components{SchemaVersion: 1, Components: list, Candidates: []ComponentMatch{}}
	slices.SortFunc(out.Components, compareComponents)
	for _, kind := range componentKinds {
		k := ComponentKind{Kind: kind, Unread: append([]string{}, unread[kind]...), Partial: len(unread[kind]) > 0}
		for _, c := range out.Components {
			switch {
			case c.Kind != kind:
			case c.Origin == "generated":
				k.Generated++
			case c.Origin == "vendored":
				k.Vendored++
			default:
				k.Count++
			}
		}
		out.Kinds = append(out.Kinds, k)
	}
	for _, link := range view.Links(results) {
		if link.Family != "container-image" || link.Status != "candidate" || link.To == nil {
			continue
		}
		from, ran := ends[link.From]
		to, built := ends[*link.To]
		if ran && built {
			out.Candidates = append(out.Candidates, ComponentMatch{From: from, To: to, Strategy: link.Strategy, Line: link.Line})
		}
	}
	slices.SortFunc(out.Candidates, func(a, b ComponentMatch) int {
		return cmp.Or(compareComponents(a.From, b.From), compareComponents(a.To, b.To), cmp.Compare(a.Line, b.Line))
	})
	out.Candidates = slices.Compact(out.Candidates)
	return out
}

func compareComponents(a, b Component) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
}

// moduleName is the last element of a module path, less a major version suffix.
func moduleName(module string) string {
	name := path.Base(module)
	if major, ok := strings.CutPrefix(name, "v"); ok && path.Dir(module) != "." {
		if n, err := strconv.Atoi(major); err == nil && n >= 2 {
			return path.Base(path.Dir(module))
		}
	}
	return name
}

// workloadKind reports whether a Kind/name of a manifest names a workload.
func workloadKind(name string) bool {
	kind, _, _ := strings.Cut(name, "/")
	switch kind {
	case "Pod", "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "ReplicationController", "Job", "CronJob":
		return true
	}
	return false
}

func componentOrigin(name string) string {
	for _, part := range strings.Split(path.Dir(name), "/") {
		if part == "vendor" || part == "node_modules" {
			return "vendored"
		}
	}
	return ""
}

// helmTemplate reports whether name is under the templates folder of a chart.
func helmTemplate(name string, charts map[string]bool) bool {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if path.Base(dir) == "templates" && charts[path.Dir(dir)] {
			return true
		}
	}
	return false
}

// goIgnored reports whether the go command leaves the file out of ./... of its
// module by its name. Outside a module the whole path counts.
func goIgnored(name string, modules map[string]bool) bool {
	if strings.HasSuffix(name, "_test.go") {
		return true
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if modules[dir] {
			name = strings.TrimPrefix(name, dir+"/")
			break
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "testdata" || strings.HasPrefix(part, "_") || strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

type goMain struct {
	line      int // of the package clause, 0 when the file is no part of a main package
	generated bool
}

// readGoMain reads the package clause. A file that no default build of linux,
// darwin or windows compiles is no part of a main package. ok is false when the
// clause could not be read.
func readGoMain(name string, src []byte) (goMain, bool) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return goMain{}, false
	}
	if file.Name.Name != "main" {
		return goMain{}, true
	}
	if !defaultBuilds(name, file) {
		return goMain{}, true
	}
	return goMain{line: fset.Position(file.Package).Line, generated: ast.IsGenerated(file)}, true
}

var (
	buildOS   = []string{"aix", "android", "darwin", "dragonfly", "freebsd", "illumos", "ios", "js", "linux", "netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows"}
	buildArch = []string{"386", "amd64", "arm", "arm64", "loong64", "mips", "mipsle", "mips64", "mips64le", "ppc64", "ppc64le", "riscv64", "s390x", "wasm"}
)

// defaultBuilds reports whether linux, darwin or windows on amd64 or arm64
// compiles the file without custom tags, by its name and its constraint.
func defaultBuilds(name string, file *ast.File) bool {
	var exprs, plus []constraint.Expr
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, c := range group.List {
			expr, err := constraint.Parse(c.Text)
			switch {
			case err != nil:
			case constraint.IsGoBuild(c.Text):
				exprs = append(exprs, expr)
			default:
				plus = append(plus, expr)
			}
		}
	}
	if len(exprs) == 0 {
		exprs = plus
	}
	var suffix []string
	stem, _, _ := strings.Cut(name, ".")
	if parts := strings.Split(stem, "_"); len(parts) > 1 {
		last := parts[len(parts)-1]
		switch {
		case slices.Contains(buildArch, last):
			suffix = append(suffix, last)
			if len(parts) > 2 && slices.Contains(buildOS, parts[len(parts)-2]) {
				suffix = append(suffix, parts[len(parts)-2])
			}
		case slices.Contains(buildOS, last):
			suffix = append(suffix, last)
		}
	}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, goarch := range []string{"amd64", "arm64"} {
			set := func(tag string) bool {
				return tag == goos || tag == goarch || tag == "gc" || tag == "cgo" || strings.HasPrefix(tag, "go1.") ||
					tag == "unix" && goos != "windows"
			}
			fails := func(tag string) bool { return !set(tag) }
			if !slices.ContainsFunc(suffix, fails) &&
				!slices.ContainsFunc(exprs, func(e constraint.Expr) bool { return !e.Eval(set) }) {
				return true
			}
		}
	}
	return false
}
