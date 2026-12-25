package view

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"text/template/parse"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// Reasons a changed setting's readers are not all known.
const (
	settingPassedElsewhere = "file-passed-elsewhere" // a Terraform module names the values file
	settingChartNotFound   = "chart-not-found"       // no Chart.yaml holds the values file
	settingModuleNotFound  = "module-not-found"      // no declaration of the variable beside the file
	settingRewritten       = "values-rewritten"      // a template writes into the values
	settingCondition       = "dependency-condition"  // the chart turns a dependency on by the key
	settingImported        = "dependency-import"     // the chart imports values of a dependency
	settingSubchartUnread  = "subchart-not-in-tree"  // a dependency takes the key and is not unpacked
	settingSubcharts       = "subcharts-object"      // a template reads .Subcharts
)

// ReviewSettingFile is a changed file that may set values or variables, with
// its bytes on each side. A side the tree lacks is nil and unread is empty.
type ReviewSettingFile struct {
	Path     string
	Old, New []byte
	Unread   string
}

// ReviewSettings is what the settings section reads: the changed settings
// files, the files of the new tree that may read them, and whether the new
// tree has a subtree that was not listed.
type ReviewSettings struct {
	Changed []ReviewSettingFile
	Tree    []FileResult
	Partial bool
}

// ReviewSettingReader is one line that reads a setting.
type ReviewSettingReader struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

// ReviewSettingRow is one Helm value key or Terraform variable that a change
// set differently, with the lines that read it. Unknown says why more lines
// may read it. A row with no key is a file whose changed keys are unknown.
type ReviewSettingRow struct {
	Path    string                `json:"path"`
	Key     string                `json:"key"`
	Readers []ReviewSettingReader `json:"readers"`
	Unknown string                `json:"unknown,omitempty"`
}

// ReviewValuesFile reports whether name is read as Helm values.
func ReviewValuesFile(name string) bool {
	base, ext := path.Base(name), path.Ext(name)
	return strings.HasPrefix(base, "values") && (ext == ".yaml" || ext == ".yml")
}

// ReviewTerraformFile reports whether name may set or read a variable.
func ReviewTerraformFile(name string) bool {
	return strings.HasSuffix(name, ".tf") || strings.HasSuffix(name, ".tofu") ||
		strings.HasSuffix(name, ".tfvars") || strings.HasSuffix(name, ".tfvars.json") || strings.HasSuffix(name, ".tf.json")
}

// reviewSettingReads names each key a change set differently and its readers
// in the new tree.
func reviewSettingReads(in ReviewSettings) []ReviewSettingRow {
	rows := []ReviewSettingRow{}
	byPath := map[string][]FileResult{}
	for _, f := range in.Tree {
		byPath[f.Path] = append(byPath[f.Path], f)
	}
	var links []Link
	roots := map[string]bool{}
	for _, f := range in.Changed {
		if ReviewValuesFile(f.Path) {
			links = helmValuesReads(in.Tree, byPath, nil, roots)
			break
		}
	}
	for _, f := range in.Changed {
		switch {
		case ReviewValuesFile(f.Path):
			rows = append(rows, helmSettingRows(f, in, byPath, links, roots)...)
		case ReviewTerraformFile(f.Path):
			rows = append(rows, terraformSettingRows(f, in)...)
		}
	}
	slices.SortFunc(rows, func(a, b ReviewSettingRow) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Key, b.Key))
	})
	return rows
}

