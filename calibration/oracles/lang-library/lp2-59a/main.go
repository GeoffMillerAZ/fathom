// Command lp259a grades the config key checks of `fathom-lang links` against
// native readers: the objects `kustomize build` renders, or the k8s.io/api
// decoder where no kustomization reaches a file. It prints positions and key
// names, never a value. It runs no plugin. A render fetches remote bases with
// git, as `kustomize build` does.
//
//	lp259a native DIR                 the native answers, as JSON
//	lp259a grade FATHOM_LANG DIR...   the bar over pinned projects
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/kustomize/api/krusty"
	ktypes "sigs.k8s.io/kustomize/api/types"
	"sigs.k8s.io/kustomize/kyaml/filesys"
)

// ref is one key reference of a source file, or of a rendered object.
type ref struct {
	Path                string
	Line, keyLine       int
	keyColumn           int
	podKind, podName    string
	namespace           string
	Kind, Name, Key     string
	answer              string
	generated, rendered bool
}

func (r ref) subject() string {
	if r.Kind == "Secret" {
		return "secret-key"
	}
	return "configmap-key"
}

func (r ref) at() string {
	return fmt.Sprintf("%s:%d %s %s", r.Path, r.Line, r.subject(), r.Key)
}

type object struct {
	path, kind, name, namespace string
	keys                        map[string]bool
}

func decode(doc []byte) (runtime.Object, bool) {
	out, _, err := scheme.Codecs.UniversalDeserializer().Decode(doc, nil, nil)
	return out, err == nil
}

func podSpec(o runtime.Object) (kind, name, namespace string, spec *corev1.PodSpec) {
	switch v := o.(type) {
	case *corev1.Pod:
		return "Pod", v.Name, v.Namespace, &v.Spec
	case *corev1.PodTemplate:
		return "PodTemplate", v.Name, v.Namespace, &v.Template.Spec
	case *corev1.ReplicationController:
		if v.Spec.Template != nil {
			return "ReplicationController", v.Name, v.Namespace, &v.Spec.Template.Spec
		}
	case *appsv1.Deployment:
		return "Deployment", v.Name, v.Namespace, &v.Spec.Template.Spec
	case *appsv1.StatefulSet:
		return "StatefulSet", v.Name, v.Namespace, &v.Spec.Template.Spec
	case *appsv1.DaemonSet:
		return "DaemonSet", v.Name, v.Namespace, &v.Spec.Template.Spec
	case *appsv1.ReplicaSet:
		return "ReplicaSet", v.Name, v.Namespace, &v.Spec.Template.Spec
	case *batchv1.Job:
		return "Job", v.Name, v.Namespace, &v.Spec.Template.Spec
	case *batchv1.CronJob:
		return "CronJob", v.Name, v.Namespace, &v.Spec.JobTemplate.Spec.Template.Spec
	}
	return "", "", "", nil
}

// podRefs lists the key references the decoder reads in one pod spec.
func podRefs(spec *corev1.PodSpec) []ref {
	var out []ref
	add := func(kind, name, key string) { out = append(out, ref{Kind: kind, Name: name, Key: key}) }
	for _, list := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
		for _, c := range list {
			for _, env := range c.Env {
				if from := env.ValueFrom; from != nil {
					if s := from.ConfigMapKeyRef; s != nil {
						add("ConfigMap", s.Name, s.Key)
					}
					if s := from.SecretKeyRef; s != nil {
						add("Secret", s.Name, s.Key)
					}
				}
			}
		}
	}
	for _, v := range spec.Volumes {
		if s := v.ConfigMap; s != nil {
			for _, item := range s.Items {
				add("ConfigMap", s.Name, item.Key)
			}
		}
		if s := v.Secret; s != nil {
			for _, item := range s.Items {
				add("Secret", s.SecretName, item.Key)
			}
		}
		if v.Projected == nil {
			continue
		}
		for _, source := range v.Projected.Sources {
			if s := source.ConfigMap; s != nil {
				for _, item := range s.Items {
					add("ConfigMap", s.Name, item.Key)
				}
			}
			if s := source.Secret; s != nil {
				for _, item := range s.Items {
					add("Secret", s.Name, item.Key)
				}
			}
		}
	}
	return out
}

