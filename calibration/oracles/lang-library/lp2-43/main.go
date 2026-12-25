// Command lp243 grades the match.* facts of the Kyverno and Gatekeeper packs
// against each engine's own matching (LP2-43). Gatekeeper's Matches is called
// in process. The Kyverno CLI applies a probe copy of each policy, whose body
// always denies, so a reported result is a matched object. README.md says how
// to run it.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/open-policy-agent/gatekeeper/v3/pkg/mutation/match"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/yaml"
)

var (
	lang    = flag.String("lang", "", "fathom-lang binary")
	cli     = flag.String("kyverno", "", "kyverno CLI binary")
	work    = flag.String("work", "", "folder for saved cases")
	out     = flag.String("record", "", "write each unit's objects and engine answer to this file")
	workers = 3
)

type object struct{ Group, Version, Kind, Namespace, Name string }

func (o object) id() string {
	return o.Group + "/" + o.Version + "/" + o.Kind + " " + o.Namespace + "/" + o.Name
}

func (o object) doc() map[string]any {
	api := o.Version
	if o.Group != "" {
		api = o.Group + "/" + o.Version
	}
	meta := map[string]any{"name": o.Name}
	if o.Namespace != "" {
		meta["namespace"] = o.Namespace
	}
	return map[string]any{"apiVersion": api, "kind": o.Kind, "metadata": meta}
}

type unit struct {
	Name  string // rule name, or "" for a policy or a constraint
	Facts map[string][]string
}

type policy struct {
	Engine, Path string
	Line         int
	Doc          map[string]any
	Units        []unit
}

var clusterScoped = map[string]bool{
	"APIService": true, "CSIDriver": true, "CSINode": true, "CertificateSigningRequest": true,
	"ClusterRole": true, "ClusterRoleBinding": true, "CustomResourceDefinition": true, "IngressClass": true,
	"MutatingWebhookConfiguration": true, "Namespace": true, "Node": true, "PersistentVolume": true,
	"PriorityClass": true, "RuntimeClass": true, "StorageClass": true, "ValidatingAdmissionPolicy": true,
	"ValidatingWebhookConfiguration": true, "VolumeAttachment": true,
}

var builtin = map[string][2]string{} // kind -> preferred group, version

var plurals = map[string]string{} // plural -> Kind

func plural(kind string) string {
	k := strings.ToLower(kind)
	switch {
	case k == "endpoints":
		return k
	case strings.HasSuffix(k, "s") || strings.HasSuffix(k, "x") || strings.HasSuffix(k, "ch"):
		return k + "es"
	case strings.HasSuffix(k, "y") && !strings.HasSuffix(k, "ay") && !strings.HasSuffix(k, "ey"):
		return k[:len(k)-1] + "ies"
	}
	return k + "s"
}

func init() {
	var all []string
	types := scheme.Scheme.AllKnownTypes()
	for gvk := range types {
		all = append(all, gvk.Group+"|"+gvk.Version+"|"+gvk.Kind)
	}
	// Stable versions sort before alpha and beta within a group.
	sort.Slice(all, func(i, j int) bool {
		a, b := strings.Split(all[i], "|"), strings.Split(all[j], "|")
		pre := func(v string) bool { return strings.Contains(v, "alpha") || strings.Contains(v, "beta") }
		if pre(a[1]) != pre(b[1]) {
			return pre(b[1])
		}
		if (a[0] == "extensions") != (b[0] == "extensions") {
			return b[0] == "extensions"
		}
		return all[i] < all[j]
	})
	for _, s := range all {
		p := strings.Split(s, "|")
		if _, ok := builtin[p[2]]; !ok && p[1] != "__internal" {
			builtin[p[2]] = [2]string{p[0], p[1]}
			plurals[plural(p[2])] = p[2]
		}
	}
}

var version = regexp.MustCompile(`^v\d+((alpha|beta)\d+)?$`)

