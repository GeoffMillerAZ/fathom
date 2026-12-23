package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// configKeyRows lists each key check as "path:line subject key outcome".
func configKeyRows(t *testing.T, dir string) []string {
	t.Helper()
	tree := view.ReadTree(context.Background(), os.DirFS(dir), view.TreeOptions{})
	var rows []string
	for _, link := range view.Links(tree.Files) {
		for _, check := range link.Checks {
			if strings.HasSuffix(check.Subject, "-key") {
				rows = append(rows, fmt.Sprintf("%s:%d %s %s %s", link.From.Path, link.Line, check.Subject, check.Name, check.Outcome))
			}
		}
	}
	slices.Sort(rows)
	return rows
}

func TestConfigKeyChecks(t *testing.T) {
	want := []string{
		"app/deployment.yaml:12 configmap-key LOG_LEVEL declared",
		"app/deployment.yaml:13 configmap-key MISSING undeclared",
		"app/deployment.yaml:14 configmap-key GONE optional-undeclared",
		"app/deployment.yaml:15 secret-key DB_PASSWORD declared",
		"app/deployment.yaml:16 configmap-key MODE declared",
		"app/deployment.yaml:17 configmap-key DB_PASSWORD declared",
		"app/deployment.yaml:18 configmap-key ANY unknown",
		"app/deployment.yaml:19 configmap-key ANY unknown",
		"app/deployment.yaml:20 secret-key api-token declared",
		"app/deployment.yaml:24 configmap-key nope.ini undeclared",
		"app/deployment.yaml:24 configmap-key renamed.conf declared",
		"app/deployment.yaml:24 configmap-key settings.ini declared",
		"app/deployment.yaml:33 configmap-key blob declared",
		"inlined/deployment.yaml:11 configmap-key A unknown",
		"overlay/cronjob.yaml:16 configmap-key B unknown",
		"overlay/cronjob.yaml:17 configmap-key A declared",
		"overlay/cronjob.yaml:18 configmap-key B undeclared",
		"plain/one.yaml:10 configmap-key A declared",
		"plain/one.yaml:11 configmap-key A unknown",
		"rekeyed/deployment.yaml:11 configmap-key A unknown",
		"rekeyed/patch.yaml:11 configmap-key B unknown",
		"remounted/deployment.yaml:11 configmap-key A unknown",
		"remounted/deployment.yaml:13 configmap-key A unknown",
		"renamed/patch.yaml:9 configmap-key B declared",
		"renamed/pod.yaml:10 configmap-key A unknown",
		"replaced/deployment.yaml:11 configmap-key A unknown",
		"replacing/deployment.yaml:11 configmap-key A unknown",
		"token/pod.yaml:21 secret-key token unknown",
		"tokengen/pod.yaml:13 secret-key token unknown",
	}
	got := configKeyRows(t, "testdata/configkeys")
	if !slices.Equal(got, want) {
		t.Fatalf("checks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The native answers are what kustomize build renders, or what the k8s.io/api
// decoder reads where no kustomization exists
// (calibration/oracles/lang-library/lp2-59a). Every definite check must be one.
func TestConfigKeyChecksAgreeWithRenderedObjects(t *testing.T) {
	raw, err := os.ReadFile("testdata/configkeys-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []string
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	definite := 0
	for _, row := range configKeyRows(t, "testdata/configkeys") {
		at, outcome := row[:strings.LastIndex(row, " ")], row[strings.LastIndex(row, " ")+1:]
		if outcome == "unknown" {
			continue
		}
		definite++
		answer := "declared"
		if outcome != answer {
			answer = "undeclared"
		}
		if !slices.Contains(native, at+" "+answer) {
			t.Errorf("%s is not a native answer", row)
		}
	}
	if definite*2 < len(native) {
		t.Fatalf("%d of %d native references are definite", definite, len(native))
	}
}
