package lang_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// F1 (later documents): a YAML file whose second document fails to decode
// keeps the first, and the file must read incomplete. A real typo keeps its
// apiVersion and kind, so the dialect stays the custom resource's and never
// falls back to Kubernetes, whose reader already discloses.
func TestLaterBadDocumentIsIncomplete(t *testing.T) {
	r := newReader(t)
	doc := func(apiVersion, kind, name string, bad bool) string {
		s := fmt.Sprintf("apiVersion: %s\nkind: %s\nmetadata:\n  name: %s\nspec: {}\n", apiVersion, kind, name)
		if bad {
			s += " bad: [\n"
		}
		return s
	}
	for _, tc := range []struct{ dialect, path, apiVersion, kind string }{
		{"kyverno", "policies/p.yaml", "kyverno.io/v1", "ClusterPolicy"},
		{"gatekeeper", "policies/t.yaml", "constraints.gatekeeper.sh/v1", "K8sRequiredLabels"},
		{"argo", "apps/a.yaml", "argoproj.io/v1alpha1", "Application"},
		{"flux", "flux/g.yaml", "source.toolkit.fluxcd.io/v1", "GitRepository"},
		{"crossplane", "xp/p.yaml", "pkg.crossplane.io/v1", "Provider"},
	} {
		t.Run(tc.dialect, func(t *testing.T) {
			good := doc(tc.apiVersion, tc.kind, "a", false) + "---\n" + doc(tc.apiVersion, tc.kind, "b", false) + "---\n" + doc(tc.apiVersion, tc.kind, "c", false)
			bad := doc(tc.apiVersion, tc.kind, "a", false) + "---\n" + doc(tc.apiVersion, tc.kind, "b", true) + "---\n" + doc(tc.apiVersion, tc.kind, "c", false)
			ok := extract(t, r, tc.path, good)
			if ok.Dialect != tc.dialect || ok.Incomplete || len(ok.Notes) != 0 {
				t.Fatalf("control: want %s complete, got dialect %q incomplete=%v notes=%v", tc.dialect, ok.Dialect, ok.Incomplete, ok.Notes)
			}
			got := extract(t, r, tc.path, bad)
			if got.Dialect != tc.dialect {
				t.Fatalf("the typo moved the dialect to %q", got.Dialect)
			}
			if len(got.Symbols) >= len(ok.Symbols) {
				t.Fatalf("test premise: the typo should lose symbols (%d vs %d)", len(got.Symbols), len(ok.Symbols))
			}
			if !got.Incomplete || !hasReason(got.Notes) {
				t.Fatalf("%d of %d symbols read and the file reads complete: incomplete=%v notes=%v", len(got.Symbols), len(ok.Symbols), got.Incomplete, got.Notes)
			}
		})
	}
}

func hasReason(notes []string) bool {
	for _, n := range notes {
		if strings.HasPrefix(n, "incomplete: ") && !strings.Contains(n, "\n") {
			return true
		}
	}
	return false
}

// F1: a document the dialect does not read (a second YAML document in a
// dialect that reads one, a second JSON value) is disclosed, not dropped.
func TestUnreadDocumentsAreIncomplete(t *testing.T) {
	r := newReader(t)
	cfn := "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  A:\n    Type: AWS::S3::Bucket\n"
	cfn2 := "Resources:\n  B:\n    Type: AWS::S3::Bucket\n"
	cfnJSON := `{"AWSTemplateFormatVersion": "2010-09-09", "Resources": {"A": {"Type": "AWS::S3::Bucket"}}}`
	for _, tc := range []struct{ name, path, src, ctl string }{
		{"cfn second yaml document", "stack.yaml", cfn + "---\n" + cfn2, cfn},
		{"cfn second json value", "stack.json", cfnJSON + "\n" + cfnJSON, cfnJSON},
		{"gitlab-ci later document", ".gitlab-ci.yml", "build:\n  script: [a]\n---\ntest:\n  script: [b\n---\ndeploy:\n  script: [c]\n", "build:\n  script: [a]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if ok := extract(t, r, tc.path, tc.ctl); ok.Incomplete || len(ok.Notes) != 0 {
				t.Fatalf("control reads incomplete: %v", ok.Notes)
			}
			got := extract(t, r, tc.path, tc.src)
			if got.Skipped != "" || !got.Incomplete || !hasReason(got.Notes) {
				t.Fatalf("dialect %q skipped %q incomplete=%v notes=%v", got.Dialect, got.Skipped, got.Incomplete, got.Notes)
			}
		})
	}
}