// parseKind reads a written kind selector: gatekeeper's group/Kind, or
// Kyverno's [[group/]version/]Kind[/subresource].
func parseKind(engine, s string) (group, ver, kind, sub string) {
	p := strings.Split(s, "/")
	group, ver = "*", "*"
	if engine == "gatekeeper" {
		return p[0], ver, p[1], ""
	}
	upper := func(s string) bool { return s != "" && s[0] >= 'A' && s[0] <= 'Z' }
	switch {
	case len(p) == 1:
		kind = p[0]
	case len(p) == 2 && version.MatchString(p[0]):
		ver, kind = p[0], p[1]
	case len(p) == 2:
		kind, sub = p[0], p[1]
	case len(p) == 3 && upper(p[2]):
		group, ver, kind = p[0], p[1], p[2]
	case len(p) == 3:
		ver, kind, sub = p[0], p[1], p[2]
	default:
		group, ver, kind, sub = p[0], p[1], p[2], p[3]
	}
	// Kind.subresource is the older spelling: a kind name holds no dot.
	if k, s, ok := strings.Cut(kind, "."); ok {
		kind, sub = k, s
	}
	return group, ver, kind, sub
}

// predict reads the facts alone: does a CREATE of o match them?
func predict(engine string, f map[string][]string, o object) bool {
	in := func(key, v string) bool { return f[key] == nil || slices.Contains(f[key], v) }
	if f["match.kinds"] != nil && !slices.ContainsFunc(f["match.kinds"], func(s string) bool {
		g, v, k, sub := parseKind(engine, s)
		return sub == "" && k == o.Kind && (g == "*" || g == o.Group) && (v == "*" || v == o.Version)
	}) {
		return false
	}
	if !in("match.api_groups", o.Group) || !in("match.api_versions", o.Version) ||
		!in("match.resources", plural(o.Kind)) || !in("match.operations", "CREATE") || !in("match.names", o.Name) {
		return false
	}
	if s := f["match.scope"]; s != nil && (s[0] == "Namespaced") != (o.Namespace != "") {
		return false
	}
	ns := o.Namespace
	if o.Kind == "Namespace" && o.Group == "" {
		ns = o.Name
	}
	// Gatekeeper's namespaces leave other cluster-scoped objects alone.
	if engine == "gatekeeper" && ns == "" {
		return true
	}
	return in("match.namespaces", ns)
}

func run(name string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("%w: %s%.600s", err, stderr.String(), stdout.String())
	}
	return stdout.Bytes(), err
}

var split = regexp.MustCompile(`(?m)^---[ \t]*(#.*)?$`)

// collect reads every admission policy document under root once.
func collect(root string, seen map[[32]byte]bool) (ps []*policy, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != root && strings.HasPrefix(d.Name(), ".") {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() || !(strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")) {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		line := 1
		for _, part := range split.Split(string(src), -1) {
			at := line
			line += strings.Count(part, "\n")
			var doc map[string]any
			if yaml.Unmarshal([]byte(part), &doc) != nil || doc == nil {
				continue
			}
			u := unstructured.Unstructured{Object: doc}
			group, _, _ := strings.Cut(u.GetAPIVersion(), "/")
			p := &policy{Doc: doc, Line: at}
			switch {
			case group == "constraints.gatekeeper.sh":
				p.Engine = "gatekeeper"
			case (group == "kyverno.io" || group == "policies.kyverno.io") && strings.HasSuffix(u.GetKind(), "Policy"):
				p.Engine = "kyverno"
			default:
				continue
			}
			if sum := sha256.Sum256([]byte(part)); !seen[sum] {
				seen[sum] = true
				rel, _ := filepath.Rel(filepath.Dir(root), path)
				p.Path = filepath.ToSlash(rel)
				if err := p.extract(part); err != nil {
					return fmt.Errorf("%s: %w", p.Path, err)
				}
				ps = append(ps, p)
			}
		}
		return nil
	})
	return ps, err
}

func (p *policy) extract(src string) error {
	dir, err := os.MkdirTemp(*work, "x")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "p.yaml"), []byte(strings.TrimPrefix(src, "\n")), 0o600); err != nil {
		return err
	}
	b, err := run(*lang, "extract", "-root", dir, "p.yaml")
	if err != nil {
		return err
	}
	var res struct {
		Files []struct {
			Result struct {
				Symbols []struct{ Key, Name, Kind string }
				Facts   []struct{ Entity, Key, Value string }
			}
		}
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return err
	}
	spec, _ := p.Doc["spec"].(map[string]any)
	for _, f := range res.Files {
		for _, s := range f.Result.Symbols {
			u := unit{Facts: map[string][]string{}}
			switch {
			case s.Kind == "KyvernoRule":
				u.Name = s.Name
			case s.Kind == "KyvernoPolicy" && spec["rules"] == nil, s.Kind == "GatekeeperConstraint":
			default:
				continue
			}
			for _, x := range f.Result.Facts {
				if x.Entity == s.Key {
					u.Facts[x.Key] = append(u.Facts[x.Key], x.Value)
				}
			}
			p.Units = append(p.Units, u)
		}
	}
	return nil
}

