package imagepin

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"math/rand/v2"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestKubernetesImageGrammarIsSubsetOfPinnedOracle(t *testing.T) {
	oracle := os.Getenv("LX32_IMAGE_ORACLE")
	if oracle == "" {
		t.Skip("set LX32_IMAGE_ORACLE to the isolated pinned LX-21 image oracle")
	}
	info, err := buildinfo.ReadFile(oracle)
	if err != nil {
		t.Fatal(err)
	}
	pins := map[string]string{}
	for _, dep := range info.Deps {
		if dep.Replace == nil {
			pins[dep.Path] = dep.Version + " " + dep.Sum
		}
	}
	if pins["github.com/distribution/reference"] != "v0.6.0 h1:0IXCQ5g4/QMHHkarYzh5l+u8T3t73zM5QvfrDyIgxBk=" ||
		pins["github.com/opencontainers/go-digest"] != "v1.0.0 h1:apOUWs51W5PlhuyGyz9FCeeBIOUDA/6nW8Oi/yOhh5U=" {
		t.Fatal("oracle lacks the two pinned reference modules")
	}
	inputs := generatedKubernetesImages()
	payload, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), oracle)
	cmd.Stdin = bytes.NewReader(payload)
	wire, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var native []map[string]string
	if err := json.Unmarshal(wire, &native); err != nil || len(native) != len(inputs) {
		t.Fatalf("oracle returned %d of %d cases: %v", len(native), len(inputs), err)
	}
	admitted, missed, falseAdmission := 0, 0, 0
	for i, input := range inputs {
		got := SplitKubernetesReference(input)
		if got.Pin == "unknown" {
			if native[i]["pin_class"] != "unknown" {
				missed++
			}
			continue
		}
		admitted++
		if native[i]["pin_class"] == "unknown" {
			falseAdmission++
			t.Errorf("reader admitted native refusal %q", input)
			continue
		}
		for _, field := range got.Fields("literal") {
			if field.Value != native[i][field.Key] {
				t.Errorf("admitted reference %q has a different %s", input, field.Key)
			}
		}
	}
	if admitted < 1000 || missed < 100 {
		t.Fatal("generator no longer exercises enough admitted and deliberately withheld cases")
	}
	t.Logf("%d generated references, %d admitted, %d native-accepted withheld, %d false admissions", len(inputs), admitted, missed, falseAdmission)
}

func generatedKubernetesImages() []string {
	rng := rand.New(rand.NewPCG(32, 24))
	registries := []string{"", "docker.io/", "localhost/", "reg.example:5000/", "reg--istry.example/", "[::1]:5000/", "HOST/", "bad_host.example/", "registry.example:/", "-host.example/"}
	parts := []string{"x", "widget", "team_name", "foo__bar", "a-b", "foo--bar", "a.b", "A", "-z", "z/", "../ref", "foo:tag/x", "repo☃"}
	tags := []string{"", ":v1", ":V1_2", ":a" + strings.Repeat("b", 127), ":a" + strings.Repeat("b", 128), ":-bad", ":", ":0", ":a.b-c"}
	digests := []string{"", "@sha256:" + strings.Repeat("a", 64), "@sha256:" + strings.Repeat("a", 63), "@sha512:" + strings.Repeat("a", 128), "@sha256:" + strings.Repeat("G", 64), "@sha999:" + strings.Repeat("a", 64)}
	inputs := []string{"", "${IMAGE}", "image\x00", "image\n", " repo ", "repo//nested"}
	for _, prefix := range []string{"", "a/", "team_name/", "registry.example/"} {
		for n := 252; n <= 257; n++ {
			inputs = append(inputs, prefix+strings.Repeat("b", n)+":v1")
		}
	}
	for range 24000 {
		name := parts[rng.IntN(len(parts))]
		if rng.IntN(3) == 0 {
			name += "/" + parts[rng.IntN(len(parts))]
		}
		inputs = append(inputs, registries[rng.IntN(len(registries))]+name+tags[rng.IntN(len(tags))]+digests[rng.IntN(len(digests))])
	}
	return inputs
}
