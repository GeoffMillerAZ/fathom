// Command localrefs lists, from the k8s.io/api Go types, every field of the built-in workload, Ingress and
// ServiceAccount objects that names a ConfigMap, a Secret, a ServiceAccount, a PersistentVolumeClaim or a Service,
// and writes one manifest per field. A field is found by its type or name, never from a list fathom keeps:
// any corev1.LocalObjectReference, any string field named SecretName, ServiceAccountName,
// DeprecatedServiceAccount or ClaimName, IngressServiceBackend.Name and ServiceAccount.Secrets.
//
//	go run ./localrefs OUTDIR
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/yaml"
)

type step struct {
	field int
	slice bool
}

type site struct {
	steps []step
	path  string
	kind  string
}

var (
	localRef = reflect.TypeOf(corev1.LocalObjectReference{})
	named    = map[string]string{
		"SecretName": "Secret", "ServiceAccountName": "ServiceAccount",
		"DeprecatedServiceAccount": "ServiceAccount", "ClaimName": "PersistentVolumeClaim",
	}
)

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

func walk(t reflect.Type, steps []step, path, context string, seen map[reflect.Type]bool, out *[]site) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] || t.PkgPath() == "k8s.io/apimachinery/pkg/apis/meta/v1" ||
		strings.HasSuffix(t.Name(), "Status") {
		return
	}
	seen[t] = true
	defer delete(seen, t)
	context += " " + t.Name()
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || f.Name == "Status" {
			continue
		}
		next, slice := f.Type, false
		if next.Kind() == reflect.Slice {
			next, slice = next.Elem(), true
		}
		for next.Kind() == reflect.Pointer {
			next = next.Elem()
		}
		at := append(append([]step{}, steps...), step{i, slice})
		p := strings.TrimPrefix(path+"."+jsonName(f), ".")
		if jsonName(f) == "" {
			p = path
		}
		if slice {
			p += "[]"
		}
		switch {
		case next == localRef:
			kind := "Secret"
			if strings.Contains(context+" "+f.Name, "ConfigMap") {
				kind = "ConfigMap"
			}
			*out = append(*out, site{at, p, kind})
		case next.Kind() == reflect.String && named[f.Name] != "":
			*out = append(*out, site{at, p, named[f.Name]})
		case f.Name == "Name" && t.Name() == "IngressServiceBackend":
			*out = append(*out, site{at, p, "Service"})
		case t.Name() == "ServiceAccount" && f.Name == "Secrets":
			*out = append(*out, site{append(at, step{field: nameField(next)}), p + ".name", "Secret"})
		default:
			walk(next, at, p, context, seen, out)
		}
	}
}

func nameField(t reflect.Type) int {
	f, _ := t.FieldByName("Name")
	return f.Index[0]
}

// set builds the objects along steps and writes name at the end.
func set(v reflect.Value, steps []step, name string) {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		v = v.Elem()
	}
	if len(steps) == 0 {
		if v.Type() == localRef {
			v.FieldByName("Name").SetString(name)
		} else {
			v.SetString(name)
		}
		return
	}
	f := v.Field(steps[0].field)
	if steps[0].slice {
		f.Set(reflect.MakeSlice(f.Type(), 1, 1))
		f = f.Index(0)
	}
	set(f, steps[1:], name)
}

func main() {
	roots := []struct {
		api, kind string
		value     any
	}{
		{"v1", "Pod", corev1.Pod{}},
		{"apps/v1", "Deployment", appsv1.Deployment{}},
		{"apps/v1", "StatefulSet", appsv1.StatefulSet{}},
		{"batch/v1", "CronJob", batchv1.CronJob{}},
		{"networking.k8s.io/v1", "Ingress", networkingv1.Ingress{}},
		{"v1", "ServiceAccount", corev1.ServiceAccount{}},
	}
	var manifests []string
	var record []string
	targets := map[string]bool{}
	for _, root := range roots {
		var sites []site
		walk(reflect.TypeOf(root.value), nil, "", "", map[reflect.Type]bool{}, &sites)
		for n, s := range sites {
			object := strings.ToLower(root.kind) + fmt.Sprintf("-%02d", n)
			target := "t-" + object
			value := reflect.New(reflect.TypeOf(root.value))
			set(value.Elem(), s.steps, target)
			data, err := json.Marshal(value.Interface())
			check(err)
			var doc map[string]any
			check(json.Unmarshal(data, &doc))
			doc["apiVersion"], doc["kind"] = root.api, root.kind
			meta := map[string]any{"name": object, "namespace": "n"}
			doc["metadata"] = meta
			delete(doc, "status")
			prune(doc)
			out, err := yaml.Marshal(doc)
			check(err)
			manifests = append(manifests, string(out))
			entry, err := json.Marshal(map[string]string{"from": root.kind + "/n/" + object, "kind": s.kind, "name": target, "field": s.path})
			check(err)
			record = append(record, string(entry))
			targets[s.kind+" "+target] = true
		}
	}
	for _, root := range record {
		var e map[string]string
		check(json.Unmarshal([]byte(root), &e))
		api := "v1"
		manifests = append(manifests, fmt.Sprintf("apiVersion: %s\nkind: %s\nmetadata: {name: %s, namespace: n}\n", api, e["kind"], e["name"]))
	}
	check(os.WriteFile(filepath.Join(os.Args[1], "objects.yaml"), []byte(strings.Join(manifests, "---\n")), 0o644))
	check(os.WriteFile(filepath.Join(os.Args[1], "native.json"), []byte("[\n"+strings.Join(record, ",\n")+"\n]\n"), 0o644))
}

// prune drops the nulls and empty maps the zero values marshal to.
func prune(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, item := range x {
			if prune(item) {
				delete(x, k)
			}
		}
		return len(x) == 0
	case []any:
		for _, item := range x {
			prune(item)
		}
		return len(x) == 0
	}
	return v == nil || v == ""
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
