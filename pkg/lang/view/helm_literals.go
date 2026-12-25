package view

import (
	"bytes"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/imagepin"
)

// The lists a chart template site belongs to.
const (
	helmListEnv        = "env"
	helmListContainers = "containers"
	helmListImage      = "image"
)

// helmLiteral is one site of a chart template. An empty text is a site only a
// render decides.
type helmLiteral struct {
	list, text, owner string
	line              int
}

var (
	// helmControl is an action that writes no text of its own.
	helmControl  = `\{\{-?\s*(?:(?:if|else|end|range|with|define|block|break|continue)\b|\$\w*\s*:?=)(?:[^}]|\}[^}])*\}\}`
	helmLead     = regexp.MustCompile(`^(\s*)(?:` + helmControl + `\s*)+`)
	helmTrail    = regexp.MustCompile(`(?:\s*` + helmControl + `)+\s*$`)
	helmComment  = regexp.MustCompile(`(?s)\{\{-?\s*/\*.*?\*/\s*-?\}\}`)
	helmIndent   = regexp.MustCompile(`\bn?indent\s+(\d+)`)
	helmKeyLine  = regexp.MustCompile(`^["']?([A-Za-z0-9_./-]+)["']?\s*:(?:\s+(.*)|(\{\{.*))?$`)
	helmKindName = regexp.MustCompile(`^[A-Za-z]+$`)
)

// helmManifest reports whether name is a template that writes a manifest of a
// chart in the tree. Helper files and NOTES.txt are not.
func helmManifest(name string, byPath map[string][]FileResult) bool {
	ext := path.Ext(name)
	if (ext != ".yaml" && ext != ".yml") || !helmTemplate(name) {
		return false
	}
	_, ok := helmChart(name, byPath)
	return ok
}

// helmFrame is one open key of a template. items says a list item was seen
// directly under it. waits says its value is on later lines and none came yet.
type helmFrame struct {
	indent       int
	key          string
	items, waits bool
}

// helmListOf is the list a key holds, or "" for another key.
func helmListOf(key string) string {
	switch key {
	case "env", "envFrom":
		return helmListEnv
	case "containers", "initContainers":
		return helmListContainers
	}
	return ""
}

