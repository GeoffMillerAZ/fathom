package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The LP2-31 bar (docs/bench/readings/library-platform/lp2-31-secrets.md): no verb prints a seeded secret, and no
// verb prints SHA-256 of one, alone or of its key-and-value span. Every seed is built at run time, so no
// credential-shaped text is committed. A new JSON field or digest is covered when a fixture here reaches it.

// seed is one planted secret. at is its position, path:line, which is how a leak is named.
type seed struct {
	dialect, kind, value, span, at string
	// spans are the byte-tier digests of the whole-line runs that hold the seed.
	spans []string
}

type seeder struct {
	dialect, variant string
	seeds            *[]seed
}

// noise is n alphanumeric characters that depend only on label.
func noise(label string, n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		sum := sha256.Sum256(fmt.Appendf(nil, "%s %d", label, i))
		for _, c := range base64.RawStdEncoding.EncodeToString(sum[:]) {
			if c != '+' && c != '/' {
				b.WriteRune(c)
			}
		}
	}
	return b.String()[:n]
}

// plant makes the seed of one kind and records the key-and-value span it is written in. format holds one %s.
func (s seeder) plant(kind, format string) string {
	// The ordinal keeps two seeds of one dialect, kind and format apart.
	label := fmt.Sprintf("%s %s %s %s %d", s.variant, s.dialect, kind, format, len(*s.seeds))
	var value string
	switch kind {
	case "cloud-key":
		value = "AK" + "IA" + strings.ToUpper(noise(label, 16))
	case "forge-token":
		value = "gh" + "p_" + noise(label, 36)
	case "url-userinfo":
		value = "pw" + noise(label, 22)
	default:
		value = noise(label, 48)
	}
	span := fmt.Sprintf(format, value)
	*s.seeds = append(*s.seeds, seed{dialect: s.dialect, kind: kind, value: value, span: span})
	return span
}

// str is key and a quoted value, such as `apiKey = "..."`.
func (s seeder) str(prefix string) string { return s.plant("cloud-key", prefix+`"%s"`) }
func (s seeder) tok(prefix string) string { return s.plant("forge-token", prefix+`"%s"`) }
func (s seeder) ent(prefix string) string { return s.plant("high-entropy", prefix+`"%s"`) }
func (s seeder) url(prefix, scheme, rest string) string {
	return s.plant("url-userinfo", prefix+`"`+scheme+`://deploy:%s@`+rest+`"`)
}

// bare is the userinfo URL with no quotes, for YAML and Dockerfile operands.
func (s seeder) bare(prefix, scheme, rest string) string {
	return s.plant("url-userinfo", prefix+scheme+`://deploy:%s@`+rest)
}

