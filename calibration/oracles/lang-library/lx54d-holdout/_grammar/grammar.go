package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"os"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

func main() {
	parser, err := tsengine.NewParser(context.Background(), "python", "tree_sitter_python")
	if err != nil {
		log.Fatal(err)
	}
	defer parser.Close()
	query, err := parser.CompileQuery("[(ERROR) (MISSING)] @invalid")
	if err != nil {
		log.Fatal(err)
	}
	input := bufio.NewScanner(os.Stdin)
	input.Buffer(make([]byte, 64*1024), 32*1024*1024)
	for input.Scan() {
		source, err := base64.StdEncoding.DecodeString(input.Text())
		if err != nil {
			log.Fatal(err)
		}
		tree, err := parser.Parse(source)
		if err != nil {
			log.Fatal(err)
		}
		matches, err := query.Run(tree)
		tree.Close()
		if err != nil {
			log.Fatal(err)
		}
		if len(matches) == 0 {
			fmt.Println("ok")
		} else {
			fmt.Println("grammar-error")
		}
	}
	if err := input.Err(); err != nil {
		log.Fatal(err)
	}
}
