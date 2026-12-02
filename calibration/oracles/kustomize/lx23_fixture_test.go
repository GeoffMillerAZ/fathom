package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"
)

// The public fixture golden holds exact source positions and the withholding
// rule. This control derives the declaration identities from the native types.
func TestLX23NativeSourceDeclarationFixture(t *testing.T) {
	b, err := os.ReadFile("../../../internal/extractor/dialects/kustomize/testdata/lx23/kustomization.yaml")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := decode("overlay/kustomization.yaml", b)
	if err != nil {
		t.Fatal(err)
	}
	dec := fixture.typed
	if !reflect.DeepEqual(dec.Resources, []string{"../base", "https://example.invalid/team/config?ref=v1"}) ||
		!reflect.DeepEqual(dec.Bases, []string{"../legacy"}) || !reflect.DeepEqual(dec.Components, []string{"../extras"}) {
		t.Fatal("native resource declarations differ")
	}
	if dec.NamePrefix != "ready-" || dec.NameSuffix != "-v2" || dec.Namespace != "preview" ||
		len(dec.Labels) != 1 || !dec.Labels[0].IncludeSelectors || !dec.Labels[0].IncludeTemplates ||
		dec.Labels[0].Pairs["track"] != "blue" {
		t.Fatal("native transformation declarations differ")
	}
	if len(dec.Patches) != 1 || dec.Patches[0].Target == nil {
		t.Fatal("native decode lost the patch target")
	}
	patch := dec.Patches[0]
	if patch.Patch == "" || patch.Target.Group != "apps" || patch.Target.Version != "v1" ||
		patch.Target.Kind != "Deployment" || patch.Target.Name != "demo" || patch.Target.LabelSelector != "app=demo" {
		t.Fatal("native inline patch declaration differs")
	}
	if len(dec.Replacements) != 2 || dec.Replacements[0].Source == nil || dec.Replacements[1].SourceValue == nil {
		t.Fatal("native decode lost replacement source declarations")
	}
	first, second := dec.Replacements[0], dec.Replacements[1]
	if first.Source.Kind != "Deployment" || first.Source.Name != "ready-demo-v2" ||
		len(first.Targets) != 1 || first.Targets[0].Select == nil || len(first.Targets[0].Reject) != 1 ||
		first.Targets[0].Select.Kind != "Service" || first.Targets[0].Select.Name != "ready-demo-v2" ||
		first.Targets[0].Reject[0].Name != "skip" ||
		!reflect.DeepEqual(first.Targets[0].FieldPaths, []string{"metadata.labels.track"}) {
		t.Fatal("native object replacement declaration differs")
	}
	if len(second.Targets) != 1 || second.Targets[0].Select == nil ||
		second.Targets[0].Select.Kind != "Deployment" || second.Targets[0].Select.Name != "demo" ||
		!reflect.DeepEqual(second.Targets[0].FieldPaths, []string{"spec.replicas"}) {
		t.Fatal("native value replacement targets differ")
	}
	if !reflect.DeepEqual(dec.Transformers, []string{"adjust.yaml"}) ||
		!reflect.DeepEqual(dec.Generators, []string{"generator.yaml"}) || len(dec.HelmCharts) != 1 ||
		dec.HelmCharts[0].Name != "sample" {
		t.Fatal("native external transformer and generator declarations differ")
	}
}

func TestLX23NativeBuiltinGeneratorDeclarations(t *testing.T) {
	const path = "../../../internal/extractor/dialects/kustomize/testdata/lx23-generators/kustomization.yaml"
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := decode("overlay/kustomization.yaml", source)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixture.typed.ConfigMapGenerator) != 1 || len(fixture.typed.SecretGenerator) != 1 {
		t.Fatal("native decode lost built-in generator declarations")
	}
}