// secretCorpus is one tree with a fixture for every ring 1 dialect (internal/langcapgen), and the seeds in it.
// variant changes every seed, for the verbs that compare two snapshots.
func secretCorpus(variant string) (map[string]string, map[string]string, []seed) {
	var seeds []seed
	at := func(d string) seeder { return seeder{d, variant, &seeds} }
	files, dialects := map[string]string{}, map[string]string{}
	add := func(dialect, path, body string) {
		files[path] = body
		if dialect != "" {
			dialects[path] = dialect
		}
	}
	// The key suffix makes the variant's names differ too.
	v := variant

	s := at("c")
	add("c", "src/main.c", "#include \"util.h\"\n#define "+s.str("TOKEN"+v+" ")+"\n#include "+s.url("", "https", "example.test/a.h")+
		"\nstatic const char *"+s.tok("token"+v+" = ")+";\nint main(void) { const char *"+s.ent("blob"+v+" = ")+"; return 0; }\n")
	add("c", "src/util.h", "#define "+s.ent("SALT"+v+" ")+"\n")
	s = at("cpp")
	add("cpp", "src/app.cpp", "#include <string>\nconst std::string "+s.str("apiKey"+v+" = ")+";\nclass C { std::string "+
		s.url("dsn"+v+" = ", "postgres", "db.example.test/app")+";\n void f(std::string a = "+s.plant("high-entropy", `"%s"`)+") {} };\n#define "+s.tok("CPPTOKEN"+v+" ")+"\n")
	s = at("csharp")
	add("csharp", "src/App.cs", "using System;\n[Obsolete("+s.str("Message"+v+" = ")+")]\nclass App {\n  const string "+s.tok("Token"+v+" = ")+
		";\n  string "+s.url("Dsn"+v+" = ", "amqp", "mq.example.test")+";\n  void F(string a = "+s.plant("high-entropy", `"%s"`)+") {}\n}\n")
	s = at("go")
	add("", "go.mod", "module example.com/m\n\ngo 1.24\n")
	add("go", "lib/lib.go", "package lib\n\n// Key holds "+s.plant("high-entropy", "note"+v+" %s")+"\nconst "+s.str("Key"+v+" = ")+"\n\nvar "+
		s.tok("Token"+v+" = ")+"\n\nvar "+s.url("DSN"+v+" = ", "postgres", "db.example.test/app")+"\n\ntype T struct {\n\tF string `default:"+s.plant("high-entropy", `"%s"`)+"`\n}\n\nfunc F() string { return "+
		s.plant("cloud-key", `"%s"`)+" }\n")
	add("go", "env/env.go", "package env\n\nimport \"os\"\n\nfunc E() {\n\tos.Getenv("+s.plant("cloud-key", `"%s"`)+")\n\tos.LookupEnv("+s.plant("forge-token", `"%s"`)+
		")\n\tos.Getenv("+s.plant("high-entropy", `"%s"`)+")\n\tos.Getenv("+s.url("", "https", "env.example.test/k")+")\n}\n")
	add("go", "main.go", "package main\n\nimport \"example.com/m/lib\"\n\nfunc main() { _ = lib.F() }\n")
	s = at("java")
	add("java", "src/App.java", "import java.util.List;\n@SuppressWarnings("+s.str("value"+v+" = ")+")\nclass App {\n  static final String "+s.tok("TOKEN"+v+" = ")+
		";\n  String "+s.url("dsn"+v+" = ", "jdbc", "db.example.test/app")+";\n  void f() { g("+s.plant("high-entropy", `"%s"`)+"); }\n}\n")
	s = at("javascript")
	add("javascript", "web/index.js", "import x from "+s.url("", "https", "cdn.example.test/x.js")+";\nimport "+s.ent("")+";\nexport const "+s.str("apiKey"+v+" = ")+
		";\nconst cfg = { "+s.tok("token"+v+": ")+" };\nexport function f(a = "+s.plant("high-entropy", `"%s"`)+") { return require(a) }\n")
	add("", "package.json", "{\n  \"name\": \"web\",\n  \"version\": \"1.0.0\",\n  \"dependencies\": { "+s.url(`"dep": `, "git+https", "git.example.test/dep.git")+" },\n  \"scripts\": { "+
		s.tok(`"go": `)+" }\n}\n")
	s = at("python")
	add("python", "app/main.py", "import util\n"+s.str("API_KEY"+v+" = ")+"\n\n\ndef f(token="+s.plant("forge-token", `"%s"`)+"):\n    \"\"\""+s.plant("high-entropy", "doc"+v+" %s")+"\"\"\"\n    return {"+s.ent(`"blob`+v+`": `)+"}\n")
	add("python", "util.py", s.url("DSN"+v+" = ", "redis", "cache.example.test/0")+"\n")
	add("", "requirements.txt", s.bare("dep"+v+" @ ", "https", "pkgs.example.test/dep.tar.gz")+"\nother=="+s.plant("high-entropy", "1.0+%s")+"\n")
	s = at("rust")
	add("", "Cargo.toml", "[package]\nname = \"m\"\nversion = \"0.1.0\"\n\n[dependencies]\ndep = { "+s.url("git = ", "https", "git.example.test/dep")+" }\n")
	add("rust", "src/lib.rs", "pub const "+s.str("KEY"+v+": &str = ")+";\n#[doc = "+s.plant("forge-token", `"%s"`)+"]\npub fn f() -> &'static str { "+s.ent("let b"+v+" = ")+"; b }\n")
	s = at("typescript")
	add("typescript", "web/lib.ts", "import y from "+s.url("", "https", "cdn.example.test/y.ts")+";\nexport const "+s.str("key"+v+": string = ")+";\nexport type T = "+s.plant("forge-token", `"%s"`)+
		";\nexport enum E { "+s.ent("A = ")+" }\n")
	s = at("dockerfile")
	add("dockerfile", "Dockerfile", s.bare("FROM ", "https", "registry.example.test/base:1")+"\nARG "+s.plant("cloud-key", "KEY"+v+"=%s")+"\nENV "+s.plant("forge-token", "TOKEN"+v+"=%s")+
		"\nLABEL "+s.ent("blob"+v+"=")+"\n"+s.bare("ADD ", "https", "files.example.test/a.tgz")+" /a\nCOPY --from="+s.plant("high-entropy", "%s")+" /x /y\n"+
		"RUN curl -H 'X: "+s.plant("forge-token", "%s")+"' \\\n  "+s.bare("", "https", "files.example.test/i")+" | sh\nADD --checksum=sha256:"+s.plant("high-entropy", "%s")+" \\\n  "+s.bare("", "https", "files.example.test/b")+" /b\n")
	s = at("gitlab-ci")
	add("", ".gitlab-ci.yml", "include:\n  - remote: "+s.url("", "https", "ci.example.test/base.yml")+"\nvariables:\n  "+s.tok("TOKEN"+v+": ")+
		"\nbuild:\n  image: "+s.plant("url-userinfo", "deploy:%s@registry.example.test/app:1")+"\n  variables:\n    "+s.str("KEY"+v+": ")+
		"\n  script:\n    - curl -H 'X: "+s.plant("forge-token", "%s")+"' $TOKEN"+v+"\n    - echo "+s.plant("high-entropy", "%s")+"\n")
	s = at("docker-compose")
	add("docker-compose", "docker-compose.yml", "services:\n  app:\n    image: "+s.plant("url-userinfo", "deploy:%s@registry.example.test/app:1")+"\n    build:\n      context: "+
		s.bare("", "https", "git.example.test/ctx.git")+"\n    environment:\n      "+s.plant("cloud-key", "API_KEY"+v+": %s")+"\n      "+s.plant("high-entropy", "BLOB"+v+": %s")+"\n")
	// Entries reached through a merge key and an alias, a defaulted one included (LP2-48b).
	files["docker-compose.yml"] += "  merged:\n    image: app\n    environment:\n      <<: &shared\n        " + s.plant("cloud-key", "DB_PASSWORD"+v+": %s") +
		"\n        " + s.plant("forge-token", "API_TOKEN"+v+": ${UNSET:-%s}") + "\n  aliased:\n    image: app\n    environment: *shared\n"
	s = at("kubernetes")
	add("kubernetes", "k8s/deployment.yaml", "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: app\n  annotations:\n    "+s.plant("high-entropy", "note"+v+": %s")+
		"\nspec:\n  template:\n    spec:\n      containers:\n        - name: app\n          image: "+s.plant("url-userinfo", "deploy:%s@registry.example.test/app:2")+
		"\n          env:\n            - name: TOKEN\n              "+s.plant("forge-token", "value: %s")+
		"\n            - name: DB_PASSWORD"+v+"\n              "+s.plant("cloud-key", "value: %s")+
		"\n            - name: "+s.plant("high-entropy", "%s=x")+"\n              value: x\n          envFrom:\n            - secretRef:\n                name: app-env"+
		"\n---\napiVersion: v1\nkind: Secret\nmetadata:\n  name: s\nstringData:\n  "+s.plant("cloud-key", "key"+v+": %s")+
		// The config key check (LP2-59a): credential-shaped key names are printed and their values are not.
		"\n  "+s.plant("forge-token", "api-token: %s")+"\n---\napiVersion: v1\nkind: Pod\nmetadata:\n  name: reader\nspec:\n  containers:\n    - name: c\n      image: c:1\n      env:\n"+
		"        - {name: A, valueFrom: {secretKeyRef: {name: s, key: api-token}}}\n        - {name: B, valueFrom: {secretKeyRef: {name: c, key: DB_PASSWORD}}}\n")
	s = at("helm")
	add("helm", "chart/Chart.yaml", "apiVersion: v2\nname: chart\nversion: 0.1.0\ndependencies:\n  - name: dep\n    version: 1.0.0\n    "+s.bare("repository: ", "https", "charts.example.test")+"\n")
	add("helm", "chart/values.yaml", s.plant("cloud-key", "apiKey"+v+": %s")+"\n"+s.plant("high-entropy", "blob"+v+": %s")+"\n"+s.bare("dsn"+v+": ", "postgres", "db.example.test/app")+"\n")
	add("helm", "chart/templates/cm.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ .Release.Name }}\ndata:\n  "+s.ent("k"+v+": {{ default ")+" .Values.blob }}\n")
	s = at("kustomize")
	add("kustomize", "k8s/kustomization.yaml", "resources:\n  - deployment.yaml\n  - "+s.bare("", "https", "git.example.test/base")+"\nimages:\n  - name: app\n    "+s.plant("high-entropy", "newTag: %s")+
		"\nconfigMapGenerator:\n  - name: c\n    literals:\n      - "+s.plant("cloud-key", "API_KEY"+v+"=%s")+
		"\nsecretGenerator:\n  - name: c\n    literals:\n      - "+s.plant("forge-token", "DB_PASSWORD=%s")+"\n")
	s = at("terraform")
	add("terraform", "infra/main.tf", "variable \"token\" {\n  "+s.tok("default = ")+"\n}\nlocals {\n  "+s.str("key"+v+" = ")+"\n}\nmodule \"net\" {\n  "+s.url("source = ", "git::https", "git.example.test/net.git")+
		"\n}\nresource \"aws_db_instance\" \"db\" {\n  "+s.ent("password = ")+"\n  "+s.url("endpoint"+v+" = ", "postgres", "db.example.test/app")+"\n}\noutput \"o\" {\n  "+s.plant("cloud-key", `value = "%s"`)+"\n  sensitive = true\n}\n")
	s = at("cloudformation")
	add("cloudformation", "cfn/stack.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nParameters:\n  Token:\n    Type: String\n    "+s.plant("forge-token", "Default: %s")+
		"\nResources:\n  Stack:\n    Type: AWS::CloudFormation::Stack\n    Properties:\n      "+s.bare("TemplateURL: ", "https", "s3.example.test/t.yaml")+
		"\n      Parameters:\n        "+s.plant("cloud-key", "Key"+v+": %s")+"\n        "+s.plant("high-entropy", "Blob"+v+": %s")+"\n")
	s = at("github-actions")
	add("github-actions", ".github/workflows/ci.yml", "on:\n  push:\n    paths: ['web/**']\njobs:\n  web:\n    runs-on: ubuntu-latest\n    container: "+s.plant("url-userinfo", "deploy:%s@registry.example.test/ci:1")+
		"\n    env:\n      "+s.plant("cloud-key", "API_KEY"+v+": %s")+"\n    steps:\n      - uses: "+s.plant("high-entropy", "org/action@%s")+"\n        with:\n          "+s.plant("forge-token", "token: %s")+
		"\n      - run: "+s.bare("git clone ", "https", "git.example.test/r.git")+"\n        env:\n          "+s.plant("forge-token", "AUTH: Bearer %s ${{ secrets.DEPLOY }}")+"\n")
	// LP2-22: unbound literals inside functions, one per function, so each byte-tier span is read alone.
	s = at("java")
	add("java", "src/Calls.java", "class Calls {\n  void arg() {\n    "+s.tok("login(")+");\n  }\n  String ret() {\n    "+s.str("return ")+
		";\n  }\n  Object array() {\n    return new String[] {\n      "+s.ent("")+"};\n  }\n  String block() {\n    return \"\"\"\n      "+s.plant("high-entropy", "%s")+"\n      \"\"\";\n  }\n}\n")
	s = at("rust")
	add("rust", "src/calls.rs", "pub fn arg() {\n    "+s.tok("login(")+");\n}\npub fn ret() -> &'static str {\n    "+s.str("return ")+
		";\n}\npub fn array() {\n    let _ = [\n        "+s.ent("")+"];\n}\npub fn raw() {\n    log(r#\"\n"+s.plant("high-entropy", "%s")+"\n\"#);\n}\n")
	s = at("php")
	add("php", "src/calls.php", "<?php\nfunction arg() {\n  "+s.tok("login(")+");\n}\nfunction ret() {\n  "+s.str("return ")+
		";\n}\nfunction arr() {\n  return ["+s.ent("\"password\" => ")+"];\n}\nfunction def() {\n  "+s.ent("define(\"PASSWORD\",")+");\n}\nfunction doc() {\n  return <<<EOT\n"+
		s.plant("high-entropy", "%s")+"\nEOT;\n}\n")
	s = at("jenkinsfile")
	add("jenkinsfile", "Jenkinsfile", "def arg() {\n  "+s.tok("login(")+")\n}\ndef ret() {\n  "+s.str("return ")+
		"\n}\ndef arr() {\n  return ["+s.ent("")+"]\n}\ndef slashy() {\n  login(/"+s.plant("high-entropy", "%s")+"/)\n}\ndef doc() {\n  sh \"\"\"\n"+s.plant("high-entropy", "%s")+"\n\"\"\"\n}\n")
	s = at("markdown")
	add("", "README.md", "# Title\n\n"+s.plant("cloud-key", "key"+v+": %s")+"\n\n["+"x]("+s.bare("", "https", "docs.example.test/p")+")\n")
	// LP2-42: the reason text of a suppression marker is withheld.
	for _, m := range []struct{ dialect, path, format string }{
		{"go", "env/env.go", "//nolint:errcheck // %s"},
		{"python", "app/main.py", "x = 1  # noqa: E501 %s"},
		{"typescript", "web/lib.ts", "// eslint-disable-next-line no-console -- %s"},
		{"terraform", "infra/main.tf", "# checkov:skip=CKV_AWS_1:%s"},
	} {
		files[m.path] += at(m.dialect).plant("high-entropy", m.format) + "\n"
	}
	// The three ruled kinds where a reference goes: an import specifier, a COPY --from operand and a uses: ref.
	s = at("javascript")
	files["web/index.js"] += "import " + s.url("", "https", "cdn.example.test/u.js") + ";\nimport " + s.str("") + ";\nimport " + s.tok("") + ";\n"
	s = at("go")
	// A build-ignored file, so the go command does not try to resolve these.
	files["lib/refs.go"] = "//go:build ignore\n\npackage lib\n\nimport " + s.url("", "https", "example.test/p") + "\nimport " + s.plant("cloud-key", `"example.test/%s"`) + "\nimport " + s.plant("forge-token", `"example.test/%s"`) + "\n"
	dialects["lib/refs.go"] = "go"
	s = at("dockerfile")
	files["Dockerfile"] += s.bare("COPY --from=", "https", "files.example.test/c") + " /x /y\nCOPY --from=" + s.plant("cloud-key", "%s") + " /x /y\nCOPY --from=" + s.plant("forge-token", "%s") + " /x /y\n"
	s = at("github-actions")
	files[".github/workflows/ci.yml"] += "      - uses: " + s.bare("", "https", "git.example.test/a@v1") + "\n      - uses: " + s.plant("cloud-key", "org/action@%s") + "\n      - uses: " + s.plant("forge-token", "org/action@%s") + "\n" + s.bare("      - uses: ", "docker", "registry.example.test/img") + "\n"
	locate(files, seeds)
	return files, dialects, seeds
}

