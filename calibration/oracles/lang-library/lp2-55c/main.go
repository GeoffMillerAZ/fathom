// Command lp2-55c compares what fathom-lang reads from a Dockerfile's downloads
// with BuildKit's parser (ADD) and the mvdan.cc/sh parser (RUN).
//
//	go run . -bin FATHOM_LANG -corpus DIR          grades the subjects under DIR
//	go run . -bin FATHOM_LANG -fixtures DIR -write  records DIR/native.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/dfgitutil"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	dockershell "github.com/moby/buildkit/frontend/dockerfile/shell"
	"mvdan.cc/sh/v3/syntax"
)

type add struct {
	Line      int    `json:"line"`
	Kind      string `json:"kind"`
	Integrity string `json:"integrity"`
}

type download struct {
	Line         int    `json:"line"`
	Piped        string `json:"piped_to_shell"`
	Verification string `json:"verification"`
	start, end   int    // lines of the instruction
}

type file struct {
	Adds      []add      `json:"adds"`
	Downloads []download `json:"downloads"`
	unreadRun int
}

var (
	selection = regexp.MustCompile(`(?i)^(?:(?:docker|container)file(?:\.[^/]*)?|[^/]+\.(?:docker|container)file)$`)
	hex40     = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	runPrefix = regexp.MustCompile(`^\s*(?i:run)(?:\s|\\\n)+(?:--\S+(?:\s|\\\n)+)*`)
	shells    = []string{"sh", "bash", "dash", "ash", "zsh", "ksh"}
	wrappers  = []string{"sudo", "env", "exec", "nohup", "time", "nice", "command", "xargs", "timeout", "gosu", "su-exec"}
	sums      = []string{"sha1sum", "sha224sum", "sha256sum", "sha384sum", "sha512sum", "md5sum", "b2sum", "shasum", "sha256", "sha512", "gpgv"}
)

// unquote removes quotes as BuildKit's word lexer does, keeping variables.
func unquote(word string, escape rune) string {
	lex := dockershell.NewLex(escape)
	lex.SkipUnsetEnv = true
	out, _, err := lex.ProcessWord(word, dockershell.EnvsFromSlice(nil))
	if err != nil {
		return word
	}
	return out
}

func addClass(source, checksum string) (add, bool) {
	ref, isGit, err := dfgitutil.ParseGitRef(source)
	git := err == nil && isGit && !ref.IndistinguishableFromLocal
	if !git && !strings.HasPrefix(source, "http://") && !strings.HasPrefix(source, "https://") {
		return add{}, false
	}
	out := add{Kind: "http", Integrity: "none"}
	pin, name := "", ""
	if git {
		out.Kind, pin, name = "git", ref.Checksum, ref.Ref
	}
	switch {
	case strings.Contains(checksum, "$"), checksum == "" && strings.Contains(pin, "$"):
		out.Integrity = "expression"
	case checksum != "":
		out.Integrity = "checksum"
	case hex40.MatchString(pin), pin == "" && hex40.MatchString(name):
		out.Integrity = "commit"
	case pin != "":
		out.Integrity = "checksum"
	case strings.Contains(name, "$"):
		out.Integrity = "expression"
	}
	return out, true
}

// valued lists the options of each wrapper whose value is the next word, from
// their manuals. A short letter also ends a cluster: -Eu root.
var valued = map[string]string{
	"sudo":    "-u -g -p -C -h -D -r -t -T -R -U --user --group --prompt --close-from --host --chdir --role --type --command-timeout --chroot --other-user",
	"env":     "-u -C --unset --chdir",
	"exec":    "-a",
	"time":    "-f -o --format --output",
	"nice":    "-n --adjustment",
	"xargs":   "-a -d -E -I -L -n -P -s --arg-file --delimiter --max-args --max-procs --max-chars",
	"timeout": "-s -k --signal --kill-after",
}

