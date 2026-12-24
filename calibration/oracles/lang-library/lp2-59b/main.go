// The native records of one subject: the environment keys its manifests write, read by compose-go,
// the k8s.io/api types and BuildKit's Dockerfile parser, and the Go reads go/types resolves. It
// prints one JSON record per site. Python and script reads come from the LP2-54 oracles. Build it
// in this directory: go build -o TOOLS/writers .
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	composetypes "github.com/compose-spec/compose-go/v2/types"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"golang.org/x/tools/go/packages"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

type record struct {
	Side string `json:"side"`
	Path string `json:"path"`
	Key  string `json:"key"`
}

var (
	out  = json.NewEncoder(os.Stdout)
	sets = map[string][]record{} // kind/namespace/name of a ConfigMap or Secret to its keys
	from []envFrom
)

type envFrom struct{ path, set, prefix string }

func emit(side, path, key string) {
	if err := out.Encode(record{side, path, key}); err != nil {
		log.Fatal(err)
	}
}

func main() {
	root, err := filepath.EvalSymlinks(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var modules []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		name := d.Name()
		if name == "go.mod" {
			modules = append(modules, filepath.Dir(p))
			return nil
		}
		ext := filepath.Ext(name)
		dockerfile := strings.HasPrefix(name, "Dockerfile") || ext == ".dockerfile"
		if !dockerfile && ext != ".yaml" && ext != ".yml" {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if dockerfile {
			docker(rel, src)
			return nil
		}
		kubernetes(rel, src)
		compose(rel, src)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range from {
		for _, r := range sets[f.set] {
			emit("write", f.path, f.prefix+r.Key)
		}
	}
	for _, dir := range modules {
		golang(root, dir)
	}
}

func docker(path string, src []byte) {
	parsed, err := parser.Parse(bytes.NewReader(src))
	if err != nil {
		return
	}
	for _, node := range parsed.AST.Children {
		instruction, err := instructions.ParseInstruction(node)
		if env, ok := instruction.(*instructions.EnvCommand); ok && err == nil {
			for _, kv := range env.Env {
				emit("write", path, kv.Key)
			}
		}
	}
}

// compose reads the model as the LP2-48b oracle does.
func compose(path string, src []byte) {
	model, err := loader.LoadModelWithContext(context.Background(), composetypes.ConfigDetails{
		ConfigFiles: []composetypes.ConfigFile{{Filename: "compose.yaml", Content: src}},
		WorkingDir:  os.TempDir(),
		Environment: composetypes.Mapping{},
	}, func(o *loader.Options) {
		o.SkipInterpolation, o.SkipExtends, o.SkipInclude, o.SkipValidation = true, true, true, true
		o.SkipNormalization, o.SkipConsistencyCheck, o.SkipResolveEnvironment = true, true, true
		o.ResolvePaths = false
		o.SetProjectName("subject", true)
	})
	if err != nil {
		return
	}
	services, _ := model["services"].(map[string]any)
	for _, raw := range services {
		service, _ := raw.(map[string]any)
		switch env := service["environment"].(type) {
		case map[string]any:
			for key := range env {
				emit("write", path, key)
			}
		case []any:
			for _, item := range env {
				key, _, _ := strings.Cut(fmt.Sprint(item), "=")
				emit("write", path, key)
			}
		}
	}
}

func kubernetes(path string, src []byte) {
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(src)))
	for {
		chunk, err := reader.Read()
		if errors.Is(err, io.EOF) || err != nil {
			return
		}
		var head struct {
			Kind     string
			Metadata struct{ Name, Namespace string }
		}
		if utilyaml.Unmarshal(chunk, &head) != nil {
			continue
		}
		id := head.Kind + "/" + head.Metadata.Namespace + "/" + head.Metadata.Name
		add := func(key string) { sets[id] = append(sets[id], record{Key: key}) }
		var spec corev1.PodSpec
		switch head.Kind {
		case "ConfigMap":
			var o corev1.ConfigMap
			if utilyaml.Unmarshal(chunk, &o) == nil {
				for k := range o.Data {
					add(k)
				}
				for k := range o.BinaryData {
					add(k)
				}
			}
			continue
		case "Secret":
			var o corev1.Secret
			if utilyaml.Unmarshal(chunk, &o) == nil {
				for k := range o.Data {
					add(k)
				}
				for k := range o.StringData {
					add(k)
				}
			}
			continue
		case "Pod":
			var o corev1.Pod
			if utilyaml.Unmarshal(chunk, &o) != nil {
				continue
			}
			spec = o.Spec
		case "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet":
			var o appsv1.Deployment
			if utilyaml.Unmarshal(chunk, &o) != nil {
				continue
			}
			spec = o.Spec.Template.Spec
		case "Job":
			var o batchv1.Job
			if utilyaml.Unmarshal(chunk, &o) != nil {
				continue
			}
			spec = o.Spec.Template.Spec
		case "CronJob":
			var o batchv1.CronJob
			if utilyaml.Unmarshal(chunk, &o) != nil {
				continue
			}
			spec = o.Spec.JobTemplate.Spec.Template.Spec
		default:
			continue
		}
		containers := append(append([]corev1.Container{}, spec.InitContainers...), spec.Containers...)
		for _, c := range containers {
			for _, e := range c.Env {
				emit("write", path, e.Name)
			}
			for _, f := range c.EnvFrom {
				switch {
				case f.ConfigMapRef != nil:
					from = append(from, envFrom{path, "ConfigMap/" + head.Metadata.Namespace + "/" + f.ConfigMapRef.Name, f.Prefix})
				case f.SecretRef != nil:
					from = append(from, envFrom{path, "Secret/" + head.Metadata.Namespace + "/" + f.SecretRef.Name, f.Prefix})
				}
			}
		}
	}
}

func golang(root, dir string) {
	pkgs, err := packages.Load(&packages.Config{
		Dir: dir, Tests: true, Env: append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0"),
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedImports | packages.NeedDeps |
			packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
	}, "./...")
	if err != nil {
		log.Print("go load failed: ", err)
		return
	}
	for _, pkg := range pkgs {
		for _, file := range pkg.Syntax {
			rel, err := filepath.Rel(root, pkg.Fset.Position(file.Pos()).Filename)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				var id *ast.Ident
				switch f := call.Fun.(type) {
				case *ast.SelectorExpr:
					id = f.Sel
				case *ast.Ident:
					id = f
				default:
					return true
				}
				fn, ok := pkg.TypesInfo.Uses[id].(*types.Func)
				if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os" || (fn.Name() != "Getenv" && fn.Name() != "LookupEnv") {
					return true
				}
				// The row prints a key only for a literal argument.
				if _, literal := ast.Unparen(call.Args[0]).(*ast.BasicLit); literal {
					if v := pkg.TypesInfo.Types[call.Args[0]].Value; v != nil && v.Kind() == constant.String {
						emit("read", filepath.ToSlash(rel), constant.StringVal(v))
					}
				}
				return true
			})
		}
	}
}
