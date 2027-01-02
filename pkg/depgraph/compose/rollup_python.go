package compose

import (
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	rollupPythonProject = "python-project"
	rollupPyManifest    = "pyproject.toml"
	rollupPyEnvironment = "pyvenv.cfg"
)

type pythonProject struct{ name, reason string }

var (
	projectNameFormat = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9_.-]*[a-zA-Z0-9])?$`)
	projectSeparators = regexp.MustCompile(`[-_.]+`)
)

// The Python project name is static metadata, never an import path.
// Read the exact TOML keys. Other casing and setup.py cannot name a project.
func readPythonProject(repo *os.Root, name string) pythonProject {
	src, err := readFile(repo, name, lang.DefaultMaxFileBytes)
	if err != nil {
		return pythonProject{reason: "unreadable-pyproject"}
	}
	var manifest map[string]any
	if toml.Unmarshal(src, &manifest) != nil {
		return pythonProject{reason: "invalid-pyproject"}
	}
	project, _ := manifest["project"].(map[string]any)
	raw, ok := project["name"]
	if !ok {
		return pythonProject{reason: "no-project-name"}
	}
	text, _ := raw.(string)
	if !projectNameFormat.MatchString(text) {
		return pythonProject{reason: "invalid-project-name"}
	}
	return pythonProject{name: projectSeparators.ReplaceAllString(strings.ToLower(text), "-")}
}

// The closest marker wins, including a marker we could not read. Never
// collapse different directories just because their normalized names agree.
func (t *rollupTree) pythonProjects() {
	roots := map[string]pythonProject{}
	counts := map[string]int{}
	for dir, m := range t.inv.Python {
		roots[dir] = m
		if m.name != "" {
			counts[m.name]++
		}
	}
	for _, name := range t.inv.Files {
		if path.Base(name) == rollupPyEnvironment {
			roots[path.Dir(name)] = pythonProject{reason: "python-environment"}
		}
	}
	truncated := false
	for _, s := range t.inv.Skipped {
		if s.Reason == "entry-limit" {
			truncated = true
		}
		switch path.Base(s.Path) {
		case rollupPyManifest:
			roots[path.Dir(s.Path)] = pythonProject{reason: "unreadable-pyproject"}
		case rollupPyEnvironment:
			roots[path.Dir(s.Path)] = pythonProject{reason: "python-environment"}
		}
	}
	locate := func(dir string) (string, pythonProject) {
		if truncated {
			return "", pythonProject{reason: "entry-limit"}
		}
		for {
			if m, ok := roots[dir]; ok {
				if m.name != "" && counts[m.name] > 1 {
					return dir, pythonProject{reason: "duplicate-project-name"}
				}
				return dir, m
			}
			if dir == "." {
				return "", pythonProject{reason: "no-python-project"}
			}
			dir = path.Dir(dir)
		}
	}
	for _, name := range t.inv.Files {
		if !strings.HasSuffix(name, ".py") {
			continue
		}
		dir, m := locate(path.Dir(name))
		id := rollupPythonProject + ":" + m.name
		if m.reason != "" {
			id = rollupFile + ":" + name
			t.units[id] = &RollupUnit{ID: id, Kind: rollupFile, Key: name, Reason: m.reason, Incomplete: []RollupCause{{Code: m.reason, Path: name}}}
		} else if t.units[id] == nil {
			t.units[id] = &RollupUnit{ID: id, Kind: rollupPythonProject, Key: m.name, Dir: dir}
		}
		t.units[id].Members = append(t.units[id].Members, name)
		t.unitOf[name] = id
	}
	for _, s := range t.inv.Skipped {
		if s.Reason == "file-limit" || !s.Subtree && !strings.HasSuffix(s.Path, ".py") {
			continue
		}
		_, m := locate(path.Dir(s.Path))
		if m.name != "" {
			t.cause(rollupPythonProject+":"+m.name, RollupCause{Code: rollupSkippedMember, Path: s.Path})
		}
	}
}

func isPythonUnit(u RollupUnit) bool {
	return u.Kind == rollupPythonProject || u.Kind == rollupFile && u.Reason != rollupNotGoSource && strings.HasSuffix(u.Key, ".py")
}
