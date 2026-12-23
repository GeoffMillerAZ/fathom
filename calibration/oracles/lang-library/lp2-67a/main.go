// Command lp2-67a writes what HashiCorp's terraform-config-inspect reads from each module under a directory:
// input and output names, flags and type kinds. No default or other value is written.
package main

import (
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-config-inspect/tfconfig"
)

type input struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Required  bool   `json:"required"`
	Sensitive bool   `json:"sensitive"`
}

type output struct {
	Name      string `json:"name"`
	Sensitive bool   `json:"sensitive"`
}

type module struct {
	Dir     string   `json:"dir"`
	Inputs  []input  `json:"inputs"`
	Outputs []output `json:"outputs"`
}

// kind is the outer word of a type constraint as config-inspect prints it.
func kind(t string) string {
	if t == "" {
		return "unset"
	}
	word, _, _ := strings.Cut(t, "(")
	return strings.Trim(strings.TrimSpace(word), `"`)
}

func main() {
	root := os.Args[1]
	dirs := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".tf") {
			dirs[filepath.Dir(p)] = true
		}
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	var out []module
	for dir := range dirs {
		m, diags := tfconfig.LoadModule(dir)
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			log.Fatal(err)
		}
		if diags.HasErrors() {
			log.Fatalf("%s: config-inspect reports errors", rel)
		}
		got := module{Dir: filepath.ToSlash(rel), Inputs: []input{}, Outputs: []output{}}
		for _, v := range m.Variables {
			got.Inputs = append(got.Inputs, input{v.Name, kind(v.Type), v.Required, v.Sensitive})
		}
		for _, o := range m.Outputs {
			got.Outputs = append(got.Outputs, output{o.Name, o.Sensitive})
		}
		slices.SortFunc(got.Inputs, func(a, b input) int { return strings.Compare(a.Name, b.Name) })
		slices.SortFunc(got.Outputs, func(a, b output) int { return strings.Compare(a.Name, b.Name) })
		out = append(out, got)
	}
	slices.SortFunc(out, func(a, b module) int { return strings.Compare(a.Dir, b.Dir) })
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(out); err != nil {
		log.Fatal(err)
	}
}
