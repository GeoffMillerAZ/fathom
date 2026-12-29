package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const resolveUsage = `  fathom-lang resolve [-root DIR] [-expect FINGERPRINT] [-deadline D] [-max-memory SIZE] [-in-process] ADDRESS

resolve prints where the symbol of one address (PATH#KEY or PATH#KEY~DISAMBIGUATOR) is now, for Go, Python,
JavaScript, TypeScript, Java and Rust. Any other answer is a refusal with exit 1: not-found, ambiguous,
stale or unread. -expect takes the fingerprint an earlier resolve printed and refuses the symbol as stale
when it differs. It is compared for Go, Python, JavaScript and Java. For the other two the precondition
reads not-applied. JSX has no fingerprint, so an expected fingerprint on a JSX symbol reads unread.`

var _ = registerVerb(verbRecord{
	Name:        "resolve",
	Usage:       resolveUsage,
	Run:         cmdResolve,
	Schemas:     []string{"resolve"},
	Provisional: true,
})

type resolveReport struct {
	SchemaVersion int `json:"schema_version"`
	view.Resolution
}

// cmdResolve finds the current span of one symbol address. A refusal is printed and exits 1.
func cmdResolve(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("resolve", flag.ContinueOnError)
	root := flags.String("root", ".", "directory the address's path is relative to")
	expect := flags.String("expect", "", "the fingerprint the symbol must have")
	deadline := flags.Duration("deadline", lang.DefaultReadDeadline, "the time the file's read may take; it may only be lowered")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "the memory the supervised child may hold, such as 512MiB or 4GiB")
	inProcess := flags.Bool("in-process", false, "read in this process, with no supervised child")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if *deadline <= 0 || *deadline > lang.DefaultReadDeadline {
		return usageError{fmt.Errorf("-deadline %v must be above 0 and at most %v", *deadline, lang.DefaultReadDeadline)}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	if flags.NArg() != 1 {
		return usageError{errors.New("resolve needs one ADDRESS")}
	}
	address := flags.Arg(0)
	// A zero Result checks the spelling of both arguments before anything is read.
	if _, err := view.ResolveAddress(address, *expect, lang.Result{}); err != nil {
		return usageError{err}
	}
	name, _ := view.AddressPath(address)
	if !fs.ValidPath(name) || name == "." {
		return usageError{errors.New("resolve needs an address whose path is a clean path under -root")}
	}
	got, err := resolveFile(ctx, *root, name, address, *expect, readConfig{deadline: *deadline}, memory, *inProcess)
	if err != nil {
		return err
	}
	if err := writeDocument(out, "resolve", resolveReport{SchemaVersion: schemaVersion, Resolution: got}); err != nil {
		return err
	}
	if got.Status != view.ResolveFound {
		return fmt.Errorf("the address is refused: %s", got.Status)
	}
	return nil
}

func resolveFile(ctx context.Context, root, name, address, expect string, cfg readConfig, memory uint64, inProcess bool) (view.Resolution, error) {
	repo, err := openTreeRoot(root)
	if err != nil {
		return view.Resolution{}, err
	}
	defer repo.Close()
	if _, err := repo.Lstat(filepath.FromSlash(name)); errors.Is(err, fs.ErrNotExist) {
		return view.RefuseAddress(address, expect, view.ResolveNotFound, "no-such-file"), nil
	}
	// The stat follows links and refuses one that leaves the root.
	if info, err := repo.Stat(filepath.FromSlash(name)); err != nil || !info.Mode().IsRegular() {
		return view.RefuseAddress(address, expect, view.ResolveUnread, "unreadable"), nil
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return view.Resolution{}, err
	}
	var files []fileResult
	if inProcess {
		files, _, err = extractInProcess(ctx, cfg, rootAbs, nil, []string{name})
	} else {
		ctx, stop := supervisedInterrupt(ctx)
		files, _, err = extractSupervised(ctx, cfg, rootAbs, "", memory, nil, []string{name})
		stop()
	}
	if err != nil {
		return view.Resolution{}, err
	}
	if len(files) != 1 || files[0].Error != "" || files[0].Result == nil {
		return view.RefuseAddress(address, expect, view.ResolveUnread, "unreadable"), nil
	}
	return view.ResolveAddress(address, expect, *files[0].Result)
}