func declared(o runtime.Object) (object, bool) {
	out := object{keys: map[string]bool{}}
	switch v := o.(type) {
	case *corev1.ConfigMap:
		out.kind, out.name, out.namespace = "ConfigMap", v.Name, v.Namespace
		for key := range v.Data {
			out.keys[key] = true
		}
		for key := range v.BinaryData {
			out.keys[key] = true
		}
	case *corev1.Secret:
		out.kind, out.name, out.namespace = "Secret", v.Name, v.Namespace
		for key := range v.Data {
			out.keys[key] = true
		}
		for key := range v.StringData {
			out.keys[key] = true
		}
	default:
		return out, false
	}
	return out, true
}

func child(n *yaml.Node, key string) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := len(n.Content) - 2; i >= 0; i -= 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// positions gives each decoded reference the lines of its name and key, by
// walking the node tree for a mapping that holds both.
func positions(root *yaml.Node, refs []ref) []ref {
	type site struct{ name, key *yaml.Node }
	found := map[string][]site{}
	add := func(kind string, name, key *yaml.Node) {
		if name != nil && key != nil {
			id := kind + "\x00" + name.Value + "\x00" + key.Value
			found[id] = append(found[id], site{name, key})
		}
	}
	var walk func(*yaml.Node, int)
	walk = func(n *yaml.Node, depth int) {
		if n == nil || depth > 40 {
			return
		}
		if s := child(n, "configMapKeyRef"); s != nil {
			add("ConfigMap", child(s, "name"), child(s, "key"))
		}
		if s := child(n, "secretKeyRef"); s != nil {
			add("Secret", child(s, "name"), child(s, "key"))
		}
		for _, v := range []struct{ field, name, kind string }{
			{"configMap", "name", "ConfigMap"}, {"secret", "secretName", "Secret"}, {"secret", "name", "Secret"},
		} {
			if s := child(n, v.field); s != nil {
				if items := child(s, "items"); items != nil {
					for _, item := range items.Content {
						add(v.kind, child(s, v.name), child(item, "key"))
					}
				}
			}
		}
		for _, c := range n.Content {
			walk(c, depth+1)
		}
		if n.Kind == yaml.AliasNode {
			walk(n.Alias, depth+1)
		}
	}
	walk(root, 0)
	var out []ref
	used := map[string]int{}
	for _, r := range refs {
		id := r.Kind + "\x00" + r.Name + "\x00" + r.Key
		sites := found[id]
		if len(sites) == 0 {
			continue
		}
		at := sites[min(used[id], len(sites)-1)]
		used[id]++
		r.Line, r.keyLine, r.keyColumn = at.name.Line, at.key.Line, at.key.Column
		out = append(out, r)
	}
	return out
}

type tree struct {
	root    string
	refs    []ref
	objects []object
	pods    map[string][]string // kind/name to source files
	members map[string]map[string]bool
}

var hashSuffix = regexp.MustCompile(`-[bcdfghkmt2456789]{10}$`)

func isKustomization(name string) bool {
	base := path.Base(name)
	return base == "kustomization.yaml" || base == "kustomization.yml" || base == "Kustomization"
}

