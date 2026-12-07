// The development replay adapter uses only the public library door and view.
package main

import (
	"context"

	"encoding/json"
	"errors"
	"io"
	"log"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type request struct {
	ID     int       `json:"id"`
	Path   string    `json:"path"`
	Paths  [2]string `json:"paths"`
	Source [2][]byte `json:"source"`
}

type result struct {
	ID       int           `json:"id"`
	Before   lang.Result   `json:"before"`
	After    lang.Result   `json:"after"`
	Document view.DeltaDoc `json:"document"`
}

func main() {
	reader, err := lang.New()
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()
	in := json.NewDecoder(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for {
		var wanted request
		if err := in.Decode(&wanted); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			log.Fatal(err)
		}
		var read [2]lang.Result
		for i, src := range wanted.Source {
			if len(src) == 0 {
				continue
			}
			path := wanted.Paths[i]
			if path == "" {
				path = wanted.Path
			}
			result, err := reader.Extract(context.Background(), lang.File{Path: path, Src: src})
			if err != nil {
				log.Fatalf("request %d side %d: %v", wanted.ID, i, err)
			}
			read[i] = result
		}
		doc := view.Delta(wanted.Path, read[0], read[1], view.Sources{Before: wanted.Source[0], After: wanted.Source[1]})
		if err := out.Encode(result{wanted.ID, read[0], read[1], doc}); err != nil {
			log.Fatal(err)
		}
	}
}
