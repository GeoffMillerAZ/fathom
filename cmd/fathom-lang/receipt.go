package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

type receiptReport struct {
	SchemaVersion int `json:"schema_version"`
	change.Receipt
}

var _ = registerVerb(verbRecord{
	Name: "receipt",
	Usage: "  fathom-lang receipt [-declare ADDR]... OLD NEW\n" +
		"  fathom-lang receipt [-declare ADDR]... -base DIR -diff FILE",
	Schemas:     []string{"receipt"},
	Provisional: true,
	Run:         cmdLangReceipt,
})

var errReceiptNotInside = errors.New("receipt is not inside; see answer, regions and unknown")

func cmdLangReceipt(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("receipt", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	var declared []string
	flags.Func("declare", "an address the edit may change: PATH, PATH#KEY or PATH##GAP; repeatable", func(v string) error {
		declared = append(declared, v)
		return nil
	})
	base := flags.String("base", "", "tree a unified diff applies to, with -diff, in place of OLD and NEW")
	diff := flags.String("diff", "", "unified diff file applied to -base in memory; nothing is written")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	patched := *base != "" || *diff != ""
	if patched && (*base == "" || *diff == "" || flags.NArg() != 0) || !patched && flags.NArg() != 2 {
		return usageError{errors.New("receipt takes OLD and NEW, or -base DIR -diff FILE")}
	}
	oldDir, source := flags.Arg(0), reviewSource{}
	if patched {
		patch, err := readPatchFile(*diff)
		if err != nil {
			return fmt.Errorf("receipt: the -diff file is unreadable: %w", errors.Unwrap(err))
		}
		oldDir, source = *base, patchSource(*base, patch)
		defer source.close()
	} else {
		source.dir = flags.Arg(1)
	}
	report, err := readReceipt(ctx, oldDir, source, declared)
	if err != nil {
		return err
	}
	if err := writeDocument(out, "receipt", receiptReport{SchemaVersion: schemaVersion, Receipt: report}); err != nil {
		return err
	}
	if report.Answer != change.ReceiptInside {
		var unread []linkSkip
		for _, gap := range report.Unknown {
			unread = append(unread, linkSkip{Path: gap.Path, Reason: gap.Reason})
		}
		return fmt.Errorf("%w%s", errReceiptNotInside, stoppedBy(ctx, unread))
	}
	return nil
}

// readReceipt opens both sides. A side that cannot be built reads unknown.
func readReceipt(ctx context.Context, oldDir string, source reviewSource, declared []string) (change.Receipt, error) {
	if source.refused != "" {
		return change.UnreadReceipt(source.refused), nil
	}
	oldRoot, reason := openDeltaRoot(oldDir)
	if reason != "" {
		return change.UnreadReceipt(reason), nil
	}
	defer oldRoot.Close()
	var newFS fs.FS = source.fsys
	if newFS == nil {
		var newRoot *os.Root
		if newRoot, reason = openDeltaRoot(source.dir); reason != "" {
			return change.UnreadReceipt(reason), nil
		}
		defer newRoot.Close()
		newFS = newRoot.FS()
	}
	reader, err := lang.New()
	if err != nil {
		return change.Receipt{}, err
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	report, err := change.ReadReceipt(ctx, reader, oldRoot.FS(), newFS, declared, treeDeltaOptions(limits, false, 0).Tree)
	if err != nil {
		return report, usageError{err}
	}
	return report, nil
}
