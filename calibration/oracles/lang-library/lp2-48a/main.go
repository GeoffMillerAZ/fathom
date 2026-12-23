// Command lp2-48a compares the environment facts fathom-lang prints with what
// the k8s.io/api typed structs read from the same files. It never uses
// fathom's code. --checkouts holds one Git checkout per subject in
// subjects.json, named for the subject, at its revision.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	appsv1beta1 "k8s.io/api/apps/v1beta1"
	appsv1beta2 "k8s.io/api/apps/v1beta2"
	batchv1 "k8s.io/api/batch/v1"
	batchv1beta1 "k8s.io/api/batch/v1beta1"
	corev1 "k8s.io/api/core/v1"
	extv1beta1 "k8s.io/api/extensions/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

var scheme = func() *runtime.Scheme {
	s := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{corev1.AddToScheme, appsv1.AddToScheme, appsv1beta1.AddToScheme,
		appsv1beta2.AddToScheme, extv1beta1.AddToScheme, batchv1.AddToScheme, batchv1beta1.AddToScheme} {
		if err := add(s); err != nil {
			log.Fatal(err)
		}
	}
	return s
}()

var (
	varName    = regexp.MustCompile(`^[-._a-zA-Z][-._a-zA-Z0-9]*$`)
	objectName = regexp.MustCompile(`^[a-z0-9]([-.a-z0-9]*[a-z0-9])?$`)
	// `$(NAME)` is the only form Kubernetes expands.
	expression = regexp.MustCompile(`\$\([-._a-zA-Z][-._a-zA-Z0-9]*\)`)
)

type tally struct {
	Files, NativeEntries, Secret, Config, EnvFrom                 int
	Incomplete, IncompleteNative, Refused, OutsideScheme, Skipped int
	Missing, Extra, NamesWithheld, JSONFiles, JSONEntries         int
}

// pod is the pod spec of a typed object.
func pod(object runtime.Object) *corev1.PodSpec {
	switch o := object.(type) {
	case *corev1.Pod:
		return &o.Spec
	case *corev1.PodTemplate:
		return &o.Template.Spec
	case *corev1.ReplicationController:
		if o.Spec.Template != nil {
			return &o.Spec.Template.Spec
		}
	case *appsv1.Deployment:
		return &o.Spec.Template.Spec
	case *appsv1.StatefulSet:
		return &o.Spec.Template.Spec
	case *appsv1.DaemonSet:
		return &o.Spec.Template.Spec
	case *appsv1.ReplicaSet:
		return &o.Spec.Template.Spec
	case *appsv1beta1.Deployment:
		return &o.Spec.Template.Spec
	case *appsv1beta1.StatefulSet:
		return &o.Spec.Template.Spec
	case *appsv1beta2.Deployment:
		return &o.Spec.Template.Spec
	case *appsv1beta2.StatefulSet:
		return &o.Spec.Template.Spec
	case *appsv1beta2.DaemonSet:
		return &o.Spec.Template.Spec
	case *extv1beta1.Deployment:
		return &o.Spec.Template.Spec
	case *extv1beta1.DaemonSet:
		return &o.Spec.Template.Spec
	case *extv1beta1.ReplicaSet:
		return &o.Spec.Template.Spec
	case *batchv1.Job:
		return &o.Spec.Template.Spec
	case *batchv1.CronJob:
		return &o.Spec.JobTemplate.Spec.Template.Spec
	case *batchv1beta1.CronJob:
		return &o.Spec.JobTemplate.Spec.Template.Spec
	}
	return nil
}

func class(e corev1.EnvVar) string {
	from := e.ValueFrom
	switch {
	case e.Value != "" && from != nil:
		return "unknown"
	case from == nil && expression.MatchString(strings.ReplaceAll(e.Value, "$$", "")):
		return "expression"
	case from == nil:
		return "literal"
	case from.SecretKeyRef != nil:
		return "secret-reference"
	case from.ConfigMapKeyRef != nil:
		return "config-reference"
	case from.FieldRef != nil || from.ResourceFieldRef != nil:
		return "field-reference"
	}
	return "unknown"
}

