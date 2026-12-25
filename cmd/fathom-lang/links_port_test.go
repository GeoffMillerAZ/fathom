package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// portTree is a tree whose manifests declare the port name PORT once and use
// it once. edge and status are what the valid tree reads.
type portTree struct {
	edge, status string
	files        map[string]string
}

func portTrees() map[string]portTree {
	service := func(meta, spec string) string {
		return "apiVersion: v1\nkind: Service\nmetadata: {name: web" + meta + "}\nspec: {selector: {app: web}, ports: [" + spec + "]}\n"
	}
	target := "{port: 80, targetPort: web}"
	workload := func(apiVersion, kind, meta, pod string) string {
		return "apiVersion: " + apiVersion + "\nkind: " + kind + "\nmetadata: {name: web" + meta + "}\nspec: {template: {metadata: {labels: {app: web}}, spec: " + pod + "}}\n"
	}
	containers := "{containers: [{name: a, ports: [{name: PORT, containerPort: 8080}]}]}"
	ns := ", namespace: shop"
	out := map[string]portTree{}
	add := func(name, edge, status string, files ...string) {
		tree := portTree{edge, status, map[string]string{}}
		for i, src := range files {
			tree.files[string(rune('a'+i))+".yaml"] = src
		}
		out[name] = tree
	}
	for _, scope := range []struct{ name, meta, status string }{{"namespaced", ns, "linked"}, {"no-namespace", "", "candidate"}} {
		for _, kind := range [][2]string{{"apps/v1", "Deployment"}, {"apps/v1", "StatefulSet"}, {"apps/v1", "DaemonSet"}, {"apps/v1", "ReplicaSet"}, {"batch/v1", "Job"}} {
			add(scope.name+" "+kind[1], "target-port", scope.status,
				service(scope.meta, target), workload(kind[0], kind[1], scope.meta, containers))
		}
		add(scope.name+" pod", "target-port", scope.status, service(scope.meta, target),
			"apiVersion: v1\nkind: Pod\nmetadata: {name: web, labels: {app: web}"+scope.meta+"}\nspec: "+containers+"\n")
		add(scope.name+" sidecar", "target-port", scope.status, service(scope.meta, target),
			workload("apps/v1", "Deployment", scope.meta, "{containers: [{name: a}], initContainers: [{name: s, restartPolicy: Always, ports: [{name: PORT, containerPort: 1}]}]}"))
		add(scope.name+" second port", "target-port", scope.status, service(scope.meta, "{name: n, port: 1, targetPort: 1}, "+target),
			workload("apps/v1", "Deployment", scope.meta, "{containers: [{name: a, ports: [{containerPort: 1}]}, {name: b, ports: [{name: other, containerPort: 2}, {name: PORT, containerPort: 3}]}]}"))
		backend := "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata: {name: web" + scope.meta + "}\nspec: "
		declares := service(scope.meta, "{name: PORT, port: 80}")
		add(scope.name+" ingress rule", "backend-port", scope.status,
			backend+"{rules: [{http: {paths: [{path: /, pathType: Prefix, backend: {service: {name: web, port: {name: web}}}}]}}]}\n", declares)
		add(scope.name+" ingress default", "backend-port", scope.status,
			backend+"{defaultBackend: {service: {name: web, port: {name: web}}}}\n", declares)
	}
	return out
}

func portRows(t *testing.T, files map[string]string, broken bool) (rows []string, code int) {
	t.Helper()
	root := t.TempDir()
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"links", "-root", root, "-family", "kubernetes"}
	if broken {
		args = append(args, "-broken")
	}
	out, stderr, code := runCmd(t, args...)
	var report linksReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, link := range report.Links {
		if strings.HasSuffix(link.Edge, "-port") {
			rows = append(rows, strings.TrimSpace(link.Edge+" "+link.Status+" "+link.Reason))
		}
	}
	return rows, code
}

func portWith(files map[string]string, name string) map[string]string {
	out := map[string]string{}
	for path, src := range files {
		out[path] = strings.ReplaceAll(src, "PORT", name)
	}
	return out
}

