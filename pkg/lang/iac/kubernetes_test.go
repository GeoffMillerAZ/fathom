package iac_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

const kubernetesList = `apiVersion: v1
kind: List
items:
- apiVersion: v1
  kind: Pod
  metadata:
    name: worker
    namespace: explicit
    annotations:
      example.test/text: annotation-payload-canary
  spec:
    serviceAccountName: workload
    containers:
    - name: worker
      image: example.test/team/worker:v1
      securityContext:
        privileged: true
      env:
      - name: TOKEN
        value: environment-canary
      - name: FROM_SECRET
        valueFrom:
          secretKeyRef: {name: settings, key: token}
      command: [command-payload-canary]
      args: [argument-payload-canary]
- apiVersion: v1
  kind: Secret
  metadata:
    name: settings
  stringData:
    token: secret-payload-canary
---
apiVersion: v1
kind: ConfigMap
metadata: {name: defaults}
data:
  config: configmap-payload-canary
`

func TestKubernetesResourceOccurrencesAndValueDisclosure(t *testing.T) {
	for _, values := range []bool{false, true} {
		var options []iac.Option
		if values {
			options = append(options, iac.WithValues())
		}
		set, err := iac.ReadFile(t.Context(), "resources.yaml", []byte(kubernetesList), options...)
		if err != nil || len(set.Resources) != 3 || set.SyntaxErrors != 0 ||
			!slices.Equal(set.Evidence.Read, []string{"resources.yaml"}) {
			t.Fatalf("Kubernetes occurrence read: %+v (%v)", set, err)
		}
		if set.Resources[0].Type != "v1/Pod" || set.Resources[0].Name != "worker" ||
			set.Resources[0].Span.StartLine != 4 || set.Resources[1].Type != "v1/Secret" ||
			set.Resources[2].Type != "v1/ConfigMap" {
			t.Fatalf("typed occurrence identity or source order changed: %+v", set.Resources)
		}
		for _, want := range []struct {
			path  string
			class iac.Class
			value any
		}{
			{"metadata.namespace", iac.ClassLiteral, "explicit"},
			{"spec.serviceAccountName", iac.ClassLiteral, "workload"},
			{"spec.containers[*].securityContext.privileged", iac.ClassLiteral, true},
			{"spec.containers[*].env[*].value", iac.ClassLiteral, nil},
			{"spec.containers[*].env[*].valueFrom.secretKeyRef", iac.ClassReference, nil},
			{"spec.containers[*].command[*]", iac.ClassLiteral, nil},
			{"spec.containers[*].args[*]", iac.ClassLiteral, nil},
		} {
			i := slices.IndexFunc(set.Resources[0].Attrs, func(a iac.Attr) bool { return a.Path == want.path })
			if i < 0 {
				t.Errorf("missing attribute %s", want.path)
				continue
			}
			got := set.Resources[0].Attrs[i]
			if !values {
				want.value = nil
			}
			if got.Class != want.class || got.Value != want.value || got.Span.StartLine < 1 || got.Span.StartCol < 1 {
				t.Errorf("%+v: want class %s and value %v", got, want.class, want.value)
			}
		}
		for _, r := range set.Resources[1:] {
			if slices.ContainsFunc(r.Attrs, func(a iac.Attr) bool { return a.Path == "metadata.namespace" }) {
				t.Errorf("resource %q supplied an unwritten namespace", r.Name)
			}
		}
		wire, err := json.Marshal(set)
		if err != nil || strings.Contains(string(wire), "-canary") {
			t.Fatalf("withheld payload reached the resource output: %v", err)
		}
	}
}

