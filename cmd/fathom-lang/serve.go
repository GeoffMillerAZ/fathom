package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"flag"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

// agentTools is the tool table describe returns, a copy of examples/lang/agenttools/tools.json.
//
//go:embed agenttools.json
var agentTools []byte

// verbFailed is the typed reason of a verb that exited 1. Its error text is not sent: it may name a local path.
const verbFailed = "verb_failed"

// overlayUnsupported is the typed reason of a method that cannot answer over an overlay.
const overlayUnsupported = "overlay-unsupported"

var _ = registerVerb(verbRecord{
	Name:        "serve",
	Usage:       "  fathom-lang serve [-root DIR] [-result-cache DIR] [-mcp]",
	Run:         cmdServe,
	Schemas:     []string{"serve"},
	Provisional: true,
})

// cmdServe answers JSON-RPC requests on standard input over one tree (supervise.ServeStdio). Each method runs the
// verb of its name with -root set to the tree, so its output is the bytes the command prints. With -mcp the session
// speaks MCP instead (supervise.ServeMCP) over the same methods.
func cmdServe(ctx context.Context, args []string, in io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	cache := treeCacheFlag(flags)
	root := flags.String("root", ".", "directory to serve")
	mcp := flags.Bool("mcp", false, "speak MCP over standard input and output")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("serve takes no arguments")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	ctx, err = cache(ctx)
	if err != nil {
		return err
	}
	verbRuns := map[string]func(context.Context, []string, io.Writer) error{
		"at":      cmdAt,
		"closure": cmdClosure,
		"find":    cmdFind,
		"outline": cmdOutline,
		"window": func(ctx context.Context, args []string, out io.Writer) error {
			return cmdWindow(ctx, args, strings.NewReader(""), out)
		},
	}
	// These take only the flags confineFlags names.
	verbRuns["boundaries"] = func(ctx context.Context, args []string, out io.Writer) error {
		return cmdBoundaries(ctx, args, out, io.Discard)
	}
	verbRuns["deps"] = cmdDeps
	verbRuns["extract"] = func(ctx context.Context, args []string, out io.Writer) error {
		// An empty reader: the supervised child is fed by its parent, never by the request stream.
		return cmdExtract(ctx, args, strings.NewReader(""), out)
	}
	verbRuns["mentions"] = func(ctx context.Context, args []string, out io.Writer) error {
		return cmdMentions(ctx, args, strings.NewReader(""), out, io.Discard)
	}
	methods := map[string]supervise.ServeMethod{}
	for name, run := range verbRuns {
		methods[name] = func(ctx context.Context, args []string) (supervise.ServeAnswer, error) {
			tree := supervise.OverlayTree(ctx)
			if tree == nil {
				tree = repo.FS()
			} else if !slices.Contains([]string{"at", "find", "outline", "window"}, name) {
				// The others read the directory, not a tree they can be handed.
				return supervise.ServeAnswer{}, &supervise.ServeRefusal{Reason: overlayUnsupported}
			}
			var err error
			if _, strict := servedFlags[name]; strict {
				args, err = confineFlags(tree, *root, name, args)
			} else {
				err = confineArgs(tree, name, args)
			}
			if err != nil {
				return supervise.ServeAnswer{}, err
			}
			var buf bytes.Buffer
			// An overlay must leave no trace in the disk cache.
			if supervise.OverlayTree(ctx) != nil {
				ctx = lang.WithResultCache(ctx, nil)
			}
			err = run(ctx, append([]string{"-root", *root}, args...), &buf)
			answer := redactSecrets(buf.Bytes())
			var usage usageError
			switch {
			case errors.Is(err, flag.ErrHelp) || errors.As(err, &usage):
				return supervise.ServeAnswer{}, err
			case errors.Is(err, errUnreadable) || errors.Is(err, errBoundaryFindings):
				return supervise.ServeAnswer{Exit: 1, Output: answer}, nil
			case err != nil:
				return supervise.ServeAnswer{Exit: 1, Output: answer, Error: verbFailed}, nil
			}
			return supervise.ServeAnswer{Output: answer}, nil
		}
	}
	// The root's own FS keeps an overlay's reads of unchanged files inside the tree.
	options := supervise.ServeOptions{Tree: repo.FS(), Tools: agentTools, Methods: methods}
	if *mcp {
		return supervise.ServeMCP(ctx, in, out, options)
	}
	return supervise.ServeStdio(ctx, in, out, options)
}

