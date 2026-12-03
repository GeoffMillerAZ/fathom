package reviewkey_test

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// isolatedTestEnv names the test a fresh copy of this binary was started
// to run alone (see runAlone).
const isolatedTestEnv = "FATHOM_ISOLATED_TEST"

// runAlone reports whether t is running in the fresh process it was
// re-run in. Otherwise it re-runs exactly t (subtests included) in a fresh
// copy of this test binary, fails t with the child's output when the child
// fails or never ran t, and returns false: the caller returns.
//
// A process-wide reading (testing.AllocsPerRun, runtime.ReadMemStats, the
// process's heap or CPU) counts every goroutine in the process, so one an
// earlier test in the same race shard left running moves it. In the child
// only t runs; every bound and assertion is the caller's, unchanged. The
// shape is cmd/fathom's TestNoHookRPCOutlivesItsDescriptorBudget (HK-3).
func runAlone(t *testing.T) bool {
	t.Helper()
	if os.Getenv(isolatedTestEnv) == t.Name() {
		return true
	}
	parts := strings.Split(t.Name(), "/")
	for i, p := range parts {
		parts[i] = "^" + regexp.QuoteMeta(p) + "$"
	}
	cmd := exec.Command(os.Args[0], "-test.run="+strings.Join(parts, "/"), "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), isolatedTestEnv+"="+t.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated run of %s: %v\n%s", t.Name(), err, out)
	}
	if !bytes.Contains(out, []byte("--- PASS: "+t.Name()+" (")) {
		t.Fatalf("isolated run never ran %s:\n%s", t.Name(), out)
	}
	t.Logf("isolated run of %s passed:\n%s", t.Name(), out)
	return false
}
