// Command grade compares the Python reader with the frozen independent native inputs.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type locator struct {
	Start   int
	End     int
	Line    int
	EndLine int `json:"end_line"`
	Name    string
}
type comparison struct {
	Shape       string
	Before      locator
	After       *locator
	Equal       map[string]bool
	Decorated   bool
	SpanChanged bool `json:"span_changed"`
}
type input struct {
	Bar, Path     string
	Before, After []byte
	Comparisons   []comparison
}
type span struct{ start, end int }

type reader struct {
	exact map[span][]lang.Symbol
	names map[string][]lang.Symbol
}

func read(r *lang.Reader, path string, source []byte) reader {
	out := reader{make(map[span][]lang.Symbol), make(map[string][]lang.Symbol)}
	res, err := r.Extract(context.Background(), lang.File{Path: path, Src: source})
	if err != nil {
		log.Printf("could not read %s: %v", path, err)
		return out
	}
	for _, sym := range res.Symbols {
		if sym.Node != nil {
			key := span{sym.Node.StartByte, sym.Node.EndByte}
			out.exact[key] = append(out.exact[key], sym)
		}
		bare := sym.Name[strings.LastIndexByte(sym.Name, '.')+1:]
		out.names[bare] = append(out.names[bare], sym)
	}
	return out
}

func find(r reader, decl locator, shape string) (lang.Symbol, string) {
	kind := "PythonFunc"
	if shape == "class" {
		kind = "PythonClass"
	}
	if shape == "assignment" {
		kind = "PythonVar"
	}
	pool := r.exact[span{decl.Start, decl.End}]
	if len(pool) == 1 && pool[0].Kind == kind {
		return pool[0], "exact"
	}
	for _, sym := range r.names[decl.Name] {
		if sym.Kind == kind && sym.Line == decl.Line {
			if sym.FingerprintWithheld != "" {
				return sym, sym.FingerprintWithheld
			}
			return sym, "span-mismatch"
		}
	}
	return lang.Symbol{}, "no-symbol"
}

func regions(s lang.Symbol) map[string]string {
	return map[string]string{"signature": s.SignatureFingerprint, "body": s.BodyFingerprint, "context": s.ContextFingerprint}
}

func main() {
	r, err := lang.New()
	if err != nil {
		log.Fatal(err)
	}
	defer r.Close()
	counts := map[string]map[string]int{}
	logged := map[string]int{}
	files := 0
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 65536), 48<<20)
	for sc.Scan() {
		var c input
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			log.Fatal(err)
		}
		files++
		a := read(r, c.Path, c.Before)
		var b reader
		if c.After != nil {
			b = read(r, c.Path, c.After)
		}
		for _, pair := range c.Comparisons {
			count := counts[pair.Shape]
			if count == nil {
				count = map[string]int{}
				counts[pair.Shape] = count
			}
			left, state := find(a, pair.Before, pair.Shape)
			count["native"]++
			count["before_"+state]++
			if c.Bar == "B8" && state == "exact" {
				delete(a.exact, span{pair.Before.Start, pair.Before.End})
			}
			if state != "exact" {
				if logged[state] < 20 {
					fmt.Fprintf(os.Stderr, "%s %s:%d %s %s native %d..%d, product %+v\n", c.Bar, c.Path, pair.Before.Line, pair.Shape, state, pair.Before.Start, pair.Before.End, left.Node)
					logged[state]++
				}
				continue
			}
			if pair.Decorated {
				count["decorated"]++
			}
			if pair.After == nil {
				continue
			}
			right, state := find(b, *pair.After, pair.Shape)
			count["after_"+state]++
			if state != "exact" {
				fmt.Fprintf(os.Stderr, "after: %s %s:%d %s %s native %d..%d, product %+v\n", c.Bar, c.Path, pair.After.Line, pair.Shape, state, pair.After.Start, pair.After.End, right.Node)
				continue
			}
			old, new := regions(left), regions(right)
			if pair.SpanChanged {
				count["span_changed"]++
			}
			allEqual := true
			for region, expected := range pair.Equal {
				allEqual = allEqual && expected
				if old[region] == "" || new[region] == "" || (old[region] == new[region]) != expected {
					key := region + "_mismatch"
					count[key]++
					if logged[key] < 35 {
						fmt.Fprintf(os.Stderr, "%s %s:%d %s %s equality want %v got %+v vs %+v\n", c.Bar, c.Path, pair.Before.Line, pair.Shape, region, expected, left.Node, right.Node)
						logged[key]++
					}
				} else {
					count[fmt.Sprintf("%s_equal_%v", region, expected)]++
				}
			}
			if allEqual && pair.SpanChanged {
				count["same_stream_changed_span"]++
			}
			if !allEqual {
				count["changed_stream"]++
			}
		}
		if c.Bar == "B8" && len(a.exact) != 0 {
			for key, symbols := range a.exact {
				for _, sym := range symbols {
					fmt.Fprintf(os.Stderr, "unexpected exact: %s %s %+v %v\n", c.Path, sym.Name, key, sym.Kind)
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("files %d\n", files)
	shapes := []string{}
	for shape := range counts {
		shapes = append(shapes, shape)
	}
	sort.Strings(shapes)
	for _, shape := range shapes {
		b, err := json.Marshal(counts[shape])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s %s\n", shape, b)
	}
}
