// Command lp2-46b grades `fathom-lang links -family container-image` against
// names read by compose-go and the Kubernetes decoder and parsed by
// distribution/reference.
//
//	go run . -tool PATH -subjects subjects.json -root DIR > record.json
//
// DIR holds one checkout per subject, in a directory named after it.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/distribution/reference"
	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/kubernetes/scheme"
)

type site struct{ path, name, image, family string }

type pair struct {
	From     string `json:"from"`
	FromName string `json:"from_name"`
	Consumer string `json:"consumer"`
	Family   string `json:"family"`
	To       string `json:"to"`
	Service  string `json:"service"`
	Producer string `json:"producer"`
	Strategy string `json:"strategy"`
}

type grade struct {
	Native    int `json:"native"`
	Tool      int `json:"tool"`
	Agreement int `json:"agreement"`
}

type result struct {
	Subject        string            `json:"subject"`
	Builds         int               `json:"builds"`
	ConsumedBuilds int               `json:"builds_with_consumer"`
	CrossFamily    int               `json:"cross_family_pairs"`
	Unloaded       int               `json:"native_unloaded_compose_files"`
	Ungraded       int               `json:"tool_pairs_without_native_verdict"`
	Grades         map[string]*grade `json:"grades"`
	Pairs          []pair            `json:"pairs"`
}

func main() {
	tool := flag.String("tool", "fathom-lang", "tool under grade")
	list := flag.String("subjects", "subjects.json", "subject list")
	root := flag.String("root", "", "directory of checkouts")
	names := flag.String("names", "", "write native verdicts for name pairs to this file, from the recorded pairs on stdin")
	flag.Parse()
	if *names != "" {
		check(writeNames(*names))
		return
	}
	var subjects []struct{ Subject string }
	raw, err := os.ReadFile(*list)
	check(err)
	check(json.Unmarshal(raw, &subjects))
	out := []result{}
	for _, s := range subjects {
		out = append(out, run(*tool, filepath.Join(*root, s.Subject), s.Subject))
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	check(enc.Encode(out))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func literal(image string) bool {
	return image != "" && !strings.Contains(image, "$") && !strings.Contains(image, "{{")
}

func normal(image string) string {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return ""
	}
	return reference.TagNameOnly(named).String()
}

func run(tool, dir, subject string) result {
	res := result{Subject: subject, Grades: map[string]*grade{}, Pairs: []pair{}}
	var producers, consumers []site
	stopped := map[string]bool{} // files the Kubernetes reader could not finish
	check(filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			if d != nil && d.Name() == ".git" {
				return fs.SkipDir
			}
			return err
		}
		if ext := filepath.Ext(p); ext != ".yml" && ext != ".yaml" {
			return nil
		}
		src, err := os.ReadFile(p)
		check(err)
		rel, err := filepath.Rel(dir, p)
		check(err)
		rel = filepath.ToSlash(rel)
		var head map[string]any
		if yaml.Unmarshal(src, &head) == nil {
			if _, ok := head["services"].(map[string]any); ok && head["apiVersion"] == nil {
				if !compose(p, rel, src, &res, &producers, &consumers) {
					res.Unloaded++
				}
				return nil
			}
			if jobs, ok := head["jobs"].(map[string]any); ok && strings.HasPrefix(rel, ".github/workflows/") {
				actions(rel, jobs, &consumers)
				return nil
			}
		}
		if !kubernetes(rel, src, &consumers) {
			stopped[rel] = true
		}
		return nil
	}))
	consumed := map[string]bool{}
	for _, c := range consumers {
		want := normal(c.image)
		for _, p := range producers {
			if want == "" || normal(p.image) != want {
				continue
			}
			strategy := "written-name"
			if p.image != c.image {
				strategy = "default-registry"
			}
			consumed[p.path+"\x00"+p.name] = true
			if c.family != "compose" {
				res.CrossFamily++
			}
			res.Pairs = append(res.Pairs, pair{c.path, c.name, c.image, c.family, p.path, p.name, p.image, strategy})
		}
	}
	res.ConsumedBuilds = len(consumed)
	key := func(p pair) string {
		return strings.Join([]string{p.From, p.FromName, p.To, p.Service, p.Strategy}, "\x00")
	}
	slices.SortFunc(res.Pairs, func(a, b pair) int { return strings.Compare(key(a)+a.Consumer, key(b)+b.Consumer) })
	grades := func(strategy string) *grade {
		if res.Grades[strategy] == nil {
			res.Grades[strategy] = &grade{}
		}
		return res.Grades[strategy]
	}
	left := map[string]int{}
	for _, p := range res.Pairs {
		grades(p.Strategy).Native++
		left[key(p)]++
	}
	var stdout bytes.Buffer
	cmd := exec.CommandContext(context.Background(), tool, "links", "-root", dir, "-family", "container-image")
	cmd.Stdout = &stdout
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		check(err)
	}
	var report struct {
		Links []struct {
			From, To         struct{ Path, Key string }
			Strategy, Status string
		}
	}
	check(json.Unmarshal(stdout.Bytes(), &report))
	for _, l := range report.Links {
		if l.Status != "candidate" {
			continue
		}
		p := pair{From: l.From.Path, FromName: object(l.From.Path, l.From.Key), To: l.To.Path,
			Service: object(l.To.Path, l.To.Key), Strategy: l.Strategy}
		if left[key(p)] == 0 && stopped[p.From] {
			res.Ungraded++
			continue
		}
		g := grades(l.Strategy)
		g.Tool++
		if left[key(p)] > 0 {
			left[key(p)]--
			g.Agreement++
		} else {
			fmt.Fprintf(os.Stderr, "%s: tool only %s %s to %s %s\n", subject, p.From, p.FromName, p.To, p.Service)
		}
	}
	for k, n := range left {
		if n > 0 {
			fmt.Fprintf(os.Stderr, "%s: native only %q x%d\n", subject, k, n)
		}
	}
	return res
}

