package main

import (
	"os"
	"path/filepath"
)

// refuseLinkOut is the error of a path written inside the root that a link takes out of it, or that does not
// stat there. A path written outside the root, absolute or through "..", is read as given.
func refuseLinkOut(rootAbs, readPath string) error {
	rel, err := filepath.Rel(rootAbs, readPath)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	root, err := os.OpenRoot(rootAbs)
	if err != nil {
		return err
	}
	defer root.Close()
	// The stat follows links and refuses one that leaves the root.
	_, err = root.Stat(rel)
	return err
}
