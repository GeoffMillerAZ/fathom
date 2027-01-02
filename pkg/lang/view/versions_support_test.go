package view

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestDeclaredVersionCarriesSupport(t *testing.T) {
	proven := func(from, to string) lang.Cohort { return lang.Cohort{From: from, To: to, State: lang.CohortProven} }
	open := func(from, to string) lang.Cohort {
		return lang.Cohort{From: from, To: to, State: lang.CohortUnmeasured}
	}
	tables := map[string][]lang.Cohort{
		"go":             {open("1.0", "1.20"), proven("1.21", "1.22")},
		"python":         {open("3.0", "3.8"), proven("3.9", "3.12"), proven("3.13", "3.13")},
		"typescript":     {open("4.0", "4.9"), proven("5.0", "5.4")},
		"java":           {proven("17", "20"), proven("21", "21")},
		"terraform":      {open("0.13", "1.4"), proven("1.5", "1.9")},
		"dockerfile":     {proven("1.0", "1.6")},
		"docker-compose": {open("2.0", "2.4"), proven("3.0", "3.9")},
		"csharp":         {proven("8", "8"), proven("9", "9")},
	}
	const in, out, unknown = "proven", "version-unmeasured", "unknown"
	goMod := func(v string) VersionFile {
		return VersionFile{Path: "go.mod", Src: []byte("module x\ngo " + v + "\n")}
	}
	python := func(v string) VersionFile {
		return VersionFile{Path: "pyproject.toml", Src: []byte("[project]\nrequires-python = \"" + v + "\"\n")}
	}
	script := func(v string) VersionFile {
		return VersionFile{Path: "package.json", Src: []byte(`{"devDependencies":{"typescript":"` + v + `"}}`)}
	}
	pom := func(v string) VersionFile {
		return VersionFile{Path: "pom.xml", Src: []byte("<project><properties><maven.compiler.release>" + v + "</maven.compiler.release></properties></project>")}
	}
	tf := func(v string) VersionFile {
		return VersionFile{Path: "main.tf", Dialect: "terraform", Src: []byte("terraform {\n required_version = \"" + v + "\"\n}\n")}
	}
	docker := func(v string) VersionFile {
		return VersionFile{Path: "Dockerfile", Dialect: "dockerfile", Src: []byte("# syntax=docker/dockerfile:" + v + "\n")}
	}
	compose := func(v string) VersionFile {
		return VersionFile{Path: "compose.yaml", Dialect: "docker-compose", Src: []byte("version: \"" + v + "\"\n")}
	}
	csharp := func(name, v string) VersionFile {
		return VersionFile{Path: "a.csproj", Src: []byte("<Project><PropertyGroup><" + name + ">" + v + "</" + name + "></PropertyGroup></Project>")}
	}
	for _, c := range []struct {
		file VersionFile
		want string
	}{
		{goMod("1.22"), in}, {goMod("1.22.7"), in}, {goMod("1.23"), out}, {goMod("1.20"), out},
		{python("3.9"), in}, {python("3.8"), out}, {python(">=3.9"), out}, {python(">= 3.13"), out},
		{python(">=3.8"), out}, {python(">=3.14"), out}, {python("^3.9"), unknown}, {python(">=3.9,<4"), unknown},
		{script("5.4.0"), in}, {script("5.5"), out}, {script("^5"), unknown}, {script("~5.4.0"), unknown},
		{pom("17"), in}, {pom("16"), out}, {pom("21"), in}, {pom("22"), out}, {pom("1.8"), out},
		{tf("~> 1.5"), unknown}, {tf("1.9"), in}, {tf("1.10"), out}, {tf("1.4"), out},
		{docker("1.6"), in}, {docker("1.7"), out}, {docker("1"), in},
		{compose("3.9"), in}, {compose("2.4"), out}, {compose("3"), in}, {compose("2.7"), out},
		{csharp("LangVersion", "9.0"), in}, {csharp("LangVersion", "10"), out}, {csharp("LangVersion", "latest"), unknown},
		{csharp("TargetFramework", "net8.0"), unknown},
		{VersionFile{Path: "global.json", Src: []byte(`{"sdk":{"version":"8.0.100"}}`)}, unknown},
		{VersionFile{Path: ".nvmrc", Src: []byte("5.4\n")}, unknown},
		{VersionFile{Path: "go.mod", Src: []byte("module x\ntoolchain go1.22.1\n")}, unknown},
		{VersionFile{Path: "Chart.yaml", Src: []byte("kubeVersion: \">=1.25\"\n")}, "no-table"},
	} {
		got := []string{}
		for _, row := range readDeclaredVersions([]VersionFile{c.file}, tables) {
			if row.Constraint != "" {
				got = append(got, row.Support)
			}
		}
		if !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s %q: support %q, want %q", c.file.Path, c.file.Src, got, c.want)
		}
	}
	// A tree with no declaration keeps its gap, with no support.
	rows := readDeclaredVersions([]VersionFile{{Path: "a.py", Dialect: "python"}}, tables)
	if len(rows) != 1 || rows[0].Reason != "undeclared" || rows[0].Support != "" {
		t.Errorf("undeclared tree: %+v", rows)
	}
	// Tables that could not be loaded are unknown, never no-table.
	if got := readDeclaredVersions([]VersionFile{goMod("1.22")}, nil)[0].Support; got != unknown {
		t.Errorf("no tables: support %q", got)
	}
}