func settingRow(file, key, unknown string, readers []ReviewSettingReader) ReviewSettingRow {
	slices.SortFunc(readers, func(a, b ReviewSettingReader) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return ReviewSettingRow{Path: file, Key: key, Readers: nonNil(slices.Compact(readers)), Unknown: unknown}
}

// related reports whether one dotted key is the other or holds it.
func related(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}

// helmChangedKeys is the dotted keys whose value differs between two values
// documents. A value that is not a map on both sides differs as a whole,
// except that an added or removed map differs key by key.
func helmChangedKeys(prefix string, old, next any, out *[]string) {
	a, aMap := helmMap(old)
	b, bMap := helmMap(next)
	if aMap && (bMap || next == missingValue) || bMap && old == missingValue {
		names := map[string]bool{}
		for name := range a {
			names[name] = true
		}
		for name := range b {
			names[name] = true
		}
		if len(names) > 0 || aMap && bMap || prefix == "" {
			for name := range names {
				from, ok := a[name]
				if !ok {
					from = missingValue
				}
				to, ok := b[name]
				if !ok {
					to = missingValue
				}
				helmChangedKeys(strings.TrimPrefix(prefix+"."+name, "."), from, to, out)
			}
			return
		}
	}
	if prefix != "" && !reflect.DeepEqual(old, next) {
		*out = append(*out, prefix)
	}
}

type missing struct{}

// missingValue stands for a key that one side does not hold.
var missingValue any = missing{}

func helmMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := map[string]any{}
		for k, child := range m {
			out[fmt.Sprint(k)] = child
		}
		return out, true
	}
	return nil, false
}

// helmDocument is a values document as a map. An empty or absent file is an
// empty map.
func helmDocument(src []byte) (map[string]any, bool) {
	var doc any
	if yaml.Unmarshal(src, &doc) != nil {
		return nil, false
	}
	if doc == nil {
		return map[string]any{}, true
	}
	return helmMap(doc)
}

type helmDependencies struct {
	Dependencies []struct {
		Name      string   `yaml:"name"`
		Alias     string   `yaml:"alias"`
		Condition string   `yaml:"condition"`
		Tags      []string `yaml:"tags"`
		Imports   []any    `yaml:"import-values"`
	} `yaml:"dependencies"`
}

// helmChartScope is how one chart's templates see the keys of the changed
// values file: each key of the file is read as the chart's prefix plus a key.
type helmChartScope struct {
	// from is the file's path below the reading chart's values, and to is the
	// reading chart's path below the file's chart.
	from, to string
}

// helmScopeKey is the name a template of the scope's chart reads key by, or
// false where it cannot see it.
func (s helmChartScope) key(key string) (string, bool) {
	switch {
	case s.from != "": // a chart above takes the file's keys under its name for it
		return s.from + "." + key, true
	case s.to == "" || key == "global" || strings.HasPrefix(key, "global."):
		return key, true
	case key == s.to:
		return "", true // the whole of the reading chart's values
	}
	return strings.CutPrefix(key, s.to+".")
}

