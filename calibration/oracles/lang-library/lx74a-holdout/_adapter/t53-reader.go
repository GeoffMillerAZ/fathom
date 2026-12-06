package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type observation struct {
	Subject, Path, Blob, Case string
	Src                       []byte
}

type reading struct {
	Subject   string               `json:"subject"`
	Path      string               `json:"path"`
	Blob      string               `json:"blob"`
	Case      string               `json:"case"`
	ReadError bool                 `json:"read_error,omitempty"`
	Result    lang.Result          `json:"result"`
	Daemon    *extractor.DocResult `json:"daemon,omitempty"`
}

func main() {
	held := flag.Bool("held", false, "collect only the public door result")
	flag.Parse()
	reader, err := lang.New()
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()
	legacy := extractor.NewMarkdownExtractor()
	decoder, encoder := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var item observation
		err := decoder.Decode(&item)
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		result, err := reader.Extract(context.Background(), lang.File{Path: item.Path, Src: item.Src})
		if err != nil && !*held {
			log.Fatal(err)
		}
		row := reading{Subject: item.Subject, Path: item.Path, Blob: item.Blob, Case: item.Case, Result: result, ReadError: err != nil}
		if !*held && item.Case == "" {
			doc, err := legacy.ExtractDoc("lx74a", item.Path, item.Src)
			if err != nil {
				log.Fatal(err)
			}
			row.Daemon = &doc
		}
		if err := encoder.Encode(row); err != nil {
			log.Fatal(err)
		}
	}
}
