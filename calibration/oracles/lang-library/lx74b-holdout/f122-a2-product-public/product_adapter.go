// LX-74b product-only SDK adapter. Build from the exact LAND-170 module with
// GOWORK=off and -buildvcs=false; the build receipt binds its source and binary.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
)

type request struct {
	ID       string   `json:"ID"`
	Path     string   `json:"Path"`
	Src      []byte   `json:"Src"`
	Siblings []string `json:"Siblings"`
}

type receipt struct {
	ID              string      `json:"id"`
	Result          lang.Result `json:"result"`
	BodyTokenCounts []int       `json:"body_token_counts"`
}

func main() {
	reader, err := lang.New(cue.Option())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer reader.Close()
	in := json.NewDecoder(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	seen := map[string]bool{}
	count := 0
	for {
		var q request
		if err := in.Decode(&q); err != nil {
			if err == io.EOF {
				break
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if q.ID == "" || q.Path == "" || seen[q.ID] {
			fmt.Fprintln(os.Stderr, "invalid or duplicate request")
			os.Exit(1)
		}
		seen[q.ID] = true
		value, err := reader.Extract(context.Background(), lang.File{Path: q.Path, Src: q.Src, Siblings: q.Siblings})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var counts []int
		if value.Joins != nil {
			counts = value.Joins.BodyTokenCounts
		}
		if err := out.Encode(receipt{ID: q.ID, Result: value, BodyTokenCounts: counts}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		count++
	}
	if count == 0 {
		fmt.Fprintln(os.Stderr, "empty product batch")
		os.Exit(1)
	}
}
