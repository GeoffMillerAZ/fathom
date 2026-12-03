package deps

import (
	"bytes"
	"context"
	"encoding/xml"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
)

// Bounds on the whole-tree walk one read call makes: entries visited and
// Java bytes parsed. Past either, every Java read is a read-limit unknown.
const (
	javaMaxEntries   = 200_000
	javaMaxTreeBytes = 256 << 20
	javaMaxParents   = 16
)

// javaTree is the per-call declaration index (E1) and root set (D3). It
// reads every regular file under the view's root through repositoryFS and
// never follows a symlink: a symlink it meets is a gap for the whole tree.
type javaTree struct {
	once  sync.Once
	limit bool
	// gapAll: some declaration may be unread anywhere (an unreadable
	// directory or file, a symlink, a parse gap of unknown package, or a source of
	// another JVM language, whose types Java sees). gapPackages:
	// packages with a file whose parse failed.
	gapAll      bool
	gapPackages map[string]bool
	keys        map[string][]string            // package.Type -> declaring files
	packages    map[string]bool                // declared packages
	byPackage   map[string]map[string][]string // package -> type name -> files
	roots       map[string][]string            // module directory -> admitted roots ("" entries: none)
	buildDirs   map[string]string              // directory -> build system ("maven", "other")
}

func (r repositoryFS) javaTree(ctx context.Context) *javaTree {
	t := r.java
	if t == nil {
		t = &javaTree{}
	}
	t.once.Do(func() { t.build(ctx, r) })
	return t
}

func (t *javaTree) build(ctx context.Context, repo repositoryFS) {
	t.keys = map[string][]string{}
	t.packages = map[string]bool{}
	t.byPackage = map[string]map[string][]string{}
	t.roots = map[string][]string{}
	t.buildDirs = map[string]string{}
	t.gapPackages = map[string]bool{}
	var javaFiles []string
	entries := 0
	err := fs.WalkDir(repo.view, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			// A directory the walk cannot list may hold any declaration.
			t.gapAll = true
			return fs.SkipDir
		}
		if entries++; entries > javaMaxEntries || ctx.Err() != nil {
			t.limit = true
			return fs.SkipAll
		}
		if d.IsDir() {
			if d.Name() == ".git" && name != "." {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			// The compiler follows a link and the walk never does, so a
			// link (to a file or a directory) may hide any declaration.
			t.gapAll = true
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		base := path.Base(name)
		switch {
		case strings.HasSuffix(base, ".java"):
			javaFiles = append(javaFiles, name)
		case strings.HasSuffix(base, ".kt") || strings.HasSuffix(base, ".kts") ||
			strings.HasSuffix(base, ".groovy") || strings.HasSuffix(base, ".scala") ||
			strings.HasSuffix(base, ".aj") || strings.HasSuffix(base, ".clj") ||
			strings.HasSuffix(base, ".cljc") || strings.HasSuffix(base, ".gvy") ||
			strings.HasSuffix(base, ".gy") || strings.HasSuffix(base, ".gsh") ||
			strings.HasSuffix(base, ".sc"):
			t.gapAll = true
		}
		switch base {
		case "pom.xml":
			if t.buildDirs[path.Dir(name)] == "" {
				t.buildDirs[path.Dir(name)] = "maven"
			}
		case "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", "build.xml",
			"BUILD", "BUILD.bazel", "build.sbt", "project.clj":
			t.buildDirs[path.Dir(name)] = "other"
		}
		return nil
	})
	if err != nil || t.limit {
		t.limit = true
		return
	}
	total := 0
	for _, name := range javaFiles {
		src, code := readSource(repo, name)
		total += len(src)
		if code == UnknownReadLimit || total > javaMaxTreeBytes {
			t.limit = true
			return
		}
		if code != "" {
			t.gapAll = true
			continue
		}
		if bytes.Contains(src, []byte(`\u`)) {
			// Read the file as the compiler does (JLS 3.3).
			var ok bool
			if src, ok = javaUnescape(src); !ok {
				t.gapAll = true
				continue
			}
		}
		declared, err := javaDeclarations(ctx, src)
		if err != nil {
			t.gapAll = true
			continue
		}
		if declared.parseError > 0 {
			if declared.pkgEnd > 0 && declared.pkgEnd <= declared.errorAt {
				t.gapPackages[declared.pkg] = true
			} else {
				t.gapAll = true
			}
		}
		if ctx.Err() != nil {
			t.limit = true
			return
		}
		if declared.module > 0 {
			continue
		}
		t.packages[declared.pkg] = true
		for i := strings.IndexByte(declared.pkg, '.'); i > 0; i = javaNextDot(declared.pkg, i) {
			// A package's ancestors are package names too (JLS 7.1).
			t.packages[declared.pkg[:i]] = true
		}
		types := t.byPackage[declared.pkg]
		if types == nil {
			types = map[string][]string{}
			t.byPackage[declared.pkg] = types
		}
		for _, typ := range declared.types {
			key := typ
			if declared.pkg != "" {
				key = declared.pkg + "." + typ
			}
			t.keys[key] = append(t.keys[key], name)
			types[typ] = append(types[typ], name)
		}
	}
	for dir, system := range t.buildDirs {
		if system == "maven" {
			t.roots[dir] = javaMavenRoots(repo, dir)
		}
	}
}