// native appends one row per slot: list, container, index, name, class.
func (t *tally) native(document map[string]any, rows *[]string, outside map[string]bool) {
	u := &unstructured.Unstructured{Object: document}
	if items, ok := document["items"].([]any); ok && strings.HasSuffix(u.GetKind(), "List") {
		for _, item := range items {
			if m, ok := item.(map[string]any); ok {
				t.native(m, rows, outside)
			}
		}
		return
	}
	owner := u.GetKind() + "/" + u.GetName()
	if u.GetNamespace() != "" {
		owner = u.GetKind() + "/" + u.GetNamespace() + "/" + u.GetName()
	}
	version, err := schema.ParseGroupVersion(u.GetAPIVersion())
	if err != nil {
		return
	}
	object, err := scheme.New(version.WithKind(u.GetKind()))
	if err != nil {
		outside[owner] = true
		return
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(document, object); err != nil {
		t.Refused++
		outside[owner] = true
		return
	}
	spec := pod(object)
	if spec == nil || u.GetName() == "" {
		return
	}
	for _, list := range []struct {
		name       string
		containers []corev1.Container
	}{{"initContainers", spec.InitContainers}, {"containers", spec.Containers}} {
		for _, c := range list.containers {
			prefix := owner + " " + list.name + "." + c.Name
			for i, e := range c.Env {
				if !varName.MatchString(e.Name) {
					t.NamesWithheld++
					continue
				}
				*rows = append(*rows, fmt.Sprintf("env %s %d %s %s", prefix, i, e.Name, class(e)))
			}
			for i, e := range c.EnvFrom {
				kind, name := "unknown", ""
				switch {
				case e.SecretRef != nil && e.ConfigMapRef == nil:
					kind, name = "secret-reference", e.SecretRef.Name
				case e.ConfigMapRef != nil && e.SecretRef == nil:
					kind, name = "config-reference", e.ConfigMapRef.Name
				}
				*rows = append(*rows, fmt.Sprintf("envfrom %s %d %s", prefix, i, kind))
				if objectName.MatchString(name) {
					*rows = append(*rows, fmt.Sprintf("object %s %d %s", prefix, i, name))
				} else if kind != "unknown" {
					t.NamesWithheld++
				}
			}
		}
	}
}

type fileFacts struct {
	Path, Error string
	Result      struct {
		Dialect, Skipped string
		Incomplete       bool
		Facts            []struct{ Entity, Key, Value string }
	}
}

// record writes the slots the decoder reads from each fixture in dir.
func record(dir string) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(files) == 0 {
		log.Fatalf("no fixtures: %v", err)
	}
	var out []string
	var t tally
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		docs, err := documents(src)
		if err != nil {
			log.Fatalf("%s: %v", filepath.Base(file), err)
		}
		var rows []string
		outside := map[string]bool{}
		for _, d := range docs {
			t.native(d, &rows, outside)
		}
		if len(outside) != 0 {
			log.Fatalf("%s holds an object with no native truth", filepath.Base(file))
		}
		for _, r := range rows {
			out = append(out, filepath.Base(file)+" "+r)
		}
	}
	slices.Sort(out)
	if err := os.WriteFile(filepath.Join(dir, "decoder.txt"), []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}
}

// extract reads every YAML and JSON file by name, in batches.
func extract(root, binary string, paths []string) map[string]fileFacts {
	read := map[string]fileFacts{}
	for batch := range slices.Chunk(paths, 100) {
		var report struct{ Files []fileFacts }
		args := append([]string{"extract", "-root", "."}, batch...)
		if err := json.Unmarshal(output(root, binary, args...), &report); err != nil {
			log.Fatal(err)
		}
		for _, f := range report.Files {
			read[f.Path] = f
		}
	}
	return read
}

// unqualified drops the file's package prefix from a fact's entity.
func unqualified(entity string) string {
	head, tail, _ := strings.Cut(entity, "/")
	return head[strings.LastIndex(head, ".")+1:] + "/" + tail
}

// row turns a fathom fact into the native row shape. A cleartext mark is no slot.
func row(entity, key, value string) (string, bool) {
	parts := strings.SplitN(key, ".", 6)
	switch {
	case len(parts) == 6 && parts[1] == "env":
		name, ok := strings.CutSuffix(parts[5], ".value_class")
		return fmt.Sprintf("env %s %s.%s %s %s %s", entity, parts[2], parts[3], parts[4], name, value), ok
	case len(parts) == 6 && parts[1] == "envfrom":
		kind := "envfrom"
		if parts[5] == "object" {
			kind = "object"
		}
		return fmt.Sprintf("%s %s %s.%s %s %s", kind, entity, parts[2], parts[3], parts[4], value), true
	}
	return "", false
}

func documents(src []byte) ([]map[string]any, error) {
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(src)))
	var out []map[string]any
	for {
		chunk, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		var m map[string]any
		if err := utilyaml.Unmarshal(chunk, &m); err != nil {
			return out, err
		}
		if m != nil {
			out = append(out, m)
		}
	}
}

