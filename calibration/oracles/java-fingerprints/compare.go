//go:build ignore

// compare hashes javac's tokens over javac's ranges (Judge.java's output,
// the first argument) and compares them with the door's Java values.
//
//	E=""; for p in parser util file; do E="$E --add-exports jdk.compiler/com.sun.tools.javac.$p=ALL-UNNAMED"; done
//	javac $E -d workspace/tmp/judge calibration/oracles/java-fingerprints/Judge.java
//	java $E -cp workspace/tmp/judge Judge <file of .java paths> workspace/tmp/judge.jsonl
//	go run calibration/oracles/java-fingerprints/compare.go workspace/tmp/judge.jsonl
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type rec struct {
	Path   string
	Bad    bool
	Tokens [][2]int
	Decls  [][]any
}

func main() {
	f, _ := os.Open(os.Args[1])
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	reader, err := lang.New()
	if err != nil {
		panic(err)
	}
	n := map[string]int{}
	shown := 0
	for sc.Scan() {
		var r rec
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			panic(err)
		}
		src, _ := os.ReadFile(r.Path)
		res, err := reader.Extract(context.Background(), lang.File{Path: r.Path[strings.LastIndex(r.Path, "/")+1:], Src: src})
		if err != nil {
			n["read-error"]++
			continue
		}
		n["files"]++
		if r.Bad {
			n["javac-rejected"]++
		}
		hash := func(a, b int) string {
			var toks [][2]int
			for _, t := range r.Tokens {
				if t[0] >= a && t[0] < b {
					toks = append(toks, t)
				}
			}
			if len(toks) == 0 {
				return ""
			}
			return extractor.EncodeFingerprintTokens(func(y func(string, string) bool) {
				for _, t := range toks {
					if !y("token", string(src[t[0]:t[1]])) {
						return
					}
				}
			})
		}
		by := map[string][]int{}
		for _, d := range r.Decls {
			by[fmt.Sprintf("%s:%d", d[0], int(d[1].(float64)))] = []int{int(d[2].(float64)), int(d[3].(float64)), int(d[4].(float64))}
		}
		valued := false
		for _, s := range res.Symbols {
			if s.Kind == "JavaImport" {
				continue
			}
			n["symbols"]++
			if s.Node == nil {
				n["withheld:"+s.FingerprintWithheld]++
				continue
			}
			valued = true
			n["valued"]++
			if r.Bad {
				n["WRONG-valued-on-rejected"]++
				continue
			}
			kind := map[string]string{"JavaMethod": "method", "JavaField": "field"}[s.Kind]
			if kind == "" {
				kind = "type"
			}
			start, end := s.Node.StartByte, s.Node.EndByte
			d := by[fmt.Sprintf("%s:%d", kind, start)]
			var sig, body string
			problem := ""
			switch {
			case d == nil || d[0] != end:
				problem = "node"
			case kind == "method" && d[1] >= 0:
				sig, body = hash(start, d[1]), hash(d[1], d[2])
			case kind == "method":
				sig = hash(start, end)
			case kind == "field" && d[1] >= 0:
				eq := -1
				for _, t := range r.Tokens {
					if t[0] >= start && t[1] <= d[1] && string(src[t[0]:t[1]]) == "=" {
						eq = t[0]
					}
				}
				if eq < 0 { // javac gives no "=" before an initializer
					problem = "no-equals"
				}
				sig, body = hash(start, eq), hash(d[1], d[2])
			case kind == "field":
				sig = hash(start, end)
			default:
				open, depth := -1, 0
				for i := len(r.Tokens) - 1; i >= 0; i-- {
					t := r.Tokens[i]
					if t[1] > end {
						continue
					}
					switch string(src[t[0]:t[1]]) {
					case "}":
						depth++
					case "{":
						depth--
						if depth == 0 {
							open = t[0]
						}
					}
					if open >= 0 {
						break
					}
				}
				sig, body = hash(start, open), hash(open, end)
			}
			if problem == "" && sig != s.SignatureFingerprint {
				problem = "signature"
			}
			if problem == "" && body != s.BodyFingerprint {
				problem = "body"
			}
			if problem != "" {
				n["WRONG-"+problem]++
				if shown < 8 {
					shown++
					fmt.Printf("%s %s %s:%d %q\n", problem, s.Name, r.Path, s.Line, s.Signature)
				}
				continue
			}
			n["agree"]++
		}
		if valued {
			n["files-valued"]++
		}
	}
	if sc.Err() != nil {
		panic(sc.Err())
	}
	out, _ := json.MarshalIndent(n, "", " ")
	fmt.Println(string(out))
}
