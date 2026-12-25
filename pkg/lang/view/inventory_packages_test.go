package view

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestInventoryDeclaredPackages(t *testing.T) {
	const sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	gomod := `module example.test/m

go 1.24

require (
	example.test/a v1.2.3
	example.test/b v0.0.0-20200101000000-abcdefabcdef // indirect
)

require example.test/c v1.0.0

replace example.test/c => ../c
`
	pyproject := `[build-system]
requires = ["build-tool"]

[project]
dependencies = [
  "alpha>=1,<2",
  "beta[extra]==1.0 ; python_version > '3'",
  "gamma @ git+https://user:secret@example.test/g@` + sha + `",
  "https://user:secret@example.test/x.tar.gz",
]

[project.optional-dependencies]
cli = ["delta"]

[dependency-groups]
dev = ["epsilon~=2.0", {include-group = "other"}]

[tool.poetry.dependencies]
python = "^3.9"
zeta = "^1.0"
eta = {git = "https://user:secret@example.test/e", branch = "main"}

[tool.poetry.group.lint.dependencies]
theta = "1.2.3"

[tool.poetry.dependencies.iota]
version = "*"
`
	npm := `{
  "name": "x",
  "dependencies": {
    "left": "1.2.3",
    "@scope/right": "^2.0.0"
  },
  "devDependencies": {"dev": "https://user:secret@example.test/d.tgz"},
  "peerDependencies": {"peer": "*"},
  "optionalDependencies": {"opt": "user/repo#` + sha + `"}
}
`
	files := []FileResult{
		{Path: "go.mod", Src: []byte(gomod)},
		{Path: "py/pyproject.toml", Src: []byte(pyproject)},
		{Path: "web/package.json", Src: []byte(npm)},
		{Path: "bad/go.mod", Src: []byte("require (\n")},
		{Path: "bad/package.json", Src: []byte("{")},
		{Path: "bad/pyproject.toml", Src: []byte("a = 1\na = 2\n")},
		{Path: "dyn/pyproject.toml", Src: []byte("[project]\ndynamic = [\"dependencies\"]\n")},
		{Path: "env/pyproject.toml", Src: []byte(`[tool.hatch.envs.default]
dependencies = ["a"]
extra-dependencies = ["b"]

[tool.rye]
dev-dependencies = ["c"]
`)},
	}
	got := []string{}
	for _, e := range InventoryWithPackages(files) {
		line := fmt.Sprintf("%s:%d %s %s %s %s %s", e.Source.Path, e.Source.Line, e.Kind, e.Reference, e.Group, e.PinClass, e.Reason)
		if strings.Contains(fmt.Sprintf("%+v", e), "secret") {
			t.Errorf("value in output: %s", line)
		}
		got = append(got, line)
	}
	want := []string{
		"bad/go.mod:1 go-module   unknown parse-error",
		"bad/package.json:1 npm-package   unknown parse-error",
		"bad/pyproject.toml:1 python-package   unknown parse-error",
		"dyn/pyproject.toml:2 python-package  project.dependencies unknown dynamic",
		"env/pyproject.toml:2 python-package  tool.hatch.envs.default.dependencies unknown unread-form",
		"env/pyproject.toml:3 python-package  tool.hatch.envs.default.extra-dependencies unknown unread-form",
		"env/pyproject.toml:6 python-package  tool.rye.dev-dependencies unknown unread-form",
		"go.mod:6 go-module example.test/a direct tag ",
		"go.mod:7 go-module example.test/b indirect commit ",
		"go.mod:10 go-module example.test/c direct unknown ",
		"py/pyproject.toml:2 python-package build-tool build-system.requires unpinned ",
		"py/pyproject.toml:6 python-package alpha project.dependencies constraint ",
		"py/pyproject.toml:7 python-package beta project.dependencies tag ",
		"py/pyproject.toml:8 python-package gamma project.dependencies commit ",
		"py/pyproject.toml:9 python-package  project.dependencies unknown invalid-name",
		"py/pyproject.toml:13 python-package delta project.optional-dependencies.cli unpinned ",
		"py/pyproject.toml:16 python-package epsilon dependency-groups.dev constraint ",
		"py/pyproject.toml:20 python-package zeta tool.poetry.dependencies constraint ",
		"py/pyproject.toml:21 python-package eta tool.poetry.dependencies branch ",
		"py/pyproject.toml:24 python-package theta tool.poetry.group.lint.dependencies tag ",
		"py/pyproject.toml:26 python-package iota tool.poetry.dependencies unpinned ",
		"web/package.json:4 npm-package left dependencies tag ",
		"web/package.json:5 npm-package @scope/right dependencies constraint ",
		"web/package.json:7 npm-package dev devDependencies unknown ",
		"web/package.json:8 npm-package peer peerDependencies unpinned ",
		"web/package.json:9 npm-package opt optionalDependencies commit ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(Inventory(files)) != 0 {
		t.Error("Inventory lists packages")
	}
}
