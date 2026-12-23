package view_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// declared renders each row as "key=constraint" or "key!reason" and checks the span.
func declared(t *testing.T, files ...view.VersionFile) []string {
	t.Helper()
	out := []string{}
	for _, row := range view.ReadDeclaredVersions(files) {
		if row.Reason != "" {
			out = append(out, strings.Join(row.Dialects, ",")+" "+row.Key+"!"+row.Reason)
			continue
		}
		for _, f := range files {
			if f.Path != row.Path {
				continue
			}
			got := string(f.Src[row.StartByte:row.EndByte])
			if !strings.Contains(got, row.Constraint) {
				t.Errorf("%s %s: span %q does not hold %q", row.Path, row.Key, got, row.Constraint)
			}
			if line := strings.Count(string(f.Src[:row.StartByte]), "\n") + 1; line != row.Line {
				t.Errorf("%s %s: line %d, span is on %d", row.Path, row.Key, row.Line, line)
			}
		}
		out = append(out, strings.Join(row.Dialects, ",")+" "+row.Key+"="+row.Constraint)
	}
	return out
}

func vf(path, dialect, src string) view.VersionFile {
	return view.VersionFile{Path: path, Dialect: dialect, Src: []byte(src)}
}

func TestReadDeclaredVersionsSources(t *testing.T) {
	const ts = "typescript,javascript "
	for _, c := range []struct {
		file view.VersionFile
		want []string
	}{
		{vf("go.mod", "", "module x\n\ngo 1.22\ntoolchain go1.23.1\n"), []string{"go go=1.22", "go toolchain=go1.23.1"}},
		{vf("pyproject.toml", "", "[project]\nrequires-python = \">=3.9\"\nclassifiers = [\n  \"Programming Language :: Python :: 3.11\",\n  \"Topic :: Other\",\n]\n"),
			[]string{"python requires-python=>=3.9", "python classifier=3.11"}},
		{vf(".python-version", "", "# pinned\n3.12.1\n"), []string{"python python-version=3.12.1"}},
		{vf("package.json", "", `{"engines":{"node":">=18"},"devDependencies":{"typescript":"~5.4.0"}}`),
			[]string{ts + "engines.node=>=18", ts + "typescript=~5.4.0"}},
		{vf("tsconfig.json", "", "{\n // c\n \"compilerOptions\": {\"target\": \"ES2022\",},\n}\n"), []string{ts + "target=ES2022"}},
		{vf("pom.xml", "", "<project><properties>\n<maven.compiler.release>17</maven.compiler.release>\n</properties></project>"),
			[]string{"java maven.compiler.release=17"}},
		{vf("build.gradle", "", "java { toolchain { languageVersion = JavaLanguageVersion.of(21) } }\n// sourceCompatibility = 8\nsourceCompatibility = JavaVersion.VERSION_17\n"),
			[]string{"java languageVersion=21", "java sourceCompatibility=17"}},
		{vf("main.tf", "terraform", "terraform {\n  required_version = \">= 1.5\"\n}\n"), []string{"terraform required_version=>= 1.5"}},
		{vf(".terraform.lock.hcl", "", "provider \"registry.example/a/b\" {\n  version = \"1.2.0\"\n}\n"),
			[]string{"terraform lock.provider=1.2.0"}},
		{vf("k.yaml", "kubernetes", "apiVersion: apps/v1\nkind: Deployment\n---\napiVersion: v1\nkind: Service\n"),
			[]string{"kubernetes apiVersion=apps/v1", "kubernetes apiVersion=v1"}},
		{vf("kustomization.yaml", "kustomize", "apiVersion: kustomize.config.k8s.io/v1beta1\n"),
			[]string{"kustomize apiVersion=kustomize.config.k8s.io/v1beta1"}},
		{vf("c/Chart.yaml", "helm", "apiVersion: v2\nkubeVersion: \">=1.25\"\n"), []string{"helm apiVersion=v2", "helm kubeVersion=>=1.25"}},
		{vf("Dockerfile", "dockerfile", "# syntax=docker/dockerfile:1.7\nFROM a\n"), []string{"dockerfile syntax=1.7"}},
		{vf("compose.yaml", "docker-compose", "version: \"3.8\"\nservices: {}\n"), []string{"docker-compose version=3.8"}},
	} {
		if got := declared(t, c.file); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.file.Path, got, c.want)
		}
	}
}

