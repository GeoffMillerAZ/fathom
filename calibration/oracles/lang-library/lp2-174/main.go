// Command lp2-174 compares the key lines of fathom-lang's generic JSON reader
// with the ones positions.cjs took from the TypeScript compiler. Only files the
// reader labels generic-json are compared. A repeated key has no last line and
// is counted apart, and so is a root that is no object, which the reader must
// call incomplete.
//
//	go run . -root DIR < positions.jsonl
//
// -root holds the checkouts positions.cjs read, each under its own name.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type record struct {
	Project string   `json:"project"`
	Path    string   `json:"path"`
	Errors  int      `json:"errors"`
	Object  bool     `json:"object"`
	Keys    [][3]any `json:"keys"`
}

type tally struct{ Files, Keys, Equal, Different, Repeated, Missing, Extra, Unread, OracleErrors, NoObject, NoObjectComplete int }

func main() {
	root := flag.String("root", ".", "directory of the checkouts")
	flag.Parse()
	reader, err := lang.New()
	if err != nil {
		log.Fatal(err)
	}
	totals := map[string]*tally{}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<28)
	for in.Scan() {
		var r record
		if err := json.Unmarshal(in.Bytes(), &r); err != nil {
			log.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join(*root, r.Project, r.Path))
		if err != nil {
			log.Fatal(err)
		}
		res, err := reader.Extract(context.Background(), lang.File{Path: r.Path, Src: src})
		if err != nil {
			log.Fatal(err)
		}
		if res.Dialect != "generic-json" {
			continue
		}
		t := totals[r.Project]
		if t == nil {
			t = &tally{}
			totals[r.Project] = t
		}
		if r.Errors > 0 {
			t.OracleErrors++
			continue
		}
		if !r.Object {
			t.NoObject++
			if !res.Incomplete {
				t.NoObjectComplete++
				fmt.Printf("complete-no-object %s %s\n", r.Project, r.Path)
			}
			continue
		}
		if res.Incomplete || res.Skipped != "" {
			t.Unread++
			fmt.Printf("unread %s %s\n", r.Project, r.Path)
			continue
		}
		want, count := map[string][2]int{}, map[string]int{}
		for _, k := range r.Keys {
			name := k[0].(string)
			count[name]++
			want[name] = [2]int{int(k[1].(float64)), int(k[2].(float64))}
		}
		if len(want) > 0 {
			t.Files++
		}
		for _, s := range res.Symbols {
			w, ok := want[s.Name]
			delete(want, s.Name)
			switch {
			case !ok:
				t.Extra++
			case count[s.Name] > 1:
				t.Repeated++
			default:
				t.Keys++
				if w == [2]int{s.Line, s.EndLine} {
					t.Equal++
				} else {
					t.Different++
					fmt.Printf("different %s %s\n", r.Project, r.Path)
				}
			}
		}
		for range want {
			t.Missing++
			fmt.Printf("missing %s %s\n", r.Project, r.Path)
		}
	}
	if err := in.Err(); err != nil {
		log.Fatal(err)
	}
	sum := tally{}
	for _, p := range slices.Sorted(maps.Keys(totals)) {
		t := totals[p]
		fmt.Printf("%s %+v\n", p, *t)
		sum.Files += t.Files
		sum.Keys += t.Keys
		sum.Equal += t.Equal
		sum.Different += t.Different
		sum.Repeated += t.Repeated
		sum.Missing += t.Missing
		sum.Extra += t.Extra
		sum.Unread += t.Unread
		sum.OracleErrors += t.OracleErrors
		sum.NoObject += t.NoObject
		sum.NoObjectComplete += t.NoObjectComplete
	}
	fmt.Printf("total %+v\n", sum)
}