func javaNextDot(s string, i int) int {
	if j := strings.IndexByte(s[i+1:], '.'); j >= 0 {
		return i + 1 + j
	}
	return -1
}

// typesIn lists the type names other files declare in pkg.
func (t *javaTree) typesIn(pkg, self string) map[string]bool {
	out := map[string]bool{}
	for name, files := range t.byPackage[pkg] {
		if slices.ContainsFunc(files, func(f string) bool { return f != self }) {
			out[name] = true
		}
	}
	return out
}

// inRoot reports whether file lies under an admitted root of the module
// whose build file is its nearest ancestor.
func (t *javaTree) inRoot(file string) bool {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if system := t.buildDirs[dir]; system != "" {
			if system != "maven" {
				return false
			}
			for _, root := range t.roots[dir] {
				prefix := path.Join(dir, root) + "/"
				if dir == "." {
					prefix = root + "/"
				}
				if strings.HasPrefix(file, prefix) {
					return true
				}
			}
			return false
		}
		if dir == "." {
			return false
		}
	}
}

// outsideReadRoots reports whether file's nearest build file is a Maven
// module whose roots D3 reads and file lies outside them (LX-65 cut 1).
func (t *javaTree) outsideReadRoots(file string) bool {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if system := t.buildDirs[dir]; system != "" {
			return system == "maven" && t.roots[dir] != nil && !t.inRoot(file)
		}
		if dir == "." {
			return false
		}
	}
}

type javaXML struct {
	XMLName  xml.Name
	Children []javaXML `xml:",any"`
	Text     string    `xml:",chardata"`
}

func (n *javaXML) child(name string) *javaXML {
	for i := range n.Children {
		if n.Children[i].XMLName.Local == name {
			return &n.Children[i]
		}
	}
	return nil
}

func (n *javaXML) has(names map[string]bool) bool {
	for i := range n.Children {
		if names[n.Children[i].XMLName.Local] || n.Children[i].has(names) {
			return true
		}
	}
	return false
}

func (n *javaXML) text(name string) (string, bool) {
	if c := n.child(name); c != nil {
		return strings.TrimSpace(c.Text), true
	}
	return "", false
}

// Core plugins whose configuration cannot add a compile source root once
// the compiler's root and argument parameters are refused.
var javaMavenPlugins = map[string]bool{
	"maven-clean-plugin": true, "maven-compiler-plugin": true, "maven-deploy-plugin": true,
	"maven-enforcer-plugin": true, "maven-failsafe-plugin": true, "maven-gpg-plugin": true,
	"maven-install-plugin": true, "maven-jar-plugin": true, "maven-javadoc-plugin": true,
	"maven-release-plugin": true, "maven-resources-plugin": true, "maven-site-plugin": true,
	"maven-source-plugin": true, "maven-surefire-plugin": true,
}

