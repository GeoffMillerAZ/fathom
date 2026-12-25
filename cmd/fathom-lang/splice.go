package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

// cmdSplice prints the merge of one Go or Python file by symbol (change.SpliceFile). A
// refusal is an error that holds the reason, so nothing is on out.
func cmdSplice(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("splice", flag.ContinueOnError)
	name := flags.String("path", "", "the path of the file, for its dialect and addresses")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 3 || *name == "" || !utf8.ValidString(*name) {
		return usageError{errors.New("splice needs -path PATH, then BASE, OURS and THEIRS")}
	}
	var sides [3][]byte
	for i, file := range flags.Args() {
		if file == os.DevNull {
			continue
		}
		src, err := readAlignSide(file)
		if err != nil {
			return err
		}
		sides[i] = src
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	merged, err := change.SpliceFile(ctx, reader, *name, sides[0], sides[1], sides[2])
	if err != nil {
		return err
	}
	if merged.Status != change.SpliceMerged {
		if merged.At != "" {
			return fmt.Errorf("splice refused: %s at %s", merged.Reason, merged.At)
		}
		return fmt.Errorf("splice refused: %s", merged.Reason)
	}
	// A merge with a credential cannot print redacted: the caller would save the marker as source.
	if !bytes.Equal(redactSecrets(merged.Merged), merged.Merged) {
		return errors.New("splice refused: credential_in_output")
	}
	_, err = out.Write(merged.Merged)
	return err
}