// universe is every kind any policy names, in its usual group and in one no
// policy names, plus one kind never named, plus the groups and versions the
// graded policy itself writes, in two namespaces under two names with the
// namespaces and names its facts write added.
func universe(ps []*policy) func(*policy) []object {
	kinds := map[string]bool{}
	for _, p := range ps {
		for _, gvk := range written(p) {
			kinds[gvk[2]] = true
		}
	}
	return func(p *policy) []object {
		gvks := map[[3]string]bool{{"", "v1", "ZzzUnnamed"}: true}
		for k := range kinds {
			g, v := "", "v1"
			if b, ok := builtin[k]; ok {
				g, v = b[0], b[1]
			}
			gvks[[3]string{g, v, k}] = true
			gvks[[3]string{"other.example.io", "v1alpha9", k}] = true
		}
		for _, gvk := range written(p) {
			gvks[gvk] = true
		}
		ns, names := []string{"team-a", "team-b"}, []string{"one", "two"}
		for _, u := range p.Units {
			ns = append(ns, u.Facts["match.namespaces"]...)
			names = append(names, u.Facts["match.names"]...)
		}
		slices.Sort(ns)
		slices.Sort(names)
		ns, names = slices.Compact(ns), slices.Compact(names)
		var objs []object
		for k := range gvks {
			spaces := ns
			// The CLI reads an unknown kind with no namespace as in "default",
			// so only built-in groups hold cluster-scoped objects.
			if clusterScoped[k[2]] && k[0] == builtin[k[2]][0] {
				spaces = []string{""}
			}
			for _, s := range spaces {
				for _, n := range names {
					objs = append(objs, object{k[0], k[1], k[2], s, n})
				}
			}
		}
		slices.SortFunc(objs, func(a, b object) int { return strings.Compare(a.id(), b.id()) })
		return objs
	}
}

// written is the group, version and kind of each target p's facts write.
func written(p *policy) (gvks [][3]string) {
	add := func(group, ver, kind string) {
		b, ok := builtin[kind]
		if group == "*" {
			group = b[0]
		}
		if ver == "*" {
			ver = "v1"
			if ok && group == b[0] {
				ver = b[1]
			}
		}
		gvks = append(gvks, [3]string{group, ver, kind})
	}
	for _, u := range p.Units {
		for _, s := range u.Facts["match.kinds"] {
			g, v, k, _ := parseKind(p.Engine, s)
			add(g, v, k)
		}
		for _, r := range u.Facts["match.resources"] {
			r, _, _ = strings.Cut(r, "/")
			k := plurals[r]
			if k == "" {
				k = strings.ToUpper(r[:1]) + r[1:]
				if strings.HasSuffix(k, "ies") {
					k = strings.TrimSuffix(k, "ies") + "y"
				}
				k = strings.TrimSuffix(k, "s")
			}
			// Each written group and version once, paired along the longer
			// list rather than crossed.
			gs, vs := u.Facts["match.api_groups"], u.Facts["match.api_versions"]
			if gs == nil {
				gs = []string{"*"}
			}
			if vs == nil {
				vs = []string{"*"}
			}
			for i := range max(len(gs), len(vs)) {
				add(gs[min(i, len(gs)-1)], vs[min(i, len(vs)-1)], k)
			}
		}
	}
	return gvks
}

func gatekeeper(p *policy, objs []object) ([]string, error) {
	spec, _ := p.Doc["spec"].(map[string]any)
	b, err := json.Marshal(spec["match"])
	if err != nil {
		return nil, err
	}
	m := &match.Match{}
	if err := json.Unmarshal(b, m); err != nil {
		return nil, err
	}
	got := []string{}
	for _, o := range objs {
		target := &match.Matchable{Object: &unstructured.Unstructured{Object: o.doc()}, Source: "Original"}
		if o.Namespace != "" {
			target.Namespace = &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: o.Namespace}}
		}
		ok, err := match.Matches(m, target)
		if err != nil {
			return nil, err
		}
		if ok {
			got = append(got, o.id())
		}
	}
	return got, nil
}

