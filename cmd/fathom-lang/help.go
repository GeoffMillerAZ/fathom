package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// verbSummaries says which question each verb answers. A registered verb with no entry lists with its name only.
var verbSummaries = map[string]string{
	"affected":               "which files may a change to these paths reach",
	"agent-config":           "what do the agent instruction files name",
	"align":                  "which symbols did each side of a merge change",
	"annotate":               "which symbol holds each search hit",
	"at":                     "what encloses this line",
	"bisect":                 "at which step did a predicate flip",
	"boundaries":             "which imports break the rules",
	"callfit":                "which calls no longer fit after a change",
	"callkeys":               "which keys do calls to known functions name",
	"capabilities":           "what can this build read",
	"catalog":                "how are provider catalogs imported and compared",
	"check":                  "does each file parse cleanly",
	"cite":                   "does the tree support this claim",
	"closure":                "what does this depend on, or what depends on it",
	"commands":               "which commands does the repository run",
	"contract":               "what does a catalog state about a type",
	"cycles":                 "which files depend on each other in a circle",
	"delta":                  "what changed between two versions of a file",
	"deps":                   "what does each file depend on directly",
	"dialects":               "which dialects are known",
	"dossier":                "what do the main reports say about this tree",
	"envjoin":                "which environment variables are read and set",
	"extract":                "what symbols and references are in these files",
	"facts":                  "what policy input does this tree give",
	"find":                   "where is a name in the tree",
	"gitlab":                 "what does a GitLab CI pipeline say",
	"ignored":                "are these paths ignored",
	"interface":              "what does a module take and give",
	"inventory":              "what external inputs and pins are declared",
	"keys":                   "which fact keys exist",
	"licences":               "which licences are stated",
	"links":                  "which files refer to which",
	"lockfile":               "what does a lockfile pin",
	"mentions":               "which symbols do the docs name",
	"mutants":                "which small edits could a test catch",
	"needs":                  "what does a consumer need from a provider",
	"occurrences":            "every written use of a name",
	"outline":                "what is in this file",
	"owners":                 "who owns these paths",
	"pack":                   "what code should be read for this line or diff",
	"pathfilters":            "do workflow path filters miss a dependency",
	"paths":                  "how does A reach B",
	"prepare-package-record": "which package record can needs use",
	"receipt":                "did a change stay inside what was declared",
	"resolve":                "where is this symbol now",
	"resources":              "which infrastructure resources are declared",
	"review":                 "what changed between two trees and what to check",
	"rollup":                 "how do the parts of a repository depend on each other",
	"roles":                  "what role does each file have",
	"rows":                   "how to load the rows into SQL",
	"sbom":                   "what goes in a software bill of materials",
	"schema":                 "what shape is each output",
	"segment":                "where can each file be split",
	"serve":                  "can one process answer many requests",
	"splice":                 "can two edits to a file merge by symbol",
	"stoppers":               "which unread files keep an answer incomplete",
	"tasks":                  "which tasks does the repository declare",
	"treedelta":              "what differs between two trees",
	"unused-exports":         "which exports does no file import",
	"version":                "which library version is this",
	"window":                 "which lines around this one make a unit",
}

// shortHelp is one line for each verb.
func shortHelp() string {
	names := maps.Clone(verbSummaries)
	for name := range verbs {
		names[name] = verbSummaries[name]
	}
	var b strings.Builder
	b.WriteString("usage: fathom-lang VERB [flags] [args]\n\n")
	for _, name := range slices.Sorted(maps.Keys(names)) {
		b.WriteString(strings.TrimRight(fmt.Sprintf("  %-22s  %s", name, names[name]), " ") + "\n")
	}
	b.WriteString("\nfathom-lang help VERB prints one verb. fathom-lang help -all prints everything.")
	return b.String()
}

// withOverride matches a paragraph about a flag of a verb other than the one above it.
var withOverride = regexp.MustCompile(`^With [^()]*\(provisional\) ([a-z-]+) `)

// paragraphVerb returns the verb whose paragraph starts at line, or "". A line of prose may start with a verb's
// name, so a bare name starts one only after a sentence has ended.
func paragraphVerb(prev, line string) []string {
	if m := withOverride.FindStringSubmatch(line); m != nil && verbSummaries[m[1]] != "" {
		return []string{m[1]}
	}
	if rest, ok := strings.CutPrefix(line, "fathom-lang "); ok {
		// "fathom-lang closure, cycles and paths (provisional) ..." is the paragraph of all three.
		head, _, _ := strings.Cut(rest, " (")
		var out []string
		for _, w := range strings.FieldsFunc(head, func(r rune) bool { return r == ' ' || r == ',' }) {
			if verbSummaries[w] != "" {
				out = append(out, w)
			} else if w != "and" {
				break
			}
		}
		return out
	}
	first, _, _ := strings.Cut(line, " ")
	if verbSummaries[first] != "" && (prev == "" || strings.HasSuffix(prev, ".")) {
		return []string{first}
	}
	return nil
}

// verbHelp is the usage lines and the paragraphs of one verb, or "" for a name that is no verb.
func verbHelp(name string) string {
	if v, ok := verbs[name]; ok {
		if v.Provisional {
			return v.Usage + "\nfathom-lang " + v.Name + " (provisional: its output may change in a minor release)"
		}
		return v.Usage
	}
	if name == "version" {
		return "  fathom-lang version\n  fathom-lang --version"
	}
	synopsis, prose, _ := strings.Cut(usage, "\n\n")
	var out []string
	in := false
	for _, line := range strings.Split(synopsis, "\n") {
		if strings.HasPrefix(line, "  fathom-lang ") {
			in = strings.HasPrefix(line+" ", "  fathom-lang "+name+" ")
		}
		if in {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return ""
	}
	prev := ""
	in = false
	for _, line := range strings.Split(prose, "\n") {
		if starts := paragraphVerb(prev, line); len(starts) > 0 {
			if in = slices.Contains(starts, name); in {
				out = append(out, "")
			}
		} else if line == "" {
			in = false
		}
		if in {
			out = append(out, line)
		}
		prev = line
	}
	return strings.Join(out, "\n")
}

// unknownCommand is short on purpose: the name is cut so that the whole message stays small.
func unknownCommand(name string) string {
	if len(name) > 80 {
		name = name[:80]
	}
	return fmt.Sprintf("fathom-lang: unknown command %q\nrun fathom-lang help for the verbs", name)
}

// cmdLangHelp is help, help -all and help VERB.
func cmdLangHelp(args []string, out, errw io.Writer) int {
	switch {
	case len(args) == 0:
		fmt.Fprintln(out, shortHelp())
	case args[0] == "-all" || args[0] == "--all":
		fmt.Fprintln(out, usageText())
	default:
		text := verbHelp(args[0])
		if text == "" {
			fmt.Fprintln(errw, unknownCommand(args[0]))
			return 2
		}
		fmt.Fprintln(out, text)
	}
	return 0
}

// printVersion prints the library version. A build that has no released version says so.
func printVersion(out io.Writer) int {
	v := buildVersion()
	if v == "" {
		v = "unknown: this build has no released version"
	}
	fmt.Fprintln(out, v)
	return 0
}

// publicRead is the public text of a failed read of a named file. A folder says what to do instead.
func publicRead(rootAbs string, err error) string {
	text := lang.PublicReadError(rootAbs, err).Error()
	if errors.Is(err, syscall.EISDIR) {
		text += "; name files, or use find, links or closure with -root"
	}
	return text
}
