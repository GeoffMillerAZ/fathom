// Command lx21selectors evaluates declared label matches with the pinned
// Kubernetes API matcher. It consumes only source selector and label sets.
package main

import (
	"encoding/json"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

type query struct {
	Selector metav1.LabelSelector
	Labels   map[string]string
}

type verdict struct {
	Matched bool
	Invalid bool
}

func main() {
	var requests []query
	if err := json.NewDecoder(os.Stdin).Decode(&requests); err != nil {
		panic(err)
	}
	results := make([]verdict, 0, len(requests))
	for _, pair := range requests {
		match, err := metav1.LabelSelectorAsSelector(&pair.Selector)
		if err != nil {
			results = append(results, verdict{Invalid: true})
			continue
		}
		results = append(results, verdict{Matched: match.Matches(labels.Set(pair.Labels))})
	}
	if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
		panic(err)
	}
}