func TestReadDeclaredVersionsDisagreeingPair(t *testing.T) {
	got := declared(t, vf(".python-version", "", "3.8\n"), vf("pyproject.toml", "", "[project]\nrequires-python = \">=3.12\"\n"))
	want := []string{"python python-version=3.8", "python requires-python=>=3.12"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want both declarations %q", got, want)
	}
}

func TestReadDeclaredVersionsUndeclaredTrees(t *testing.T) {
	for dialect, c := range map[string]struct{ path, src, want string }{
		"go":             {"a.go", "package a\n", "go !undeclared"},
		"python":         {"a.py", "x = 1\n", "python !undeclared"},
		"typescript":     {"a.ts", "let a = 1\n", "typescript,javascript !undeclared"},
		"javascript":     {"a.js", "let a = 1\n", "typescript,javascript !undeclared"},
		"java":           {"A.java", "class A {}\n", "java !undeclared"},
		"dockerfile":     {"Dockerfile", "FROM a\n# syntax=docker/dockerfile:1\n", "dockerfile !undeclared"},
		"docker-compose": {"compose.yaml", "services: {}\n", "docker-compose !undeclared"},
		"kubernetes":     {"k.yaml", "kind: Pod\n", "kubernetes !undeclared"},
		"kustomize":      {"kustomization.yaml", "resources: []\n", "kustomize !undeclared"},
		"helm":           {"Chart.yaml", "name: a\n", "helm !undeclared"},
		"terraform":      {"main.tf", "locals {}\n", "terraform !undeclared"},
		"github-actions": {".github/workflows/a.yaml", "on: push\n", "github-actions !service-unversioned"},
	} {
		if got := declared(t, vf(c.path, dialect, c.src)); !reflect.DeepEqual(got, []string{c.want}) {
			t.Errorf("%s: got %q, want %q", dialect, got, c.want)
		}
	}
}