func TestKubernetesResourcePlainSubsetAndPartialRead(t *testing.T) {
	const source = `apiVersion: v1
kind: Pod
metadata: {name: worker}
spec:
  hostNetwork: true
  hostNetwork: false
  hostPID: !!bool true
  serviceAccountName: &incoming opted-in
  schedulerName: *incoming
  nodeName: '${NODE}'
  hostIPC: false
  HostIPC: true
  securityContext:
    <<: {runAsUser: 1000}
---
apiVersion: apps/v1
kind: Deployment
metadata: {generateName: controller-}
---
apiVersion: v1
kind: ConfigMap
metadata: {name: trailing}
data: [
`
	set, err := iac.ReadFile(t.Context(), "partial.yaml", []byte(source), iac.WithValues())
	if err != nil || len(set.Resources) != 1 || len(set.Dropped) != 1 || set.SyntaxErrors == 0 ||
		!slices.Equal(set.Evidence.Unread, []string{"partial.yaml"}) {
		t.Fatalf("partial Kubernetes read: %+v (%v)", set, err)
	}
	for _, want := range []struct {
		path  string
		class iac.Class
	}{
		{"spec.hostNetwork", iac.ClassUnknown},
		{"spec.hostPID", iac.ClassUnknown},
		{"spec.serviceAccountName", iac.ClassUnknown},
		{"spec.schedulerName", iac.ClassUnknown},
		{"spec.nodeName", iac.ClassExpression},
		{"spec.hostIPC", iac.ClassUnknown},
		{"spec.HostIPC", iac.ClassUnknown},
		{"spec.securityContext", iac.ClassUnknown},
	} {
		if !slices.ContainsFunc(set.Resources[0].Attrs, func(a iac.Attr) bool {
			return a.Path == want.path && a.Class == want.class && a.Value == nil
		}) {
			t.Errorf("unsafe value slot %q did not disclose %s", want.path, want.class)
		}
	}
}

func TestKubernetesResourceDoesNotDiscloseForeignPaths(t *testing.T) {
	const src = `apiVersion: example.test/v1
kind: Deployment
metadata:
  name: instance
  labels:
    example.test/team: controls
    'nested.example': {field: label-canary}
spec:
  template:
    spec:
      containers:
      - image: registry.example/team/unit:tag
        securityContext:
          privileged: true
          hostPort: 333
  'selector.matchLabels':
    x: selector-canary
`
	set, err := iac.ReadFile(t.Context(), "foreign.yaml", []byte(src), iac.WithValues())
	if err != nil || len(set.Resources) != 1 {
		t.Fatalf("unreadable custom object: %v", err)
	}
	for _, a := range set.Resources[0].Attrs {
		switch a.Path {
		case "apiVersion", "kind", "metadata.name":
		case `metadata.labels["example.test/team"]`:
			if a.Value != "controls" {
				t.Errorf("ordinary label did not retain its value")
			}
		default:
			if a.Value != nil {
				t.Errorf("foreign path %s gained a value", a.Path)
			}
		}
	}
}

func TestKubernetesResourceRouteUsesDocumentHeaders(t *testing.T) {
	const unrelated = "example: {apiVersion: v1, kind: Pod}\n"
	untyped, err := iac.ReadFile(t.Context(), "unrelated.yaml", []byte(unrelated))
	if _, ok := err.(*iac.NoReaderError); untyped != nil || !ok {
		t.Fatalf("document without Kubernetes headers routed: %+v (%v)", untyped, err)
	}
	const kustomization = "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nresources: []\n"
	unnamed, err := iac.ReadFile(t.Context(), "kustomization.yaml", []byte(kustomization))
	if err != nil || len(unnamed.Resources) != 0 || len(unnamed.Dropped) != 1 || len(unnamed.Evidence.Unknowns) != 1 {
		t.Fatalf("written type with no name did not disclose the missing identity: %+v (%v)", unnamed, err)
	}

}

func TestKubernetesResourceReadsOnlyWrittenFlatTypedListItems(t *testing.T) {
	const list = `apiVersion: v1
kind: ConfigMapList
items:
- apiVersion: v1
  kind: ConfigMap
  metadata: {name: first}
- kind: ConfigMap
  metadata: {name: missing-version}
- apiVersion: v1
  kind: ConfigMap
  metadata: {name: last}
`
	set, err := iac.ReadFile(t.Context(), "configmaps.yaml", []byte(list))
	if err != nil || len(set.Resources) != 2 || len(set.Dropped) != 1 ||
		set.Resources[0].Type != "v1/ConfigMap" || set.Resources[0].Name != "first" ||
		set.Resources[1].Name != "last" || set.Resources[1].Span.StartLine != 9 {
		t.Fatalf("typed List did not retain its two written children and refusal: %+v (%v)", set, err)
	}
}

