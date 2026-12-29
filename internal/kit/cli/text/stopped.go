// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"errors"
	"io"
	"syscall"
)

// ReaderStopped reports whether writing failed only because the reader had
// enough, as "head" does. A command should then finish as if all was written.
func ReaderStopped(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, io.ErrClosedPipe)
}