func TestReadDeclaredVersionsGaps(t *testing.T) {
	for name, c := range map[string]struct {
		file view.VersionFile
		want string
	}{
		"parse":    {vf("go.mod", "", "go (\n"), "go !parse-error"},
		"unread":   {view.VersionFile{Path: "go.mod", Err: "byte-limit"}, "go !byte-limit"},
		"variable": {vf("pom.xml", "", "<project><properties><maven.compiler.release>${v}</maven.compiler.release></properties></project>"), "java maven.compiler.release!not-a-version-literal"},
		"parent":   {vf("pom.xml", "", "<project><parent><version>1</version></parent></project>"), "java !inherited-config"},
		"extends":  {vf("tsconfig.json", "", `{"extends":"./b.json"}`), "typescript,javascript !inherited-config"},
		"url":      {vf("package.json", "", `{"dependencies":{"typescript":"https://host.invalid/secret.tgz"}}`), "typescript,javascript typescript!not-a-version-literal"},
		"computed": {vf("main.tf", "terraform", "terraform {\n required_version = var.v\n}\n"), "terraform required_version!not-a-version-literal"},
		"gradle":   {vf("build.gradle.kts", "", "sourceCompatibility = javaVersion\n"), "java sourceCompatibility!unread-form"},
		"nesting":  {vf("main.tf", "terraform", "a = "+strings.Repeat("[", 500)), "terraform !nesting-limit"},
		"untagged": {vf("Dockerfile", "dockerfile", "# syntax=docker/dockerfile\n"), "dockerfile syntax!not-a-version-literal"},
	} {
		if got := declared(t, c.file); !reflect.DeepEqual(got, []string{c.want}) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestReadDeclaredVersionsGradleForms(t *testing.T) {
	for name, c := range map[string]struct {
		src  string
		want []string
	}{
		"toolchain call":  {"kotlin { jvmToolchain(17) }\n", []string{"java jvmToolchain=17"}},
		"toolchain block": {"kotlin { jvmToolchain { x() } }\n", []string{"java jvmToolchain!unread-form"}},
		"single-quoted glob": {"exclude '**/*.xml'\nexclude 'a\\'//b'\nsourceCompatibility = '17'\n",
			[]string{"java sourceCompatibility=17"}},
	} {
		if got := declared(t, vf("build.gradle", "", c.src)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestReadDeclaredVersionsIncompleteTree(t *testing.T) {
	got := declared(t, vf("a.py", "python", ""), vf("go.mod", "", "module x\ngo 1.22\n"),
		view.VersionFile{Path: "sub", Err: "unreadable"})
	for _, want := range []string{"python !incomplete-tree", "terraform !incomplete-tree",
		"github-actions !incomplete-tree", "go go=1.22"} {
		if !slices.Contains(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	for _, row := range got {
		if strings.HasSuffix(row, "!undeclared") || strings.HasPrefix(row, "go !") {
			t.Errorf("unexpected row %q", row)
		}
	}
}

func TestReadDeclaredVersionsAgreesWithGo(t *testing.T) {
	const src = "module x\n\ngo 1.22.3 // c\ntoolchain go1.23.1\n"
	name := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(name, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "mod", "edit", "-json", name).Output()
	if err != nil {
		t.Fatal(err)
	}
	var tool struct{ Go, Toolchain string }
	if err := json.Unmarshal(out, &tool); err != nil {
		t.Fatal(err)
	}
	want := []string{"go go=" + tool.Go, "go toolchain=" + tool.Toolchain}
	if got := declared(t, vf("go.mod", "", src)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, go reads %q", got, want)
	}
}

func TestReadDeclaredVersionsOtherForms(t *testing.T) {
	const ts = "typescript,javascript "
	for name, c := range map[string]struct {
		file view.VersionFile
		want []string
	}{
		"poetry":        {vf("pyproject.toml", "", "[tool.poetry.dependencies]\npython = \"^3.9\"\n"), []string{"python tool.poetry.dependencies.python=^3.9"}},
		"poetry table":  {vf("pyproject.toml", "", "[tool.poetry.dependencies.python]\nversion = \"^3.9\"\n"), []string{"python tool.poetry.dependencies.python!unread-form"}},
		"poetry inline": {vf("pyproject.toml", "", "[tool.poetry]\ndependencies = { python = \"^3.9\" }\n"), []string{"python tool.poetry.dependencies.python!unread-form"}},
		"poetry list":   {vf("pyproject.toml", "", "[tool.poetry.dependencies]\npython = [{ version = \"^3.9\" }]\n"), []string{"python tool.poetry.dependencies.python!unread-form"}},
		"setup.py":      {vf("setup.py", "python", "setup(name=\"x\", python_requires=\">=3.8\")\n"), []string{"python python_requires!unread-form"}},
		"setup.cfg":     {vf("setup.cfg", "", "[options]\npython_requires = >=3.8\n"), []string{"python python_requires!unread-form"}},
		"setup comment": {vf("setup.py", "python", "# python_requires=\">=3.8\"\nsetup()\n"), []string{"python !undeclared"}},
		"cfg semicolon": {vf("setup.cfg", "python", "[options]\n; python_requires = >=3.8\n"), []string{"python !undeclared"}},
		"setup trailer": {vf("setup.py", "python", "setup()  # no python_requires\n"), []string{"python !undeclared"}},
		"setup hash":    {vf("setup.py", "python", "setup(url=\"a#b\", python_requires=\">=3.8\")\n"), []string{"python python_requires!unread-form"}},
		"go.work":       {vf("go.work", "", "go 1.22\ntoolchain go1.23.1\n"), []string{"go go=1.22", "go toolchain=go1.23.1"}},
		"nvmrc":         {vf(".nvmrc", "", "18.17.0\n"), []string{ts + "nvmrc=18.17.0"}},
		"node-version":  {vf(".node-version", "", "v20\n"), []string{ts + "node-version=v20"}},
		"nvmrc alias":   {vf(".nvmrc", "", "lts/*\n"), []string{ts + "nvmrc!not-a-version-literal"}},
		"bom directive": {vf("Dockerfile", "dockerfile", "\ufeff# syntax=docker/dockerfile:1.7\nFROM a\n"), []string{"dockerfile syntax=1.7"}},
		"bom python":    {vf(".python-version", "", "\ufeff3.12\n"), []string{"python python-version=3.12"}},
		"bom compose":   {vf("compose.yaml", "docker-compose", "\ufeffversion: \"3.8\"\n"), []string{"docker-compose version=3.8"}},
	} {
		if got := declared(t, c.file); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
