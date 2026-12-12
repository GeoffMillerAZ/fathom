// The LX-74d replay adapter uses only the public library door and view. It
// returns the delta document as the exact bytes json.Marshal emits, and each
// entry's bytes, so a replay can compare emitted bytes (bars B3, B4 and B8).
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
	ID       int      `json:"id"`
	Document []byte   `json:"document"`
	Entries  [][]byte `json:"entries"`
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
		document, err := json.Marshal(doc)
		if err != nil {
			log.Fatal(err)
		}
		entries := make([][]byte, len(doc.Entries))
		for i, entry := range doc.Entries {
			if entries[i], err = json.Marshal(entry); err != nil {
				log.Fatal(err)
			}
		}
		if err := out.Encode(result{wanted.ID, document, entries}); err != nil {
			log.Fatal(err)
		}
	}
}
