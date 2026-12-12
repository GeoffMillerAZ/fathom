package view

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestMarkdownPathTestWitnessIncludesUniqueAndRepeatedEndpoints(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := []byte("# Top\n## Repeat\nfirst\n# Other\n## Repeat\nsecond\n")
	result, err := reader.Extract(context.Background(), lang.File{Path: "sample.md", Src: src})
	if err != nil {
		t.Fatal(err)
	}
	paths, usable := markdownPathTestWitness(result, src)
	if !usable || len(paths) != len(result.Symbols) {
		t.Fatalf("witness covers %d/%d symbols, usable=%v", len(paths), len(result.Symbols), usable)
	}
	want := map[string][]string{"Top": {"Top"}, "Repeat@1": {"Top", "Repeat"}, "Other": {"Other"}, "Repeat@2": {"Other", "Repeat"}}
	seen := map[string]int{}
	for _, symbol := range result.Symbols {
		key := symbol.Name
		if key == "Repeat" {
			seen[key]++
			key += "@" + string(rune('0'+seen[symbol.Name]))
		}
		if got := paths[deltaSpan{symbol.Node.StartByte, symbol.Node.EndByte}]; !reflect.DeepEqual(got, want[key]) {
			t.Errorf("%s path %q, want %q", key, got, want[key])
		}
	}
}

func TestLX74dPathWitnessDevelopmentReplay(t *testing.T) {
	input := os.Getenv("LX74D_PATH_WITNESS_INPUT")
	if input == "" {
		t.Skip("set LX74D_PATH_WITNESS_INPUT for the frozen native development replay")
	}
	f, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	type expectedPath struct {
		Name string   `json:"name"`
		Line int      `json:"line"`
		Path []string `json:"path"`
	}
	type item struct {
		File     string         `json:"file"`
		Source   string         `json:"source"`
		Expected []expectedPath `json:"expected"`
	}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	// Offered counts every side and expected endpoint before the reader runs;
	// sides and endpoints count only what a usable side admits. An unusable
	// side stays offered and is a mismatch.
	offeredSides, offeredEndpoints := 0, 0
	sides, endpoints, mismatches := 0, 0, 0
	for scanner.Scan() {
		var in item
		if err := json.Unmarshal(scanner.Bytes(), &in); err != nil {
			t.Fatal(err)
		}
		offeredSides++
		offeredEndpoints += len(in.Expected)
		source, err := base64.StdEncoding.DecodeString(in.Source)
		if err != nil {
			t.Fatal(err)
		}
		result, err := reader.Extract(context.Background(), lang.File{Path: in.File, Src: source})
		if err != nil {
			t.Fatal(err)
		}
		witness, usable := markdownPathTestWitness(result, source)
		if !usable {
			mismatches++
			continue
		}
		sides++
		actual := map[string][]string{}
		for _, symbol := range result.Symbols {
			if symbol.Node == nil {
				continue
			}
			path := witness[deltaSpan{symbol.Node.StartByte, symbol.Node.EndByte}]
			actual[symbol.Name+"\x00"+strconv.Itoa(symbol.Line)] = path
		}
		if len(actual) != len(in.Expected) {
			mismatches += absInt(len(actual) - len(in.Expected))
		}
		for _, want := range in.Expected {
			endpoints++
			if got, ok := actual[want.Name+"\x00"+strconv.Itoa(want.Line)]; !ok || !reflect.DeepEqual(got, want.Path) {
				mismatches++
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("LX-74d B1 path replay offered: %d endpoints on %d sides", offeredEndpoints, offeredSides)
	if mismatches != 0 {
		t.Fatalf("LX-74d B1 path replay: %d mismatches across %d endpoints and %d usable sides", mismatches, endpoints, sides)
	}
	t.Logf("LX-74d B1 path replay: %d endpoints across %d usable sides, zero mismatches", endpoints, sides)
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