// probe is p's matching with a body that denies every matched object. A
// cleanup policy and the other CEL kinds are probed as their validating
// counterpart, which matches with the same code.
func probe(p *policy, u unit) map[string]any {
	kind := p.Doc["kind"].(string)
	meta, _ := p.Doc["metadata"].(map[string]any)
	clean := map[string]any{"name": "probe"}
	if ns := meta["namespace"]; ns != nil {
		clean["namespace"] = ns
	}
	spec, _ := p.Doc["spec"].(map[string]any)
	deny := map[string]any{"message": "m", "deny": map[string]any{}}
	if u.Name != "" || spec["matchConstraints"] == nil {
		rule := map[string]any{"name": "probe", "validate": deny, "match": spec["match"]}
		if u.Name != "" {
			for _, r := range anyList(spec["rules"]) {
				if r, _ := r.(map[string]any); r["name"] == u.Name {
					rule["match"] = r["match"]
				}
			}
		}
		k := "ClusterPolicy"
		if kind == "Policy" || kind == "CleanupPolicy" {
			k = "Policy"
		}
		return map[string]any{"apiVersion": "kyverno.io/v1", "kind": k, "metadata": clean,
			"spec": map[string]any{"background": false, "rules": []any{rule}}}
	}
	k := "ValidatingPolicy"
	if strings.HasPrefix(kind, "Namespaced") {
		k = "Namespaced" + k
	}
	return map[string]any{"apiVersion": "policies.kyverno.io/v1", "kind": k, "metadata": clean,
		"spec": map[string]any{"validationActions": []any{"Deny"}, "matchConstraints": spec["matchConstraints"],
			"validations": []any{map[string]any{"expression": "false"}}}}
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// kyverno asks the CLI in batches: its fake cluster holds one object per
// resource, namespace and name, whatever the group.
func kyverno(p *policy, u unit, objs []object) ([]string, error) {
	var batches [][]object
	taken := map[string]int{}
	for _, o := range objs {
		k := plural(o.Kind) + " " + o.Namespace + "/" + o.Name
		i := taken[k]
		taken[k] = i + 1
		if i == len(batches) {
			batches = append(batches, nil)
		}
		batches[i] = append(batches[i], o)
	}
	got := []string{}
	for _, b := range batches {
		ids, err := apply(p, u, b)
		if err != nil {
			return nil, err
		}
		got = append(got, ids...)
	}
	slices.Sort(got)
	return slices.Compact(got), nil
}

func apply(p *policy, u unit, objs []object) ([]string, error) {
	dir, err := os.MkdirTemp(*work, "k")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	b, err := yaml.Marshal(probe(p, u))
	if err != nil {
		return nil, err
	}
	var res bytes.Buffer
	for _, o := range objs {
		d, _ := json.Marshal(o.doc())
		fmt.Fprintf(&res, "---\n%s\n", d)
	}
	pf, rf := filepath.Join(dir, "p.yaml"), filepath.Join(dir, "r.yaml")
	if err := os.WriteFile(pf, b, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(rf, res.Bytes(), 0o600); err != nil {
		return nil, err
	}
	// The CLI exits non-zero when a resource is denied: read the report.
	b, runErr := run(*cli, "apply", pf, "--resource", rf, "--policy-report", "--output-format", "json")
	// A report with no result prints nothing: the plain run then says whether
	// the policy loaded.
	if runErr == nil && bytes.IndexByte(b, '{') < 0 {
		b, err := run(*cli, "apply", pf, "--resource", rf)
		if err != nil || !applied.Match(b) {
			return nil, fmt.Errorf("no policy applied: %v %.300s", err, b)
		}
		return []string{}, nil
	}
	got := []string{}
	reports := 0
	// A namespaced policy prints one report a resource, each its own line.
	for _, line := range bytes.Split(b, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("{")) {
			continue
		}
		var report struct {
			Kind    string
			Results []struct {
				Result    string
				Resources []struct{ APIVersion, Kind, Namespace, Name string }
			}
		}
		if err := json.Unmarshal(line, &report); err != nil || report.Kind == "" {
			return nil, fmt.Errorf("unread report: %v %v", runErr, err)
		}
		reports++
		for _, r := range report.Results {
			if r.Result != "fail" {
				return nil, fmt.Errorf("result %q", r.Result)
			}
			for _, x := range r.Resources {
				group, ver, ok := strings.Cut(x.APIVersion, "/")
				if !ok {
					group, ver = "", x.APIVersion
				}
				got = append(got, object{group, ver, x.Kind, x.Namespace, x.Name}.id())
			}
		}
	}
	if reports == 0 {
		return nil, fmt.Errorf("no report: %v %.300s", runErr, b)
	}
	return got, nil
}

var applied = regexp.MustCompile(`Applying [1-9]\d* policy rule`)

type verdict struct {
	Policy, Engine, Unit string
	Computed             []string
	Error                string
	Missed, Extra        []string // engine only, facts only
	Matched              int
	Objects              []string `json:",omitempty"`
	Engines              []string `json:",omitempty"`
}

func grade(p *policy, u unit, objs []object) verdict {
	v := verdict{Policy: fmt.Sprintf("%s:%d", p.Path, p.Line), Engine: p.Engine, Unit: u.Name, Computed: u.Facts["match.computed"]}
	if v.Computed != nil {
		return v
	}
	var got []string
	var err error
	if p.Engine == "gatekeeper" {
		got, err = gatekeeper(p, objs)
	} else {
		got, err = kyverno(p, u, objs)
	}
	if err != nil {
		v.Error = strings.ReplaceAll(err.Error(), *work, "")
		return v
	}
	for _, id := range got {
		if !slices.ContainsFunc(objs, func(o object) bool { return o.id() == id }) {
			v.Error = "engine reports an object outside the universe: " + id
			return v
		}
	}
	v.Matched = len(got)
	for _, o := range objs {
		want, have := slices.Contains(got, o.id()), predict(p.Engine, u.Facts, o)
		if want && !have {
			v.Missed = append(v.Missed, o.id())
		}
		if have && !want {
			v.Extra = append(v.Extra, o.id())
		}
	}
	if *out != "" {
		for _, o := range objs {
			v.Objects = append(v.Objects, o.id())
		}
		v.Engines = got
	}
	return v
}

func main() {
	flag.Parse()
	seen := map[[32]byte]bool{}
	var ps []*policy
	for _, root := range flag.Args() {
		got, err := collect(filepath.Clean(root), seen)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		ps = append(ps, got...)
	}
	objects := universe(ps)
	type job struct {
		p *policy
		u unit
	}
	var jobs []job
	for _, p := range ps {
		for _, u := range p.Units {
			jobs = append(jobs, job{p, u})
		}
	}
	res := make([]verdict, len(jobs))
	var wg sync.WaitGroup
	next := make(chan int)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				j := jobs[i]
				objs := objects(j.p)
				key, _ := json.Marshal([]any{j.p.Doc, j.p.Path, j.p.Line, j.u, objs, *out != ""})
				file := filepath.Join(*work, fmt.Sprintf("case-%x.json", sha256.Sum256(key)))
				if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &res[i]) == nil {
					continue
				}
				res[i] = grade(j.p, j.u, objs)
				b, _ := json.Marshal(res[i])
				os.WriteFile(file, b, 0o600)
			}
		}()
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	wg.Wait()

	count := map[string]int{}
	for _, p := range ps {
		count[p.Engine+" documents"]++
		if len(p.Units) == 0 {
			count[p.Engine+" documents with no unit"]++
		}
	}
	for i, v := range res {
		count[v.Engine+" units"]++
		if v.Computed == nil {
			for k := range jobs[i].u.Facts {
				count[v.Engine+" graded writing "+k]++
			}
		}
		switch {
		case v.Computed != nil:
			count[v.Engine+" computed"]++
			for _, r := range v.Computed {
				count[v.Engine+" computed "+r]++
			}
		case v.Error != "":
			count[v.Engine+" engine error"]++
			fmt.Printf("ERROR %s %s: %.400s\n", v.Policy, v.Unit, v.Error)
		case v.Missed != nil || v.Extra != nil:
			count[v.Engine+" disagree"]++
			fmt.Printf("DIFF %s %s: engine only %d %q, facts only %d %q\n", v.Policy, v.Unit,
				len(v.Missed), v.Missed[:min(3, len(v.Missed))], len(v.Extra), v.Extra[:min(3, len(v.Extra))])
		default:
			count[v.Engine+" agree"]++
			if v.Matched == 0 {
				count[v.Engine+" agree on an empty match"]++
			}
		}
	}
	var keys []string
	for k := range count {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Println(k, count[k])
	}
	if *out != "" {
		b, _ := json.MarshalIndent(res, "", " ")
		os.WriteFile(*out, append(b, '\n'), 0o600)
	}
}
