package lang

import (
	"strings"
	"time"
)

// StructuralKinds is the list of non-code kinds whose Signature is returned.
var StructuralKinds = structuralKinds

// CredentialKey reports whether a fact key's last segment looks like a credential.
var CredentialKey = credentialKey

// StructuralCuts is the list of structural kinds whose Signature is cut.
var StructuralCuts = structuralCuts

// QuoteLed is the list of code dialects whose Signature is returned up to its first quote.
var QuoteLed = quoteLed

// WithoutReadDeadline is a test-only option: the Reader it builds has no read
// deadline, so a test about what a read says cannot see the answer a slow read
// gets (Incomplete with a read-deadline note) when the machine is loaded. A
// later WithLimits with a ReadDeadline sets a bound again. It reaches only the
// unexported config, so nothing outside this package's tests can build such a
// Reader, and a Reader built without it is unchanged.
func WithoutReadDeadline() Option {
	return func(c *config) error {
		c.deadline = 0
		return nil
	}
}

// ReadDeadlineOf is the deadline a Reader waits for one file; 0 is none.
func ReadDeadlineOf(r *Reader) time.Duration { return r.deadline }

// ReadDeadlineNotePrefix opens the one note an abandoned read carries.
const ReadDeadlineNotePrefix = "read-deadline:"

// Abandoned reports whether res is the answer Extract gives a read that passed
// its deadline: Incomplete, with a read-deadline note.
func Abandoned(res Result) bool {
	if !res.Incomplete {
		return false
	}
	for _, n := range res.Notes {
		if strings.HasPrefix(n, ReadDeadlineNotePrefix) {
			return true
		}
	}
	return false
}
