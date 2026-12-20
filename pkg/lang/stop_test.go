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

// The memory stop controls of T175-R4 b and T179. Each reads an authored dense
// source in a test process of its own, under a lowered grammar module limit,
// because the limit is fixed when the process runtime is built. The two limits
// were found by scans over this source (the receipts name them): at
// stopAtLimit the module is at the limit when the parse stops, and at
// stopBelowLimit the guest allocator's grow is refused while the module is
// under it. Before LX-54s the second read as a plain extractor error.
const (
	stopEntries    = 20_000 // dict entries in the authored source
	stopAtLimit    = 400    // scan 1: every limit from 330 to 900 stops at the limit
	stopBelowLimit = 310    // T179-R2: the guest allocator refuses with the module at 306 pages
	stopChildEnv   = "FATHOM_STOP_LIMIT"
	stopCaseEnv    = "FATHOM_STOP_CASE" // "" reads the dict source, "style" the injected one, "carry" the dict then a small file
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
	Stop       string   `json:"stop"`
	FirstStop  string   `json:"first_stop"` // the carry case: the stop of the first read
	Notes      []string `json:"notes"`
	Symbols    int      `json:"symbols"`
}

// readUnderLimit runs TestStopChild alone, for the case named, with the limit
// lowered to pages.
func readUnderLimit(t *testing.T, kind string, pages uint32) stopOutcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStopChild$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), stopChildEnv+"="+strconv.FormatUint(uint64(pages), 10), stopCaseEnv+"="+kind)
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
	kind := os.Getenv(stopCaseEnv)
	if kind == "style" {
		f = lang.File{Path: "page.html", Src: styleSource(20_500)}
	}
	res, err := r.Extract(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	stopPages, first := tsengine.StopModulePages(), ""
	if kind == "carry" { // the same reader reads a small file next
		first = res.Stop
		if res, err = r.Extract(context.Background(), lang.File{Path: "small.py", Src: []byte("def f():\n    return 1\n")}); err != nil {
			t.Fatal(err)
		}
	}
	o := stopOutcome{Limit: uint32(pages), StopPages: stopPages, PeakPages: tsengine.PeakModulePages(),
		Incomplete: res.Incomplete, Stop: res.Stop, FirstStop: first, Notes: res.Notes, Symbols: len(res.Symbols)}
	b, _ := json.Marshal(o)
	fmt.Println(stopLine + string(b))
}

func memoryNote(pages uint32) string {
	return fmt.Sprintf("extractor error: the grammar module's memory limit (%d MiB, MemoryLimitPages) was reached", pages*64/1024)
}

// TestMemoryStopShapes is S1 of T175-R4 b after the repair: the stop at the
// limit and the refused grow under it both read Incomplete with Stop
// module-memory-limit and the memory note.
func TestMemoryStopShapes(t *testing.T) {
	at := readUnderLimit(t, "", stopAtLimit)
	if at.StopPages != stopAtLimit {
		t.Fatalf("at-limit control stopped at %d pages, want %d", at.StopPages, stopAtLimit)
	}
	if !at.Incomplete || at.Stop != lang.StopMemory || len(at.Notes) != 1 || at.Notes[0] != memoryNote(stopAtLimit) {
		t.Fatalf("at-limit control: incomplete=%v stop=%q notes=%q", at.Incomplete, at.Stop, at.Notes)
	}
	below := readUnderLimit(t, "", stopBelowLimit)
	if below.StopPages == 0 || below.StopPages >= stopBelowLimit {
		t.Fatalf("below-limit control stopped at %d pages, want under %d", below.StopPages, stopBelowLimit)
	}
	if !below.Incomplete || below.Stop != lang.StopMemory || len(below.Notes) != 1 || below.Notes[0] != memoryNote(stopBelowLimit) {
		t.Fatalf("below-limit control: incomplete=%v stop=%q notes=%q", below.Incomplete, below.Stop, below.Notes)
	}
}

// A budget spent inside an injected range is no stop of the file: the host
// completes and the range is withheld with its note (T175-R4 c, T179-R4).
func TestStopInjectedRangeHasNone(t *testing.T) {
	got := readUnderLimit(t, "style", stopAtLimit)
	if !got.Incomplete || got.Stop != "" || got.Symbols == 0 || len(got.Notes) != 1 ||
		!strings.HasPrefix(got.Notes[0], "incomplete: injected css range at line 2 not read: ") {
		t.Fatalf("injected-range budget: incomplete=%v stop=%q symbols=%d notes=%q", got.Incomplete, got.Stop, got.Symbols, got.Notes)
	}
}

// The read after a memory stop on the same reader is clean. The faulted
// parser is discarded, so this is the reader's view; the one-module check of
// T177-R3 d is tsengine's TestRefusalDoesNotCarry.
func TestStopDoesNotCarry(t *testing.T) {
	got := readUnderLimit(t, "carry", stopBelowLimit)
	if got.FirstStop != lang.StopMemory {
		t.Fatalf("the first read's stop %q, want %q", got.FirstStop, lang.StopMemory)
	}
	if got.Incomplete || got.Stop != "" || len(got.Notes) != 0 || got.Symbols == 0 {
		t.Fatalf("the next read: incomplete=%v stop=%q notes=%q symbols=%d", got.Incomplete, got.Stop, got.Notes, got.Symbols)
	}
}

// The deadline stop names parse-deadline, and a complete read carries no stop
// key in its JSON (T175-R4 c, d).
func TestStopDeadlineAndComplete(t *testing.T) {
	r := newReader(t)
	ok := extract(t, r, "ok.py", "def f():\n    return 1\n")
	if ok.Incomplete || ok.Stop != "" {
		t.Fatalf("a complete read: incomplete=%v stop=%q", ok.Incomplete, ok.Stop)
	}
	if b, err := json.Marshal(ok); err != nil || bytes.Contains(b, []byte(`"stop"`)) {
		t.Fatalf("a complete read's JSON holds a stop key: %v %s", err, b)
	}
	defer shrinkParseTimeout()()
	old := tsengine.ParseHardBackstop
	tsengine.ParseHardBackstop = 30 * time.Second
	defer func() { tsengine.ParseHardBackstop = old }()
	got := extract(t, r, "big/defs.py", manyDefs(2000))
	if !got.Incomplete || got.Stop != lang.StopTime {
		t.Fatalf("a nanosecond deadline: incomplete=%v stop=%q notes=%q", got.Incomplete, got.Stop, got.Notes)
	}
}
