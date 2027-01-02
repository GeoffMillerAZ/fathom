package main

import (
	"encoding/json"
	"os"
	"strings"

	"helm.sh/helm/v4/pkg/chart/loader/archive"
	"helm.sh/helm/v4/pkg/chart/v2/loader"
)

type entry struct {
	Name    string
	Version string
	Site    string
}
type result struct {
	Path         string
	Refused      bool
	Dependencies []entry
}

func main() {
	out := json.NewEncoder(os.Stdout)
	for _, p := range os.Args[1:] {
		b, err := os.ReadFile(p)
		if err != nil {
			panic(err)
		}
		c, err := loader.LoadFiles([]*archive.BufferedFile{{Name: "Chart.yaml", Data: b}})
		r := result{Path: p, Refused: err != nil}
		if err == nil {
			for _, d := range c.Metadata.Dependencies {
				class := "remote"
				if strings.TrimSpace(d.Repository) == "" {
					class = "bundled"
				} else if strings.HasPrefix(d.Repository, "file://") {
					class = "local"
				}
				r.Dependencies = append(r.Dependencies, entry{d.Name, d.Version, class})
			}
		}
		if err := out.Encode(r); err != nil {
			panic(err)
		}
	}
}