// F8: an alias chain multiplies by its fan-out per level, so a file under 1 KB
// asks for gigabytes. The file is refused whole, in time, as incomplete, and
// real anchors still read.
func TestYAMLAliasBombIsRefused(t *testing.T) {
	r := newReader(t)
	bomb := func(levels int) string {
		var b strings.Builder
		b.WriteString("l0: &l0 [x, x, x, x, x, x, x, x, x, x]\n")
		for i := 1; i <= levels; i++ {
			fmt.Fprintf(&b, "l%d: &l%d [%s]\n", i, i, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d, ", i-1), 10), ", "))
		}
		return b.String()
	}
	cfnHead := "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  A:\n    Type: AWS::S3::Bucket\n"
	for _, tc := range []struct{ name, path, head string }{
		{"cloudformation", "stack.yaml", cfnHead},
		{"docker-compose", "docker-compose.yml", "services:\n  a:\n    image: x\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.head + bomb(6)
			if len(src) > 1024 {
				t.Fatalf("the bomb is %d bytes", len(src))
			}
			got := extract(t, r, tc.path, src)
			if !got.Incomplete || !hasReason(got.Notes) || len(got.Symbols) != 0 {
				t.Fatalf("the bomb reads: incomplete=%v symbols=%d notes=%v", got.Incomplete, len(got.Symbols), got.Notes)
			}
			if !strings.Contains(strings.Join(got.Notes, " "), "alias") {
				t.Errorf("the reason does not name the aliases: %v", got.Notes)
			}
		})
	}
	t.Run("real anchors still read", func(t *testing.T) {
		src := "services:\n  a: &base\n    image: x\n    environment: &env {A: '1', B: '2'}\n  b:\n    <<: *base\n    environment: *env\n"
		got := extract(t, r, "docker-compose.yml", src)
		if got.Incomplete || len(got.Symbols) < 2 {
			t.Fatalf("anchors refused: incomplete=%v symbols=%d notes=%v", got.Incomplete, len(got.Symbols), got.Notes)
		}
	})
}

// F9: nesting inside the size limit must be refused, not recursed into. Go
// reports a stack overflow as a fatal error that recover cannot catch, so each
// case runs in a subprocess: a fatal fails the case, not the whole run. Each
// reader below died on the input shown, or is bounded only by a guard in the
// extractor and not by the runtime. Every input is the deepest shape that fits
// in the 2 MiB file limit.
type deepCase struct {
	name, path string
	src        func() string
	ctl        string
}

func rep(s string, n int) string { return strings.Repeat(s, n) }

// fill is head, then as many lines of unit repeated per line as fit in 2 MiB
// (a minified file is not read, so a line is kept short).
func fill(head, unit string, perLine int) string {
	line := rep(unit, perLine) + "\n"
	return head + rep(line, (2<<20-len(head))/len(line))
}

const armSchema = `{"$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#", "resources": `

