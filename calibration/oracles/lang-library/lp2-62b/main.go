// Command lp2-62b lists the Compose services compose-go loads and the workloads
// the Kubernetes decoder reads under a folder: kind, folder and name by tabs.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

var workloads = map[string]bool{"Pod": true, "Deployment": true, "StatefulSet": true, "DaemonSet": true,
	"ReplicaSet": true, "ReplicationController": true, "Job": true, "CronJob": true}

func main() {
	root := os.DirFS(os.Args[1])
	_ = fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		ext := path.Ext(name)
		if err != nil || !entry.Type().IsRegular() || ext != ".yaml" && ext != ".yml" {
			return nil
		}
		for _, part := range strings.Split(path.Dir(name), "/") {
			if part == "vendor" || part == "node_modules" {
				return nil
			}
		}
		src, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		compose(name, src)
		kubernetes(name, src)
		return nil
	})
}

// compose loads a file whose top level has a services map of maps.
func compose(name string, src []byte) {
	var top struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if yaml.Unmarshal(src, &top) != nil || len(top.Services) == 0 {
		return
	}
	model, err := loader.LoadModelWithContext(context.Background(),
		types.ConfigDetails{WorkingDir: "/", ConfigFiles: []types.ConfigFile{{Filename: path.Base(name), Content: src}},
			Environment: types.Mapping{}},
		func(o *loader.Options) {
			o.SkipValidation, o.SkipInterpolation, o.SkipNormalization, o.SkipExtends = true, true, true, true
			o.SkipInclude, o.SkipResolveEnvironment, o.SkipConsistencyCheck = true, true, true
			o.SetProjectName("p", true)
		})
	if err != nil {
		fmt.Fprintln(os.Stderr, "compose-go refused", name)
		return
	}
	services, _ := model["services"].(map[string]any)
	for service := range services {
		fmt.Printf("compose-service\t%s\t%s\n", path.Dir(name), service)
	}
}

func kubernetes(name string, src []byte) {
	decoder := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(src), 4096)
	for {
		object := unstructured.Unstructured{}
		if err := decoder.Decode(&object.Object); err != nil {
			if !errors.Is(err, io.EOF) && bytes.Contains(src, []byte("apiVersion:")) {
				fmt.Fprintln(os.Stderr, "decoder refused", name)
			}
			return
		}
		if object.GetAPIVersion() != "" && workloads[object.GetKind()] && object.GetName() != "" {
			fmt.Printf("kubernetes-workload\t%s\t%s/%s\n", path.Dir(name), object.GetKind(), object.GetName())
		}
	}
}