// confineArgs refuses arguments that would read outside the served tree, whose digest would then not name what was
// read: a second -root, and for every verb but find a path that is absolute or leaves the tree, directly or through
// a symlink. -supervised-child would read the request stream.
func confineArgs(tree fs.FS, verb string, args []string) error {
	flagsEnded := false
	for _, a := range args {
		// A value-taking flag can consume "--". Never let a request choose a
		// directory, even if this scan and the flag parser disagree on position.
		if name, _, _ := strings.Cut(a, "="); name == "-result-cache" || name == "--result-cache" || name == "-module-memory" || name == "--module-memory" {
			return &supervise.ServeRefusal{Reason: "flag_not_served"}
		}
		if !flagsEnded && a == "--" {
			flagsEnded = true
			continue
		}
		if !flagsEnded && strings.HasPrefix(a, "-") {
			switch name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "="); name {
			case "root", "supervised-child":
				return &supervise.ServeRefusal{Reason: "flag_not_served"}
			}
			continue
		}
		if verb == "find" {
			continue
		}
		p := a
		if verb == "closure" {
			p, _, _ = strings.Cut(p, "#")
		} else if i := strings.LastIndex(p, ":"); i >= 0 && verb != "outline" {
			p = p[:i]
		}
		if err := confinePath(tree, p); err != nil {
			return err
		}
	}
	return nil
}

// confinePath refuses a path that is absolute or leaves the tree, directly or through a symlink.
func confinePath(tree fs.FS, p string) error {
	if p == "" {
		return nil
	}
	if !filepath.IsLocal(p) {
		return &supervise.ServeRefusal{Reason: "outside_tree"}
	}
	if _, err := fs.Stat(tree, filepath.ToSlash(filepath.Clean(p))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return &supervise.ServeRefusal{Reason: "outside_tree"}
	}
	return nil
}

type servedFlag int

const (
	switchFlag servedFlag = iota // takes no value
	valueFlag                    // takes a value that names no path
	treeFlag                     // takes a directory the verb opens under -root
	fileFlag                     // takes a file the verb opens from the working directory
)

// servedFlags are the only flags these methods accept. A flag that writes, reads another place or reads the request
// stream is not named.
var servedFlags = map[string]map[string]servedFlag{
	"boundaries": {"rules": fileFlag, "sarif": switchFlag, "strict": switchFlag, "trust-unmeasured": valueFlag},
	"deps": {"any-build": switchFlag, "build-context": treeFlag, "dialect": valueFlag, "export": switchFlag,
		"rows": switchFlag, "trust-unmeasured": valueFlag},
	"extract": {"deadline": valueFlag, "in-process": switchFlag, "max-memory": valueFlag, "rows": switchFlag,
		"walk": switchFlag},
	"mentions": {"deadline": valueFlag, "include-ignored": switchFlag, "max-bytes": valueFlag,
		"max-entries": valueFlag, "max-files": valueFlag},
}

// confineFlags reads args as the flag package will, so a value is never taken for "--" or a path for a flag. It
// refuses a flag servedFlags does not name and every path outside the tree. A file flag's value is returned under
// root.
func confineFlags(tree fs.FS, root, verb string, args []string) ([]string, error) {
	out := slices.Clone(args)
	i := 0
	for ; i < len(out); i++ {
		if out[i] == "--" {
			i++
			break
		}
		if len(out[i]) < 2 || out[i][0] != '-' {
			break
		}
		name, value, joined := strings.Cut(strings.TrimPrefix(out[i][1:], "-"), "=")
		kind, ok := servedFlags[verb][name]
		if !ok {
			return nil, &supervise.ServeRefusal{Reason: "flag_not_served"}
		}
		if kind == switchFlag {
			continue
		}
		if !joined {
			if i+1 == len(out) {
				break // the verb reports the missing value
			}
			i++
			value = out[i]
		}
		if kind == valueFlag {
			continue
		}
		if err := confinePath(tree, value); err != nil {
			return nil, err
		}
		if kind == fileFlag && value != "" {
			value = filepath.Join(root, value)
			if joined {
				value = "-" + name + "=" + value
			}
			out[i] = value
		}
	}
	for _, p := range out[min(i, len(out)):] {
		if err := confinePath(tree, p); err != nil {
			return nil, err
		}
	}
	return out, nil
}
