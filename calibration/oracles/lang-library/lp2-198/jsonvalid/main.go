// Command jsonvalid judges files with encoding/json: one line of accepted or
// rejected per file, in order.
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	for _, name := range os.Args[1:] {
		src, err := os.ReadFile(name)
		switch {
		case err != nil:
			fmt.Println("other")
		case json.Valid(src):
			fmt.Println("accepted")
		default:
			fmt.Println("rejected")
		}
	}
}