func TestPortNameLinks(t *testing.T) {
	trees := portTrees()
	if len(trees) != 20 {
		t.Fatalf("%d trees, want 20", len(trees))
	}
	for name, tree := range trees {
		rows, code := portRows(t, portWith(tree.files, "web"), false)
		if want := []string{tree.edge + " " + tree.status}; code != 0 || !slices.Equal(rows, want) {
			t.Errorf("%s valid: exit %d, %q, want %q", name, code, rows, want)
		}
		if rows, code = portRows(t, portWith(tree.files, "web"), true); code != 0 || len(rows) != 0 {
			t.Errorf("%s valid -broken: exit %d, %q", name, code, rows)
		}
		rows, code = portRows(t, portWith(tree.files, "web-renamed"), true)
		if want := []string{tree.edge + " missing port-not-declared"}; code != 1 || !slices.Equal(rows, want) {
			t.Errorf("%s renamed: exit %d, %q, want %q", name, code, rows, want)
		}
	}
}

func TestPortNameLinksUnknown(t *testing.T) {
	const service = "apiVersion: v1\nkind: Service\nmetadata: {name: web, namespace: shop}\nspec: {selector: {app: web}, ports: [{port: 80, targetPort: web}]}\n"
	pod := func(meta, labels string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata: {name: web" + meta + ", labels: {app: " + labels + "}}\nspec: {containers: [{name: a, ports: [{name: old, containerPort: 1}]}]}\n"
	}
	ingress := "apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata: {name: web, namespace: shop}\nspec: {defaultBackend: {service: {name: web, port: {name: web}}}}\n"
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no label match":        {map[string]string{"s.yaml": service, "p.yaml": pod(", namespace: shop", "other")}, "target-port unknown target-not-in-tree"},
		"templated label":       {map[string]string{"s.yaml": service, "p.yaml": pod(", namespace: shop", "'${APP}'")}, "target-port unknown needs-render"},
		"unread manifest":       {map[string]string{"s.yaml": service, "p.yaml": pod(", namespace: shop", "web"), "q.yaml": "apiVersion: v1\nkind: Pod\nmetadata: {name: \"${NAME}\"}\n"}, "target-port unknown unreadable"},
		"one side namespace":    {map[string]string{"s.yaml": service, "p.yaml": pod("", "web")}, "target-port unknown needs-render"},
		"templated port":        {map[string]string{"s.yaml": strings.Replace(service, "targetPort: web", "targetPort: '${PORT}'", 1), "p.yaml": pod(", namespace: shop", "web")}, "target-port unknown needs-render"},
		"templated declaration": {map[string]string{"s.yaml": service, "p.yaml": strings.Replace(pod(", namespace: shop", "web"), "name: old", "name: '${PORT}'", 1)}, "target-port unknown needs-render"},
		"manifest in JSON":      {map[string]string{"s.yaml": service, "p.yaml": pod(", namespace: shop", "web"), "q.json": `{"apiVersion": "v1", "kind": "Pod"}`}, "target-port unknown unreadable"},
		"no selector":           {map[string]string{"s.yaml": strings.Replace(service, "selector: {app: web}, ", "", 1)}, "target-port unknown target-not-in-tree"},
		"no service":            {map[string]string{"i.yaml": ingress}, "backend-port unknown target-not-in-tree"},
		"numeric":               {map[string]string{"s.yaml": strings.Replace(service, "targetPort: web", "targetPort: 8080", 1)}, ""},
		"plain init container":  {map[string]string{"s.yaml": service, "p.yaml": strings.Replace(pod(", namespace: shop", "web"), "{containers: [{name: a, ports: [{name: old", "{initContainers: [{name: i, ports: [{name: web, containerPort: 2}]}], containers: [{name: a, ports: [{name: old", 1)}, "target-port missing port-not-declared"},
	} {
		rows, _ := portRows(t, tc.files, false)
		if got := strings.Join(rows, ","); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestPortNameLinksGolden(t *testing.T) {
	out, stderr, code := runCmd(t, "links", "-root", "testdata/links-ports", "-family", "kubernetes")
	if code != 0 || stderr != "" {
		t.Fatalf("links exit %d: %s", code, stderr)
	}
	checkGolden(t, "links-ports.json", []byte(out))
	sarif, _, code := runCmd(t, "links", "-root", "testdata/links-ports", "-family", "kubernetes", "-broken", "-sarif")
	if code != 1 || strings.Count(sarif, `"ruleId"`) != 2 {
		t.Fatalf("sarif exit %d: %s", code, sarif)
	}
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
}