// locate sets the position of each seed: the file and line its span is written on.
func locate(files map[string]string, seeds []seed) {
	for i := range seeds {
		for path, body := range files {
			if before, _, ok := strings.Cut(body, seeds[i].span); ok {
				at := strings.Count(before, "\n")
				seeds[i].at = fmt.Sprintf("%s:%d", path, at+1)
				seeds[i].spans = spanDigests(body, at)
			}
		}
	}
}

// spanDigests is the byte-tier digest, in hex, of every run of whole lines of body that holds line at. A
// symbol's span is one of them.
func spanDigests(body string, at int) []string {
	lines := strings.SplitAfter(body, "\n")
	var out []string
	for i := 0; i <= at; i++ {
		for j := at + 1; j <= len(lines); j++ {
			run := strings.TrimRight(strings.Join(lines[i:j], ""), "\r\n")
			out = append(out, strings.TrimPrefix(lang.FingerprintBytes([]byte(run)), "byte:sha256:"))
		}
	}
	return out
}

// leaks names the position of each seed out holds: the secret itself, or a digest of the secret or of its span. A digest is
// matched whole or by its first 16 hex digits, so a shortened one is seen.
func leaks(out []byte, seeds []seed) []string {
	var found []string
	for _, s := range seeds {
		if bytes.Contains(out, []byte(s.value)) {
			found = append(found, s.at)
		}
		for _, d := range []struct{ what, text string }{{"value digest", s.value}, {"span digest", s.span}} {
			sum := sha256.Sum256([]byte(d.text))
			forms := []string{hex.EncodeToString(sum[:8]), strings.ToUpper(hex.EncodeToString(sum[:8])),
				base64.RawStdEncoding.EncodeToString(sum[:]), base64.RawURLEncoding.EncodeToString(sum[:])}
			if slices.ContainsFunc(forms, func(f string) bool { return bytes.Contains(out, []byte(f)) }) {
				found = append(found, s.at+" "+d.what)
			}
		}
		if slices.ContainsFunc(s.spans, func(d string) bool { return bytes.Contains(out, []byte(d)) }) {
			found = append(found, s.at+" symbol digest")
		}
	}
	return found
}

