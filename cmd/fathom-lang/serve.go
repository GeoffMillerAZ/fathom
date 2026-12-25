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
	"strings"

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
	Usage:       "  fathom-lang serve [-root DIR] [-mcp]",
	Run:         cmdServe,
	Schemas:     []string{"serve"},
	Provisional: true,
})

// cmdServe answers JSON-RPC requests on standard input over one tree (supervise.ServeStdio). Each method runs the
// verb of its name with -root set to the tree, so its output is the bytes the command prints. With -mcp the session
// speaks MCP instead (supervise.ServeMCP) over the same methods.
func cmdServe(ctx context.Context, args []string, in io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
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
	verbRuns := map[string]func(context.Context, []string, io.Writer) error{
		"at":      cmdAt,
		"closure": cmdClosure,
		"find":    cmdFind,
		"outline": cmdOutline,
		"window": func(ctx context.Context, args []string, out io.Writer) error {
			return cmdWindow(ctx, args, strings.NewReader(""), out)
		},
	}
	methods := map[string]supervise.ServeMethod{}
	for name, run := range verbRuns {
		methods[name] = func(ctx context.Context, args []string) (supervise.ServeAnswer, error) {
			tree := supervise.OverlayTree(ctx)
			if tree == nil {
				tree = repo.FS()
			} else if name == "closure" {
				// closure reads the directory, not a tree it can be handed.
				return supervise.ServeAnswer{}, &supervise.ServeRefusal{Reason: overlayUnsupported}
			}
			if err := confineArgs(tree, name, args); err != nil {
				return supervise.ServeAnswer{}, err
			}
			var buf bytes.Buffer
			err := run(ctx, append([]string{"-root", *root}, args...), &buf)
			answer := redactSecrets(buf.Bytes())
			var usage usageError
			switch {
			case errors.Is(err, flag.ErrHelp) || errors.As(err, &usage):
				return supervise.ServeAnswer{}, err
			case errors.Is(err, errUnreadable):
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
		if p == "" {
			continue
		}
		if !filepath.IsLocal(p) {
			return &supervise.ServeRefusal{Reason: "outside_tree"}
		}
		if _, err := fs.Stat(tree, filepath.ToSlash(filepath.Clean(p))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return &supervise.ServeRefusal{Reason: "outside_tree"}
		}
	}
	return nil
}
