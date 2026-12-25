// Command lp2-151 edits each top level shell function of the named projects and
// records whether bash prints both sides the same and whether their
// fingerprints agree. The record holds only hashes and verdicts, one line per
// pair. The counts file holds what the proof reads.
//
// Usage: lp2-151 -bash BASH -out RECORD -counts FILE NAME=DIR...
//
// A function is loaded, never called. Bash first parses the text alone and the
// text is skipped unless it is one definition with nothing outside its braces.
// Every bash runs under sandbox-exec with writes, network and fork denied.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
)

const perProject = 200

var bashPath string

func bash(script string, args ...string) (string, bool) {
	argv := append([]string{"-p", "(version 1)(allow default)(deny file-write*)(deny network*)(deny process-fork)",
		bashPath, "--noprofile", "--norc"}, args...)
	cmd := exec.Command("/usr/bin/sandbox-exec", argv...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C"}
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.Output()
	return string(out), err == nil
}

var head = regexp.MustCompile(`^(function )?\S+ \(\) $`)

// printed returns what "declare -f" says for a snippet that is one definition.
func printed(snippet, name string) (string, bool) {
	pretty, ok := bash(snippet+"\n", "--pretty-print", "/dev/stdin")
	if !ok {
		return "", false
	}
	lines := strings.Split(strings.TrimRight(pretty, "\n"), "\n")
	if len(lines) < 3 || !head.MatchString(lines[0]) || !strings.HasPrefix(lines[1], "{ ") {
		return "", false
	}
	for i, line := range lines[2:] {
		if strings.HasPrefix(line, "}") && i != len(lines)-3 {
			return "", false
		}
	}
	if !strings.HasPrefix(lines[len(lines)-1], "}") {
		return "", false
	}
	out, ok := bash(snippet + "\ndeclare -f -- '" + name + "'\n")
	return out, ok && out != ""
}

type function struct{ name, text, hash string }

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func read(e *extractor.TSExtractor, text, name string) (extractor.NodeFingerprint, bool) {
	nodes, out, _, err := e.ExtractDoor("s", "d/f.sh", []byte(text), extractor.DoorWant{Fingerprints: true})
	if err != nil {
		return extractor.NodeFingerprint{}, false
	}
	for i, n := range nodes {
		if n.Kind == "BashFunction" && n.Name == name {
			return out.Fingerprints[i], out.Fingerprints[i].Body != ""
		}
	}
	return extractor.NodeFingerprint{}, false
}

// functions lists the top level functions of the tracked shell files of dir.
func functions(e *extractor.TSExtractor, dir string) []function {
	var out []function
	seen := map[string]bool{}
	shebang := regexp.MustCompile(`^#!.*\b(ba)?sh\b`)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		ext := filepath.Ext(path)
		if ext != ".sh" && ext != ".bash" && !shebang.Match(src) {
			return nil
		}
		nodes, _, _, err := e.ExtractDoor("s", "d/f.sh", src, extractor.DoorWant{})
		if err != nil {
			return nil
		}
		lines := strings.Split(string(src), "\n")
		end := 0
		slices.SortFunc(nodes, func(a, b core.SymbolNode) int { return a.Line - b.Line })
		for _, n := range nodes {
			if n.Kind != "BashFunction" || n.Line <= end || n.EndLine < n.Line || n.EndLine > len(lines) {
				continue
			}
			end = n.EndLine
			if strings.HasPrefix(lines[n.Line-1], " ") || strings.HasPrefix(lines[n.Line-1], "\t") {
				continue
			}
			text := strings.Join(lines[n.Line-1:n.EndLine], "\n")
			if h := digest(text); !seen[h] {
				seen[h] = true
				out = append(out, function{n.Name, text, h})
			}
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	slices.SortFunc(out, func(a, b function) int { return strings.Compare(a.hash, b.hash) })
	return out
}

func main() {
	log.SetFlags(0)
	outPath := flag.String("out", "", "record file, appended to")
	countsPath := flag.String("counts", "", "counts file, written from the record")
	flag.StringVar(&bashPath, "bash", "bash", "judge")
	flag.Parse()
	done := map[string]bool{}
	if data, err := os.ReadFile(*outPath); err == nil {
		for line := range strings.Lines(string(data)) {
			if f := strings.Split(line, "\t"); len(f) == 6 {
				done[f[0]+f[1]+f[2]] = true
			}
		}
	}
	record, err := os.OpenFile(*outPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		log.Fatal(err)
	}
	w := bufio.NewWriter(record)
	e, err := extractor.NewTSExtractor("bash")
	if err != nil {
		log.Fatal(err)
	}
	for _, arg := range flag.Args() {
		project, dir, _ := strings.Cut(arg, "=")
		all := functions(e, dir)
		taken, skipped, invalid := 0, 0, 0
		for _, f := range all {
			if taken == perProject {
				break
			}
			before, ok := printed(f.text, f.name)
			if !ok {
				skipped++
				continue
			}
			taken++
			a, read1 := read(e, f.text, f.name)
			for _, ed := range edits {
				if done[project+ed.kind+f.hash] {
					continue
				}
				edited, ok := ed.apply(f.text, seed(f.hash+ed.kind))
				if !ok || edited == f.text {
					continue
				}
				after, ok := printed(edited, f.name)
				if !ok {
					invalid++
					continue
				}
				b, read2 := read(e, edited, f.name)
				fp := "unread"
				if read1 && read2 {
					fp = "differ"
					if a.Body == b.Body && a.Signature == b.Signature {
						fp = "equal"
					}
				} else if read1 {
					fp = "lost"
				}
				bashSame := "differ"
				if before == after {
					bashSame = "equal"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", project, ed.kind, f.hash, digest(edited), bashSame, fp)
				if err := w.Flush(); err != nil {
					log.Fatal(err)
				}
				if bashSame == "differ" && fp == "equal" || bashSame == "equal" && fp != "equal" && ed.layout && os.Getenv("LP2_151_SHOW") != "" {
					var show bytes.Buffer
					fmt.Fprintf(&show, "== %s %s %s %s/%s\n--- before\n%s\n--- after\n%s\n", project, ed.kind, f.hash, bashSame, fp, f.text, edited)
					_, _ = os.Stderr.Write(show.Bytes())
				}
			}
		}
		log.Printf("%s: functions %d, sampled %d, skipped %d, invalid edits %d", project, len(all), taken, skipped, invalid)
	}
	if err := writeCounts(*outPath, *countsPath); err != nil {
		log.Fatal(err)
	}
}

// writeCounts counts the record by project, edit kind and both verdicts.
func writeCounts(recordPath, countsPath string) error {
	data, err := os.ReadFile(recordPath)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for line := range strings.Lines(string(data)) {
		if f := strings.Split(strings.TrimSuffix(line, "\n"), "\t"); len(f) == 6 {
			counts[strings.Join([]string{f[0], f[1], f[4], f[5]}, "\t")]++
		}
	}
	var out strings.Builder
	for _, key := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(&out, "%s\t%d\n", key, counts[key])
	}
	return os.WriteFile(countsPath, []byte(out.String()), 0o644)
}

func seed(s string) int {
	sum := sha256.Sum256([]byte(s))
	return int(binary.BigEndian.Uint32(sum[:4]))
}