func TestKubernetesResourceLineBreaksKeepSourceLocations(t *testing.T) {
	const pod = "apiVersion: v1\nkind: Pod\nmetadata: {name: sample}\nspec:\n  containers:\n    - name: app\n      image: image:v1\n"
	const marked = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sample # comment\n}\ndata:\n  config: |\n    first\n    second\n  sibling: value\n"
	read := func(t *testing.T, raw string) string {
		t.Helper()
		result, err := iac.ReadFile(t.Context(), "pod.yaml", []byte(raw), iac.WithValues())
		if err != nil || len(result.Resources) != 1 || result.SyntaxErrors != 0 {
			t.Fatalf("manifest read: %+v (%v)", result, err)
		}
		buf, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		return string(buf)
	}
	wantPod, wantMarked := read(t, pod), read(t, marked)
	for _, tc := range []struct{ name, separator string }{
		{"CRLF", "\r\n"}, {"CR", "\r"}, {"NEL", "\u0085"}, {"LS", "\u2028"}, {"PS", "\u2029"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := read(t, strings.ReplaceAll(pod, "\n", tc.separator)); got != wantPod {
				t.Errorf("changed plain-scalar positions: %s", got)
			}
			if got := read(t, strings.ReplaceAll(marked, "\n", tc.separator)); got != wantMarked {
				t.Errorf("changed block-scalar or flow positions: %s", got)
			}
		})
	}
}

func TestKubernetesResourceImagePartsHaveClosedAdmissionAndSixKeys(t *testing.T) {
	const pod = "apiVersion: v1\nkind: Pod\nmetadata: {name: sample}\nspec:\n  containers:\n    - name: app\n      image: "
	for _, tc := range []struct {
		name, image string
		class       iac.Class
		pin         string
	}{
		{"tag", "registry.example/test:v1", iac.ClassLiteral, "tag"},
		{"registry-label-hyphens", "reg--istry.example/test:v1", iac.ClassUnknown, "unknown"},
		{"expression", "${IMAGE}", iac.ClassExpression, "unknown"},
		{"non-string", "42", iac.ClassUnknown, "unknown"},
		{"maximum-name", strings.Repeat("a", 255), iac.ClassLiteral, "untagged"},
		{"overlong-name", strings.Repeat("a", 256), iac.ClassUnknown, "unknown"},
		{"unsupported-digest", "registry.example/test@sha999:" + strings.Repeat("a", 64), iac.ClassUnknown, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, values := range []bool{false, true} {
				var opts []iac.Option
				if values {
					opts = append(opts, iac.WithValues())
				}
				result, err := iac.ReadFile(t.Context(), "pod.yaml", []byte(pod+tc.image+"\n"), opts...)
				if err != nil || len(result.Resources) != 1 {
					t.Fatalf("image read: %+v (%v)", result, err)
				}
				const prefix = "spec.containers[*].image"
				got := map[string]iac.Attr{}
				for _, attr := range result.Resources[0].Attrs {
					if attr.Path == prefix {
						if attr.Class != tc.class || attr.Value != nil {
							t.Errorf("source image attr: %+v", attr)
						}
					}
					if key, ok := strings.CutPrefix(attr.Path, prefix+"."); ok {
						got[key] = attr
					}
				}
				if len(got) != 6 {
					t.Fatalf("image slots: %+v", got)
				}
				partClass := iac.ClassLiteral
				if tc.pin == "unknown" {
					partClass = iac.ClassUnknown
				}
				for _, key := range []string{"registry", "repository", "tag", "digest", "pin_class", "value_class"} {
					attr, exists := got[key]
					if !exists || attr.Class != partClass || attr.Span.StartLine != 7 {
						t.Errorf("%s has no typed location: %+v", key, attr)
					}
					if (!values || tc.pin == "unknown") && attr.Value != nil {
						t.Errorf("read disclosed withheld %s", key)
					}
				}
				if values && tc.pin != "unknown" && (got["pin_class"].Value != tc.pin || got["value_class"].Value != string(tc.class) ||
					got["digest"].Value != "") {
					t.Errorf("pin, class or absent digest differs: %+v", got)
				}

			}
		})
	}
}

