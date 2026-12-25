// Command lp2136oracle records the routines libpg_query (PostgreSQL 17) finds.
// It only parses: no SQL runs and no server starts.
//
// The corpus folder holds one checkout per subject of subjects.json, named by
// its "name", fetched at its "commit". The fixture folder is read as the
// subject "fixtures".
//
//	go run . -corpus DIR -fixtures ../../../../internal/extractor/testdata/sqlroutines -out record
//
// A file is graded when libpg_query parses it whole. The others are counted.
// The record is one JSON file per subject. A routine is "name:line", and a
// file is named by the first 16 hex digits of its SHA-256.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	pg "github.com/pganalyze/pg_query_go/v6"
)

type file struct {
	Path     string   `json:"path"`
	SHA256   string   `json:"sha256_16"`
	Routines []string `json:"routines,omitempty"`
}

type subject struct {
	Name       string `json:"name"`
	Repo       string `json:"repo,omitempty"`
	Commit     string `json:"commit,omitempty"`
	SQLFiles   int    `json:"sql_files"`
	Unparsed   int    `json:"unparsed"`
	Procedures int    `json:"procedures"`
	Files      []file `json:"files"`
}

func main() {
	corpus := flag.String("corpus", "", "folder of checkouts")
	fixtures := flag.String("fixtures", "", "folder of hand-written fixtures")
	out := flag.String("out", "record", "folder of records to write")
	flag.Parse()
	var subjects []subject
	b, err := os.ReadFile("subjects.json")
	check(err)
	check(json.Unmarshal(b, &subjects))
	for i := range subjects {
		read(&subjects[i], filepath.Join(*corpus, subjects[i].Name))
	}
	fx := subject{Name: "fixtures"}
	read(&fx, *fixtures)
	check(os.MkdirAll(*out, 0o755))
	for _, s := range append(subjects, fx) {
		b, err = json.Marshal(s)
		check(err)
		check(os.WriteFile(filepath.Join(*out, s.Name+".json"), append(b, '\n'), 0o644))
	}
}

func read(s *subject, root string) {
	check(filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(path, ".sql") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s.SQLFiles++
		routines, procedures, err := parse(string(src))
		if err != nil {
			s.Unparsed++
			return nil
		}
		rel, err := filepath.Rel(root, path)
		s.Procedures += procedures
		s.Files = append(s.Files, file{filepath.ToSlash(rel), fmt.Sprintf("%x", sha256.Sum256(src))[:16], routines})
		return err
	}))
}

func parse(src string) (routines []string, procedures int, err error) {
	tree, err := pg.Parse(src)
	if err != nil {
		return nil, 0, err
	}
	scan, err := pg.Scan(src)
	if err != nil {
		return nil, 0, err
	}
	for _, raw := range tree.Stmts {
		fn := raw.Stmt.GetCreateFunctionStmt()
		if fn == nil {
			continue
		}
		// The statement's location includes the comments before it.
		at := int(raw.StmtLocation)
		for _, t := range scan.Tokens {
			if int(t.Start) >= at && t.Token != pg.Token_SQL_COMMENT && t.Token != pg.Token_C_COMMENT {
				at = int(t.Start)
				break
			}
		}
		if fn.IsProcedure {
			procedures++
		}
		name := fn.Funcname[len(fn.Funcname)-1].GetString_().Sval
		routines = append(routines, fmt.Sprintf("%s:%d", name, 1+strings.Count(src[:at], "\n")))
	}
	return routines, procedures, nil
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