var deepCases = []deepCase{
	{"terraform expression", "infra/main.tf", func() string { return "a = [\n" + rep("[\n", 400_000) }, "a = [\n[\n]\n]\n"},
	{"terraform blocks", "infra/main.tf", func() string { return rep("b {\n", 400_000) }, "b {\n b {\n }\n}\n"},
	{"tfvars", "infra/prod.tfvars", func() string { return "a = [\n" + rep("[\n", 900_000) }, "a = [1]\n"},
	{"terragrunt", "live/terragrunt.hcl", func() string { return "a = [\n" + rep("[\n", 900_000) }, "inputs = {\n a = [1]\n}\n"},
	{"packer", "img/web.pkr.hcl", func() string { return "a = [\n" + rep("[\n", 900_000) }, "source \"a\" \"b\" {\n x = [1]\n}\n"},
	{"nomad", "jobs/web.nomad.hcl", func() string { return "job \"j\" {\n" + rep("b {\n", 400_000) }, "job \"j\" {\n}\n"},
	{"cargo", "crate/Cargo.toml", func() string { return "a = [\n" + rep("[\n", 1_000_000) }, "[package]\nname = \"x\"\nversion = \"1.0.0\"\n"},
	{"nginx", "etc/nginx.conf", func() string { return rep("a {\n", 450_000) }, "events {}\nhttp {\n  server {\n    listen 80;\n  }\n}\n"},
	{"package.json", "package.json", func() string { return fill("{\"name\": \"x\", \"a\":\n", "[", 400) }, `{"name": "x", "version": "1.0.0"}`},
	{"arm template (jsonc)", "deploy/azuredeploy.json", func() string { return fill(armSchema+"\n", "[", 400) }, armSchema + `[]}`},
	{"caddyfile", "Caddyfile", func() string { return "a {\n" + rep("{\n", (2<<20-4)/2) }, "a.example {\n  reverse_proxy b:80\n}\n"},
	{"pom.xml", "pom.xml", func() string { return fill("<project>\n", "<a>", 100) }, "<project><artifactId>x</artifactId><groupId>g</groupId></project>"},
	{"proxysql.cnf (libconfig)", "proxysql.cnf", func() string { return fill("admin_variables=\n", "(", 400) }, "admin_variables=\n{\n  admin_credentials=\"admin:admin\"\n}\n"},

	// The guards below were bypassable by a shape the first guard did not count:
	// a run of prefix operators, a conditional or a splat (HCL), an escaped brace
	// or a quote that puts a text scanner out of step with the parser (nginx and
	// Caddyfile), a dotted key or a four-quote string end (TOML), and a parser
	// with no guard at all (proto). Each of these killed the process.
	{"terraform unary not", "infra/main.tf", func() string { return "a = [\n" + rep("!\n", 1_000_000) }, "a = [1]\n"},
	{"terraform unary minus", "infra/main.tf", func() string { return "a = [\n" + rep("-\n", 1_000_000) }, "a = [1]\n"},
	{"tfvars unary not", "infra/prod.tfvars", func() string { return "a = [\n" + rep("!\n", 1_000_000) }, "a = [1]\n"},
	{"terragrunt unary minus", "live/terragrunt.hcl", func() string { return "a = [\n" + rep("-\n", 1_000_000) }, "inputs = {\n a = [1]\n}\n"},
	{"packer unary not", "img/web.pkr.hcl", func() string { return "a = [\n" + rep("!\n", 1_000_000) }, "source \"a\" \"b\" {\n x = [1]\n}\n"},
	{"nomad unary minus", "jobs/web.nomad.hcl", func() string { return "job \"j\" {\na = [\n" + rep("-\n", 1_000_000) }, "job \"j\" {\n}\n"},
	{"docker-bake unary not", "build/docker-bake.hcl", func() string { return "a = [\n" + rep("!\n", 1_000_000) }, "target \"a\" {\n}\n"},
	{"terraform conditional", "infra/main.tf", func() string { return "a = [\n" + rep("a ?\n", 500_000) }, "a = [1]\n"},
	{"terraform splat", "infra/main.tf", func() string { return fill("a = [\nf(x)\n", "[*].a", 100) }, "a = [1]\n"},
	{"terraform index chain", "infra/main.tf", func() string { return fill("a = [\nf(x)\n", "[0]", 100) }, "a = [1]\n"},
	{"nginx escaped brace", "etc/nginx.conf", func() string { return rep("\\}{\n", 500_000) }, "events {}\nhttp {\n  server {\n    listen 80;\n  }\n}\n"},
	{"nginx quote then brace", "etc/nginx.conf", func() string { return "\"a\"\" {\"\n" + rep("a{\n", 650_000) }, "events {}\nhttp {\n  server {\n    listen 80;\n  }\n}\n"},
	{"caddyfile quote after a semicolon", "Caddyfile", func() string { return "a {\nb;\"\n" + rep("{\n", 1_000_000) }, "a.example {\n  reverse_proxy b:80\n}\n"},
	{"caddyfile quote after a brace", "Caddyfile", func() string { return "a {\nb}\"\n" + rep("{\n", 1_000_000) }, "a.example {\n  reverse_proxy b:80\n}\n"},
	{"caddyfile.prod quote after a semicolon", "Caddyfile.prod", func() string { return "a {\nb;\"\n" + rep("{\n", 1_000_000) }, "a.example {\n  reverse_proxy b:80\n}\n"},
	{"toml dotted key", "data.toml", func() string { return oneLine("a", ".a", "=1\n") }, "a = 1\n"},
	{"cargo dotted key", "crate/Cargo.toml", func() string { return oneLine("a", ".a", "=1\n") }, "[package]\nname = \"x\"\nversion = \"1.0.0\"\n"},
	{"pyproject dotted key", "pyproject.toml", func() string { return oneLine("a", ".a", "=1\n") }, "[project]\nname = \"x\"\n"},
	{"toml dotted table header", "data.toml", func() string { return oneLine("[a", ".a", "]\n") }, "a = 1\n"},
	{"toml dotted array-of-tables header", "data.toml", func() string { return oneLine("[[a", ".a", "]]\n") }, "a = 1\n"},
	{"toml dotted inline key", "data.toml", func() string { return oneLine("a = {a", ".a", "=1}\n") }, "a = 1\n"},
	{"toml four-quote string end", "data.toml", func() string { return "a = [\"\"\"x\"\"\"\", [\n" + rep("[\n", 1_000_000) }, "a = 1\n"},
	{"proto option array", "api/x.proto", func() string { return "syntax=\"proto3\";\noption (a) = [\n" + rep("[\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto option message", "api/x.proto", func() string { return "syntax=\"proto3\";\noption (a) = {\n" + rep("a: {\n", 400_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto nested messages", "api/x.proto", func() string { return "syntax=\"proto3\";\n" + rep("message M {\n", 170_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	// The guards below counted a part of what the parser recurses on or spends its
	// time on: a for-expression turns newlines off, a directive nests past the
	// sequence that opens it, a template melds its pieces pairwise, proto recurses
	// on `-` and on a comment and builds a name by concatenation.
	{"terraform for-expression not", "infra/main.tf", func() string { return "a = {for k, v in x : k => \n" + rep("!\n", 1_000_000) }, "a = [1]\n"},
	{"terraform for-expression minus", "infra/main.tf", func() string { return "a = {for k, v in x :\nk => \n" + rep("-\n", 1_000_000) }, "a = [1]\n"},
	{"tfvars for-expression", "infra/prod.tfvars", func() string { return "a = {for k, v in x : k => \n" + rep("!\n", 1_000_000) }, "a = [1]\n"},
	{"terragrunt for-expression", "live/terragrunt.hcl", func() string { return "a = {for k, v in x : k => \n" + rep("!\n", 1_000_000) }, "inputs = {\n a = [1]\n}\n"},
	{"packer for-expression", "img/web.pkr.hcl", func() string { return "a = {for k, v in x : k => \n" + rep("-\n", 1_000_000) }, "source \"a\" \"b\" {\n x = [1]\n}\n"},
	{"nomad for-expression", "jobs/web.nomad.hcl", func() string { return "job \"j\" {\na = {for k, v in x : k => \n" + rep("-\n", 1_000_000) }, "job \"j\" {\n}\n"},
	{"docker-bake for-expression", "build/docker-bake.hcl", func() string { return "a = {for k, v in x : k => \n" + rep("!\n", 1_000_000) }, "target \"a\" {\n}\n"},
	{"terraform open if directives", "infra/main.tf", func() string { return "a = <<E\n" + rep("%{if a}\n", 250_000) }, "a = [1]\n"},
	{"terraform open for directives", "infra/main.tf", func() string { return "a = <<E\n" + rep("%{for a in b}\n", 140_000) }, "a = [1]\n"},
	{"terraform heredoc of dollars", "infra/main.tf", func() string { return "a = <<E\n" + rep("$$$$$$$$$$$$$$$$$$$$\n", 95_000) + "E\n" }, "a = <<E\nx\nE\n"},
	{"terraform heredoc of percents", "infra/main.tf", func() string { return "a = <<E\n" + rep("%%%%%%%%%%%%%%%%%%%%\n", 95_000) + "E\n" }, "a = <<E\nx\nE\n"},
	{"proto minus after an equals sign", "api/x.proto", func() string { return "syntax=\"proto3\";\noption a = \n" + rep("-\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto comments after an equals sign", "api/x.proto", func() string { return "syntax=\"proto3\";\noption a = \n" + rep("//\n", 690_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto minus in an option", "api/x.proto", func() string { return "syntax=\"proto3\";\nenum E{\n A = 1 [b = \n" + rep("-\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto minus in an aggregate", "api/x.proto", func() string { return "syntax=\"proto3\";\noption a = {\nb: \n" + rep("-\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto plus run in an option", "api/x.proto", func() string { return "syntax=\"proto3\";\nenum E{\n A = 1 [b = \n" + rep("+\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto dot run in a message", "api/x.proto", func() string { return "syntax=\"proto3\";\nmessage m{\n" + rep(".\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto repeated strings", "api/x.proto", func() string { return "syntax=\"proto3\";\noption a = \"a\"\n" + rep("\"a\"\n", 500_000) + ";\n" }, "syntax = \"proto3\";\nmessage M {}\n"},
	{"proto bracket after a single-quoted slash pair", "api/x.proto", func() string { return "syntax=\"proto3\";\noption (a) = '//' [\n" + rep("[\n", 1_000_000) }, "syntax = \"proto3\";\nmessage M {}\n"},
}

// oneLine is head, then unit repeated to fill the 2 MiB limit on a single line,
// then tail. A file that opens with 66,000 blank lines passes the minified-file
// check, which reads only the first 64 KiB, so a dotted key (which cannot span
// lines) reaches its reader.
func oneLine(head, unit, tail string) string {
	pad := rep("\n", 66_000)
	return pad + head + rep(unit, (2<<20-256-len(pad)-len(head)-len(tail))/len(unit)) + tail
}

const deepChildEnv = "FATHOM_DEEP_CASE"

func TestDeepNestingIsRefusedNotFatal(t *testing.T) {
	for _, tc := range deepCases {
		t.Run(tc.name, func(t *testing.T) {
			// A reader that is slow where it should refuse is a failure too, so a case
			// that has not finished in two minutes is killed.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDeepNestingChild$", "-test.count=1")
			cmd.Env = append(os.Environ(), deepChildEnv+"="+tc.name)
			out, err := cmd.CombinedOutput()
			if err != nil {
				tail := string(out)
				if len(tail) > 1500 {
					tail = tail[:1500]
				}
				t.Fatalf("the reader did not refuse the nesting: %v\n%s", err, tail)
			}
		})
	}
}

// TestDeepNestingChild is one case of the test above, run alone in its own
// process; without the variable it does nothing.
func TestDeepNestingChild(t *testing.T) {
	name := os.Getenv(deepChildEnv)
	if name == "" {
		t.Skip("run by TestDeepNestingIsRefusedNotFatal")
	}
	for _, tc := range deepCases {
		if tc.name != name {
			continue
		}
		r := newReader(t, lang.WithoutReadDeadline()) // the parent's two minutes bound a slow case
		src := tc.src()
		if len(src) > 2<<20 {
			t.Fatalf("the input is %d bytes, over the 2 MiB limit", len(src))
		}
		ok := extract(t, r, tc.path, tc.ctl)
		if ok.Skipped != "" || ok.Incomplete || len(ok.Notes) != 0 {
			t.Fatalf("control: skipped %q incomplete=%v notes=%v", ok.Skipped, ok.Incomplete, ok.Notes)
		}
		got := extract(t, r, tc.path, src)
		if got.Skipped != "" {
			t.Fatalf("skipped (%s), so no reader was reached", got.Skipped)
		}
		if !got.Incomplete || !hasReason(got.Notes) || !strings.Contains(strings.Join(got.Notes, " "), "not read") {
			t.Fatalf("incomplete=%v notes=%v", got.Incomplete, got.Notes)
		}
		return
	}
	t.Fatalf("no case %q", name)
}

// Brackets in a comment, a string or the middle of an nginx word are not
// nesting, so a file that is long but flat reads whole.
func TestFlatFilesWithBracketsAreNotRefused(t *testing.T) {
	r := newReader(t)
	flat := strings.Repeat("# [[[[[[[[[[\n", 12_000)
	for _, tc := range []struct{ path, src string }{
		{"infra/main.tf", flat + strings.Repeat("// {{{{{\n", 12_000) + "variable \"v\" {\n  default = \"[[[[[\"\n}\n"},
		{"crate/Cargo.toml", flat + "[package]\nname = \"x[[[[\"\nversion = '1'\n" + "tool = '[[[[[[[[[['\n"},
		{"etc/nginx.conf", strings.Repeat("# {{{{{{{{\n", 12_000) + "http {\n  server { return 200 \"{{{{{\"; }\n}\n"},
	} {
		got := extract(t, r, tc.path, tc.src)
		if got.Skipped != "" || got.Incomplete || len(got.Symbols) == 0 {
			t.Errorf("%s: skipped %q incomplete=%v symbols=%d notes=%v", tc.path, got.Skipped, got.Incomplete, len(got.Symbols), got.Notes)
		}
	}
}

// F10: a file the Reader read has a Dialect (types.go: Dialect is set unless
// Skipped), also when its extension is shared by several dialects and it holds
// nothing, or only junk, to emit.
func TestReadFileAlwaysHasADialect(t *testing.T) {
	r := newReader(t)
	for _, path := range alwaysDialectPaths {
		for name, src := range map[string]string{"empty": "", "comment": "# nothing here\n", "junk": "}}}}}", "section": "global\n  maxconn 10\n"} {
			t.Run(path+"/"+name, func(t *testing.T) {
				got := extract(t, r, path, src)
				if got.Skipped != "" {
					return // not read, so the contract says nothing
				}
				if got.Dialect == "" || got.Level == "" {
					t.Fatalf("read with dialect %q level %q: %+v", got.Dialect, got.Level, got)
				}
			})
		}
	}
}

// alwaysDialectPaths is one path per dispatch shape the Reader routes by: an
// extension, a basename, a glob, a content sniff, a shebang, a tool kind, a
// document engine, a native reader and a generic reader.
var alwaysDialectPaths = []string{
	"img/web.pkr.hcl", "img/prod.pkrvars.hcl", "jobs/web.nomad.hcl", "build/docker-bake.hcl", "live/terragrunt.hcl", "infra/main.tf", "infra/prod.tfvars",
	"haproxy.cfg", "conf/app.cfg", "etc/nginx.conf", "conf/site.conf", "Caddyfile", "Caddyfile.prod", "etc/nginx/sites-enabled/default", "a.Caddyfile",
	"bin/run", "a.m", "a.h", "a.cc", "a.go", "a.py", "a/b.ts", "page.html", "App.vue",
	"go.mod", "go.work", "Cargo.toml", "package.json", "data.json", "data.toml", "tsconfig.json", "azuredeploy.json",
	"docker-compose.yml", "k/deploy.yaml", "stack.yaml", "data.yaml", ".github/workflows/ci.yml", "chart/Chart.yaml", "chart/values.yaml", "kustomization.yaml",
	"api/x.proto", "nb/a.ipynb", "p.rego", "proxysql.cnf", "pom.xml", "x.cue", "Dockerfile", "Makefile", "x.sql", "CMakeLists.txt", "x.templ", "x.cmake",
	"README.md", "x.sh", "x.rb", "x.java", "x.rs", "x.c", "x.cs", "x.lua", "x.kt", "x.swift", "x.ini", "x.xml", "x.jsonc",
}

// F11: a Go named type that is not a struct is not canonically a struct.
func TestGoTypeCanonicalFollowsTheDeclaration(t *testing.T) {
	r := newReader(t)
	got := extract(t, r, "a/a.go", "package a\n\ntype S struct{ F int }\ntype N int\ntype A = string\ntype Fn func()\ntype I interface{ M() }\ntype G = struct{}\n")
	want := map[string]string{"S": "struct", "N": "type", "A": "type_alias", "Fn": "type", "I": "interface", "G": "type_alias"}
	seen := 0
	for _, s := range got.Symbols {
		if w, ok := want[s.Name]; ok {
			seen++
			if s.Canonical != w {
				t.Errorf("type %s reads canonical %q, want %q", s.Name, s.Canonical, w)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("read %d of %d types: %+v", seen, len(want), got.Symbols)
	}
}

// F12: Symbol.Package is the extractor's scope, and for Go a method's and a
// field's is its owner type. Reference.From joins on Key, so the shape is
// pinned: a change is a Breaking change.
func TestGoSymbolScopeIsPinned(t *testing.T) {
	r := newReader(t)
	got := extract(t, r, "a/a.go", "package a\n\ntype T struct{ F int }\n\nfunc (t T) M() {}\n\nfunc Fn() { T{}.M() }\n")
	keys := map[string]string{} // name -> key|package
	for _, s := range got.Symbols {
		keys[s.Name] = s.Key + "|" + s.Package
	}
	for name, want := range map[string]string{"Fn": "a.Fn|a", "T": "a.T|a", "T.M": "T.T.M|T", "T.F": "T.T.F|T"} {
		if keys[name] != want {
			t.Errorf("%s reads key|package %q, want %q (all: %v)", name, keys[name], want, keys)
		}
	}
	from := ""
	for _, ref := range got.References {
		if strings.HasSuffix(ref.To, "M") {
			from = ref.From
		}
	}
	if from != "a.Fn" {
		t.Errorf("the call's From is %q, want a.Fn", from)
	}
}