// helmTemplateLiterals reads by line and indent the environment names and images
// a chart template writes. It renders nothing. A condition does not drop a site.
func helmTemplateLiterals(src []byte) []helmLiteral {
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	text := helmComment.ReplaceAllStringFunc(string(src), func(s string) string {
		return strings.Repeat("\n", strings.Count(s, "\n"))
	})
	var out []helmLiteral
	var stack []helmFrame
	var top []int // lines of actions outside every key of the open document
	owner, block := "", -1
	add := func(list, text string, line int) {
		out = append(out, helmLiteral{list: list, text: text, line: line})
	}
	// end closes a document. One with no written kind may be built by a helper.
	end := func(from int) {
		if owner == "" {
			for _, line := range top {
				add(helmListContainers, "", line)
			}
		}
		for i := from; i < len(out); i++ {
			out[i].owner = owner
		}
		stack, top, owner, block = nil, nil, "", -1
	}
	start := 0
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line, number := strings.TrimRight(lines[i], " \t\r"), i+1
		for strings.Count(line, "{{") > strings.Count(line, "}}") && i+1 < len(lines) {
			i++
			line += " " + strings.TrimSpace(lines[i])
		}
		if line == "---" || strings.HasPrefix(line, "--- ") {
			end(start)
			start = len(out)
			continue
		}
		line = helmTrail.ReplaceAllString(helmLead.ReplaceAllString(line, "$1"), "")
		rest := strings.TrimLeft(line, " ")
		indent := len(line) - len(rest)
		if rest == "" || rest[0] == '#' {
			continue
		}
		if block >= 0 && indent <= block {
			block = -1
		}
		if strings.HasPrefix(rest, "{{") {
			at := len(stack) - 1
			if m := helmIndent.FindStringSubmatch(rest); m != nil {
				// A list may sit at the column of its key, and so may the value
				// of a key that has none yet.
				n, _ := strconv.Atoi(m[1])
				for at >= 0 && (stack[at].indent > n || stack[at].indent == n && helmListOf(stack[at].key) == "" && !stack[at].waits) {
					at--
				}
			} else {
				// The helper picks its own column, so any open list may take its text.
				for at > 0 && helmListOf(stack[at].key) == "" {
					at--
				}
			}
			if at < 0 {
				top = append(top, number)
			} else if list := helmListOf(stack[at].key); list != "" {
				add(list, "", number)
			}
			if at >= 0 {
				stack[at].waits = false
			}
			continue
		}
		item := rest == "-" || strings.HasPrefix(rest, "- ")
		dash := indent
		for rest == "-" || strings.HasPrefix(rest, "- ") {
			trimmed := strings.TrimLeft(rest[1:], " ")
			indent += len(rest) - len(trimmed)
			rest = trimmed
		}
		for len(stack) > 0 && (item && stack[len(stack)-1].indent > dash || !item && stack[len(stack)-1].indent >= indent) {
			stack = stack[:len(stack)-1]
		}
		parent := helmFrame{}
		if len(stack) > 0 {
			if item {
				stack[len(stack)-1].items = true
			}
			parent = stack[len(stack)-1]
		}
		m := helmKeyLine.FindStringSubmatch(rest)
		if m == nil {
			// A line that is no key, such as a flow value or an action item,
			// hides the names of its list.
			if list := helmListOf(parent.key); list != "" && rest != "" && rest != "[]" {
				add(list, "", number)
			}
			continue
		}
		key, value := m[1], helmLineValue(m[2]+m[3])
		if len(stack) > 0 {
			stack[len(stack)-1].waits = false
		}
		stack = append(stack, helmFrame{indent: indent, key: key, waits: value == ""})
		if block < 0 && (strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">")) {
			block = indent
		}
		// Text inside a block scalar may or may not become a manifest.
		literal := func() string {
			if block >= 0 && indent > block || strings.Contains(value, "{{") || strings.ContainsAny(value, "|>*&{[") {
				return ""
			}
			return strings.Trim(value, `"'`)
		}
		empty := value == "" || value == "[]" || value == "{}" || value == "null" || value == "~" || value[0] == '&'
		switch {
		case key == "kind" && indent == 0 && helmKindName.MatchString(value):
			owner = value
		case key == "image":
			add(helmListImage, literal(), number)
		case key == "name" && parent.key == "env" && parent.items:
			add(helmListEnv, literal(), number)
		case key == "envFrom" && value != "[]":
			add(helmListEnv, "", number)
		case key == "env" && !empty:
			add(helmListEnv, "", number)
		case (key == "containers" || key == "initContainers") && !empty:
			add(helmListContainers, "", number)
		}
	}
	end(start)
	return out
}

// helmLineValue drops the comment of a one-line value.
func helmLineValue(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		if n := strings.IndexByte(value[1:], value[0]); n >= 0 {
			if tail := strings.TrimSpace(value[n+2:]); tail == "" || tail[0] == '#' {
				return value[:n+2]
			}
		}
		return value
	}
	if strings.HasPrefix(value, "#") {
		return ""
	}
	before, _, _ := strings.Cut(value, " #")
	return strings.TrimSpace(before)
}

// appendHelmLiterals lists the images of one chart template. A site only a
// render decides is unknown and carries no reference.
func appendHelmLiterals(out []InventoryEntry, file FileResult) []InventoryEntry {
	for _, found := range helmTemplateLiterals(file.Src) {
		if found.list == helmListEnv {
			continue
		}
		site := InputSite{Path: file.Path, Entity: found.owner, Fact: "helm.template." + found.list, Line: found.line}
		parts := imagepin.SplitImageReference(found.text)
		if found.text == "" || parts.Pin == "unknown" {
			out = append(out, InventoryEntry{Kind: InputImage, PinClass: "unknown", Source: site})
			continue
		}
		facts := inputFacts{}
		for _, field := range parts.Fields("literal") {
			facts["image."+field.Key] = []string{field.Value}
		}
		out = append(out, inventoryImage(site, facts))
	}
	return out
}