func load(root string) (tree, error) {
	t := tree{root: root, pods: map[string][]string{}, members: map[string]map[string]bool{}}
	children := map[string][]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			if d != nil && d.Name() == ".git" {
				return fs.SkipDir
			}
			return err
		}
		if ext := path.Ext(name); ext != ".yaml" && ext != ".yml" && ext != ".json" && !isKustomization(name) {
			return nil
		}
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if isKustomization(name) {
			children[name] = t.children(name, src)
			return nil
		}
		decoder := yaml.NewDecoder(bytes.NewReader(src))
		for {
			var node yaml.Node
			if err := decoder.Decode(&node); err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return nil // a template or another format
			}
			if len(node.Content) == 0 {
				continue
			}
			var value any
			if node.Decode(&value) != nil {
				continue
			}
			raw, err := json.Marshal(value)
			if err != nil {
				continue
			}
			o, ok := decode(raw)
			if !ok {
				continue
			}
			if declaration, ok := declared(o); ok {
				declaration.path = name
				t.objects = append(t.objects, declaration)
				continue
			}
			kind, pod, namespace, spec := podSpec(o)
			if spec == nil {
				continue
			}
			t.pods[kind+"/"+pod] = append(t.pods[kind+"/"+pod], name)
			// Line numbers of a node decoded from a stream count from the file.
			for _, r := range positions(node.Content[0], podRefs(spec)) {
				r.Path, r.podKind, r.podName, r.namespace = name, kind, pod, namespace
				t.refs = append(t.refs, r)
			}
		}
	})
	for k := range children {
		seen := map[string]bool{}
		var visit func(string)
		visit = func(member string) {
			if seen[member] {
				return
			}
			seen[member] = true
			for _, next := range children[member] {
				visit(next)
			}
		}
		visit(k)
		t.members[k] = seen
	}
	return t, err
}

// children lists the files a kustomization names, as the kustomize types read it.
func (t tree) children(name string, src []byte) []string {
	var k ktypes.Kustomization
	if k.Unmarshal(src) != nil {
		return nil
	}
	k.FixKustomization()
	names := append(append([]string{}, k.Resources...), k.Components...)
	for _, p := range k.Patches {
		names = append(names, p.Path)
	}
	for _, p := range k.PatchesStrategicMerge { //nolint:staticcheck // pinned projects still write it
		names = append(names, string(p))
	}
	var out []string
	for _, n := range names {
		if n == "" || strings.Contains(n, "://") {
			continue
		}
		target := path.Join(path.Dir(name), n)
		info, err := os.Stat(filepath.Join(t.root, target))
		if err != nil {
			continue
		}
		if !info.IsDir() {
			out = append(out, target)
			continue
		}
		for _, base := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
			if _, err := os.Stat(filepath.Join(t.root, target, base)); err == nil {
				out = append(out, path.Join(target, base))
			}
		}
	}
	return out
}

// render builds one kustomization and answers each reference of its pods.
func (t tree) render(kustomization string) (answers map[string][]ref, ok bool) {
	options := krusty.MakeDefaultOptions()
	options.LoadRestrictions = ktypes.LoadRestrictionsNone
	defer func() {
		if recover() != nil {
			answers, ok = nil, false
		}
	}()
	resources, err := krusty.MakeKustomizer(options).Run(filesys.MakeFsOnDisk(), filepath.Join(t.root, path.Dir(kustomization)))
	if err != nil {
		if os.Getenv("DBG") != "" {
			fmt.Fprintln(os.Stderr, kustomization, err)
		}
		return nil, false
	}
	type built struct {
		object
		original  string
		generated bool
	}
	objects := map[string]built{}
	var pods []ref
	for _, r := range resources.Resources() {
		raw, err := r.MarshalJSON()
		if err != nil {
			continue
		}
		o, ok := decode(raw)
		if !ok {
			continue
		}
		original := r.OrgId().Name
		if d, ok := declared(o); ok {
			// A generated name carries a hash suffix the written one lacks.
			// An object no source file writes came from a generator.
			written := func(name string) bool {
				return slices.ContainsFunc(t.objects, func(o object) bool { return o.kind == d.kind && o.name == name })
			}
			generated := !written(original)
			if generated {
				// A generated name carries a content hash the written one lacks.
				original = hashSuffix.ReplaceAllString(original, "")
			}
			objects[d.kind+"\x00"+d.namespace+"\x00"+d.name] = built{d, original, generated}
			continue
		}
		kind, _, namespace, spec := podSpec(o)
		if spec == nil {
			continue
		}
		if _, written := t.pods[kind+"/"+original]; !written {
			// A configuration's name reference may add a hash to a workload.
			original = hashSuffix.ReplaceAllString(original, "")
		}
		for _, x := range podRefs(spec) {
			x.podKind, x.podName, x.namespace = kind, original, namespace
			pods = append(pods, x)
		}
	}
	answers = map[string][]ref{}
	for _, x := range pods {
		target, found := objects[x.Kind+"\x00"+x.namespace+"\x00"+x.Name]
		written := x.Name
		if found {
			written = target.original
			x.answer = "undeclared"
			if target.keys[x.Key] {
				x.answer = "declared"
			}
			x.generated = target.generated
		}
		id := strings.Join([]string{x.podKind, x.podName, x.Kind, written, x.Key}, "\x00")
		answers[id] = append(answers[id], x)
	}
	return answers, true
}