func helmSettingRows(f ReviewSettingFile, in ReviewSettings, byPath map[string][]FileResult, links []Link, roots map[string]bool) []ReviewSettingRow {
	if f.Unread != "" {
		return []ReviewSettingRow{settingRow(f.Path, "", f.Unread, nil)}
	}
	old, ok := helmDocument(f.Old)
	next, ok2 := helmDocument(f.New)
	if !ok || !ok2 {
		return []ReviewSettingRow{settingRow(f.Path, "", ReviewUnreadable, nil)}
	}
	var keys []string
	helmChangedKeys("", old, next, &keys)
	if len(keys) == 0 {
		return nil
	}
	chart := path.Dir(f.Path)
	for len(byPath[path.Join(chart, "Chart.yaml")]) == 0 && chart != "." {
		chart = path.Dir(chart)
	}
	unknown := []string{}
	if in.Partial {
		unknown = append(unknown, "unread-file")
	}
	if len(byPath[path.Join(chart, "Chart.yaml")]) == 0 {
		unknown = append(unknown, settingChartNotFound)
	}
	// The charts that see the file: its own, those under it and those above.
	scopes := map[string][]helmChartScope{chart: {{}}}
	for name := range byPath {
		if path.Base(name) != "Chart.yaml" {
			continue
		}
		dir := path.Dir(name)
		for _, parent := range helmParents(dir, byPath) {
			if path.Dir(parent.valuesFile) == chart {
				scopes[dir] = append(scopes[dir], helmChartScope{to: parent.prefix})
			}
		}
	}
	for _, parent := range helmParents(chart, byPath) {
		above := path.Dir(parent.valuesFile)
		scopes[above] = append(scopes[above], helmChartScope{from: parent.prefix})
	}
	within := func(name string) []helmChartScope {
		dir, ok := helmChart(name, byPath)
		if !ok {
			return nil
		}
		return scopes[dir]
	}
	for _, link := range links {
		if within(link.From.Path) == nil || strings.HasPrefix(link.From.Key, "values.") {
			continue
		}
		switch link.From.Key {
		case "values":
			unknown = append(unknown, reasonWholeValue)
		case "index", "variable":
			unknown = append(unknown, reasonComputedAccess)
		case "":
			unknown = append(unknown, ReviewUnreadable)
		default:
			unknown = append(unknown, link.Reason)
		}
	}
	for name := range roots {
		if within(name) != nil {
			unknown = append(unknown, reasonWholeValue)
		}
	}
	dependencies := map[string]helmDependencies{}
	for _, file := range in.Tree {
		base := path.Base(file.Path)
		if (base == "Chart.yaml" || base == "requirements.yaml") && scopes[path.Dir(file.Path)] != nil {
			var read helmDependencies
			if file.Src == nil || yaml.Unmarshal(file.Src, &read) != nil {
				unknown = append(unknown, ReviewUnreadable)
			}
			all := dependencies[path.Dir(file.Path)]
			all.Dependencies = append(all.Dependencies, read.Dependencies...)
			dependencies[path.Dir(file.Path)] = all
		}
		if !helmTemplate(file.Path) || within(file.Path) == nil {
			continue
		}
		if file.Err != "" || file.Src == nil {
			unknown = append(unknown, ReviewUnreadable)
			continue
		}
		if bytes.Contains(file.Src, []byte(".Subcharts")) {
			unknown = append(unknown, settingSubcharts)
		}
		d := &helmDefaults{}
		for _, tree := range helmParse(file, map[string]map[string]*parse.Tree{}) {
			if !d.writes(tree) || len(d.open) > 0 {
				unknown = append(unknown, settingRewritten)
			}
		}
	}
	base := path.Base(f.Path)
	for _, file := range in.Tree {
		if !ReviewTerraformFile(file.Path) {
			continue
		}
		if file.Src == nil {
			unknown = append(unknown, ReviewUnreadable)
		} else if read := extractor.ScanTerraformReads(file.Src, []string{"var", "x"}); read.Unbounded != "" {
			unknown = append(unknown, read.Unbounded)
		} else if slices.ContainsFunc(read.Strings, func(s [2]int) bool { return bytes.Contains(file.Src[s[0]:s[1]], []byte(base)) }) {
			unknown = append(unknown, settingPassedElsewhere)
		}
	}
	var rows []ReviewSettingRow
	for _, key := range keys {
		reasons := slices.Clone(unknown)
		var readers []ReviewSettingReader
		for _, link := range links {
			read, ok := strings.CutPrefix(link.From.Key, "values.")
			if !ok {
				continue
			}
			for _, scope := range within(link.From.Path) {
				if seen, ok := scope.key(key); ok && (seen == "" || related(seen, read)) {
					readers = append(readers, ReviewSettingReader{link.From.Path, link.Line})
				}
			}
		}
		for dir, chartScopes := range scopes {
			for _, scope := range chartScopes {
				seen, ok := scope.key(key)
				if !ok {
					continue
				}
				for _, dependency := range dependencies[dir].Dependencies {
					name := cmp.Or(dependency.Alias, dependency.Name)
					for _, condition := range strings.Split(dependency.Condition, ",") {
						if condition = strings.TrimSpace(condition); condition != "" && related(seen, condition) {
							reasons = append(reasons, settingCondition)
						}
					}
					for _, tag := range dependency.Tags {
						if related(seen, "tags."+tag) {
							reasons = append(reasons, settingCondition)
						}
					}
					if len(dependency.Imports) > 0 && related(seen, name) {
						reasons = append(reasons, settingImported)
					}
					unpacked := len(byPath[path.Join(dir, "charts", dependency.Name, "Chart.yaml")]) > 0
					if !unpacked && (related(seen, name) || related(seen, "global")) {
						reasons = append(reasons, settingSubchartUnread)
					}
				}
			}
		}
		slices.Sort(reasons)
		reason := ""
		if len(reasons) > 0 {
			reason = reasons[0]
		}
		rows = append(rows, settingRow(f.Path, key, reason, readers))
	}
	return rows
}

