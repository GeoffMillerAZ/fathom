// Command lp2-240 prints the merged compiler options the reader gives each
// configuration named on standard input, one JSON line each.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/tsjsconfig"
)

func main() {
	root := os.DirFS(os.Args[1])
	var names []string
	packages := map[string]string{}
	for in := bufio.NewScanner(os.Stdin); in.Scan(); {
		name := in.Text()
		if path.Base(name) != "package.json" {
			names = append(names, name)
			continue
		}
		var doc struct{ Name string }
		data, err := fs.ReadFile(root, name)
		if err == nil && json.Unmarshal(data, &doc) == nil && doc.Name != "" {
			packages[doc.Name] = path.Dir(name)
		}
	}
	source := tsjsconfig.Source{
		Read: func(name string) ([]byte, bool, bool) {
			data, err := fs.ReadFile(root, name)
			if errors.Is(err, fs.ErrNotExist) {
				return nil, false, true
			}
			if info, e := fs.Stat(root, name); e == nil && info.IsDir() {
				return nil, false, true
			}
			return data, err == nil, err == nil || strings.Contains(err.Error(), "not a directory")
		},
		Member: func(_, pkg string) (string, bool) {
			dir, ok := packages[pkg]
			return dir, ok
		},
	}
	for _, name := range names {
		merged := tsjsconfig.Merge(source, name)
		line, err := json.Marshal(struct {
			File   string
			Config tsjsconfig.Config
		}{name, merged})
		if err != nil {
			os.Exit(1)
		}
		fmt.Println(string(line))
	}
}
