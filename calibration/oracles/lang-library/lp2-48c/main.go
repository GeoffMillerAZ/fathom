// Command lp2-48c compares the env and with slots fathom-lang reads against the
// entries GitHub's workflow parser reads (entries.mjs), with each value classed
// by actionlint's expression parser.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/rhysd/actionlint"
)

type nativeSlot struct {
	Entity string `json:"entity"`
	Slot   string `json:"slot"`
	Source string `json:"source,omitempty"`
	Class  string `json:"class"`
}

type nativeFile struct {
	Root     string       `json:"root"`
	Path     string       `json:"path"`
	Accepted bool         `json:"accepted"`
	Slots    []nativeSlot `json:"slots"`
}

// classify is the class of one written value by actionlint's parse of each of
// its expressions.
func classify(source string) string {
	if !strings.Contains(source, "${{") {
		return "literal"
	}
	secret, gap := false, false
	for {
		_, body, found := strings.Cut(source, "${{")
		if !found {
			break
		}
		lexer := actionlint.NewExprLexer(body)
		tree, err := actionlint.NewExprParser().Parse(lexer)
		if err != nil {
			return "unknown"
		}
		// A secrets or github variable is named only as the receiver of a
		// property or a literal index. Any other use reads all of it.
		named := map[actionlint.ExprNode]bool{}
		actionlint.VisitExprNode(tree, func(node, _ actionlint.ExprNode, entering bool) {
			if !entering {
				return
			}
			var receiver actionlint.ExprNode
			property := ""
			switch n := node.(type) {
			case *actionlint.ObjectDerefNode:
				receiver, property = n.Receiver, n.Property
			case *actionlint.IndexAccessNode:
				if s, ok := n.Index.(*actionlint.StringNode); ok {
					receiver, property = n.Operand, s.Value
				}
			case *actionlint.VariableNode:
				if (n.Name == "secrets" || n.Name == "github") && !named[n] {
					gap = true
				}
			}
			if v, ok := receiver.(*actionlint.VariableNode); ok {
				named[v] = true
				if v.Name == "secrets" || v.Name == "github" && strings.EqualFold(property, "token") {
					secret = true
				}
			}
		})
		source = body[lexer.Offset():]
	}
	switch {
	case gap:
		return "unknown"
	case secret:
		return "secret-reference"
	}
	return "expression"
}

func native(tools string, roots []string) []nativeFile {
	command := exec.Command("node", append([]string{"entries.mjs", tools}, roots...)...)
	command.Stderr = os.Stderr
	out, err := command.Output()
	if err != nil {
		log.Fatal(err)
	}
	var files []nativeFile
	if err := json.Unmarshal(out, &files); err != nil {
		log.Fatal(err)
	}
	for _, f := range files {
		for i := range f.Slots {
			f.Slots[i].Class = classify(f.Slots[i].Source)
			f.Slots[i].Source = ""
		}
	}
	return files
}