// A finite run of green fixtures cannot establish support past its last release.
func TestPilotConstraintsStayWithinEvidence(t *testing.T) {
	for v, want := range map[string]string{">=3.8": "version-unmeasured", ">=3.14": "version-unmeasured", "^3.14": "unknown", "~>3.14": "unknown", "3.15": "version-unmeasured"} {
		rows := ReadDeclaredVersions([]VersionFile{{Path: "pyproject.toml", Src: []byte("[project]\nrequires-python = \"" + v + "\"\n")}})
		if len(rows) != 1 || rows[0].Constraint != v || rows[0].Support != want {
			t.Errorf("%q: %+v", v, rows)
		}
	}
	for _, v := range []string{"3.12", "[3.12]", "true"} {
		rows := ReadDeclaredVersions([]VersionFile{{Path: "pyproject.toml", Src: []byte("[project]\nrequires-python = " + v + "\n")}})
		if len(rows) != 1 || rows[0].Reason != "unread-form" || rows[0].Constraint != "" || rows[0].Support != "" {
			t.Errorf("non-string %q: %+v", v, rows)
		}
	}
}

func TestPilotTOMLKeysPreserveSegments(t *testing.T) {
	for _, src := range []string{
		`"project.requires-python" = "3.12"`,
		"[tool]\n\"poetry.dependencies.python\" = \"3.12\"",
		"[\"tool.poetry.dependencies\"]\npython = \"3.12\"",
		"[[project]]\nrequires-python = \"3.12\"",
		"[[tool]]\n[tool.poetry.dependencies]\npython = \"3.12\"",
		"[[tool.poetry]]\n[tool.poetry.dependencies]\npython = \"3.12\"",
	} {
		for _, row := range ReadDeclaredVersions([]VersionFile{{Path: "pyproject.toml", Src: []byte(src)}}) {
			if row.Support != "" || row.Constraint != "" {
				t.Errorf("unrelated key %q emitted %+v", src, row)
			}
		}
	}
	for _, src := range []string{`project.requires-python = "3.12"`, `"project"."requires-python" = "3.12"`, `tool.poetry.dependencies.python = "3.12"`} {
		rows := ReadDeclaredVersions([]VersionFile{{Path: "pyproject.toml", Src: []byte(src)}})
		if len(rows) != 1 || rows[0].Constraint != "3.12" || rows[0].Support != "proven" {
			t.Errorf("real declaration %q: %+v", src, rows)
		}
	}
}

func TestScriptVersionsRequireTheirOwnManifest(t *testing.T) {
	tables := map[string][]lang.Cohort{"typescript": {{From: "4.0", To: "5.9", State: lang.CohortProven}}}
	for _, tc := range []struct{ path, src, key, want string }{
		{"tsconfig.json", `{"devDependencies":{"typescript":"5.2.2"}}`, "typescript", ""},
		{"tsconfig.json", `{"dependencies":{"typescript":"5.2.2"}}`, "typescript", ""},
		{"tsconfig.json", `{"engines":{"node":"5.2"}}`, "engines.node", ""},
		{"package.json", `{"compilerOptions":{"target":"ES2022"}}`, "target", ""},
		{"package.json", `{"engines":{"node":"5.2"}}`, "engines.node", "unknown"},
		{"tsconfig.json", `{"compilerOptions":{"target":"ES2022"}}`, "target", "unknown"},
		{"package.json", `{"dependencies":{"typescript":"5.2.2"}}`, "typescript", "proven"},
		{"package.json", `{"devDependencies":{"typescript":"5.2.2"}}`, "typescript", "proven"},
	} {
		got := ""
		for _, v := range ReadDeclaredVersions([]VersionFile{{Path: tc.path, Src: []byte(tc.src)}}) {
			if v.Key == tc.key && v.Constraint != "" {
				got = cohortSupport(tables, v)
			}
		}
		if got != tc.want {
			t.Errorf("%s %s support=%q want %q", tc.path, tc.src, got, tc.want)
		}
	}
}