func TestLX23NativeStrategicPatchFilenames(t *testing.T) {
	bin := os.Getenv("KUSTOMIZE_BIN")
	if bin == "" {
		t.Skip("set KUSTOMIZE_BIN to the pinned binary for native integration")
	}
	for _, name := range []string{"[west].yaml", "[west coast].yaml", "@west.yaml", "patch #1.yaml"} {
		t.Run(name, func(t *testing.T) {
			work := t.TempDir()
			const root = "kustomization.yaml"
			const prefix = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: fixture-config\ndata:\n  item: "
			fixture := map[string]string{
				root: "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\n" +
					"resources:\n- base.yaml\npatchesStrategicMerge:\n- " + strconv.Quote(name) + "\n",
				"base.yaml": prefix + "original\n",
				name:        prefix + "patched\n",
			}
			for file, data := range fixture {
				if err := os.WriteFile(filepath.Join(work, file), []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			r := runner{binary: bin, timeout: 30 * time.Second, env: nativeEnv(work, bin)}
			raw, err := build(t.Context(), r, work, root)
			if err != nil {
				t.Fatal(err)
			}
			var got struct{ Data map[string]string }
			if err := kyaml.Unmarshal(raw, &got); err != nil || got.Data["item"] != "patched" {
				t.Fatalf("native patch result lacks the expected change: %v, %v", got.Data, err)
			}
		})
	}
}

func TestLX23NativeRenderedGraphControl(t *testing.T) {
	bin := os.Getenv("KUSTOMIZE_BIN")
	if bin == "" {
		t.Skip("set KUSTOMIZE_BIN to the pinned binary for native integration")
	}
	work := t.TempDir()
	const fixture = "../../../internal/extractor/dialects/kustomize/testdata/lx23-control"
	if err := os.CopyFS(work, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	r := runner{binary: bin, timeout: 30 * time.Second, env: nativeEnv(work, bin)}
	const root = "overlay/kustomization.yaml"
	baseline, err := build(t.Context(), r, work, root)
	if err != nil {
		t.Fatal(err)
	}
	assertLX23RenderedGraph(t, baseline, 3, "ready-demo-v2")

	for _, variant := range []struct {
		source, field string
		replicas      int
		replacement   string
	}{
		{"component/kustomization.yaml", "patches", 1, "ready-demo-v2"},
		{root, "replacements", 3, "placeholder"},
	} {
		t.Run(variant.field, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join(work, variant.source))
			if err != nil {
				t.Fatal(err)
			}
			got, err := variantBuild(t.Context(), r, work, root, variant.source, original, entry{Field: variant.field, Index: 0})
			if err != nil {
				t.Fatal(err)
			}
			assertLX23RenderedGraph(t, got, variant.replicas, variant.replacement)
		})
	}
	t.Run("unqualified-patch", func(t *testing.T) {
		file := filepath.Join(work, "component", "kustomization.yaml")
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		qualifiers := []byte("    group: apps\n    version: v1\n")
		if bytes.Count(data, qualifiers) != 1 {
			t.Fatal("expected the component's explicit patch qualifications")
		}
		if err := os.WriteFile(file, bytes.Replace(data, qualifiers, nil, 1), 0644); err != nil {
			t.Fatal(err)
		}
		rendered, err := build(t.Context(), r, work, root)
		if err != nil {
			t.Fatal(err)
		}
		assertLX23RenderedGraph(t, rendered, 3, "ready-demo-v2")
	})
}

func assertLX23RenderedGraph(t *testing.T, raw []byte, replicas int, replacement string) {
	t.Helper()
	var object struct {
		Kind     string
		Metadata struct {
			Name string
		}
		Spec struct {
			Replicas int
			Selector struct {
				MatchLabels map[string]string `yaml:"matchLabels"`
			}
			Template struct {
				Spec struct {
					Containers []struct {
						Name string
						Env  []struct{ Name, Value string }
					}
				}
			}
		}
	}
	if err := kyaml.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	if object.Kind != "Deployment" || object.Metadata.Name != "ready-demo-v2" ||
		object.Spec.Replicas != replicas || object.Spec.Selector.MatchLabels["track"] != "blue" {
		t.Fatal("native patch or transform did not match the expected Deployment")
	}
	containers := object.Spec.Template.Spec.Containers
	if len(containers) != 1 || containers[0].Name != "web" || len(containers[0].Env) != 1 ||
		containers[0].Env[0].Name != "APP_NAME" || containers[0].Env[0].Value != replacement {
		t.Fatal("native replacement did not match the expected target field")
	}
}