// record writes the fixtures' truth for TestGHASlotsAgreeWithNativeParsers. The
// entity of a workflow or action is its written name.
func record(tools, dir string) {
	name := regexp.MustCompile(`(?m)^name: *(.+)$`)
	truth := map[string][]nativeSlot{}
	for _, f := range native(tools, []string{dir}) {
		if !f.Accepted {
			log.Fatalf("%s: the parser rejects the fixture", f.Path)
		}
		src, err := os.ReadFile(filepath.Join(dir, f.Path))
		if err != nil {
			log.Fatal(err)
		}
		for i := range f.Slots {
			if f.Slots[i].Entity == "" {
				f.Slots[i].Entity = name.FindStringSubmatch(string(src))[1]
			}
		}
		truth[f.Path] = f.Slots
	}
	out, err := json.MarshalIndent(truth, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "native.json"), append(out, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
}

type extracted struct {
	Files []struct {
		Path   string
		Result *struct {
			Incomplete bool
			Skipped    string
			Facts      []struct{ Entity, Key, Value string }
			Unresolved []struct{ From, Edge, Reason string }
		}
	}
}

var actionOwner = regexp.MustCompile(`(^|/)action\.ya?ml$`)

func main() {
	log.SetFlags(0)
	tools := flag.String("tools", "", "directory holding node_modules")
	binary := flag.String("fathom-lang", "", "fathom-lang binary")
	checkouts := flag.String("checkouts", "", "directory of the pinned checkouts")
	recordDir := flag.String("record", "", "write native.json under this fixture tree and stop")
	verbose := flag.Bool("v", false, "print each difference")
	flag.Parse()
	if *recordDir != "" {
		record(*tools, *recordDir)
		return
	}
	var subjects []struct{ Subject string }
	raw, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(raw, &subjects); err != nil {
		log.Fatal(err)
	}
	fmt.Println("subject files rejected skipped skipped-entries incomplete entries secret literal expression unknown-native read-unknown absent disagree extra")
	for _, subject := range subjects {
		root := filepath.Join(*checkouts, subject.Subject)
		files := native(*tools, []string{root})
		args := []string{"extract", "-root", root, "-in-process"}
		for _, f := range files {
			args = append(args, f.Path)
		}
		out, err := exec.Command(*binary, args...).Output()
		var got extracted
		if jsonErr := json.Unmarshal(out, &got); jsonErr != nil {
			log.Fatal(err, jsonErr)
		}
		results := map[string]int{}
		for i, f := range got.Files {
			results[f.Path] = i
		}
		var rejected, incomplete, skipped, skippedEntries, entries, unknownRead, absent, disagree, extra int
		classes := map[string]int{}
		for _, f := range files {
			if !f.Accepted {
				rejected++
				continue
			}
			index, ok := results[f.Path]
			if !ok || got.Files[index].Result == nil {
				log.Fatalf("%s: not extracted", f.Path)
			}
			result := got.Files[index].Result
			// A skipped file says so as a whole and is not compared.
			if result.Skipped != "" {
				skipped++
				skippedEntries += len(f.Slots)
				continue
			}
			if result.Incomplete {
				incomplete++
			}
			// A workflow or action is one per file, so its name is not compared.
			owner := func(entity, slot string) string {
				if strings.HasPrefix(slot, "gha.workflow.") || actionOwner.MatchString(f.Path) {
					entity = ""
				}
				// A job of an unnamed workflow is owned as "<file>.<job>".
				entity = entity[strings.LastIndexByte(entity, '.')+1:]
				return entity + " " + slot
			}
			ours := map[string]string{}
			for _, fact := range result.Facts {
				slot, ok := strings.CutSuffix(fact.Key, ".value_class")
				if ok && (strings.HasPrefix(slot, "gha.workflow.env.") || strings.HasPrefix(slot, "gha.job.env.") || strings.HasPrefix(slot, "gha.step.")) {
					ours[owner(fact.Entity, slot)] = fact.Value
				}
			}
			unknown := map[string]bool{}
			for _, u := range result.Unresolved {
				unknown[owner(u.From, u.Edge)] = true
			}
			for _, n := range f.Slots {
				id := owner(n.Entity, n.Slot)
				entries++
				classes[n.Class]++
				class, read := ours[id]
				delete(ours, id)
				switch {
				case !read:
					// The map's unknown, or the whole file read incomplete.
					mapKey := id
					for _, field := range []string{".env.", ".with."} {
						if before, _, ok := strings.Cut(id, field); ok {
							mapKey = before + strings.TrimSuffix(field, ".")
							break
						}
					}
					if result.Incomplete || unknown[mapKey] {
						unknownRead++
						continue
					}
					absent++
					if *verbose {
						fmt.Println("  absent", f.Path, id)
					}
				case class == "unknown":
					unknownRead++
					if *verbose {
						fmt.Println("  unknown", f.Path, id, n.Class)
					}
				case class != n.Class:
					disagree++
					if *verbose {
						fmt.Println("  disagree", f.Path, id, class, n.Class)
					}
				}
			}
			extra += len(ours)
			if *verbose {
				keys := []string{}
				for id := range ours {
					keys = append(keys, id)
				}
				slices.Sort(keys)
				for _, id := range keys {
					fmt.Println("  extra", f.Path, id)
				}
			}
		}
		fmt.Println(subject.Subject, len(files), rejected, skipped, skippedEntries, incomplete, entries, classes["secret-reference"], classes["literal"],
			classes["expression"], classes["unknown"], unknownRead, absent, disagree, extra)
	}
}
