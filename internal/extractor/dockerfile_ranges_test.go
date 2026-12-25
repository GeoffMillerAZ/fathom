package extractor

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// dockerRanges is one judged file: the lines of BuildKit's stages, ARG instructions and stage instructions.
type dockerRanges struct {
	Path, SHA string
	Error     bool
	Stages    [][2]int
	Args      [][2]int
	Body      [][3]int
}

// dockerRangeCounts is what a comparison graded. A file either reader refuses is counted and not graded.
type dockerRangeCounts struct {
	files, refused, unknown, multi            int
	stages, stagesEqual, args, argsEqual      int
	argsMissing, argsExtra, lines, linesNamed int
}

// The recorded answers are BuildKit's parser over the fixtures, and over pinned public projects, written by
// judge.go beside them. The projects are read only where LP2163_CORPUS names the folder that holds them.
func TestDockerfileStageRangesAgreeWithBuildKit(t *testing.T) {
	x, err := NewDockerfileExtractor()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.Close() })
	const oracle = "../../calibration/oracles/lang-library/lp2-163/"
	t.Run("fixtures", func(t *testing.T) {
		got := compareDockerRanges(t, x, oracle+"recorded.jsonl", "../..")
		files, err := filepath.Glob("testdata/lp2-163/*.Dockerfile")
		if err != nil {
			t.Fatal(err)
		}
		if got.files != len(files) || got.refused != 0 || got.unknown != 0 {
			t.Errorf("graded %+v of %d fixtures", got, len(files))
		}
	})
	t.Run("corpus", func(t *testing.T) {
		corpus := os.Getenv("LP2163_CORPUS")
		if corpus == "" {
			t.Skip("LP2163_CORPUS is not set")
		}
		records, err := filepath.Glob(oracle + "record/*.jsonl")
		if err != nil || len(records) == 0 {
			t.Fatalf("no records: %v", err)
		}
		for _, record := range records {
			name := strings.TrimSuffix(filepath.Base(record), ".jsonl")
			t.Logf("%s %+v", name, compareDockerRanges(t, x, record, filepath.Join(corpus, name)))
		}
	})
}

func compareDockerRanges(t *testing.T, x *DockerfileExtractor, record, root string) (c dockerRangeCounts) {
	t.Helper()
	recorded, err := os.Open(record)
	if err != nil {
		t.Fatal(err)
	}
	defer recorded.Close()
	scanner := bufio.NewScanner(recorded)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var want dockerRanges
		if err := json.Unmarshal(scanner.Bytes(), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join(root, want.Path))
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(src); hex.EncodeToString(sum[:8]) != want.SHA {
			t.Fatalf("%s is not the judged file", want.Path)
		}
		c.files++
		if want.Error {
			c.refused++
			continue
		}
		res, err := x.ExtractDoorDoc("svc", "Dockerfile", src)
		if err != nil {
			t.Fatal(err)
		}
		if res.Incomplete != "" {
			c.unknown++
			continue
		}
		var stages, args [][2]int
		for _, n := range res.Nodes {
			switch n.Kind {
			case core.KindDockerStage:
				stages = append(stages, [2]int{n.Line, n.EndLine})
			case "DockerfileArg":
				args = append(args, [2]int{n.Line, n.EndLine})
			}
		}
		order := func(a, b [2]int) int { return a[0] - b[0] }
		slices.SortFunc(stages, order)
		slices.SortFunc(args, order)
		args = slices.Compact(args)
		if len(want.Stages) > 1 {
			c.multi++
		}
		c.stages += len(want.Stages)
		for _, s := range want.Stages {
			if slices.Contains(stages, s) {
				c.stagesEqual++
			}
		}
		if !slices.Equal(stages, want.Stages) && (len(stages) != 0 || len(want.Stages) != 0) {
			t.Errorf("%s: stages %v, want %v", want.Path, stages, want.Stages)
		}
		c.args += len(want.Args)
		for _, a := range want.Args {
			if slices.Contains(args, a) {
				c.argsEqual++
			} else {
				c.argsMissing++
				t.Errorf("%s: no ARG on %v", want.Path, a)
			}
		}
		for _, a := range args {
			if !slices.Contains(want.Args, a) {
				c.argsExtra++
				t.Errorf("%s: an ARG on %v that BuildKit does not read", want.Path, a)
			}
		}
		for _, in := range want.Body {
			for line := in[1]; line <= in[2]; line++ {
				c.lines++
				var holds [][2]int
				for _, s := range stages {
					if s[0] <= line && line <= s[1] {
						holds = append(holds, s)
					}
				}
				if len(holds) == 1 && holds[0] == want.Stages[in[0]] {
					c.linesNamed++
				} else {
					t.Errorf("%s:%d: stages %v, want stage %d", want.Path, line, holds, in[0])
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return c
}
