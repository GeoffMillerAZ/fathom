package lang_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestDockerfileSemanticFacts(t *testing.T) {
	src, err := os.ReadFile("testdata/lx20/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	got, err := r.Extract(context.Background(), lang.File{Path: "Dockerfile", Src: src})
	if err != nil {
		t.Fatal(err)
	}
	if got.Skipped != "" || got.Incomplete || got.Dialect != "dockerfile" {
		t.Fatalf("Dockerfile extraction: %+v", got)
	}
	type golden struct {
		Facts    []lang.Fact       `json:"facts"`
		Links    []lang.Reference  `json:"links"`
		Unknowns []lang.Unresolved `json:"unknowns"`
	}
	selected := golden{got.Facts, []lang.Reference{}, got.Unresolved}
	for _, edge := range got.References {
		if strings.HasPrefix(edge.Edge, "docker.") {
			selected.Links = append(selected.Links, edge)
		}
	}
	want, err := os.ReadFile("testdata/lx20/facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected golden
	if err := json.Unmarshal(want, &expected); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"heredoc-sensitive-marker", "arg-sensitive-marker", "env-sensitive-marker"} {
		if encoded, err := json.Marshal(got); err != nil || strings.Contains(string(encoded), marker) {
			t.Fatalf("Dockerfile evidence exposed withheld content")
		}
	}
	if !reflect.DeepEqual(selected, expected) {
		data, _ := json.MarshalIndent(selected, "", "  ")
		t.Errorf("Dockerfile semantic golden mismatch:\n%s", data)
	}
}

func TestDockerfileImageFacts(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	src := "ARG IMAGE_TOKEN=withheld-image-value\n" +
		"FROM alpine AS untagged\n" +
		"FROM localhost:5000/team/image:latest@" + digest + " AS pinned\n" +
		"FROM alpine@sha256:" + strings.Repeat("a", 32) + " AS invalid\n" +
		"FROM ${IMAGE_TOKEN} AS secret\n" +
		"FROM ${MISSING} AS missing\n"
	result := extract(t, newReader(t), "Dockerfile", src)
	want := map[string]struct{ registry, repository, tag, digest, pin, class string }{
		"untagged": {"", "alpine", "", "", "untagged", "literal"},
		"pinned":   {"localhost:5000", "team/image", "latest", digest, "digest", "literal"},
		"invalid":  {"", "", "", "", "unknown", "unknown"},
		"secret":   {"", "", "", "", "unknown", "expression"},
		"missing":  {"", "", "", "", "unknown", "expression"},
	}
	for stage, fields := range want {
		got := map[string]string{}
		for _, fact := range result.Facts {
			if fact.Entity == "Dockerfile."+stage && strings.HasPrefix(fact.Key, "image.") {
				got[fact.Key] = fact.Value
			}
		}
		expected := map[string]string{
			"image.registry": fields.registry, "image.repository": fields.repository,
			"image.tag": fields.tag, "image.digest": fields.digest,
			"image.pin_class": fields.pin, "image.value_class": fields.class,
		}
		if !reflect.DeepEqual(got, expected) {
			t.Errorf("%s: got %v, want %v", stage, got, expected)
		}
	}
	data, err := json.Marshal(result)
	if err != nil || strings.Contains(string(data), "withheld-image-value") {
		t.Fatalf("Dockerfile evidence exposed a credential-shaped build argument")
	}
}

func TestDockerfileCredentialDefaultsStayOutOfTheResult(t *testing.T) {
	const source = "ARG TOKEN_REGISTRY=withheld-global.example.invalid/team/base\n" +
		"ARG BASE=${TOKEN_REGISTRY}\n" +
		"FROM ${BASE} AS unknown\n" +
		"FROM scratch AS seed\n" +
		"ARG BASE_APIKEY_SUFFIX=withheld-stage-local\n" +
		"ARG DERIVED=${BASE_APIKEY_SUFFIX}\n" +
		"FROM seed AS child\n" +
		"ENV RESULT=${BASE_APIKEY_SUFFIX}\n" +
		"FROM ${BASE_APIKEY_SUFFIX} AS outside\n"
	res := extract(t, newReader(t), "Dockerfile", source)
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, sentinel := range []string{"withheld-global", "withheld-stage-local"} {
		if strings.Contains(string(data), sentinel) {
			t.Fatal("serialized Dockerfile result exposed a credential-shaped default")
		}
	}
	for entity, key := range map[string]string{
		"Dockerfile.unknown": "image.value_class",
		"Dockerfile.outside": "image.value_class",
		"Dockerfile.seed":    "docker.arg.DERIVED.value_class",
		"Dockerfile.child":   "docker.env.RESULT.value_class",
	} {
		found := false
		for _, fact := range res.Facts {
			if fact.Entity == entity && fact.Key == key && fact.Value == "expression" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s %s did not disclose an expression", entity, key)
		}
	}
}

func TestDockerfileExternalImagesDoNotJoinToTheirOwnStage(t *testing.T) {
	const source = "FROM alpine\nFROM scratch AS seed\nFROM seed AS final\n"
	res := extract(t, newReader(t), "Dockerfile", source)
	image := refTo(t, res, "alpine", "docker.base_image")
	if image.ToKey != "" || image.From != "Dockerfile.alpine" {
		t.Errorf("external image reference = %+v, want no local target", image)
	}
	stage := refTo(t, res, "seed", "docker.from_stage")
	if stage.ToKey != "Dockerfile.seed" || stage.From != "Dockerfile.final" {
		t.Errorf("prior stage reference = %+v, want the seed stage key", stage)
	}
}

func TestDockerfileUnknownENVShadowsARG(t *testing.T) {
	const source = "FROM scratch AS seed\nARG VALUE=known\nENV VALUE=${MISSING}\n" +
		"ENV DERIVED=$VALUE\nFROM seed AS child\nENV CHILD=$VALUE\n"
	got := extract(t, newReader(t), "Dockerfile", source)
	for entity, key := range map[string]string{"Dockerfile.seed": "DERIVED", "Dockerfile.child": "CHILD"} {
		found, disclosed := false, false
		for _, fact := range got.Facts {
			if fact.Entity == entity && fact.Key == "docker.env."+key+".value_class" && fact.Value == "expression" {
				found = true
			}
		}
		for _, u := range got.Unresolved {
			if u.From == entity && u.Edge == "docker.env."+key && u.Reason == "value-unavailable" {
				disclosed = true
			}
		}
		if !found || !disclosed {
			t.Errorf("unknown ENV shadow of ARG was not disclosed for %s %s", entity, key)
		}
	}
}
