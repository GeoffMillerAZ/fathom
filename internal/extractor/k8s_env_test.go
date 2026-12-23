package extractor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const k8sEnvManifest = `apiVersion: apps/v1
kind: Deployment
metadata: {name: web}
x-shared: &shared
  - {name: SHARED, value: WITHHELD_shared}
x-base: &base {name: MERGED, value: WITHHELD_merged}
spec:
  template:
    spec:
      initContainers:
        - name: init
          env: *shared
      containers:
        - name: app
          env:
            - {name: DB_PASSWORD, value: WITHHELD_password}
            - {name: API_TOKEN, value: ""}
            - name: FROM_SECRET
              valueFrom: {secretKeyRef: {name: s, key: k}}
            - name: FROM_CONFIG
              valueFrom: {configMapKeyRef: {name: c, key: k}}
            - name: FROM_FIELD
              valueFrom: {fieldRef: {fieldPath: metadata.name}}
            - name: FROM_RESOURCE
              valueFrom: {resourceFieldRef: {resource: limits.cpu}}
            - {name: URL, value: "http://$(HOST)/WITHHELD"}
            - {name: ESCAPED, value: "$$(HOST)"}
            - {name: BOTH, value: WITHHELD_both, valueFrom: {fieldRef: {fieldPath: metadata.name}}}
            - {name: "WITHHELD name", value: x}
            - <<: *base
            - {name: NOTHING}
          envFrom:
            - secretRef: {name: app-secret}
            - configMapRef: {name: app-config}
              prefix: P_
            - configMapRef: {name: "Not An Object"}
`

func k8sEnvFacts(t *testing.T, source string) (DocResult, []string) {
	t.Helper()
	got, err := NewK8sExtractor().ExtractDoorDoc("test", "deployment.yaml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, f := range got.Facts {
		if strings.HasPrefix(f.Key, "k8s.env") {
			lines = append(lines, fmt.Sprintf("%d %s=%s", f.Line, f.Key, f.Value))
		}
	}
	return got, lines
}

func TestReadK8sEnvironment(t *testing.T) {
	got, lines := k8sEnvFacts(t, k8sEnvManifest)
	want := []string{
		"5 k8s.env.initContainers.init.0.SHARED.value_class=literal",
		"16 k8s.env.containers.app.0.DB_PASSWORD.value_class=literal",
		"16 k8s.env.containers.app.0.DB_PASSWORD.cleartext=true",
		"17 k8s.env.containers.app.1.API_TOKEN.value_class=literal",
		"18 k8s.env.containers.app.2.FROM_SECRET.value_class=secret-reference",
		"20 k8s.env.containers.app.3.FROM_CONFIG.value_class=config-reference",
		"22 k8s.env.containers.app.4.FROM_FIELD.value_class=field-reference",
		"24 k8s.env.containers.app.5.FROM_RESOURCE.value_class=field-reference",
		"26 k8s.env.containers.app.6.URL.value_class=expression",
		"27 k8s.env.containers.app.7.ESCAPED.value_class=literal",
		"28 k8s.env.containers.app.8.BOTH.value_class=unknown",
		"30 k8s.env.containers.app.10.MERGED.value_class=literal",
		"31 k8s.env.containers.app.11.NOTHING.value_class=literal",
		"33 k8s.envfrom.containers.app.0.value_class=secret-reference",
		"33 k8s.envfrom.containers.app.0.object=app-secret",
		"34 k8s.envfrom.containers.app.1.value_class=config-reference",
		"34 k8s.envfrom.containers.app.1.object=app-config",
		"36 k8s.envfrom.containers.app.2.value_class=config-reference",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("facts:\n%s", strings.Join(lines, "\n"))
	}
	for _, u := range []DocUnresolved{
		{From: "Deployment/web", Edge: "k8s.env.containers.app.8.BOTH", Reason: "value-and-value-from", Line: 28},
		{From: "Deployment/web", Edge: "k8s.env.containers.app.9", Reason: "name-withheld", Line: 29},
		{From: "Deployment/web", Edge: "k8s.envfrom.containers.app.2", Reason: "name-withheld", Line: 36},
	} {
		if !slices.Contains(got.Unresolved, u) {
			t.Errorf("missing %+v in %+v", u, got.Unresolved)
		}
	}
	if got.Incomplete != "" {
		t.Errorf("incomplete = %q", got.Incomplete)
	}
	if raw, err := json.Marshal(got); err != nil || strings.Contains(string(raw), "WITHHELD") {
		t.Errorf("a value left: %v %s", err, raw)
	}
}

