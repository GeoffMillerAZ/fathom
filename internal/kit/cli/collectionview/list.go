// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/listpart"
	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
)

// List loads records and applies a collection's rendering and query contract.
//
// Run and RunFlags return an exit code: 0 when the answer was written, 1 when the
// record asked for is not there, and 2 when the command was called wrongly or
// could not load or write. A reader that stops early, such as "head", is not a
// failure.
type List[T any] struct {
	Collection *collection.Collection[T]
	Load       func(context.Context) ([]T, error)

	// Named turns what was typed beside the flags into the ID of a record, when a record has
	// more names than its ID. When it is nil, one ID is expected.
	Named func(typed []string) string

	// Asked is what an address of the list asks for, such as "/checkouts?f.app=web". It takes the place of the
	// flags that choose records, and as many are written as the page of that address shows.
	Asked *collection.Query

	// Parts are what the list writes besides itself: timelineview.List for the timeline, treeview.List for
	// what a record is made of, and linksview.List for the records around it. A list alone brings none of
	// them into the program.
	Parts []listpart.Part

	// Sources reads what the source of quoted words says now. The command then has the flag -check, which looks
	// whether the sources of an open record still say what is quoted from them.
	Sources evidence.Sources
}

func (l List[T]) Run(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int {
	if l.Collection == nil || l.Load == nil {
		fmt.Fprintln(stderr, "A collection and loader are required.")
		return 2
	}
	if err := complete(l.Collection.Schema(), l.Parts); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	f := Bind(fs, l.Collection.Schema(), l.Parts...)
	if l.Sources != nil {
		fs.BoolVar(&f.check, "check", false, "With an ID: read the sources of its evidence again and say what they do not say any more. It changes nothing, and ends with 1 when something is different or could not be read")
	}
	fs.SetOutput(io.Discard)
	options, operands := interspersed(fs, args)
	if err := fs.Parse(options); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(stdout)
			fmt.Fprintf(stdout, "Usage: %s [flags] [ID]\n", name)
			fs.PrintDefaults()
			return 0
		}
		fmt.Fprintln(stderr, text.Clean(err.Error()))
		return 2
	}
	if l.Asked != nil {
		if err := text.Beside(fs, "o", "output", "columns", "limit"); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	return l.RunFlags(ctx, f, operands, stdout, stderr)
}

// RunFlags executes a list with flags already parsed by a command adapter.
func (l List[T]) RunFlags(ctx context.Context, f *Flags, operands []string, stdout, stderr io.Writer) int {
	if l.Collection == nil || l.Load == nil {
		fmt.Fprintln(stderr, "A collection and loader are required.")
		return 2
	}
	if l.Named != nil && len(operands) > 0 {
		operands = []string{l.Named(operands)}
	}
	if len(operands) > 1 {
		fmt.Fprintln(stderr, "Expected at most one record ID.")
		return 2
	}
	q, err := f.Query()
	if err != nil {
		fmt.Fprintln(stderr, text.Clean(err.Error()))
		return 2
	}
	if l.Asked != nil {
		q = *l.Asked
	}
	if len(operands) == 1 {
		q = q.WithSelected(operands[0])
		if q.Selected == "" {
			fmt.Fprintln(stderr, "Record ID must not be empty.")
			return 2
		}
	}
	items, err := l.Load(ctx)
	if err != nil {
		fmt.Fprintln(stderr, text.Clean(err.Error()))
		return 2
	}
	result := l.Collection.Apply(items, q)
	if err := errors.Join(counted(result, q.Since), pinned(result, q.Pins), around(result, q)); err != nil {
		fmt.Fprintln(stderr, text.Clean(err.Error()))
		return 2
	}
	if no := result.Refused(); no != nil {
		fmt.Fprintln(stderr, text.Clean(no.Error()))
		return 2
	}
	if l.Asked != nil && result.Pages > 1 && q.Selected == "" && (f.limit == 0 || f.limit >= len(result.Rows)) {
		fmt.Fprintf(stderr, "This is page %d of %d, with %d of %d %s.\n", max(1, result.Query.Page), result.Pages, len(result.Rows), result.Matched, text.Clean(result.Schema.Many))
	}
	if q.Selected != "" && (len(operands) == 1 || l.Asked != nil) && result.Selected == nil {
		warnings(stderr, result)
		return 1
	}
	if result.Selected != nil {
		result.Selected.Evidence = evidence.Mark(l.Sources, result.Selected.Evidence)
	}
	code := 0
	if f.check {
		if result.Selected == nil || f.output != "table" {
			fmt.Fprintln(stderr, "-check needs the ID of one record, and prints text.")
			return 2
		}
		f.looks = l.Sources.Look(ctx, result.Selected.Evidence, "")
		if len(f.looks) == 0 {
			fmt.Fprintln(stderr, "No evidence of this record quotes a source that can be read here, so there is nothing to check.")
		}
		for _, look := range f.looks {
			if look.Changed() {
				code = 1
			} else if look.Found != evidence.FoundSame && code == 0 {
				code = 2 // nobody knows
			}
		}
	}
	err = f.Write(stdout, stderr, os.Environ(), result)
	if err != nil && !text.ReaderStopped(err) {
		fmt.Fprintln(stderr, text.Clean(err.Error()))
		return 2
	}
	return code
}

// interspersed moves options and their arguments before operands for flag.Parse.
// The order of option occurrences is preserved, including repeated filters.
func interspersed(fs *flag.FlagSet, args []string) (options, operands []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return options, append(operands, args[i+1:]...)
		case arg == "-" || !strings.HasPrefix(arg, "-"):
			operands = append(operands, arg)
		default:
			options = append(options, arg)
			key, _, inline := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
			if fl := fs.Lookup(key); fl != nil && !inline && !boolean(fl) && i+1 < len(args) {
				options = append(options, args[i+1])
				i++
			}
		}
	}
	return options, operands
}

// boolean reports whether a flag stands alone, so what follows it is not its value.
func boolean(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}
