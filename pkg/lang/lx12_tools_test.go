package lang_test

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Each row names an authored site. Distinct strategies can refer to the
// same operand. Only the exact same-file test can yield a file key.
func TestLX12ToolFileKeys(t *testing.T) {
	r := newReader(t)
	type site struct {
		edge, target, strategy, reason string
		line                           int
	}
	const missing = "no-file-match"
	const strategy = "strategy-target"
	for _, tc := range []struct {
		dialect, path, source string
		want                  []site
	}{
		{"dockerfile", "Dockerfile", "FROM alpine:3 AS base\nFROM base AS build\nCOPY --from=base /bin /out\n",
			[]site{{"call", "alpine", "", missing, 1}, {"docker.base_image", "alpine:3", "", "external-image", 1},
				{"call", "base", "", "", 2}, {"docker.from_stage", "base", "", "", 2}, {"docker.copy_from", "base", "", "", 3}}},
		{"cloudformation", "tiny.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  Bucket: {Type: 'AWS::S3::Bucket'}\n  Child:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      TemplateURL: './nested.yaml'\nOutputs:\n  Bucket:\n    Value: !Ref Bucket\n  Result:\n    Value: !Ref Child\n",
			[]site{{"ref", "Bucket", "", "ambiguous-file-match", 10}, {"nested_stack", "nested.yaml", "repo-path", strategy, 7},
				{"ref", "Child", "", "", 12}}},
		{"github-actions", ".github/workflows/ci.yml", "on: push\njobs:\n  build:\n    needs: [absent, absent, test]\n    runs-on: ubuntu-latest\n  test:\n    runs-on: ubuntu-latest\n",
			[]site{{"needs", "absent", "", missing, 4}, {"needs", "absent", "", missing, 4}, {"needs", "test", "", "", 4}}},
		{"docker-compose", "compose.yaml", "services:\n  app:\n    image: worker:v1\n    depends_on: [absent, db]\n  db: {}\n",
			[]site{{"runs", "worker:v1", "image-ref", strategy, 3}, {"depends_on", "absent", "", missing, 4}, {"depends_on", "db", "", "", 4}}},
		{"kubernetes", "pod.yaml", "apiVersion: v1\nkind: Pod\nmetadata: {name: worker}\nspec:\n  serviceAccountName: absent\n  containers:\n    - name: app\n      image: demo:1\n",
			[]site{{"service_account", "absent", "entity-name", strategy, 5}, {"runs", "demo:1", "image-ref", strategy, 8}}},
		{"helm", "chart/templates/u.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ include \"missing\" . }}\n",
			[]site{{"include", "missing", "template-name", strategy, 4}}},
		{"kustomize", "kustomization.yaml", "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nresources:\n  - missing.yaml\n",
			[]site{{"resource", "missing.yaml", "repo-path", strategy, 4}, {"resource", "missing.yaml", "", "", 4}}},
		{"terraform", "u.tf", "output \"probe\" {\n  value = var.missing\n}\n",
			[]site{{"references", "terraform.address=var.missing", "label-selector", strategy, 2}, {"references", "var.missing", "", missing, 2}}},
	} {
		t.Run(tc.dialect, func(t *testing.T) {
			res := extract(t, r, tc.path, tc.source, "chart/Chart.yaml")
			if res.Dialect != tc.dialect || res.Skipped != "" || res.Incomplete || len(res.Unresolved) > 0 {
				t.Fatalf("wrong dialect, incomplete, or duplicated: %+v", res)
			}
			checkJoins(t, res)
			want := slices.Clone(tc.want)
			for _, ref := range res.References {
				reason, present := callGround(t, ref)
				got := site{ref.Edge, ref.To, ref.Strategy, reason, ref.Line}
				i := slices.Index(want, got)
				if i < 0 || present != (ref.ToKey == "") || reason != ref.ToKeyReason {
					t.Errorf("unexpected site %+v, key %q", got, ref.ToKey)
					continue
				}
				want = slices.Delete(want, i, i+1)
			}
			if len(want) > 0 {
				t.Errorf("missing sites: %+v", want)
			}
		})
	}
}

// The name of one service is also the fully qualified key of another.
func TestLX12ToolKeyCollision(t *testing.T) {
	const source = "services:\n  app:\n    depends_on: [compose.db]\n  db: {}\n  compose.db: {}\n"
	res := extract(t, newReader(t), "compose.yaml", source)
	checkJoins(t, res)
	if len(res.References) != 1 {
		t.Fatalf("references: %+v", res.References)
	}
	r := res.References[0]
	if r.To != "compose.db" || r.Line != 3 || r.ToKey != "" || r.ToKeyReason != "ambiguous-file-match" {
		t.Errorf("file join: %+v", r)
	}
	// The in-file-name strategy joins the declared name, not a symbol key.
	links := view.Links([]view.FileResult{{Path: "compose.yaml", Src: []byte(source), Result: res}})
	if len(links) != 1 || links[0].Strategy != "in-file-name" || links[0].Status != "linked" ||
		links[0].To == nil || links[0].To.Key != "compose.db" || links[0].From.Key != "compose.app" {
		t.Fatalf("project lookup: %+v", links)
	}
}

// A FROM without an alias can have the same spelling as the stage.
// The image itself is external even then.
func TestLX12DockerBaseImageSkipsStage(t *testing.T) {
	got := extract(t, newReader(t), "Dockerfile", "FROM alpine\n")
	ref := refTo(t, got, "alpine", "docker.base_image")
	if ref.ToKey != "" || ref.ToKeyReason != "external-image" || ref.Line != 1 || ref.Strategy != "" {
		t.Fatalf("image joined as a stage: %+v", ref)
	}
}