func TestReadK8sEnvironmentGapsAreIncomplete(t *testing.T) {
	const head = "apiVersion: v1\nkind: Pod\nmetadata: {name: p}\nspec:\n  containers:\n    - name: c\n"
	for name, body := range map[string]string{
		"env is no list":     "      env: {{ toYaml .Values.env }}\n",
		"entry is no object": "      env: [WITHHELD]\n",
		"envFrom is no list": "      envFrom: WITHHELD\n",
		"containers is text": "  initContainers: '{{ WITHHELD }}'\n",
		"containers is map":  "  initContainers: {name: WITHHELD}\n",
	} {
		got, lines := k8sEnvFacts(t, head+body)
		if got.Incomplete == "" || len(lines) != 0 {
			t.Errorf("%s: incomplete %q, facts %v", name, got.Incomplete, lines)
		}
	}
	for _, body := range []string{"spec: {containers: WITHHELD}\n", "spec: {template: {spec: {containers: {a: b}}}}\n"} {
		if got, _ := k8sEnvFacts(t, "apiVersion: v1\nkind: Pod\nmetadata: {name: p}\n"+body); got.Incomplete == "" {
			t.Errorf("%s: read whole", body)
		}
	}
	var wide strings.Builder
	wide.WriteString("apiVersion: v1\nkind: Pod\nmetadata: {name: p}\nx: &e\n")
	for range 200 {
		wide.WriteString("  - {name: A}\n")
	}
	wide.WriteString("spec:\n  containers:\n")
	for range 200 {
		wide.WriteString("    - {name: c, env: *e}\n")
	}
	got, lines := k8sEnvFacts(t, wide.String())
	if got.Incomplete == "" || len(lines) != maxK8sEnvEntries {
		t.Errorf("aliased lists: incomplete %q, %d facts", got.Incomplete, len(lines))
	}
}

// The expected slots are what the k8s.io/api typed structs read from the same
// fixtures. calibration/oracles/lang-library/lp2-48a writes them with -record.
func TestK8sEnvironmentAgreesWithDecoder(t *testing.T) {
	files, err := filepath.Glob("testdata/k8senv/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	var got []string
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		res, err := NewK8sExtractor().ExtractDoorDoc("test", filepath.Base(file), src)
		if err != nil || res.Incomplete != "" {
			t.Fatalf("%s: %q, %v", file, res.Incomplete, err)
		}
		for _, f := range res.Facts {
			parts := strings.SplitN(f.Key, ".", 6)
			if len(parts) != 6 || parts[1] != "env" && parts[1] != "envfrom" {
				continue
			}
			list := parts[2] + "." + parts[3]
			var row string
			if name, ok := strings.CutSuffix(parts[5], ".value_class"); parts[1] == "env" {
				if !ok {
					continue // the cleartext mark is no slot
				}
				row = fmt.Sprintf("env %s %s %s %s %s", f.Entity, list, parts[4], name, f.Value)
			} else {
				kind := "envfrom"
				if parts[5] == "object" {
					kind = "object"
				}
				row = fmt.Sprintf("%s %s %s %s %s", kind, f.Entity, list, parts[4], f.Value)
			}
			got = append(got, filepath.Base(file)+" "+row)
		}
	}
	slices.Sort(got)
	raw, err := os.ReadFile("testdata/k8senv/decoder.txt")
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Split(strings.TrimSpace(string(raw)), "\n"); !slices.Equal(got, want) {
		t.Errorf("slots differ from the decoder\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), raw)
	}
}

func TestReadK8sEnvironmentInListItemsAndPodTemplates(t *testing.T) {
	_, lines := k8sEnvFacts(t, `apiVersion: v1
kind: List
items:
  - apiVersion: v1
    kind: PodTemplate
    metadata: {name: t}
    template: {spec: {containers: [{name: "Bad Name", env: [{name: A}]}]}}
`)
	want := []string{"7 k8s.env.containers._0.0.A.value_class=literal"}
	if !slices.Equal(lines, want) {
		t.Errorf("facts = %v", lines)
	}
}
