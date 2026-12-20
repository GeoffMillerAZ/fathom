package lang_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The memory stop controls of T175-R4 b. Each reads an authored dense source
// in a test process of its own, under a lowered grammar module limit, because
// the limit is fixed when the process runtime is built. The two limits were
// found by a scan over this source (the receipt names it): at stopAtLimit the
// module is at the limit when the parse stops, and at stopBelowLimit a grow
// that would cross the limit is refused while the module is under it.
const (
	stopEntries    = 20_000 // dict entries in the authored source
	stopAtLimit    = 400    // scan 1: every limit from 330 to 900 stops at the limit
	stopBelowLimit = 310    // T179-R2: the guest allocator refuses with the module at 306 pages
	stopChildEnv   = "FATHOM_STOP_LIMIT"
	stopCaseEnv    = "FATHOM_STOP_CASE" // "" reads the dict source, "style" the injected one
	stopLine       = "STOP-CHILD "
)

// stopSource is a dense Python file written by the test: one top-level dict
// literal of n short entries (T175-R4 b, T144-R3).
func stopSource(n int) []byte {
	var b bytes.Buffer
	b.WriteString("TABLE = {\n")
	for i := range n {
		fmt.Fprintf(&b, "    \"k%06d\": (%d, %d.5, \"v%d\"),\n", i, i, i, i)
	}
	b.WriteString("}\n")
	return b.Bytes()
}

// styleSource is an HTML page whose one style element holds dense CSS: the
// host reads the element as raw text, and the injected CSS range is where a
// grammar module budget is spent.
func styleSource(n int) []byte {
	var b bytes.Buffer
	b.WriteString("<!doctype html>\n<html><head><style>\n")
	for i := range n {
		fmt.Fprintf(&b, ".c%d > a:hover, #i%d { margin: %dpx %dpx; color: #%06x; }\n", i, i, i%97, i%13, i%0xffffff)
	}
	b.WriteString("</style></head><body><p>x</p></body></html>\n")
	return b.Bytes()
}

// stopOutcome is what the child reports.
type stopOutcome struct {
	Limit      uint32   `json:"limit"`
	StopPages  uint32   `json:"stop_pages"`
	PeakPages  uint32   `json:"peak_pages"`
	Incomplete bool     `json:"incomplete"`
	Notes      []string `json:"notes"`
	Symbols    int      `json:"symbols"`
}

// readUnderLimit runs TestStopChild alone with the limit lowered to pages.
func readUnderLimit(t *testing.T, pages uint32) stopOutcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStopChild$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), stopChildEnv+"="+strconv.FormatUint(uint64(pages), 10))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child at %d pages: %v\n%s", pages, err, stopTail(out))
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if line, ok := strings.CutPrefix(sc.Text(), stopLine); ok {
			var o stopOutcome
			if err := json.Unmarshal([]byte(line), &o); err != nil {
				t.Fatal(err)
			}
			return o
		}
	}
	t.Fatalf("child at %d pages printed no outcome\n%s", pages, stopTail(out))
	return stopOutcome{}
}

func stopTail(b []byte) string {
	if len(b) > 1500 {
		b = b[len(b)-1500:]
	}
	return string(b)
}

// TestStopChild reads the authored source under the limit in the variable;
// without the variable it does nothing.
func TestStopChild(t *testing.T) {
	v := os.Getenv(stopChildEnv)
	if v == "" {
		t.Skip("run by the memory stop controls")
	}
	pages, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	if err := tsengine.LowerMemoryLimitPages(uint32(pages)); err != nil {
		t.Fatal(err)
	}
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	f := lang.File{Path: "table.py", Src: stopSource(stopEntries)}
	if os.Getenv(stopCaseEnv) == "style" {
		f = lang.File{Path: "page.html", Src: styleSource(20_500)}
	}
	res, err := r.Extract(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	o := stopOutcome{Limit: uint32(pages), StopPages: tsengine.StopModulePages(), PeakPages: tsengine.PeakModulePages(),
		Incomplete: res.Incomplete, Notes: res.Notes, Symbols: len(res.Symbols)}
	b, _ := json.Marshal(o)
	fmt.Println(stopLine + string(b))
}

func memoryNote(pages uint32) string {
	return fmt.Sprintf("extractor error: the grammar module's memory limit (%d MiB, MemoryLimitPages) was reached", pages*64/1024)
}

// TestMemoryStopShapes is S1 of T175-R4 b on the engine as main has it: the
// stop at the limit names the memory budget, and the stop under the limit is
// a plain extractor error that names no budget.
func TestMemoryStopShapes(t *testing.T) {
	at := readUnderLimit(t, stopAtLimit)
	if at.StopPages != stopAtLimit {
		t.Fatalf("at-limit control stopped at %d pages, want %d", at.StopPages, stopAtLimit)
	}
	if !at.Incomplete || len(at.Notes) != 1 || at.Notes[0] != memoryNote(stopAtLimit) {
		t.Fatalf("at-limit control: incomplete=%v notes=%q", at.Incomplete, at.Notes)
	}
	below := readUnderLimit(t, stopBelowLimit)
	if below.StopPages == 0 || below.StopPages >= stopBelowLimit {
		t.Fatalf("below-limit control stopped at %d pages, want under %d", below.StopPages, stopBelowLimit)
	}
	if !below.Incomplete || len(below.Notes) != 1 || strings.Contains(below.Notes[0], "memory limit") ||
		!strings.HasPrefix(below.Notes[0], "extractor error: ") || !strings.Contains(below.Notes[0], "returned null") {
		t.Fatalf("below-limit control: incomplete=%v notes=%q", below.Incomplete, below.Notes)
	}
}