func takesValue(wrapper, option string) bool {
	list := strings.Fields(valued[wrapper])
	if strings.HasPrefix(option, "--") {
		return slices.Contains(list, option)
	}
	// The first letter that takes a value takes the rest of the cluster.
	for i := 1; i < len(option); i++ {
		if slices.Contains(list, "-"+option[i:i+1]) {
			return i == len(option)-1
		}
	}
	return false
}

// words is a command's name and arguments through the known wrappers.
func words(args []string) []string {
	for len(args) > 1 && slices.Contains(wrappers, path.Base(args[0])) {
		name := path.Base(args[0])
		if name == "command" && (args[1] == "-v" || args[1] == "-V") {
			return nil
		}
		args = args[1:]
		for len(args) > 0 && (strings.HasPrefix(args[0], "-") || strings.Contains(args[0], "=")) {
			skip := 1
			if takesValue(name, args[0]) {
				skip = 2
			}
			args = args[min(skip, len(args)):]
		}
		if (name == "timeout" || name == "gosu" || name == "su-exec") && len(args) > 0 {
			args = args[1:]
		}
	}
	return args
}

// text is a word with its quotes removed. An expansion keeps a "$".
func text(word *syntax.Word) string {
	var out strings.Builder
	var parts func([]syntax.WordPart)
	parts = func(list []syntax.WordPart) {
		for _, p := range list {
			switch p := p.(type) {
			case *syntax.Lit:
				out.WriteString(strings.ReplaceAll(p.Value, `\`, ""))
			case *syntax.SglQuoted:
				out.WriteString(p.Value)
			case *syntax.DblQuoted:
				parts(p.Parts)
			default:
				out.WriteString("$")
			}
		}
	}
	parts(word.Parts)
	return out.String()
}

func callWords(call *syntax.CallExpr) []string {
	var args []string
	for _, a := range call.Args {
		args = append(args, text(a))
	}
	return words(args)
}

func calls(node syntax.Node) (out [][]string) {
	syntax.Walk(node, func(n syntax.Node) bool {
		if c, ok := n.(*syntax.CallExpr); ok {
			if w := callWords(c); len(w) > 0 {
				out = append(out, w)
			}
		}
		return true
	})
	return out
}

func readsStdin(w []string) bool {
	if !slices.Contains(shells, path.Base(w[0])) {
		return false
	}
	for _, a := range w[1:] {
		if a == "-" || strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "s") {
			return true
		}
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "c") || !strings.HasPrefix(a, "-") {
			return false
		}
	}
	return true
}

func verifies(w []string) bool {
	has := func(flags ...string) bool {
		return slices.ContainsFunc(w[1:], func(a string) bool { return slices.Contains(flags, a) })
	}
	switch name := path.Base(w[0]); name {
	case "gpg":
		return has("--verify", "--verify-files")
	case "cosign":
		return slices.ContainsFunc(w[1:], func(a string) bool { return strings.HasPrefix(a, "verify") })
	case "minisign":
		return has("-V", "-Vm")
	case "rpm":
		return has("-K", "--checksig")
	case "openssl":
		return has("dgst")
	default:
		return slices.Contains(sums, name)
	}
}

// script reads one shell text whose first byte is on the given line.
func script(src string, line int, shellHeredoc *bool) (found []download, verified bool, err error) {
	tree, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(src), "")
	if err != nil {
		return nil, false, err
	}
	piped := map[*syntax.CallExpr]bool{}
	syntax.Walk(tree, func(n syntax.Node) bool {
		if b, ok := n.(*syntax.BinaryCmd); ok && (b.Op == syntax.Pipe || b.Op == syntax.PipeAll) {
			if slices.ContainsFunc(calls(b.Y), readsStdin) {
				syntax.Walk(b.X, func(x syntax.Node) bool {
					if c, ok := x.(*syntax.CallExpr); ok {
						piped[c] = true
					}
					return true
				})
			}
		}
		if s, ok := n.(*syntax.Stmt); ok {
			if c, ok := s.Cmd.(*syntax.CallExpr); ok {
				w := callWords(c)
				// A heredoc fed to a shell is a script.
				for _, r := range s.Redirs {
					if r.Hdoc != nil && len(w) > 0 && slices.Contains(shells, path.Base(w[0])) {
						var body strings.Builder
						syntax.NewPrinter().Print(&body, r.Hdoc)
						inner, v, err := script(body.String(), line+int(r.Hdoc.Pos().Line())-1, shellHeredoc)
						if err == nil {
							found, verified = append(found, inner...), verified || v
						}
					}
				}
			}
		}
		return true
	})
	syntax.Walk(tree, func(n syntax.Node) bool {
		c, ok := n.(*syntax.CallExpr)
		if !ok {
			return true
		}
		w := callWords(c)
		if len(w) == 0 {
			return true
		}
		verified = verified || verifies(w)
		if name := path.Base(w[0]); name == "curl" || name == "wget" {
			d := download{Line: line + int(c.Args[0].Pos().Line()) - 1, Piped: "no"}
			for _, a := range c.Args {
				if strings.HasSuffix(text(a), name) {
					d.Line = line + int(a.Pos().Line()) - 1
					break
				}
			}
			if piped[c] {
				d.Piped = "yes"
			}
			found = append(found, d)
		}
		return true
	})
	return found, verified, nil
}

func read(src []byte) (file, error) {
	var out file
	parsed, err := parser.Parse(strings.NewReader(string(src)))
	if err != nil {
		return out, err
	}
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	posix := true
	for _, node := range parsed.AST.Children {
		instruction, err := instructions.ParseInstruction(node)
		if err != nil {
			return out, err
		}
		switch c := instruction.(type) {
		case *instructions.ShellCommand:
			posix = len(c.Shell) > 0 && slices.Contains(shells, path.Base(c.Shell[0]))
		case *instructions.AddCommand:
			for _, source := range c.SourcePaths {
				if a, ok := addClass(unquote(source, parsed.EscapeToken), unquote(c.Checksum, parsed.EscapeToken)); ok {
					a.Line = node.StartLine
					out.Adds = append(out.Adds, a)
				}
			}
		case *instructions.RunCommand:
			if !posix {
				continue
			}
			found, verified, err := run(c, node, lines, parsed.EscapeToken)
			if err != nil {
				out.unreadRun++
				continue
			}
			for _, d := range found {
				d.start, d.end = node.StartLine, node.EndLine
				d.Verification = "absent"
				if verified {
					d.Verification = "present"
				}
				out.Downloads = append(out.Downloads, d)
			}
		}
	}
	slices.SortStableFunc(out.Downloads, func(a, b download) int { return a.Line - b.Line })
	return out, nil
}

func run(c *instructions.RunCommand, node *parser.Node, lines []string, escape rune) (found []download, verified bool, err error) {
	if !c.PrependShell {
		w := words(c.CmdLine)
		if len(w) > 0 && (path.Base(w[0]) == "curl" || path.Base(w[0]) == "wget") {
			found = []download{{Line: node.StartLine, Piped: "no"}}
		}
		return found, false, nil
	}
	// The instruction's own lines, so the shell parser keeps line numbers: a
	// comment or blank line inside a continuation becomes a bare continuation.
	var own []string
	continued := true
	end := node.StartLine - 1
	for ; end < len(lines) && continued; end++ {
		line := strings.TrimRight(lines[end], " \t")
		if t := strings.TrimSpace(line); end >= node.StartLine && (t == "" || strings.HasPrefix(t, "#")) {
			own = append(own, `\`)
			continue
		}
		if continued = strings.HasSuffix(line, string(escape)); continued {
			line = strings.TrimSuffix(line, string(escape)) + `\`
		}
		own = append(own, line)
	}
	command := strings.Join(own, "\n")
	prefix := runPrefix.FindString(command)
	command = strings.Repeat("\n", strings.Count(prefix, "\n")) + command[len(prefix):]
	if len(c.Files) > 0 {
		bare := true
		for _, word := range strings.Fields(c.CmdLine[0]) {
			bare = bare && strings.HasPrefix(word, "<<")
		}
		if bare {
			at := end + 1
			for _, f := range c.Files {
				first, _, _ := strings.Cut(f.Data, "\n")
				if !strings.HasPrefix(first, "#!") || slices.ContainsFunc(shells, func(s string) bool { return strings.HasSuffix(strings.TrimSpace(first), s) }) {
					d, v, err := script(f.Data, at, nil)
					if err != nil {
						return nil, false, err
					}
					found, verified = append(found, d...), verified || v
				}
				at += strings.Count(f.Data, "\n") + 1
			}
			return found, verified, nil
		}
		for _, f := range c.Files {
			command += "\n" + f.Data + f.Name
		}
	}
	return script(command, node.StartLine, nil)
}

// ours reads the same file through fathom-lang extract.
func ours(bin, name string) (file, map[int]bool, bool) {
	raw, err := exec.Command(bin, "extract", name).Output()
	if err != nil {
		log.Fatal(err)
	}
	var doc struct {
		Files []struct {
			Result struct {
				Dialect string
				Facts   []struct {
					Key, Value string
					Line       int
				}
				Unresolved []struct {
					Edge string
					Line int
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		log.Fatal(err)
	}
	var out file
	if doc.Files[0].Result.Dialect != "dockerfile" {
		return out, nil, false
	}
	adds, downloads := map[int]*add{}, map[int]*download{}
	var addIDs, downloadIDs []int
	for _, f := range doc.Files[0].Result.Facts {
		parts := strings.Split(f.Key, ".")
		if len(parts) != 4 || parts[1] != "add" && parts[1] != "download" {
			continue
		}
		id, _ := strconv.Atoi(parts[2])
		if parts[1] == "add" {
			if adds[id] == nil {
				adds[id], addIDs = &add{Line: f.Line}, append(addIDs, id)
			}
			if parts[3] == "kind" {
				adds[id].Kind = f.Value
			} else {
				adds[id].Integrity = f.Value
			}
			continue
		}
		if downloads[id] == nil {
			downloads[id], downloadIDs = &download{Line: f.Line}, append(downloadIDs, id)
		}
		if parts[3] == "verification" {
			downloads[id].Verification = f.Value
		} else {
			downloads[id].Piped = f.Value
		}
	}
	slices.Sort(addIDs)
	slices.Sort(downloadIDs)
	for _, id := range addIDs {
		out.Adds = append(out.Adds, *adds[id])
	}
	for _, id := range downloadIDs {
		out.Downloads = append(out.Downloads, *downloads[id])
	}
	unknown := map[int]bool{}
	for _, u := range doc.Files[0].Result.Unresolved {
		if u.Edge == "docker.run" {
			unknown[u.Line] = true
		}
	}
	return out, unknown, true
}

func tracked(root string) (out []string) {
	raw, err := exec.Command("git", "-C", root, "ls-files", "-s", "-z").Output()
	if err != nil {
		log.Fatal(err)
	}
	for _, record := range strings.Split(string(raw), "\x00") {
		meta, name, ok := strings.Cut(record, "\t")
		if ok && strings.HasPrefix(meta, "100") && selection.MatchString(path.Base(name)) {
			out = append(out, name)
		}
	}
	return out
}

func main() {
	bin := flag.String("bin", "", "fathom-lang binary")
	corpus := flag.String("corpus", "", "directory of pinned checkouts, one per subject")
	fixtures := flag.String("fixtures", "", "fixture directory")
	write := flag.Bool("write", false, "record the fixtures' native.json")
	verbose := flag.Bool("v", false, "print each difference")
	flag.Parse()
	if *write {
		native := map[string]file{}
		err := filepath.WalkDir(*fixtures, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !selection.MatchString(d.Name()) {
				return err
			}
			src, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			f, err := read(src)
			native[d.Name()] = f
			return err
		})
		if err != nil {
			log.Fatal(err)
		}
		raw, err := json.MarshalIndent(native, "", "  ")
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*fixtures, "native.json"), append(raw, '\n'), 0o644); err != nil {
			log.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []struct{ Subject, Revision string }
	if err := json.Unmarshal(raw, &subjects); err != nil {
		log.Fatal(err)
	}
	total := map[string]int{}
	for _, s := range subjects {
		root := filepath.Join(*corpus, s.Subject)
		rev, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		if err != nil || strings.TrimSpace(string(rev)) != s.Revision {
			log.Fatalf("%s is not at its pin", s.Subject)
		}
		n := map[string]int{}
		for _, name := range tracked(root) {
			full := filepath.Join(root, name)
			src, err := os.ReadFile(full)
			if err != nil {
				log.Fatal(err)
			}
			n["files"]++
			native, err := read(src)
			if err != nil {
				n["native-refused-files"]++
				continue
			}
			got, unknown, classified := ours(*bin, full)
			if !classified {
				n["unclassified-files"]++
				n["unclassified-adds"] += len(native.Adds)
				n["unclassified-downloads"] += len(native.Downloads)
				continue
			}
			say := func(format string, args ...any) {
				if *verbose {
					fmt.Printf("%s/%s: "+format+"\n", append([]any{s.Subject, name}, args...)...)
				}
			}
			n["native-unread-run"] += native.unreadRun
			n["adds"] += len(native.Adds)
			for _, a := range native.Adds {
				// An unknown kind is compared on the integrity class alone.
				for i, o := range got.Adds {
					if o.Kind == "unknown" && o.Line == a.Line && o.Integrity == a.Integrity {
						got.Adds[i].Kind = a.Kind
						n["adds-kind-unknown"]++
						break
					}
				}
				if a.Integrity == "checksum" || a.Integrity == "commit" {
					n["adds-pinned"]++
				}
				if i := slices.Index(got.Adds, a); i >= 0 {
					got.Adds = slices.Delete(got.Adds, i, i+1)
					n["adds-agree"]++
				} else {
					n["adds-differ"]++
					say("add %+v not read, ours %+v", a, got.Adds)
				}
			}
			for _, a := range got.Adds {
				n["adds-extra"]++
				say("extra add %+v", a)
			}
			for _, d := range native.Downloads {
				n["downloads"]++
				if d.Piped == "yes" {
					n["downloads-piped"]++
				}
				i := slices.IndexFunc(got.Downloads, func(o download) bool { return o.Line == d.Line })
				if i < 0 {
					n["missed"]++
					explained := false
					for line := range unknown {
						explained = explained || line >= d.start && line <= d.end
					}
					if !explained {
						n["missed-without-unknown"]++
						say("missed line %d", d.Line)
					}
					continue
				}
				o := got.Downloads[i]
				got.Downloads = slices.Delete(got.Downloads, i, i+1)
				n["found"]++
				if o.Piped != d.Piped {
					n["piped-"+o.Piped+"-native-"+d.Piped]++
					say("line %d piped %s native %s", d.Line, o.Piped, d.Piped)
				}
				if o.Verification != d.Verification {
					n["verification-"+o.Verification+"-native-"+d.Verification]++
					say("line %d verification %s native %s", d.Line, o.Verification, d.Verification)
				}
			}
			for _, o := range got.Downloads {
				n["not-native"]++
				say("not native line %d", o.Line)
			}
		}
		line, _ := json.Marshal(n)
		fmt.Printf("%s %s\n", s.Subject, line)
		for k, v := range n {
			total[k] += v
		}
	}
	line, _ := json.Marshal(total)
	fmt.Printf("total %s\n", line)
}