func TestKubernetesResourcePolicyUsesSeparatelyWrittenTypeFields(t *testing.T) {
	const body = `
metadata: {name: sample}
spec:
  replicas: 2
  template:
    spec:
      containers:
        - name: test
          image: registry.example/test:v1
          envFrom: [{secretRef: {name: settings}}]
`
	for _, tc := range []struct {
		header string
		known  bool
	}{
		{"apiVersion: apps/v1\nkind: Deployment", true},
		{"apiVersion: apps\nkind: v1/Deployment", false},
	} {
		result, err := iac.ReadFile(t.Context(), "workload.yaml", []byte(tc.header+body), iac.WithValues())
		if err != nil || len(result.Resources) != 1 || result.Resources[0].Type != "apps/v1/Deployment" {
			t.Fatalf("written identity: %+v (%v)", result, err)
		}
		var replicas, images, wiring bool
		for _, attr := range result.Resources[0].Attrs {
			replicas = replicas || attr.Path == "spec.replicas" && attr.Value != nil
			images = images || strings.HasSuffix(attr.Path, ".image.pin_class")
			wiring = wiring || attr.Class == iac.ClassReference
		}
		if replicas != tc.known || images != tc.known || wiring != tc.known {
			t.Errorf("type shape %q gives replica=%v images=%v wiring=%v", tc.header, replicas, images, wiring)
		}
	}
}

func TestKubernetesResourceTypedListRefusalKeepsWrapperOut(t *testing.T) {
	const input = `apiVersion: v1
kind: ConfigMapList
metadata: {name: wrapper}
items: %s
  - apiVersion: v1
    kind: ConfigMap
    metadata: {name: child}
`
	for _, tc := range []struct {
		tag   string
		plain bool
	}{{"", true}, {"!!seq", false}} {
		src := strings.Replace(input, "%s", tc.tag, 1)
		got, err := iac.ReadFile(t.Context(), "list.yaml", []byte(src), iac.WithValues())
		if err != nil {
			t.Fatal(err)
		}
		if tc.plain {
			if len(got.Resources) != 1 || got.Resources[0].Name != "child" || len(got.Dropped) != 0 {
				t.Errorf("plain typed list: %+v", got)
			}
		} else if len(got.Resources) != 0 || !slices.Equal(got.Dropped, []iac.Dropped{{Name: "document[1]"}}) ||
			!slices.Equal(got.Evidence.Unread, []string{"list.yaml"}) {
			t.Errorf("tagged items exposed a wrapper: %+v", got)
		}
	}
}

func TestKubernetesResourceBOMRetainsAuthoredColumns(t *testing.T) {
	const manifest = "\ufeffapiVersion: v1\nkind: Pod\nmetadata: {name: sample}\n"
	result, err := iac.ReadFile(t.Context(), "bom.yaml", []byte(manifest), iac.WithValues())
	if err != nil || len(result.Resources) != 1 {
		t.Fatalf("BOM manifest read: %+v (%v)", result, err)
	}
	resource := result.Resources[0]
	if resource.Span.StartLine != 1 || resource.Span.StartCol != 2 {
		t.Errorf("authored BOM contribution missing from resource span: %+v", resource.Span)
	}
	for _, attr := range resource.Attrs {
		switch attr.Path {
		case "apiVersion":
			if attr.Span.StartCol != 2 || attr.Span.EndCol != 16 {
				t.Errorf("first line span includes the wrong bytes: %+v", attr.Span)
			}
		case "kind":
			if attr.Span.StartLine != 2 || attr.Span.StartCol != 1 {
				t.Errorf("BOM changed a later line: %+v", attr.Span)
			}
		}
	}
}

func TestResourceRootIdentityDisambiguatesYAMLReaders(t *testing.T) {
	const kube = "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: sample}\n"
	for _, tc := range []struct {
		name, source string
		wantTool     string
	}{
		{"payload-marker", kube + "data: {AWSTemplateFormatVersion: '2010-09-09'}\n", "kubernetes"},
		{"payload-resources", kube + "data: {Resources: {Bucket: {Type: 'AWS::S3::Bucket'}}}\n", "kubernetes"},
		{"cfn-with-kube-nested", "AWSTemplateFormatVersion: '2010-09-09'\nMetadata: {apiVersion: v1, kind: Pod}\nResources: {Bucket: {Type: 'AWS::S3::Bucket'}}\n", "cloudformation"},
		{"cfn-typed-resource-only", "Metadata: {apiVersion: v1, kind: Pod}\nResources: {Bucket: {Type: 'AWS::S3::Bucket'}}\n", "cloudformation"},
		{"two-root-identities", kube + "AWSTemplateFormatVersion: '2010-09-09'\n", ""},
		{"separate-root-identities", kube + "---\nAWSTemplateFormatVersion: '2010-09-09'\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := iac.ReadFile(t.Context(), "root.yaml", []byte(tc.source), iac.WithValues())
			if tc.wantTool == "" {
				if result != nil || err == nil || !strings.Contains(err.Error(), "ambiguous resource format") {
					t.Fatalf("ambiguous resource read: %+v (%v)", result, err)
				}
				return
			}
			if err != nil || len(result.Resources) != 1 || string(result.Resources[0].Tool) != tc.wantTool {
				t.Fatalf("root identity read: %+v (%v), want %s", result, err, tc.wantTool)
			}
			for _, attr := range result.Resources[0].Attrs {
				if strings.HasPrefix(attr.Path, "data.") && attr.Value != nil {
					t.Errorf("payload admission disclosed an attribute: %+v", attr)
				}
			}
		})
	}
}