// object drops the file prefix of a symbol key, which is the file name
// without its extension.
func object(path, key string) string {
	base := filepath.Base(path)
	return strings.TrimPrefix(key, strings.TrimSuffix(base, filepath.Ext(base))+".")
}

// compose reads one file alone, as the tool does. A service that extends
// another, and one in an override file without build, may inherit a build.
func compose(abs, rel string, src []byte, res *result, producers, consumers *[]site) bool {
	model, err := loader.LoadModelWithContext(context.Background(), types.ConfigDetails{
		WorkingDir:  filepath.Dir(abs),
		ConfigFiles: []types.ConfigFile{{Filename: abs, Content: src}},
		Environment: types.Mapping{},
	}, func(o *loader.Options) {
		o.SkipInterpolation, o.SkipValidation, o.SkipNormalization, o.SkipConsistencyCheck = true, true, true, true
		o.SkipExtends, o.SkipInclude, o.SkipResolveEnvironment = true, true, true
		o.ResolvePaths = false
		o.SetProjectName("subject", true)
	})
	if err != nil {
		return false
	}
	override := strings.Contains(filepath.Base(rel), ".override.")
	services, _ := model["services"].(map[string]any)
	for name, v := range services {
		s, _ := v.(map[string]any)
		image, _ := s["image"].(string)
		switch {
		case s["build"] != nil:
			res.Builds++
			if literal(image) {
				*producers = append(*producers, site{rel, name, image, "compose"})
			}
		case s["extends"] == nil && !override && literal(image):
			*consumers = append(*consumers, site{rel, name, image, "compose"})
		}
	}
	return true
}

func actions(rel string, jobs map[string]any, consumers *[]site) {
	add := func(job string, v any) {
		if m, ok := v.(map[string]any); ok {
			v = m["image"]
		}
		if image, ok := v.(string); ok && literal(image) {
			*consumers = append(*consumers, site{rel, job, image, "github-actions"})
		}
	}
	for name, v := range jobs {
		job, _ := v.(map[string]any)
		add(name, job["container"])
		services, _ := job["services"].(map[string]any)
		for _, s := range services {
			add(name, s)
		}
	}
}