func output(dir, name string, args ...string) []byte {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1 && len(out) > 0) {
		log.Fatalf("%s %s: %v", filepath.Base(name), args[0], err)
	}
	return out
}

func main() {
	binary := flag.String("fathom-lang", "", "fathom-lang binary")
	checkouts := flag.String("checkouts", "", "directory of subject checkouts")
	verbose := flag.Bool("v", false, "print each difference")
	fixtures := flag.String("record", "", "fixture directory to write decoder.txt into, then stop")
	flag.Parse()
	if *fixtures != "" {
		record(*fixtures)
		return
	}
	raw, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []struct{ Subject, Revision string }
	if err := json.Unmarshal(raw, &subjects); err != nil {
		log.Fatal(err)
	}
	var total tally
	for _, s := range subjects {
		root := filepath.Join(*checkouts, s.Subject)
		if got := strings.TrimSpace(string(output(root, "git", "rev-parse", "HEAD"))); got != s.Revision {
			log.Fatalf("%s is at %s", s.Subject, got)
		}
		var paths []string
		for _, path := range strings.Split(string(output(root, "git", "ls-files", "-z")), "\x00") {
			ext := filepath.Ext(path)
			if info, err := os.Lstat(filepath.Join(root, path)); err == nil && info.Mode().IsRegular() &&
				(ext == ".yaml" || ext == ".yml" || ext == ".json") {
				paths = append(paths, path)
			}
		}
		read := extract(root, *binary, paths)
		var t tally
		for _, path := range paths {
			src, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				continue
			}
			file, listed := read[path]
			var got, want []string
			for _, f := range file.Result.Facts {
				if r, ok := row(unqualified(f.Entity), f.Key, f.Value); ok {
					got = append(got, r)
				}
			}
			docs, err := documents(src)
			outside := map[string]bool{}
			for _, d := range docs {
				t.native(d, &want, outside)
			}
			switch {
			case err != nil:
				t.Skipped++
				if listed && len(got) > 0 && !file.Result.Incomplete {
					t.OutsideScheme++
				}
				continue
			case file.Result.Incomplete || file.Error != "" || file.Result.Skipped != "" || !listed:
				if len(want) > 0 {
					t.Incomplete++
					t.IncompleteNative += len(want)
					if file.Result.Dialect == "generic-json" {
						t.JSONFiles++
						t.JSONEntries += len(want)
					}
					if *verbose && len(want) > 0 {
						fmt.Println("incomplete", s.Subject, path, len(want), cmp.Or(file.Error, file.Result.Skipped, "parse"))
					}
				}
				continue
			}
			// An object the native side cannot type has no truth to compare.
			got = slices.DeleteFunc(got, func(r string) bool {
				if owner := strings.Fields(r)[1]; outside[owner] {
					t.OutsideScheme++
					return true
				}
				return false
			})
			if len(want) == 0 && len(got) == 0 {
				continue
			}
			t.Files++
			counts := map[string]int{}
			for _, r := range want {
				counts[r]++
				fields := strings.Fields(r)
				switch fields[0] {
				case "env":
					t.NativeEntries++
					switch fields[len(fields)-1] {
					case "secret-reference":
						t.Secret++
					case "config-reference":
						t.Config++
					}
				case "envfrom":
					t.EnvFrom++
				}
			}
			for _, r := range got {
				counts[r]--
			}
			for r, n := range counts {
				if n > 0 {
					t.Missing += n
				} else {
					t.Extra -= n
				}
				if n != 0 && *verbose {
					fmt.Println("differs", s.Subject, path, strconv.Itoa(n), r)
				}
			}
		}
		line, _ := json.Marshal(t)
		fmt.Println(s.Subject, string(line))
		add := func(a *int, b int) { *a += b }
		add(&total.Files, t.Files)
		add(&total.NativeEntries, t.NativeEntries)
		add(&total.Secret, t.Secret)
		add(&total.Config, t.Config)
		add(&total.EnvFrom, t.EnvFrom)
		add(&total.Incomplete, t.Incomplete)
		add(&total.IncompleteNative, t.IncompleteNative)
		add(&total.Refused, t.Refused)
		add(&total.OutsideScheme, t.OutsideScheme)
		add(&total.Skipped, t.Skipped)
		add(&total.Missing, t.Missing)
		add(&total.Extra, t.Extra)
		add(&total.NamesWithheld, t.NamesWithheld)
		add(&total.JSONFiles, t.JSONFiles)
		add(&total.JSONEntries, t.JSONEntries)
	}
	line, _ := json.Marshal(total)
	fmt.Println("total", string(line))
}