func TestResourceRootIdentityPreservesCloudFormationJSON(t *testing.T) {
	const source = `{"AWSTemplateFormatVersion":"2010-09-09","Metadata":{"apiVersion":"v1","kind":"Pod","note":"left\/right"},"Resources":{"Bucket":{"Type":"AWS::S3::Bucket"}}}`
	for _, opts := range [][]iac.Option{nil, {iac.WithValues()}} {
		got, err := iac.ReadFile(t.Context(), "template.json", []byte(source), opts...)
		if err != nil || got == nil || len(got.Resources) != 1 || got.Resources[0].Type != "AWS::S3::Bucket" {
			t.Fatalf("CloudFormation JSON read: %+v (%v)", got, err)
		}
	}
}

func TestResourceRootIdentityRefusesQuotedCompetingRoots(t *testing.T) {
	const pod = "apiVersion: v1\nkind: Pod\nmetadata: {name: sample}\n"
	for _, source := range []string{
		pod + "'AWSTemplateFormatVersion': '2010-09-09'\n",
		pod + "---\n'AWSTemplateFormatVersion': '2010-09-09'\n",
		"\"AWSTemplateFormatVersio\\x6e\": '2010-09-09'\n---\n" + pod,
	} {
		got, err := iac.ReadFile(t.Context(), "resource.yaml", []byte(source))
		if got != nil || err == nil || !strings.Contains(err.Error(), "ambiguous resource format") {
			t.Errorf("competing roots: %+v (%v) for %q", got, err, source)
		}
	}
}

func TestKubernetesResourceMultilinePlainFlowSpans(t *testing.T) {
	for _, lines := range [][]string{
		{"apiVersion: v1", "kind: ConfigMap", "metadata: {name: sample}", "data: {file: first", "    second}"},
		{"apiVersion: v1", "kind: ConfigMap", "metadata: {name: sample}", "data: {file: first", "", "    second}"},
	} {
		for _, newline := range []string{"\n", "\r\n", "\r", "\u0085", "\u2028", "\u2029"} {
			src := strings.Join(lines, newline) + newline
			result, err := iac.ReadFile(t.Context(), "flow.yaml", []byte(src), iac.WithValues())
			if err != nil || result == nil || len(result.Resources) != 1 {
				t.Fatalf("multiline flow: %+v (%v)", result, err)
			}
			resource := result.Resources[0]
			if resource.Span.EndLine != len(lines) || resource.Span.EndCol != 12 {
				t.Errorf("resource ended before the closing brace: %+v", resource.Span)
			}
			index := slices.IndexFunc(resource.Attrs, func(a iac.Attr) bool { return a.Path == "data.file" })
			if index < 0 {
				t.Fatal("missing data.file classification")
			}
			attr := resource.Attrs[index]
			if attr.Span.StartLine != 4 || attr.Span.StartCol != 8 || attr.Span.EndLine != len(lines) ||
				attr.Span.EndCol != 11 || attr.Value != nil {
				t.Errorf("multiline flow attribute extent or disclosure changed: %+v", attr)
			}
		}
	}
}