// Elements that can move or add source roots, or switch build content.
var javaMavenRefused = map[string]bool{
	"profiles": true, "extensions": true, "compileSourceRoots": true, "compilerArgs": true,
	"compilerArgument": true, "compilerArguments": true, "generatedSourcesDirectory": true,
	"testCompileSourceRoots": true,
}

// Compiler settings that change which files of a root compile.
var javaCompilerRefused = map[string]bool{
	"excludes": true, "testExcludes": true, "includes": true, "testIncludes": true,
}

func javaMavenAdmits(n *javaXML) bool {
	if javaMavenRefused[n.XMLName.Local] {
		return false
	}
	if n.XMLName.Local == "plugin" {
		group, ok := n.text("groupId")
		artifact, _ := n.text("artifactId")
		if (ok && group != "org.apache.maven.plugins") || !javaMavenPlugins[artifact] {
			return false
		}
		if artifact == "maven-compiler-plugin" && n.has(javaCompilerRefused) {
			return false
		}
	}
	for i := range n.Children {
		if !javaMavenAdmits(&n.Children[i]) {
			return false
		}
	}
	return true
}

func javaReadPOM(repo repositoryFS, name string) *javaXML {
	src, code := readSource(repo, name)
	if code != "" {
		return nil
	}
	var root javaXML
	decoder := xml.NewDecoder(bytes.NewReader(src))
	decoder.Strict = true
	if decoder.Decode(&root) != nil || root.XMLName.Local != "project" {
		return nil
	}
	return &root
}

// javaMavenRoots returns the module's main and test roots, relative to dir,
// or nil when any POM on its parent chain is untracked or customized.
func javaMavenRoots(repo repositoryFS, dir string) []string {
	main, test := "", ""
	seen := map[string]bool{}
	file := path.Join(dir, "pom.xml")
	for depth := 0; ; depth++ {
		if depth > javaMaxParents || seen[file] {
			return nil
		}
		seen[file] = true
		pom := javaReadPOM(repo, file)
		if pom == nil || !javaMavenAdmits(pom) {
			return nil
		}
		if depth == 0 {
			if packaging, ok := pom.text("packaging"); ok && packaging != "jar" {
				return nil
			}
		}
		if build := pom.child("build"); build != nil {
			if v, ok := build.text("sourceDirectory"); ok && main == "" {
				if main = javaRootLiteral(v); main == "" {
					return nil
				}
			}
			if v, ok := build.text("testSourceDirectory"); ok && test == "" {
				if test = javaRootLiteral(v); test == "" {
					return nil
				}
			}
		}
		parent := pom.child("parent")
		if parent == nil {
			break
		}
		group, _ := parent.text("groupId")
		artifact, _ := parent.text("artifactId")
		version, _ := parent.text("version")
		relative, ok := parent.text("relativePath")
		if !ok {
			relative = "../pom.xml"
		}
		if relative == "" || strings.Contains(relative, "$") || strings.HasPrefix(relative, "/") {
			return nil
		}
		next := path.Join(path.Dir(file), relative)
		if !strings.HasSuffix(next, ".xml") {
			next = path.Join(next, "pom.xml")
		}
		if next == ".." || strings.HasPrefix(next, "../") || !validPath(next) {
			return nil
		}
		target := javaReadPOM(repo, next)
		if target == nil {
			return nil
		}
		tg, ok := target.text("groupId")
		if !ok {
			if p := target.child("parent"); p != nil {
				tg, _ = p.text("groupId")
			}
		}
		ta, _ := target.text("artifactId")
		tv, ok := target.text("version")
		if !ok {
			if p := target.child("parent"); p != nil {
				tv, _ = p.text("version")
			}
		}
		if tg != group || ta != artifact || tv != version || group == "" || artifact == "" {
			return nil
		}
		file = next
	}
	if main == "" {
		main = "src/main/java"
	}
	if test == "" {
		test = "src/test/java"
	}
	return []string{main, test}
}

// javaRootLiteral admits a plain relative path with no property reference.
func javaRootLiteral(v string) string {
	v = strings.TrimSuffix(v, "/")
	if strings.ContainsAny(v, "$\\") || !validPath(v) {
		return ""
	}
	return v
}
