// Command lp2-45b reads symbol moves on seeded and real history and grades
// them against a native recount.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

type subject struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	URL      string `json:"url"`
	Commit   string `json:"commit"`
	Count    int    `json:"count"`
}

// commitMoves is one first-parent commit and its native moves.
type commitMoves struct {
	Subject string `json:"subject"`
	Commit  string `json:"commit"`
	Moves   []move `json:"moves"`
}

// listed is the commit list of one subject. The digest covers the full hashes,
// one per line, newest first.
type listed struct {
	Subject string `json:"subject"`
	Count   int    `json:"count"`
	SHA256  string `json:"sha256"`
}

// packed is a history file. Its rows hold only the commits that say something. A listed commit
// without a row has none of what the rows hold.
type packed[T any] struct {
	Commits []listed `json:"commits"`
	Rows    []T      `json:"rows"`
}

// listCommits reads the commit list of every subject from its clone.
func listCommits(subjects []subject, clones string) (map[string][]string, []listed, error) {
	all, lists := map[string][]string{}, []listed{}
	for _, s := range subjects {
		list, err := commits(filepath.Join(clones, s.Name), s.Commit, s.Count)
		if err != nil {
			return nil, nil, err
		}
		all[s.Name] = list
		lists = append(lists, listed{s.Name, len(list), digest(strings.Join(list, "\n") + "\n")})
	}
	return all, lists, nil
}

func readJSON(name string, v any) error {
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func writeJSON(name string, v any) error {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(name, append(data, '\n'), 0o644)
}

func gzipJSON(v any) ([]byte, error) {
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	if err := json.NewEncoder(z).Encode(v); err != nil {
		return nil, err
	}
	err := z.Close()
	return out.Bytes(), err
}

func packJSON(name string, v any) error {
	data, err := gzipJSON(v)
	if err != nil {
		return err
	}
	return os.WriteFile(name, data, 0o644)
}

// nativeHistory recounts every listed commit. It runs no fathom code.
func nativeHistory(subjects []subject, clones, interpreter string) (*packed[commitMoves], error) {
	all, lists, err := listCommits(subjects, clones)
	if err != nil {
		return nil, err
	}
	out := &packed[commitMoves]{Commits: lists}
	py, err := startPython(interpreter, "pynative.py")
	if err != nil {
		return nil, err
	}
	for _, s := range subjects {
		read := py.read
		if s.Language == "go" {
			read = func(src []byte) (parsed, error) {
				decls, err := goDecls(src)
				return parsed{Decls: decls, Error: err != nil}, nil
			}
		}
		dir := filepath.Join(clones, s.Name)
		h, err := openHistory(dir, s.Language, read)
		if err != nil {
			return nil, err
		}
		list := all[s.Name]
		total, unparsed := 0, 0
		for _, c := range list {
			old, err := h.tree(c + "^1")
			if err != nil {
				return nil, err
			}
			new, err := h.tree(c)
			if err != nil {
				return nil, err
			}
			moves := nativeMoves(old, new)
			total += len(moves)
			for _, file := range new {
				if file.Error {
					unparsed++
					break
				}
			}
			if len(moves) > 0 {
				out.Rows = append(out.Rows, commitMoves{s.Name, c, moves})
			}
		}
		log.Printf("%s: %d commits, %d native moves, %d commits with a file the native parser refused", s.Name, len(list), total, unparsed)
	}
	return out, nil
}

func main() {
	clones := flag.String("clones", "", "folder holding one clone per subject, outside this repository")
	interpreter := flag.String("python", "python3", "CPython that reads the Python subjects")
	bin := flag.String("fathom", "", "fathom-lang binary (record only)")
	flag.Parse()
	var subjects []subject
	if err := readJSON("subjects.json", &subjects); err != nil {
		log.Fatal(err)
	}
	switch strings.Join(flag.Args(), " ") {
	case "native":
		rows, err := nativeHistory(subjects, *clones, *interpreter)
		if err == nil {
			err = packJSON("native.json.gz", rows)
		}
		if err != nil {
			log.Fatal(err)
		}
	case "freeze":
		if err := freeze(subjects, *clones, *interpreter); err != nil {
			log.Fatal(err)
		}
	case "record":
		if err := record(subjects, *clones, *bin); err != nil {
			log.Fatal(err)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: lp2-45b -clones DIR [-python P] [-fathom BIN] native|freeze|record")
		os.Exit(2)
	}
}