// native answers every source reference. An answer is "" when no native reader
// gives one, or two renders disagree.
func (t tree) native() (refs []ref, rendered, refused int) {
	renders := map[string]map[string][]ref{}
	for _, k := range sortedKeys(t.members) {
		if answers, ok := t.render(k); ok {
			renders[k] = answers
			rendered++
		} else {
			refused++
		}
	}
	for _, r := range t.refs {
		var answers []string
		reached := false
		id := strings.Join([]string{r.podKind, r.podName, r.Kind, r.Name, r.Key}, "\x00")
		for k, members := range t.members {
			if !members[r.Path] {
				continue
			}
			reached = true
			for _, x := range renders[k][id] {
				if x.answer != "" {
					answers = append(answers, x.answer)
					r.generated = r.generated || x.generated
				}
			}
		}
		if !reached {
			for _, o := range t.objects {
				if o.kind == r.Kind && o.name == r.Name && o.namespace == r.namespace && (r.namespace != "" || o.path == r.Path) {
					answers = append(answers, map[bool]string{true: "declared", false: "undeclared"}[o.keys[r.Key]])
				}
			}
		}
		slices.Sort(answers)
		if answers = slices.Compact(answers); len(answers) == 1 {
			r.answer = answers[0]
		}
		r.rendered = reached
		refs = append(refs, r)
	}
	slices.SortFunc(refs, func(a, b ref) int { return cmp.Compare(a.at(), b.at()) })
	return refs, rendered, refused
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// checks runs fathom-lang and returns each key check's outcome by position.
func checks(binary, root string) (map[string]string, error) {
	cmd := exec.Command(binary, "links", "-root", root)
	cmd.Stderr = os.Stderr
	raw, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && len(raw) > 0) {
		return nil, err
	}
	var report struct {
		Links []struct {
			From   struct{ Path string } `json:"from"`
			Line   int
			Checks []struct{ Subject, Name, Outcome string }
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, link := range report.Links {
		for _, c := range link.Checks {
			if !strings.HasSuffix(c.Subject, "-key") {
				continue
			}
			at := fmt.Sprintf("%s:%d %s %s", link.From.Path, link.Line, c.Subject, c.Name)
			if previous, seen := out[at]; seen && previous != c.Outcome {
				c.Outcome = "unknown"
			}
			out[at] = c.Outcome
		}
	}
	return out, nil
}

func answerOf(outcome string) string {
	if outcome == "optional-undeclared" {
		return "undeclared"
	}
	return outcome
}

type counts struct {
	Rendered, Refused, Source, Native, Declared, Generator, Definite, Wrong int
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "native":
		t, err := load(args[1])
		if err != nil {
			return err
		}
		refs, _, _ := t.native()
		rows := []string{}
		for _, r := range refs {
			if r.answer != "" {
				rows = append(rows, r.at()+" "+r.answer)
			}
		}
		out := json.NewEncoder(os.Stdout)
		out.SetIndent("", "  ")
		return out.Encode(slices.Compact(rows))
	case len(args) >= 3 && args[0] == "grade":
		return grade(args[1], args[2:])
	}
	return errors.New("usage: lp259a native DIR | lp259a grade FATHOM_LANG DIR...")
}

func grade(binary string, roots []string) error {
	var total counts
	type mutation struct {
		root string
		ref  ref
	}
	var candidates [][]mutation
	for _, root := range roots {
		t, err := load(root)
		if err != nil {
			return err
		}
		got, err := checks(binary, root)
		if err != nil {
			return err
		}
		var c counts
		var refs []ref
		refs, c.Rendered, c.Refused = t.native()
		c.Source = len(refs)
		native := map[string]string{}
		var mutable []mutation
		for _, r := range refs {
			native[r.at()] = r.answer
			if r.answer == "" {
				continue
			}
			c.Native++
			if r.answer == "declared" {
				if r.generated {
					c.Generator++
				} else {
					c.Declared++
				}
			}
			if outcome := got[r.at()]; outcome != "" && outcome != "unknown" {
				c.Definite++
				if outcome == "declared" {
					mutable = append(mutable, mutation{root, r})
				}
			}
		}
		for _, at := range sortedKeys(got) {
			if outcome := got[at]; outcome != "unknown" && answerOf(outcome) != native[at] {
				c.Wrong++
				fmt.Printf("wrong: %s %s %s, native %q\n", filepath.Base(root), at, outcome, native[at])
			}
		}
		candidates = append(candidates, mutable)
		fmt.Printf("%s %+v\n", filepath.Base(root), c)
		total.Rendered, total.Refused = total.Rendered+c.Rendered, total.Refused+c.Refused
		total.Source, total.Native = total.Source+c.Source, total.Native+c.Native
		total.Declared, total.Generator = total.Declared+c.Declared, total.Generator+c.Generator
		total.Definite, total.Wrong = total.Definite+c.Definite, total.Wrong+c.Wrong
	}
	fmt.Printf("total %+v\n", total)

	// 100 renamed references, taken from the projects in turn and evenly
	// through each.
	var picked []mutation
	for n := 0; len(picked) < 100 && n < 100; n++ {
		for _, list := range candidates {
			if len(picked) == 100 || len(list) == 0 {
				continue
			}
			step := max(1, len(list)*len(candidates)/100)
			if n*step < len(list) {
				picked = append(picked, mutation{list[n*step].root, list[n*step].ref})
			}
		}
	}
	undeclared, stillDeclared := 0, 0
	for _, m := range picked {
		file := filepath.Join(m.root, m.ref.Path)
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		lines := strings.SplitAfter(string(src), "\n")
		line := lines[m.ref.keyLine-1]
		at := strings.Index(line[m.ref.keyColumn-1:], m.ref.Key)
		if at < 0 {
			return fmt.Errorf("no key at %s:%d", m.ref.Path, m.ref.keyLine)
		}
		end := m.ref.keyColumn - 1 + at + len(m.ref.Key)
		lines[m.ref.keyLine-1] = line[:end] + "-renamed" + line[end:]
		if err := os.WriteFile(file, []byte(strings.Join(lines, "")), 0o600); err != nil {
			return err
		}
		got, err := checks(binary, m.root)
		if restore := os.WriteFile(file, src, 0o600); err != nil || restore != nil {
			return errors.Join(err, restore)
		}
		switch got[m.ref.at()+"-renamed"] {
		case "declared":
			stillDeclared++
		case "undeclared", "optional-undeclared":
			undeclared++
		}
	}
	fmt.Printf("renamed %d, declared %d, undeclared %d\n", len(picked), stillDeclared, undeclared)
	return nil
}
