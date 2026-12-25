package view

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"gopkg.in/yaml.v3"
)

// The reasons PlainYAML gives for no key paths. The set is closed.
const (
	YAMLAlias      = "yaml-alias"       // an alias node: its keys are written elsewhere
	YAMLMergeKey   = "yaml-merge-key"   // a merge key
	YAMLParseError = "yaml-parse-error" // the parser refused the file
	YAMLTemplate   = "yaml-template"    // a template marker: the text is not the document
	YAMLKeyCap     = "yaml-key-cap"     // more than maxYAMLKeys key paths
	YAMLComplexKey = "yaml-complex-key" // a key that is a collection has no name
	YAMLEncoding   = "yaml-encoding"    // not UTF-8
	YAMLUnread     = "yaml-unread"      // the bytes could not be read again or parsed within the limits
)

// maxYAMLKeys is the most key paths, list items included, one file may hold.
const maxYAMLKeys = 20000

const (
	yamlKeyKind = "YAMLKey"
	yamlKeyFile = "plain.yaml-keys" // the name the key reader claims
)

// PlainYAMLCandidate reports whether r, the read of the file at p, is one
// PlainYAML answers: a .yml or .yaml file that no dialect claims.
func PlainYAMLCandidate(p string, r lang.Result) bool {
	ext := strings.ToLower(path.Ext(p))
	return r.Skipped == lang.SkipUnclassified && (ext == ".yml" || ext == ".yaml")
}

// PlainYAML returns r, a PlainYAMLCandidate read of src, with one YAMLKey symbol
// per key path and list item and no Skipped reason. A symbol starts at its key
// and ends on the last line of its value. On any refusal r is returned as it was,
// with the reason. It never returns part of a file's paths.
func PlainYAML(ctx context.Context, r lang.Result, src []byte) (lang.Result, string) {
	reader, err := yamlKeyReader()
	if err != nil {
		return r, YAMLUnread
	}
	reason := YAMLUnread // stays when the reader never runs the extractor
	got, err := reader.Extract(context.WithValue(ctx, yamlReasonKey{}, &reason), lang.File{Path: yamlKeyFile, Src: src})
	switch {
	case err != nil || got.Skipped != "":
		return r, YAMLUnread
	case reason != "":
		return r, reason
	case got.Incomplete:
		return r, YAMLUnread
	}
	r.Skipped, r.Symbols = "", got.Symbols
	return r, ""
}

type yamlReasonKey struct{}

// The key paths are read through a Reader, so their names are withheld by the
// same rule as every other symbol name (pkg/lang/redact.go).
var yamlKeyReader = sync.OnceValues(func() (*lang.Reader, error) {
	return lang.New(lang.WithExtractor(lang.Match{
		ID: "plain-yaml-keys", Kind: "tooling", Basenames: []string{yamlKeyFile},
		Kinds: map[string]string{yamlKeyKind: "variable"},
	}, yamlKeyExtractor{}))
})

type yamlKeyExtractor struct{}

func (yamlKeyExtractor) Extract(ctx context.Context, f lang.File) (lang.Extracted, error) {
	syms, reason := yamlKeySymbols(f.Src)
	if p, ok := ctx.Value(yamlReasonKey{}).(*string); ok {
		*p = reason
	}
	return lang.Extracted{Symbols: syms}, nil
}

type yamlKeys struct {
	syms   []lang.Symbol
	end    func(n *yaml.Node, column int, inFlow bool) int
	reason string
}

// yamlKeySymbols returns the key paths of every document of src, or none and the
// reason.
func yamlKeySymbols(src []byte) ([]lang.Symbol, string) {
	for _, marker := range []string{"{{", "{%", "<%"} {
		if bytes.Contains(src, []byte(marker)) {
			return nil, YAMLTemplate
		}
	}
	end, ok := extractor.YAMLValueEnds(src)
	if !ok {
		return nil, YAMLEncoding
	}
	k := &yamlKeys{end: end}
	dec := yaml.NewDecoder(bytes.NewReader(src))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return k.syms, ""
		} else if err != nil {
			return nil, YAMLParseError
		}
		for _, root := range doc.Content {
			k.walk(root, "", 0, false)
		}
		if k.reason != "" {
			return nil, k.reason
		}
	}
}

// walk adds the paths under n, held at column by a key or a dash, and returns the
// last line of n, 0 when n says no more than where it starts.
func (k *yamlKeys) walk(n *yaml.Node, prefix string, column int, inFlow bool) int {
	if k.reason != "" {
		return 0
	}
	if n.Kind == yaml.AliasNode {
		k.reason = YAMLAlias
		return 0
	}
	last := k.end(n, column, inFlow)
	inFlow = inFlow || n.Style&yaml.FlowStyle != 0
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content) && k.reason == ""; i += 2 {
			key := n.Content[i]
			switch {
			case key.Kind == yaml.AliasNode:
				k.reason = YAMLAlias
			case key.Kind != yaml.ScalarNode:
				k.reason = YAMLComplexKey
			case key.ShortTag() == "!!merge":
				k.reason = YAMLMergeKey
			default:
				last = max(last, k.add(yamlKeyPath(prefix, key.Value), key.Line, n.Content[i+1], key.Column, inFlow))
			}
		}
	case yaml.SequenceNode:
		for i, item := range n.Content {
			if k.reason != "" {
				break
			}
			// The column of a block sequence is that of its dashes.
			last = max(last, k.add(prefix+"["+strconv.Itoa(i)+"]", item.Line, item, n.Column, inFlow))
		}
	}
	return last
}

// add appends the symbol of name, then the paths under its value, and returns its
// last line.
func (k *yamlKeys) add(name string, line int, value *yaml.Node, column int, inFlow bool) int {
	if len(k.syms) == maxYAMLKeys {
		k.reason = YAMLKeyCap
		return 0
	}
	at := len(k.syms)
	k.syms = append(k.syms, lang.Symbol{Name: name, Kind: yamlKeyKind, Line: line})
	end := max(line, k.walk(value, name, column, inFlow))
	k.syms[at].EndLine = end
	return end
}

// yamlKeyPath joins a key to its parent's path. A key that would not read back
// from a dotted path is bracketed and quoted.
func yamlKeyPath(prefix, key string) string {
	odd := func(r rune) bool { return strings.ContainsRune(`.[]"`, r) || unicode.IsSpace(r) || !unicode.IsPrint(r) }
	switch {
	case key == "" || strings.IndexFunc(key, odd) >= 0:
		return prefix + "[" + strconv.Quote(key) + "]"
	case prefix == "":
		return key
	}
	return prefix + "." + key
}