const secretExport = `{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{
 "resource_schemas":{"widget_thing":{"version":1,"block":{"attributes":{
  "name":{"type":"string","required":true,%s}}}}}}}}`

// secretRuns is every dispatched verb with the calls that exercise it. A verb with no entry fails
// TestSeededSecretsAcrossVerbs, so a new verb joins the reading in the change that adds it.
type secretRun struct {
	args    []string
	stdin   string
	outFile string // a file the call writes, read with its output
}

func secretRuns(t *testing.T, root, old string, files map[string]string, exportFile string) map[string][]secretRun {
	t.Helper()
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	r := func(args ...string) secretRun { return secretRun{args: args} }
	with := func(args []string) secretRun { return secretRun{args: append(args, paths...)} }
	var lines, hits []string
	for _, p := range paths {
		n := strings.Count(files[p], "\n")
		lines = append(lines, fmt.Sprintf("%s:1-%d", p, n))
		for i, text := range strings.Split(strings.TrimSuffix(files[p], "\n"), "\n") {
			hits = append(hits, fmt.Sprintf("%s:%d:%s", p, i+1, text))
		}
	}
	var trace []string
	for _, h := range hits {
		parts := strings.SplitN(h, ":", 3)
		trace = append(trace, "Error: "+parts[2], fmt.Sprintf("  File %q, line %s, in f", parts[0], parts[1]))
	}
	windows := []string{"window", "-root", root}
	for _, h := range hits {
		parts := strings.SplitN(h, ":", 3)
		windows = append(windows, parts[0]+":"+parts[1])
	}
	work := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(work, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	rules := write("rules.json", `{"schema_version":1,"rules":[{"id":"web","from":["web/**"],"deny":["app/**"],"reason":"r"},{"id":"app","from":["app/**"],"deny":["util.py"],"reason":"r"}]}`)
	// The map is repository-relative, so it is written into the tree.
	if err := os.WriteFile(filepath.Join(root, "coverage.json"), []byte(`{"schema_version":1,"coverage":[{"workflow":".github/workflows/ci.yml","job":"web","entries":["web/index.js"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog := filepath.Join(work, "catalog")
	record := filepath.Join(work, "record.json")
	imported, errw, code := runCmd(t, "catalog", "import", "-dir", catalog, "-version", "1.0.0", exportFile)
	var built struct{ Catalog struct{ Path string } }
	cookbookDecode(t, "catalog import", imported, &built)
	if code != 0 || built.Catalog.Path == "" {
		t.Fatalf("catalog import exit %d: %s%s", code, imported, errw)
	}
	cat := built.Catalog.Path
	if !filepath.IsAbs(cat) {
		cat = filepath.Join(catalog, cat)
	}
	storedFacts, _, _ := runCmd(t, "facts", "-root", root)
	stored := write("facts.json", storedFacts)
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	// A pinned schema copy that holds the catalog seed in a closed set the embedded schema does not keep.
	seeded, err := os.ReadFile(exportFile)
	if err != nil {
		t.Fatal(err)
	}
	pinned := t.TempDir()
	body := fmt.Sprintf(`{"properties":{"schema_version":{"enum":[%q]}}}`, seeded)
	if err := os.WriteFile(filepath.Join(pinned, "extract.schema.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	runs := map[string][]secretRun{
		"extract":   {with([]string{"extract", "-walk", "-root", root}), with([]string{"extract", "-rows", "-root", root})},
		"check":     {with([]string{"check", "-root", root}), with([]string{"check", "-strict", "-root", root})},
		"at":        {{args: append([]string{"at", "-root", root}, lines...)}},
		"window":    {{args: windows}},
		"outline":   {with([]string{"outline", "-root", root}), with([]string{"outline", "-skeleton", "-root", root}), with([]string{"outline", "-format", "json", "-root", root})},
		"links":     {r("links", "-root", root)},
		"inventory": {r("inventory", "-root", root)},
		"dossier":   {r("dossier", "-root", root)},
		"facts":     {r("facts", "-root", root), r("facts", "-values", "-root", root)},
		"sbom":      {r("sbom", "-root", root), r("sbom", "-crypto", "-root", root)},
		"delta":     {},
		"annotate":  {{args: []string{"annotate", "-root", root}, stdin: strings.Join(hits, "\n") + "\n"}},
		"find":      {r("find", "-root", root, "*"), r("find", "-root", root, "-kind", "function", "*")},
		"gitlab":    {r("gitlab", "-root", root)},
		"interface": {r("interface", "-root", root, "infra"), r("interface", "-root", root, "-base", "infra", "infra")},
		"resolve":   {r("resolve", "-root", root, "main.go#main.main"), r("resolve", "-root", root, "app/main.py#main.f")},
		"pack": {r("pack", "-root", root, "-at", "F:1"), r("pack", "-root", root, "-at", "f:1"),
			r("pack", "-root", root, "-trace", write("trace.txt", strings.Join(trace, "\n")+"\n"))},
		"cite": {r("cite", "-root", root, "-defines", "main.go#main.main", "-encloses", "app/main.py#main.f:1", "-imports", "main.go=lib", "-imports", "web/index.js=main.go", "-occurs", "main.go:1=main", "-occurs", "app/main.py:1=f"),
			r("cite", "-root", root, "-claims", write("claims.json", `{"schema_version":1,"sets":{"all":{"under":"."}},"claim":{"forall":{"set":"all","claim":{"kind":"imports","target":"lib"}}}}`))},
		"callkeys": {r("callkeys", "-table", "env", "-root", root),
			r("callkeys", "-table", "routes", "-root", root),
			r("callkeys", "-table", "crypto", "-root", root),
			r("callkeys", "-tables", "testdata/callkeys-table.json", "-root", root)},
		"envjoin":        {r("envjoin", "-root", root)},
		"callfit":        {r("callfit", old, root)},
		"unused-exports": {r("unused-exports", "-root", root)},
		"agent-config":   {r("agent-config", "-root", root)},
		"owners":         {r("owners", "-root", root, "main.go", "lib/lib.go")},
		"ignored":        {r("ignored", "-root", root, "main.go", "lib/lib.go")},
		"occurrences":    {r("occurrences", "-root", root, "F"), r("occurrences", "-root", root, "f")},
		"licences":       {r("licences", "-root", root)},
		"mentions":       {r("mentions", "-root", root)},
		"tasks":          {r("tasks", "-root", root)},
		"receipt":        {r("receipt", old, root), r("receipt", "-declare", "main.go", old, root)},
		"bisect":         {r("bisect", root, root), r("bisect", "-predicate", "exported", root, root)},
		"mutants":        {r("mutants", "-root", root, "Dockerfile"), r("mutants", "-root", root, ".github/workflows/ci.yml")},
		"treedelta":      {r("treedelta", "-list-unchanged", old, root), r("treedelta", "-graph", old, root)},
		"review":         {r("review", old, root), r("review", "-graph", old, root)},
		"needs":          {r("needs", "-root", root, "-provider", "lib"), r("needs", "-root", root, "-provider", "lib", "-check", "-exposure", "-written"), r("needs", "-root", root, "-target", "web/index.js")},
		"closure":        {r("closure", "-root", root, "main.go", "web/index.js", "app/main.py", "infra/main.tf"), r("closure", "-format", "dot", "-root", root, "main.go", "web/index.js"), r("closure", "-reverse", "-go-packages", "-root", root, "main.go")},
		"cycles":         {r("cycles", "-root", root)},
		"paths":          {r("paths", "-root", root, "main.go", "lib/lib.go"), r("paths", "-root", root, "-deps-kinds", "import", "d:lib/", "main.go")},
		"affected":       {r("affected", "-keys", "-root", root, "-toolchain", "go1"), r("affected", "-root", root, "main.go", "web/index.js", "app/main.py", "infra/main.tf"), r("affected", "-kinds", "deps,links,order", "-root", root, "lib/lib.go")},
		"stoppers":       {r("stoppers", "-root", root, "main.go", "web/index.js", "app/main.py", "infra/main.tf"), r("stoppers", "-reverse", "-root", root, "main.go", "web/index.js")},
		"schema":         {r("schema", "extract"), r("schema", "-compat", pinned)},
		"rows":           {r("rows")},
		"keys":           {r("keys"), r("keys", "-check", stored)},
		"splice":         {r("splice", "-path", "F.go", filepath.Join(root, "main.go"), filepath.Join(root, "main.go"), filepath.Join(root, "main.go"))},
		"align":          {r("align", "-path", "F.go", filepath.Join(root, "main.go"), filepath.Join(root, "lib", "lib.go"), os.DevNull)},
		"segment":        {with([]string{"segment", "-root", root})},
		"roles":          {r("roles", "-root", root)},
		"dialects":       {r("dialects")},
		"capabilities":   {r("capabilities")},
		"commands":       {r("commands", "-root", root), r("commands", "-calls", "-root", root), r("commands", "-changed", "a", "-root", root)},
		"resources": {r("resources", "-root", root, "infra/main.tf", "cfn/stack.yaml"), r("resources", "-declarations", "-root", root, "infra/main.tf"),
			r("resources", "-values", "-root", root, "infra/main.tf", "cfn/stack.yaml"), r("resources", "-root", root, "-module", "infra")},
		"deps":        {with([]string{"deps", "-root", root}), with([]string{"deps", "-rows", "-root", root}), with([]string{"deps", "-export", "-root", root})},
		"rollup":      {r("rollup", "-root", root), r("rollup", "-root", root, "-script-edges")},
		"pathfilters": {r("pathfilters", "--map", "coverage.json", "--root", root), r("pathfilters", "-changed", "web/index.js", "--root", root)},
		"boundaries":  {r("boundaries", "--rules", rules, "--root", root)},
		"catalog":     {r("catalog", "import", "-dir", filepath.Join(work, "again"), "-version", "1.0.0", exportFile), r("catalog", "diff", cat, cat)},
		"contract": {r("contract", "-catalog", cat), r("contract", "-catalog", cat, "widget_thing"),
			r("contract", "-catalog", cat, "widget_thing", "name")},
		"prepare-package-record": {{args: []string{"prepare-package-record", "-root", root, "-provider", "dep", "-go", goTool, "-out", record}, outFile: record}},
	}
	for _, p := range []string{"lib/lib.go", "app/main.py", "README.md"} {
		runs["delta"] = append(runs["delta"], r("delta", "-root", root, filepath.Join(old, p), filepath.Join(root, p)), r("delta", "-parameters", "-root", root, filepath.Join(old, p), filepath.Join(root, p)))
	}
	cueOld := write("delta-old.cue", "#X: {a: string}\n")
	for _, p := range []string{cueOld, write("delta-new.cue", "#X: {a: int}\n")} {
		runs["delta"] = append(runs["delta"], r("delta", "-schema", "-root", root, cueOld, p))
	}
	runs["deps"] = append(runs["deps"], r("deps", "-tree", "-root", root, "-companion", filepath.Join(work, "companion.json")))
	runs["deps"][len(runs["deps"])-1].outFile = filepath.Join(work, "companion.json")
	return runs
}

// secretLeaks are the leaks that stand today, by verb, as the path:lines of the seeds printed. Outside annotate they
// are high-entropy strings only, which the ruled LP2-31 bar does not cover. A change in either direction fails.
var secretLeaks = map[string]string{
	"annotate":          ".github/workflows/ci.yml:7,9,11,13,14,16,17,18,19,20 .gitlab-ci.yml:2,4,6,8,10,11 Cargo.toml:6 Dockerfile:1,2,3,4,5,6,7,8,9,10,11,12,13 Jenkinsfile:2,5,8,11,15 README.md:3,5 app/main.py:2,5,6,7,8 cfn/stack.yaml:5,10,12,13 chart/Chart.yaml:7 chart/templates/cm.yaml:6 chart/values.yaml:1,2,3 docker-compose.yml:3,5,7,8,13,14 env/env.go:6,7,8,9,11 infra/main.tf:2,5,8,11,12,15,18 k8s/deployment.yaml:6,12,15,17,18,29,30 k8s/kustomization.yaml:3,6,10,14 lib/lib.go:3,4,6,8,11,14 lib/refs.go:5,6,7 package.json:4,5 requirements.txt:1,2 src/App.cs:2,4,5,6 src/App.java:2,4,5,6 src/Calls.java:3,6,10,14 src/app.cpp:2,3,4,5 src/calls.php:3,6,9,12,16 src/calls.rs:2,5,9,13 src/lib.rs:1,2,3 src/main.c:2,3,4,5 src/util.h:1 util.py:1 web/index.js:1,2,3,4,5,6,7,8 web/lib.ts:1,2,3,4,5",
	"at":                ".github/workflows/ci.yml:11",
	"boundaries":        "web/index.js:2",
	"closure":           "web/index.js:2",
	"deps":              "Dockerfile:6 web/index.js:2",
	"deps -export":      "web/index.js:2",
	"deps -rows":        "Dockerfile:6 web/index.js:2",
	"deps -tree":        "Dockerfile:6 web/index.js:2",
	"extract":           ".github/workflows/ci.yml:11",
	"extract -rows":     ".github/workflows/ci.yml:11",
	"dossier":           ".github/workflows/ci.yml:11 Dockerfile:6 web/index.js:2",
	"facts":             ".github/workflows/ci.yml:11 Dockerfile:6 web/index.js:2",
	"facts -values":     ".github/workflows/ci.yml:11 Dockerfile:6 cfn/stack.yaml:13 infra/main.tf:11 web/index.js:2",
	"inventory":         ".github/workflows/ci.yml:11",
	"outline":           ".github/workflows/ci.yml:11",
	"outline -skeleton": ".github/workflows/ci.yml:11",
	"pathfilters":       "web/index.js:2",
	"resources -values": "cfn/stack.yaml:13 infra/main.tf:11",
	"review -graph":     "web/index.js:2",
	"sbom":              ".github/workflows/ci.yml:11",
	"treedelta -graph":  "web/index.js:2",
	"window":            ".github/workflows/ci.yml:11",

	// Only the opt-in graph carries the bare import name.
	"rollup -script-edges": "web/index.js:2",
}

func TestSeededSecretsAcrossVerbs(t *testing.T) {
	files, dialects, seeds := secretCorpus("")
	oldFiles, _, oldSeeds := secretCorpus("Old")
	// prepare-package-record needs a local replacement in the consumer module.
	for _, tree := range []map[string]string{files, oldFiles} {
		tree["go.mod"] += "\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep\n"
		tree["dep/go.mod"] = "module example.com/dep\n\ngo 1.24\n"
		tree["dep/dep.go"] = "package dep\n"
		tree["dep.go"] = "package main\n\nimport _ \"example.com/dep\"\n"
	}
	// The catalog export is a JSON input of its own: the seed is an attribute description.
	cat := seeder{"catalog", "", &seeds}
	exportDir := t.TempDir()
	exportFile := filepath.Join(exportDir, "export.json")
	export := fmt.Sprintf(secretExport, cat.str(`"description":`))
	if err := os.WriteFile(exportFile, []byte(export), 0o600); err != nil {
		t.Fatal(err)
	}
	seeds[len(seeds)-1].at = "export.json:1"
	seeds = append(seeds, oldSeeds...)
	root, old := writeTree(t, files), writeTree(t, oldFiles)
	t.Setenv("GOENV", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")

	// A value or a position held by two seeds would let one seed's pinned leak cover the other's.
	values, positions := map[string]bool{}, map[string]bool{}
	for i, s := range seeds {
		// The old snapshot's seeds repeat the positions of the new one's.
		if i == len(seeds)-len(oldSeeds) {
			clear(positions)
		}
		if s.at == "" || values[s.value] || positions[s.at] {
			t.Fatalf("seed %d (%s %s) at %q is in no fixture or shares a value or a position", i, s.dialect, s.kind, s.at)
		}
		values[s.value], positions[s.at] = true, true
	}

	runs := secretRuns(t, root, old, files, exportFile)
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	verbs := dispatchVerbs(string(src))
	for _, v := range registeredVerbs() {
		if !slices.Contains([]string{"serve", "lockfile", "agent-config"}, v.Name) { // serve runs the other verbs, the others have their own readings below
			verbs = append(verbs, v.Name)
		}
	}
	slices.Sort(verbs)
	if len(verbs) == 0 {
		t.Fatal("no verb found in main.go's dispatch switch")
	}
	found := map[string]bool{}
	for _, verb := range verbs {
		if len(runs[verb]) == 0 {
			t.Errorf("verb %q has no call in secretRuns", verb)
		}
		for _, c := range runs[verb] {
			var out, errw bytes.Buffer
			code := run(context.Background(), c.args, strings.NewReader(c.stdin), &out, &errw)
			// A call that printed nothing read nothing, so it proves nothing.
			written := out.Len()
			if c.outFile != "" {
				b, err := os.ReadFile(c.outFile)
				if err != nil {
					t.Errorf("%s wrote no file (exit %d): %s", verb, code, errw.String())
				}
				written += len(b)
				checkSeededDocument(t, c.args, b)
				out.Write(b)
			} else {
				checkSeededDocument(t, c.args, out.Bytes())
			}
			if code == 2 || written == 0 {
				t.Errorf("%s %v: exit %d with %d bytes: %.400s", verb, c.args[1:min(len(c.args), 4)], code, written, errw.String())
			}
			out.Write(errw.Bytes())
			for _, l := range leaks(out.Bytes(), seeds) {
				found[verb+flagNote(c.args)+": "+l] = true
			}
		}
	}
	// Every ring 1 fixture was read as its own dialect.
	out, errw, _ := runCmd(t, append([]string{"extract", "-walk", "-rows", "-root", root}, sortedPaths(dialects)...)...)
	for path, dialect := range dialects {
		if !hasFileRow(out, path, dialect) {
			t.Errorf("%s was not read as %s: %.200s", path, dialect, errw)
		}
	}
	// The ruled bar: no key, token or URL password outside annotate, and no digest anywhere.
	kinds := map[string]string{}
	for _, s := range seeds {
		kinds[s.at] = s.kind
	}
	for _, l := range sortedPaths(found) {
		verb, rest, _ := strings.Cut(l, ": ")
		at, what, digest := strings.Cut(rest, " ")
		if digest || (verb != "annotate" && kinds[at] != "high-entropy") {
			t.Errorf("%s printed the %s seed at %s %s", verb, kinds[at], at, what)
		}
	}
	got := leakTable(found)
	if !maps.Equal(got, secretLeaks) {
		var lines strings.Builder
		for _, verb := range sortedPaths(got) {
			fmt.Fprintf(&lines, "%q: %q,\n", verb, got[verb])
		}
		t.Errorf("leaks differ from secretLeaks:\n%s", lines.String())
	}
}

// leakTable folds "verb: path:line [what]" lines into the shape of secretLeaks.
func leakTable(found map[string]bool) map[string]string {
	lines := map[string]map[string][]string{}
	for l := range found {
		verb, rest, _ := strings.Cut(l, ": ")
		at, what, digest := strings.Cut(rest, " ")
		path, line, _ := strings.Cut(at, ":")
		if digest {
			line += "(" + what + ")"
		}
		if lines[verb] == nil {
			lines[verb] = map[string][]string{}
		}
		lines[verb][path] = append(lines[verb][path], line)
	}
	out := map[string]string{}
	for verb, paths := range lines {
		var parts []string
		for _, path := range sortedPaths(paths) {
			slices.SortFunc(paths[path], func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
			parts = append(parts, path+":"+strings.Join(paths[path], ","))
		}
		out[verb] = strings.Join(parts, " ")
	}
	return out
}

func flagNote(args []string) string {
	for _, f := range []string{"-values", "-rows", "-tree", "-export", "-declarations", "-skeleton", "-graph", "-script-edges"} {
		if slices.Contains(args, f) {
			return " " + f
		}
	}
	return ""
}

func sortedPaths[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func hasFileRow(rows, path, dialect string) bool {
	for _, line := range strings.Split(rows, "\n") {
		if strings.Contains(line, `"row":"file"`) && strings.Contains(line, `"path":"`+path+`"`) {
			return strings.Contains(line, `"dialect":"`+dialect+`"`)
		}
	}
	return false
}

// TestSeededSecretsScanner: the scanner finds a value and each digest form, so an empty finding is not blindness.
func TestSeededSecretsScanner(t *testing.T) {
	var seeds []seed
	seeder{"go", "", &seeds}.str("key = ")
	seeds[0].at = "a.go:1"
	seeds[0].spans = spanDigests("x {\n"+seeds[0].span+"\n}\n", 1)
	s := seeds[0]
	value, span := sha256.Sum256([]byte(s.value)), sha256.Sum256([]byte(s.span))
	for text, want := range map[string]string{
		"x " + s.value + " y":                                   "a.go:1",
		"sha256:" + hex.EncodeToString(value[:]):                "a.go:1 value digest",
		hex.EncodeToString(span[:8]):                            "a.go:1 span digest",
		base64.StdEncoding.EncodeToString(span[:]):              "a.go:1 span digest",
		base64.URLEncoding.EncodeToString(value[:]):             "a.go:1 value digest",
		"nothing planted here, only key = withheld":             "",
		lang.FingerprintBytes([]byte("x {\n" + s.span + "\n}")): "a.go:1 symbol digest",
	} {
		if got := strings.Join(leaks([]byte(text), seeds), ","); got != want {
			t.Errorf("scanner read %q, want %q", got, want)
		}
	}
}

// The lockfile verb is registered from its own file, so it is not in main.go's dispatch and has its reading here.
func TestSeededSecretsInLockfile(t *testing.T) {
	values := []string{"hunter2-userinfo-Zq8", "Vt5nR8kWq2LmZx9cPd4Jf7Hs", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"}
	body := `{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"1.0.0",` +
		`"resolved":"https://u:` + values[0] + `@registry.example.test/a/-/a-1.0.0.tgz",` +
		`"integrity":"` + values[1] + `","funding":"` + values[2] + `"},` +
		`"node_modules/b":{"version":"` + values[2] + ` x","name":"` + values[1] + ` x","dependencies":{"c":"` + values[0] + `"}}}}`
	var seeds []seed
	for _, v := range values {
		seeds = append(seeds, seed{value: v, span: v, at: "package-lock.json:1 " + v[:4]})
	}
	file := filepath.Join(t.TempDir(), "package-lock.json")
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errw, code := runCmd(t, "lockfile", file)
	if code != 0 {
		t.Fatalf("lockfile exit %d: %s", code, errw)
	}
	if got := leaks([]byte(out+errw), seeds); len(got) != 0 {
		t.Errorf("leaked: %v", got)
	}
}

func TestSeededSecretsInCargoLockfile(t *testing.T) {
	values := []string{"hunter2-userinfo-Zq8", "Vt5nR8kWq2LmZx9cPd4Jf7Hs", "ghp_abcdefghijklmnopqrstuvwxyz0123456789"}
	body := "version = 4\n# " + values[2] + "\n[[package]]\nname = \"a\"\nversion = \"1.0.0\"\n" +
		"source = \"git+https://u:" + values[0] + "@example.test/a#" + values[1] + "\"\nchecksum = \"" + values[1] + "\"\n" +
		"[[package]]\nname = \"" + values[1] + " x\"\nversion = \"" + values[2] + " x\"\nsource = \"" + values[0] + "\"\n"
	var seeds []seed
	for _, v := range values {
		seeds = append(seeds, seed{value: v, span: v, at: "Cargo.lock:1 " + v[:4]})
	}
	file := filepath.Join(t.TempDir(), "Cargo.lock")
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errw, code := runCmd(t, "lockfile", file)
	if code != 0 {
		t.Fatalf("lockfile exit %d: %s", code, errw)
	}
	if got := leaks([]byte(out+errw), seeds); len(got) != 0 {
		t.Errorf("leaked: %v", got)
	}
}

// The agent-config verb is registered from its own file, so it has its reading here.
func TestSeededSecretsInAgentConfig(t *testing.T) {
	var seeds []seed
	s := seeder{"agent-config", "", &seeds}
	key, token, password := s.plant("cloud-key", "%s"), s.plant("forge-token", "%s"), s.plant("url-userinfo", "%s")
	for i := range seeds {
		seeds[i].at = fmt.Sprintf(".mcp.json:%d", i+1)
	}
	body := `{"mcpServers":{` +
		`"a":{"command":"npx","args":["--registry=https://u:` + password + `@r.example.test","pkg@` + token + `","` + key + `"],"env":{"K":"` + key + `"}},` +
		`"b":{"url":"https://u:` + password + `@r.example.test/` + key + `","headers":{"Authorization":"Bearer ` + token + `"}},` +
		`"c":{"command":"` + token + ` x"},"d":{"command":"docker","args":["run","-e","K=` + key + `","` + token + `"]},` +
		`"` + token + `":{"command":"./` + key + `","env":{"` + key + `":"1"}}}}`
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".mcp.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	open := map[string]string{
		".devcontainer.json":    `{"image":"` + token + `","initializeCommand":"` + key + `","postCreateCommand":{"` + token + `":["` + password + `"]}}`,
		".vscode/tasks.json":    `{"tasks":[{"label":"` + token + `","command":"` + key + `","args":["` + password + `"],"runOptions":{"runOn":"folderOpen"}}]}`,
		".claude/settings.json": `{"hooks":{"` + token + `":[{"matcher":"` + key + `","hooks":[{"type":"command","command":"` + password + `"}]}]}}`,
		"AGENTS.md":             "`docs/" + key + ".md` [a](" + token + ".md) @x/" + password + ".md `" + key + "/*` `~/" + token + "`\n",
	}
	for name, content := range open {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, errw, code := runCmd(t, "agent-config", "-root", root)
	if code != 0 {
		t.Fatalf("agent-config exit %d: %s", code, errw)
	}
	if err := validateRows(validator(t, "agent-config"), out); err != nil {
		t.Error(err)
	}
	if got := leaks([]byte(out+errw), seeds); len(got) != 0 {
		t.Errorf("leaked: %v", got)
	}
}

// LP2-45c: a signature that holds a seeded literal gets no name-free digest.
func TestSeededSecretsInSignatureShape(t *testing.T) {
	var seeds []seed
	goValue := seeder{"go", "shape", &seeds}.str("")
	pyValue := seeder{"python", "shape", &seeds}.str("")
	root := writeTree(t, map[string]string{
		"a.go": "package a\n\nfunc F([len(" + goValue + ")]int) {}\n",
		"a.py": "def f(key=" + pyValue + "):\n    pass\n",
	})
	for _, name := range []string{"a.go", "a.py"} {
		out, errw, code := runCmd(t, "extract", filepath.Join(root, name))
		if code != 0 {
			t.Fatalf("extract exit %d: %s", code, errw)
		}
		if strings.Contains(out, "signature_shape_fingerprint") || !strings.Contains(out, "signature_fingerprint") {
			t.Errorf("%s: %s", name, out)
		}
	}
}

// The ignored verb is registered from its own file, so it has its reading here. Positions are printed. A
// pattern and a comment are not.
func TestSeededSecretsInIgnored(t *testing.T) {
	var seeds []seed
	s := seeder{"ignored", "", &seeds}
	key, token, password := s.plant("cloud-key", "%s"), s.plant("forge-token", "%s"), s.plant("url-userinfo", "%s")
	for i := range seeds {
		seeds[i].at = fmt.Sprintf(".gitignore:%d", i+1)
	}
	body := "# " + key + "\n" + token + "[\n!" + password + "\na\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errw, _ := runCmd(t, "ignored", "-root", root, "a", "b")
	if err := validateRows(validator(t, "ignored"), out); err != nil {
		t.Error(err)
	}
	if got := leaks([]byte(out+errw), seeds); len(got) != 0 {
		t.Errorf("leaked: %v", got)
	}
}

// The owners verb is registered from its own file, so it has its reading here. Handles are printed. An email
// address, a comment and a line that is not read are not.
func TestSeededSecretsInOwners(t *testing.T) {
	var seeds []seed
	s := seeder{"owners", "", &seeds}
	key, token, password := s.plant("cloud-key", "%s"), s.plant("forge-token", "%s"), s.plant("url-userinfo", "%s")
	for i := range seeds {
		seeds[i].at = fmt.Sprintf("CODEOWNERS:%d", i+1)
	}
	body := "a " + key + "@example.test # " + password + "\n!" + token + " @a\nb " + token + ":" + password + "\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "CODEOWNERS"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errw, _ := runCmd(t, "owners", "-root", root, "a", "b", "c")
	if err := validateRows(validator(t, "owners"), out); err != nil {
		t.Error(err)
	}
	if got := leaks([]byte(out+errw), seeds); len(got) != 0 {
		t.Errorf("leaked: %v", got)
	}
}

// A field named like a credential still shows its declared type, and its default shows nowhere.
func TestSeededSecretsInIDLFieldType(t *testing.T) {
	var seeds []seed
	value := seeder{"protobuf", "", &seeds}.plant("cloud-key", "%s")
	seeds[0].at = "a.proto:3"
	var roots [2]string
	for i, kind := range []string{"string", "bytes"} {
		roots[i] = t.TempDir()
		write(t, roots[i], "a.proto", "syntax = \"proto2\";\nmessage M {\n  optional "+kind+" api_token = 1 [default = \""+value+"\"];\n}\n")
	}
	for want, args := range map[string][]string{
		`"string"`:                  {"facts", "-values", "-root", roots[0]},
		`"value":"string"`:          {"extract", "-root", roots[0], "a.proto"},
		`"idl.fieldtype.api_token"`: {"treedelta", "-facts", roots[0], roots[1]},
	} {
		out, errw, _ := runCmd(t, args...)
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(out)); err != nil {
			t.Fatal(err, errw)
		}
		if !strings.Contains(compact.String(), want) {
			t.Errorf("%s: no %s in %s", args[0], want, out)
		}
		if got := leaks([]byte(out+errw), seeds); len(got) != 0 {
			t.Errorf("%s leaked: %v", args[0], got)
		}
	}
}