func TestKubernetesResourceFlowRootIsOneUnknown(t *testing.T) {
	for _, source := range []string{
		`{apiVersion: v1, kind: Pod, metadata: {name: withheld}}`,
		`{"apiVersio\u006e":"v1","kind":"Pod","metadata":{"name":"withheld"}}`,
		"---\n{apiVersion: v1, kind: Pod, metadata: {name: withheld}}\n...\n",
		"\ufeff--- {apiVersion: v1, kind: Pod, metadata: {name: withheld}} # end\n",
		`{apiVersion: v1, kind: ConfigMap, metadata: {name: withheld}, data: {AWSTemplateFormatVersion: '2010-09-09'}}`,
	} {
		for _, opts := range [][]iac.Option{nil, {iac.WithValues()}} {
			set, err := iac.ReadFile(t.Context(), "pod.yaml", []byte(source), opts...)
			if err != nil || set == nil || len(set.Resources) != 0 || len(set.Dropped) != 0 || set.SyntaxErrors != 0 ||
				len(set.Evidence.Unknowns) != 1 || set.Evidence.Unknowns[0].Code != iac.UnknownUnsupportedForm ||
				!slices.Equal(set.Evidence.Unread, []string{"pod.yaml"}) || len(set.Evidence.Read) != 0 {
				t.Errorf("flow-style root did not return one explicit unknown: %+v (%v)", set, err)
			}
		}
	}
}

func TestKubernetesResourceRootRequiresPlainIdentities(t *testing.T) {
	for _, source := range []string{
		"apiVersion: &api v1\nkind: Pod\nmetadata: {name: skipped}\n",
		"apiVersion: v1\nkind: !!str Pod\nmetadata: {name: skipped}\n",
		"apiVersion: v1\napiVersion: v1\nkind: Pod\nmetadata: {name: skipped}\n",
		"apiVersion: v1\nkind: Pod\nKind: Pod\nmetadata: {name: skipped}\n",
		"apiVersion: v1\nkind: Pod\n<<: {metadata: {name: skipped}}\n",
	} {
		got, err := iac.ReadFile(t.Context(), "pod.yaml", []byte(source), iac.WithValues())
		if err != nil || got == nil || len(got.Resources) != 0 || len(got.Dropped) != 1 ||
			len(got.Evidence.Unknowns) != 1 || got.Evidence.Unknowns[0].Code != iac.UnknownUnsupportedForm {
			t.Errorf("nonplain root: %+v (%v)", got, err)
		}
	}
}

func TestKubernetesResourceFlowRootRefusalPreservesBlockSiblings(t *testing.T) {
	const yaml = "apiVersion: v1\nkind: Pod\nmetadata: {name: sample}\n"
	const json = `{ "apiVersio\u006e": "v1", "kind": "Pod", "metadata": {"name":"withheld","note":"left/right"} }`
	raw := yaml + "---\n" + json + "\n---\n" + strings.Replace(yaml, "sample", "after", 1)
	for _, opts := range [][]iac.Option{nil, {iac.WithValues()}} {
		got, err := iac.ReadFile(t.Context(), "stream.yaml", []byte(raw), opts...)
		if err != nil || got == nil || len(got.Resources) != 2 || got.Resources[0].Name != "sample" ||
			got.Resources[1].Name != "after" || got.Resources[1].Span.StartLine != 7 || got.SyntaxErrors != 0 ||
			len(got.Evidence.Unknowns) != 1 || got.Evidence.Unknowns[0].Code != iac.UnknownUnsupportedForm ||
			got.Evidence.Unknowns[0].Span.StartLine != 5 || len(got.Dropped) != 0 {
			t.Errorf("a flow-root refusal lost actual YAML siblings or their positions: %+v (%v)", got, err)
		}
	}
}

func TestResourceRootIdentityPreservesTruncatedCloudFormationJSON(t *testing.T) {
	for _, opts := range [][]iac.Option{nil, {iac.WithValues()}} {
		got, err := iac.ReadFile(t.Context(), "template.json", []byte(`{"AWSTemplateFormatVersion":`), opts...)
		if err != nil || got == nil || got.SyntaxErrors != 1 || len(got.Evidence.Read) != 0 ||
			!slices.Equal(got.Evidence.Unread, []string{"template.json"}) || len(got.Resources) != 0 ||
			len(got.Evidence.Unknowns) != 1 || got.Evidence.Unknowns[0].Code != iac.UnknownSyntax {
			t.Errorf("truncated CloudFormation result: %+v (%v)", got, err)
		}
	}
}