// kubernetes reports false when the document reader stops before the end.
func kubernetes(rel string, src []byte, consumers *[]site) bool {
	docs := utilyaml.NewYAMLReader(bufReader(src))
	for {
		doc, err := docs.Read()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		obj, gvk, err := scheme.Codecs.UniversalDeserializer().Decode(doc, nil, nil)
		if runtime.IsNotRegisteredError(err) {
			// A custom kind, such as a Knative Service, holds the same
			// pod template type.
			obj, gvk, err = unstructured.UnstructuredJSONScheme.Decode(toJSON(doc), nil, nil)
		}
		if err != nil {
			continue
		}
		data, err := json.Marshal(obj)
		check(err)
		var shape struct {
			Metadata struct{ Name, Namespace string }
			Spec     json.RawMessage
		}
		check(json.Unmarshal(data, &shape))
		var spec struct {
			Template    *corev1.PodTemplateSpec
			JobTemplate *struct {
				Spec struct{ Template corev1.PodTemplateSpec }
			}
		}
		var pod corev1.PodSpec
		switch {
		case gvk.Kind == "Pod":
			check(json.Unmarshal(shape.Spec, &pod))
		case len(shape.Spec) > 0 && json.Unmarshal(shape.Spec, &spec) == nil && spec.Template != nil:
			pod = spec.Template.Spec
		case spec.JobTemplate != nil:
			pod = spec.JobTemplate.Spec.Template.Spec
		default:
			continue
		}
		containers := slices.Concat(pod.InitContainers, pod.Containers)
		for _, e := range pod.EphemeralContainers {
			containers = append(containers, corev1.Container{Image: e.Image})
		}
		for _, c := range containers {
			if literal(c.Image) {
				*consumers = append(*consumers, site{rel, path.Join(gvk.Kind, shape.Metadata.Namespace, shape.Metadata.Name), c.Image, "kubernetes"})
			}
		}
	}
}

func toJSON(doc []byte) []byte {
	data, err := utilyaml.ToJSON(doc)
	if err != nil {
		return nil
	}
	return data
}

func bufReader(src []byte) *bufio.Reader { return bufio.NewReader(bytes.NewReader(src)) }

type verdict struct {
	Producer string `json:"producer"`
	Consumer string `json:"consumer"`
	Strategy string `json:"strategy"`
}

// writeNames judges every pair of a fixed list of spellings, and every name
// pair of the recorded subjects. An empty strategy means no match.
func writeNames(out string) error {
	digest := "@sha256:" + strings.Repeat("a", 64)
	spellings := []string{
		"web", "web:latest", "web:1", "library/web", "docker.io/web", "docker.io/library/web",
		"index.docker.io/library/web:latest", "registry-1.docker.io/library/web", "ghcr.io/web",
		"ghcr.io/library/web", "acme/web", "docker.io/acme/web", "localhost/web",
		"reg.example:5000/web", "web" + digest, "web:latest" + digest, "docker.io/library/web" + digest,
	}
	var verdicts []verdict
	for _, p := range spellings {
		for _, c := range spellings {
			v := verdict{Producer: p, Consumer: c}
			switch {
			case p == c:
				v.Strategy = "written-name"
			case normal(p) != "" && normal(p) == normal(c):
				v.Strategy = "default-registry"
			}
			verdicts = append(verdicts, v)
		}
	}
	var recorded []result
	if err := json.NewDecoder(os.Stdin).Decode(&recorded); err != nil {
		return err
	}
	for _, r := range recorded {
		for _, p := range r.Pairs {
			verdicts = append(verdicts, verdict{p.Producer, p.Consumer, p.Strategy})
		}
	}
	key := func(v verdict) string { return v.Producer + "\x00" + v.Consumer }
	slices.SortFunc(verdicts, func(a, b verdict) int { return strings.Compare(key(a), key(b)) })
	data, err := json.MarshalIndent(slices.Compact(verdicts), "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(data, '\n'), 0o644)
}
