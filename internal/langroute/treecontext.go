package langroute

import (
	"path"
	"strings"
)

// treeMarkerNames are the files whose presence on a path's ancestor
// directories BuildSiblingIndex turns into a classification fact: a Helm chart
// root, a Timoni module root, a CUE module root and an Ansible role root. The
// index fields that feed no classification (the Dockerfile cross-reference
// maps) have no marker here, and TestTreeMarkersCoverTheClassifyingIndex fails
// when the index gains a field that is in neither set.
var treeMarkerNames = []string{
	"Chart.yaml", "timoni.cue", "cue.mod/module.cue", "tasks/main.yml", "tasks/main.yaml",
}

// TreeMarkers is the sibling list that saturates the classification index for
// relPath: every marker file in every ancestor directory of relPath, the
// repository root included. A caller reads a file with no siblings and again
// with this list; where the two readings differ, the file's classification
// depends on the tree around it and the file alone does not decide it.
func TreeMarkers(relPath string) []string {
	slash := path.Clean(strings.ReplaceAll(relPath, `\`, "/"))
	var markers []string
	for dir := path.Dir(slash); ; dir = path.Dir(dir) {
		for _, name := range treeMarkerNames {
			markers = append(markers, path.Join(dir, name))
		}
		if dir == "." || dir == "/" {
			return markers
		}
	}
}
