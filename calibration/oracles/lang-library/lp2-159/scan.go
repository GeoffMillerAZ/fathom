//go:build ignore

// Command scan writes, for each SQL file of a list, the ranges libpg_query calls identifiers: IDENT tokens and
// unreserved keywords. Run it from a scratch module that requires github.com/pganalyze/pg_query_go/v6.
//
//	go run scan.go LIST >rows.jsonl
//
// LIST holds one path a line. A leading byte order mark and each line that starts with a backslash, a psql command,
// are blanked before the scan, as the reader passes over them. Offsets do not move.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log"
	"os"

	pg "github.com/pganalyze/pg_query_go/v6"
)

func main() {
	list, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer list.Close()
	out := json.NewEncoder(os.Stdout)
	paths := bufio.NewScanner(list)
	for paths.Scan() {
		source, err := os.ReadFile(paths.Text())
		if err != nil {
			log.Fatal(err)
		}
		row := struct {
			Path     string
			Source   []byte
			Accepted bool
			Names    [][2]int
		}{Path: paths.Text(), Source: source}
		if result, err := pg.Scan(string(blanked(source))); err == nil {
			row.Accepted = true
			for _, token := range result.Tokens {
				if token.Token == pg.Token_IDENT || token.KeywordKind == pg.KeywordKind_UNRESERVED_KEYWORD {
					row.Names = append(row.Names, [2]int{int(token.Start), int(token.End)})
				}
			}
		}
		if err := out.Encode(row); err != nil {
			log.Fatal(err)
		}
	}
	if err := paths.Err(); err != nil {
		log.Fatal(err)
	}
}

func blanked(source []byte) []byte {
	lines := bytes.SplitAfter(bytes.Clone(source), []byte("\n"))
	if len(lines) > 0 && bytes.HasPrefix(lines[0], []byte("\xef\xbb\xbf")) {
		copy(lines[0], "   ")
	}
	for _, line := range lines {
		if bytes.HasPrefix(bytes.TrimLeft(line, " \t"), []byte(`\`)) {
			for i := range line {
				if line[i] != '\n' {
					line[i] = ' '
				}
			}
		}
	}
	return bytes.Join(lines, nil)
}