// terraformSettings is each variable a file sets, by name, as the tokens of
// its expression: the assignments of a variables file, or the defaults of a
// configuration file's variable blocks.
func terraformSettings(name string, src []byte) (map[string]string, string) {
	out := map[string]string{}
	if src == nil {
		return out, ""
	}
	if strings.HasSuffix(name, ".tfvars.json") {
		var doc map[string]any
		if json.Unmarshal(src, &doc) != nil {
			return nil, ReviewUnreadable
		}
		for key, v := range doc {
			encoded, err := json.Marshal(v)
			if err != nil {
				return nil, ReviewUnreadable
			}
			out[key] = string(encoded)
		}
		return out, ""
	}
	if read := extractor.ScanTerraformReads(src, []string{"var", "x"}); read.Unbounded != "" {
		return nil, read.Unbounded
	}
	file, _ := hclsyntax.ParseConfig(src, "main.tf", hcl.InitialPos)
	body := file.Body.(*hclsyntax.Body)
	set := func(key string, attr *hclsyntax.Attribute) {
		at := attr.Expr.Range()
		out[key] = reviewHCLText(string(src[at.Start.Byte:at.End.Byte]))
	}
	if strings.HasSuffix(name, ".tfvars") {
		for key, attr := range body.Attributes {
			set(key, attr)
		}
		return out, ""
	}
	for _, block := range body.Blocks {
		if block.Type == "variable" && len(block.Labels) == 1 {
			if attr := block.Body.Attributes["default"]; attr != nil {
				set(block.Labels[0], attr)
			}
		}
	}
	return out, ""
}

// declaresVariable reports whether src holds a variable block of this name.
func declaresVariable(src []byte, name string) bool {
	if extractor.ScanTerraformReads(src, []string{"var", "x"}).Unbounded != "" {
		return false
	}
	file, _ := hclsyntax.ParseConfig(src, "main.tf", hcl.InitialPos)
	return slices.ContainsFunc(file.Body.(*hclsyntax.Body).Blocks, func(b *hclsyntax.Block) bool {
		return b.Type == "variable" && len(b.Labels) == 1 && b.Labels[0] == name
	})
}

func terraformSettingRows(f ReviewSettingFile, in ReviewSettings) []ReviewSettingRow {
	if strings.HasSuffix(f.Path, ".tf.json") {
		return []ReviewSettingRow{settingRow(f.Path, "", ReviewUnreadable, nil)}
	}
	if f.Unread != "" {
		return []ReviewSettingRow{settingRow(f.Path, "", f.Unread, nil)}
	}
	old, why := terraformSettings(f.Path, f.Old)
	next, why2 := terraformSettings(f.Path, f.New)
	if why = cmp.Or(why2, why); why != "" {
		return []ReviewSettingRow{settingRow(f.Path, "", why, nil)}
	}
	var keys []string
	for key, v := range old {
		if other, ok := next[key]; !ok || other != v {
			keys = append(keys, key)
		}
	}
	for key := range next {
		if _, ok := old[key]; !ok {
			keys = append(keys, key)
		}
	}
	var rows []ReviewSettingRow
	for _, key := range keys {
		reason, declared := "", false
		if in.Partial {
			reason = "unread-file"
		}
		var readers []ReviewSettingReader
		for _, file := range in.Tree {
			if path.Dir(file.Path) != path.Dir(f.Path) || !ReviewTerraformFile(file.Path) || strings.Contains(path.Base(file.Path), ".tfvars") {
				continue
			}
			if file.Src == nil || strings.HasSuffix(file.Path, ".tf.json") {
				reason = ReviewUnreadable
				continue
			}
			declared = declared || declaresVariable(file.Src, key)
			read, why := readTerraformOccurrences(file.Src, "var."+key)
			if why != "" {
				reason = why
				continue
			}
			for _, at := range read.Ranges {
				readers = append(readers, ReviewSettingReader{file.Path, int(at.Line)})
			}
			if len(read.Unknown) > 0 {
				reason = read.Unknown[0].Reason
			}
		}
		// A variables file that no module here declares is passed to another
		// one. A default is written in the declaration itself.
		if !declared && strings.Contains(path.Base(f.Path), ".tfvars") {
			reason = settingModuleNotFound
		}
		rows = append(rows, settingRow(f.Path, key, reason, readers))
	}
	return rows
}
