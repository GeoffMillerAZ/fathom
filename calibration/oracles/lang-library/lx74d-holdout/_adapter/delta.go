// The LX-74d replay adapter uses only the public library door and view. It
// returns the delta document as the exact bytes json.Marshal emits, and each
// entry's bytes, so a replay can compare emitted bytes (bars B3, B4 and B8).
// It also returns the two results the view was given, marshalled before the
// view runs, so B2 can bind each emitted record to the occurrence the door
// returned. An authored request edits those results before the view reads
// them: it withholds one section's exactness or drops one section, as a caller
// could (authored shapes). The "view-writes" op is a control only: it changes
// a section's body fingerprint after the results are captured, as a view that
// wrote into its input would, and B2 must then reject the document.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type request struct {
	ID     int        `json:"id"`
	Path   string     `json:"path"`
	Paths  [2]string  `json:"paths"`
	Source [2][]byte  `json:"source"`
	Author []authored `json:"author,omitempty"`
}

// authored names one section by side and start byte: "inexact" clears its
// signature fingerprint, "drop" removes it from the result.
type authored struct {
	Side      int    `json:"side"`
	StartByte int    `json:"start_byte"`
	Op        string `json:"op"`
}

type result struct {
	ID       int       `json:"id"`
	Document []byte    `json:"document"`
	Entries  [][]byte  `json:"entries"`
	Results  [2][]byte `json:"results"`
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
		for _, edit := range wanted.Author {
			if edit.Op == "view-writes" {
				continue
			}
			if err := apply(&read[edit.Side], edit); err != nil {
				log.Fatalf("request %d: %v", wanted.ID, err)
			}
		}
		var results [2][]byte
		for i := range read {
			var err error
			if results[i], err = json.Marshal(read[i]); err != nil {
				log.Fatal(err)
			}
		}
		for _, edit := range wanted.Author {
			if edit.Op != "view-writes" {
				continue
			}
			if err := apply(&read[edit.Side], edit); err != nil {
				log.Fatalf("request %d: %v", wanted.ID, err)
			}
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
		if err := out.Encode(result{wanted.ID, document, entries, results}); err != nil {
			log.Fatal(err)
		}
	}
}

func apply(result *lang.Result, edit authored) error {
	for i, symbol := range result.Symbols {
		if symbol.Kind != "DocChunk" || symbol.Node == nil || symbol.Node.StartByte != edit.StartByte {
			continue
		}
		switch edit.Op {
		case "inexact":
			result.Symbols[i].SignatureFingerprint = ""
		case "view-writes":
			result.Symbols[i].BodyFingerprint = "v1:sha256:" + strings.Repeat("ab", 32)
		case "drop":
			result.Symbols = append(result.Symbols[:i:i], result.Symbols[i+1:]...)
		default:
			return fmt.Errorf("unknown authored op %q", edit.Op)
		}
		return nil
	}
	return fmt.Errorf("no section starts at byte %d on side %d", edit.StartByte, edit.Side)
}
