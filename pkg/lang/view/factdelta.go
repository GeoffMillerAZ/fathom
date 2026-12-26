package view

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// FactDelta is the change between the facts of two trees. It names positions
// and keys and never a value. No row under a path means nothing changed there
// only when no unknown row covers it.
type FactDelta struct {
	Changes []FactChange  `json:"changes"`
	Unknown []FactUnknown `json:"unknown"`
}

// FactChange is one added, removed or changed fact. Key is the written key
// with list indexes as "[]", Template the catalog template that covers it. A
// line is 0 on the side that does not have the fact.
type FactChange struct {
	Path     string `json:"path"`
	Entity   string `json:"entity"`
	Template string `json:"template"`
	Key      string `json:"key"`
	Change   string `json:"change"`
	OldLine  int    `json:"old_line"`
	NewLine  int    `json:"new_line"`
}

// FactUnknown is a fact family of a file that could not be compared. An empty
// Template covers every family of the path, and a Template ending in ".*"
// every key under it. Under image.* a Dockerfile may still list the changes of
// the stages that were read. An empty Entity with a Template covers the whole file.
type FactUnknown struct {
	Path     string `json:"path"`
	Entity   string `json:"entity"`
	Template string `json:"template"`
	Reason   string `json:"reason"`
}

const (
	factReference = "gha.uses.reference"
	factPinClass  = "gha.uses.pin_class"
)

var listIndex = regexp.MustCompile(`\.[0-9]+(\.|$)`)

// DiffFacts compares the facts of two trees, file by file. A path in one slice
// only is an added or a removed file, so the caller names an unread file with
// its Err and never leaves it out. Values are compared as a multiset under the
// entity and key, so an item inserted in a list marks no other item changed.
// Images that only changed order are unknown under image.*.
// One old and one new value under a key is a change. A rename is a removal and
// an addition.
func DiffFacts(oldFiles, newFiles []FileResult) FactDelta {
	out := FactDelta{Changes: []FactChange{}, Unknown: []FactUnknown{}}
	catalog, err := coverage.LoadFactCatalog()
	if err != nil {
		out.Unknown = append(out.Unknown, FactUnknown{Path: ".", Reason: "catalog-unreadable"})
		return out
	}
	d := factDiffer{catalog: catalog, dialects: map[string]bool{}, out: &out}
	for _, key := range catalog.Keys {
		if key.Surface == coverage.SurfaceFact {
			for _, dialect := range key.Dialects {
				d.dialects[dialect] = true
			}
		}
	}
	pairs := map[string]*[2]*FileResult{}
	for side, files := range [2][]FileResult{oldFiles, newFiles} {
		for i := range files {
			if pairs[files[i].Path] == nil {
				pairs[files[i].Path] = &[2]*FileResult{}
			}
			pairs[files[i].Path][side] = &files[i]
		}
	}
	for path, pair := range pairs {
		d.file(path, pair)
	}
	slices.SortFunc(out.Changes, func(a, b FactChange) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Entity, b.Entity), cmp.Compare(a.Key, b.Key),
			cmp.Compare(a.Change, b.Change), cmp.Compare(a.OldLine, b.OldLine), cmp.Compare(a.NewLine, b.NewLine))
	})
	slices.SortFunc(out.Unknown, func(a, b FactUnknown) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Entity, b.Entity),
			cmp.Compare(a.Template, b.Template), cmp.Compare(a.Reason, b.Reason))
	})
	out.Unknown = slices.Compact(out.Unknown)
	return out
}

type factDiffer struct {
	catalog  *coverage.FactCatalog
	dialects map[string]bool
	out      *FactDelta
}

// fileCoverage is one side's record for every fact family of a file.
func (d *factDiffer) fileCoverage(file *FileResult) coverage.Record {
	record := coverage.Record{Scope: coverage.ScopeFile, Family: "facts", State: coverage.Vouched}
	if file == nil {
		return record
	}
	ground := func(code coverage.Code) { record.Grounds = append(record.Grounds, code) }
	switch result := file.Result; {
	case file.Err != "":
		ground(coverage.Code(file.Err))
	case result.Skipped != "":
		ground(coverage.Code(result.Skipped))
	case d.dialects[result.Dialect]:
		if result.Incomplete {
			ground(coverage.CodeIncomplete)
		}
		// A count with no positions is a grammar known to reject valid text
		// (Dockerfile), which says nothing about the file. Its fact parser
		// reports its own failures.
		if result.SyntaxErrorCount > 0 && result.SyntaxErrors != nil {
			ground(coverage.CodeSyntaxError)
		}
	}
	return record
}

// holdsFacts is false for a file that was read by a dialect with no facts. A
// file that was not read, for any reason, may hold facts.
func (d *factDiffer) holdsFacts(file *FileResult) bool {
	return file != nil && (file.Err != "" || file.Result.Skipped != "" || d.dialects[file.Result.Dialect])
}

func (d *factDiffer) file(path string, pair *[2]*FileResult) {
	if !d.holdsFacts(pair[0]) && !d.holdsFacts(pair[1]) {
		return
	}
	met := coverage.MeetCoverage(d.fileCoverage(pair[0]), d.fileCoverage(pair[1]))
	if met.State != coverage.Vouched {
		for _, code := range met.Grounds {
			d.out.Unknown = append(d.out.Unknown, FactUnknown{Path: path, Reason: string(code)})
		}
		return
	}
	var sides [2]map[factGroup][]factValue
	var gaps []FactUnknown
	for i, file := range pair {
		sides[i] = map[factGroup][]factValue{}
		if file != nil {
			sides[i] = factGroups(file.Result)
			gaps = append(gaps, d.gaps(path, file.Result)...)
		}
	}
	groups := map[factGroup]bool{}
	for _, side := range sides {
		for group := range side {
			groups[group] = true
		}
	}
	// A tag or branch leaves only the pin class unread, and the reference
	// decides it. Equal references mean an equal pin class.
	gaps = slices.DeleteFunc(gaps, func(gap FactUnknown) bool {
		group := factGroup{gap.Entity, factReference}
		return gap.Reason == "tag-or-branch" && slices.EqualFunc(sides[0][group], sides[1][group], sameValue)
	})
	// A slot whose class was read leaves only its other keys unread, so the
	// gap says something only where a side holds one of them.
	gaps = slices.DeleteFunc(gaps, func(gap FactUnknown) bool {
		slot, ok := strings.CutSuffix(gap.Template, ".*")
		// Only an absent value is known to hide nothing. Every other reason
		// may hide a name that changed.
		if !ok || gap.Reason != "value-unavailable" {
			return false
		}
		if _, ok := d.catalog.Lookup(coverage.SurfaceFact, dialectOf(pair), strings.ReplaceAll(slot, "[]", ".0")+".value_class"); !ok {
			return false
		}
		for group := range groups {
			if covered([]FactUnknown{gap}, group) {
				return false
			}
		}
		return true
	})
	unread := idlUnreadSides(pair)
	for i, side := range unread.marks {
		for _, entity := range side {
			d.out.Unknown = append(d.out.Unknown, FactUnknown{path, entity, "idl.*", "idl-unread-" + sideNames[i]})
		}
	}
	d.out.Unknown = append(d.out.Unknown, gaps...)
	// Where both sides leave as many stages unread, the stages that were read
	// are still compared. factGroups holds the unread ones out.
	if unreadStages(pair[0]) == unreadStages(pair[1]) {
		gaps = slices.DeleteFunc(slices.Clone(gaps), func(gap FactUnknown) bool {
			return gap.Template == imageGroup && dialectOf(pair) == "dockerfile"
		})
	}
	renamed := idlRenamedRoutes(pair, sides)
	for group := range groups {
		if renamed[group] || covered(gaps, group) {
			continue
		}
		// Markers and imports say how to read the facts. They are none themselves.
		if group.key == "idl.unread" || group.key == "idl.import" {
			continue
		}
		before, after := sides[0][group], sides[1][group]
		idl := strings.HasPrefix(group.key, "idl.")
		// Nothing is absent from a part of a side that was not read.
		if idl && group.key != "idl.package" {
			hidden := false
			for i, values := range [2][]factValue{before, after} {
				if len(values) == 0 && unread.hides(i, group) {
					hidden = true
					d.out.Unknown = append(d.out.Unknown, FactUnknown{path, group.entity, "idl.*", "idl-unread-" + sideNames[i]})
				}
			}
			if hidden {
				continue
			}
		}
		template := group.key
		if group.key != imageGroup {
			entry, ok := d.catalog.Lookup(coverage.SurfaceFact, dialectOf(pair), strings.ReplaceAll(group.key, "[]", ".0"))
			if !ok {
				d.out.Unknown = append(d.out.Unknown, FactUnknown{path, group.entity, "", "unlisted-key"})
				continue
			}
			template = entry.Template
		}
		if slices.ContainsFunc(slices.Concat(before, after), func(v factValue) bool { return strings.Contains(v.value, "***") }) {
			if group.key == imageGroup {
				template = "image.*"
			}
			d.out.Unknown = append(d.out.Unknown, FactUnknown{path, group.entity, template, "value-withheld"})
			continue
		}
		if idl && len(before) == 1 && len(after) == 1 {
			if reason := idlUncompared(pair, before[0].value, after[0].value); reason != "" {
				if reason != idlSame {
					d.out.Unknown = append(d.out.Unknown, FactUnknown{path, group.entity, group.key, reason})
				}
				continue
			}
		}
		removed, added := unmatched(before, after)
		// The last Dockerfile stage ships and each container runs its own
		// image, so the images that stayed must also keep their order.
		if group.key == imageGroup && !keptOrder(before, after, removed, added) {
			d.out.Unknown = append(d.out.Unknown, FactUnknown{path, group.entity, imageGroup, "order-changed"})
		}
		row := func(key, template, change string, oldLine, newLine int) {
			d.out.Changes = append(d.out.Changes, FactChange{path, group.entity, template, key, change, oldLine, newLine})
		}
		changed := len(removed) == 1 && len(added) == 1
		// A file on both sides that gains or loses its package changed it.
		if group.key == "idl.package" && pair[0] != nil && pair[1] != nil && len(removed)+len(added) == 1 {
			was, is := 0, 0
			if len(removed) == 1 {
				was = removed[0].line
			} else {
				is = added[0].line
			}
			row(group.key, template, DeltaChanged, was, is)
			continue
		}
		if group.key != imageGroup {
			if changed {
				row(group.key, template, DeltaChanged, removed[0].line, added[0].line)
				continue
			}
			for _, v := range removed {
				row(group.key, template, DeltaRemoved, v.line, 0)
			}
			for _, v := range added {
				row(group.key, template, DeltaAdded, 0, v.line)
			}
			continue
		}
		if changed {
			was, is := removed[0].parts(), added[0].parts()
			for _, key := range imageKeys {
				if was[key] != is[key] {
					row(key, key, DeltaChanged, removed[0].line, added[0].line)
				}
			}
			continue
		}
		for _, v := range removed {
			for key, part := range v.parts() {
				if part != "" {
					row(key, key, DeltaRemoved, v.line, 0)
				}
			}
		}
		for _, v := range added {
			for key, part := range v.parts() {
				if part != "" {
					row(key, key, DeltaAdded, 0, v.line)
				}
			}
		}
	}
}

func dialectOf(pair *[2]*FileResult) string {
	for _, file := range []*FileResult{pair[1], pair[0]} {
		if file != nil && file.Result.Dialect != "" {
			return file.Result.Dialect
		}
	}
	return ""
}

type factGroup struct{ entity, key string }

type factValue struct {
	value string
	line  int
}

func sameValue(a, b factValue) bool { return a.value == b.value }

// The image keys describe one written reference, so they are matched as one
// value: each key matched alone could pair the parts of two images.
const imageGroup = "image.*"

var imageKeys = []string{"image.digest", "image.pin_class", "image.registry", "image.repository", "image.tag", "image.value_class"}

// parts splits a joined image value back into its keys.
func (v factValue) parts() map[string]string {
	out := map[string]string{}
	for _, field := range strings.Split(v.value, "\x00") {
		key, value, _ := strings.Cut(field, "\x01")
		out[key] = value
	}
	return out
}

// fileOwners is the entities that stand for a whole file under a written
// display name: a composite action is named by its "name".
func fileOwners(result lang.Result) map[string]bool {
	owners := map[string]bool{}
	for _, symbol := range result.Symbols {
		if symbol.Kind == "GHAActionDef" {
			owners[symbol.Key] = true
		}
	}
	return owners
}

// entityOf drops the entity where it is positional or spells a value: a
// Dockerfile stage is numbered or named after its image, and a workflow or an
// action is the one owner of its file under a display name.
func entityOf(dialect string, owners map[string]bool, entity, key string) string {
	if dialect == "dockerfile" || owners[entity] ||
		strings.HasPrefix(key, "gha.workflow.") || strings.HasPrefix(key, "gha.workflow_call.") {
		return ""
	}
	return entity
}

// factGroups collects the values of one file under entity and key, in line
// order.
func factGroups(result lang.Result) map[factGroup][]factValue {
	out := map[factGroup][]factValue{}
	images := map[factGroup]map[int][]string{}
	unread, owners := unreadStageLines(result), fileOwners(result)
	for _, fact := range result.Facts {
		if unread[fact.Line] && slices.Contains(imageKeys, fact.Key) {
			continue
		}
		// "gha.workflow_call" is itself a key, so it is tested as a prefix.
		entity := entityOf(result.Dialect, owners, fact.Entity, fact.Key+".")
		if slices.Contains(imageKeys, fact.Key) {
			group := factGroup{entity, imageGroup}
			if images[group] == nil {
				images[group] = map[int][]string{}
			}
			images[group][fact.Line] = append(images[group][fact.Line], fact.Key+"\x01"+fact.Value)
			continue
		}
		group := factGroup{entity, collapseIndexes(fact.Key)}
		out[group] = append(out[group], factValue{fact.Value, fact.Line})
	}
	for group, lines := range images {
		for line, fields := range lines {
			slices.Sort(fields)
			out[group] = append(out[group], factValue{strings.Join(fields, "\x00"), line})
		}
	}
	for _, values := range out {
		slices.SortFunc(values, func(a, b factValue) int {
			return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.value, b.value))
		})
	}
	return out
}

// collapseIndexes writes each list index of a key as "[]".
func collapseIndexes(key string) string {
	for listIndex.MatchString(key) {
		key = listIndex.ReplaceAllString(key, "[]$1")
	}
	return key
}

// unreadStageLines is the lines of the Dockerfile stages whose base was not
// read.
func unreadStageLines(result lang.Result) map[int]bool {
	lines := map[int]bool{}
	for _, u := range result.Unresolved {
		if result.Dialect == "dockerfile" && u.Edge == "docker.from" {
			lines[u.Line] = true
		}
	}
	return lines
}

func unreadStages(file *FileResult) int {
	if file == nil {
		return 0
	}
	return len(unreadStageLines(file.Result))
}

// unmatched returns the values of each side that the other does not hold,
// counting repeats.
func unmatched(before, after []factValue) (removed, added []factValue) {
	left := map[string]int{}
	for _, v := range after {
		left[v.value]++
	}
	matched := map[string]int{}
	for _, v := range before {
		if left[v.value] > 0 {
			left[v.value]--
			matched[v.value]++
			continue
		}
		removed = append(removed, v)
	}
	for _, v := range after {
		if matched[v.value] > 0 {
			matched[v.value]--
			continue
		}
		added = append(added, v)
	}
	return removed, added
}

// maxOrderCells bounds the table keptOrder fills. Above it, a list whose first
// pairing differs in order counts as reordered.
const maxOrderCells = 1 << 22

// keptOrder reports whether the values that stayed are in the same order on
// both sides. Equal values are interchangeable, so the longest common
// subsequence decides, not the copies that unmatched happened to pair.
func keptOrder(before, after, removed, added []factValue) bool {
	if slices.EqualFunc(without(before, removed), without(after, added), sameValue) {
		return true
	}
	if len(before)*len(after) > maxOrderCells {
		return false
	}
	longest := make([]int, len(after)+1)
	for _, b := range before {
		diagonal := 0
		for i, a := range after {
			above := longest[i+1]
			if sameValue(b, a) {
				longest[i+1] = diagonal + 1
			} else {
				longest[i+1] = max(above, longest[i])
			}
			diagonal = above
		}
	}
	return longest[len(after)] == len(before)-len(removed)
}

// without returns the values that are not on the lines of the dropped ones.
func without(values, dropped []factValue) []factValue {
	return slices.DeleteFunc(slices.Clone(values), func(v factValue) bool { return slices.Contains(dropped, v) })
}

// gaps names the families one side's unresolved rows leave unread.
func (d *factDiffer) gaps(path string, result lang.Result) []FactUnknown {
	var out []FactUnknown
	owners := fileOwners(result)
	for _, u := range result.Unresolved {
		add := func(template string) {
			out = append(out, FactUnknown{path, entityOf(result.Dialect, owners, u.From, u.Edge+"."), template, u.Reason})
		}
		switch {
		case u.Edge == "docker.from", u.Edge == "runs":
			add(imageGroup)
		case u.Edge == factPinClass:
			add(factPinClass)
			if u.Reason != "tag-or-branch" {
				add(factReference)
			}
		case strings.HasSuffix(u.Edge, ".permissions"):
			add(u.Edge)
			add(u.Edge + ".*")
		default:
			if entry, ok := d.catalog.Lookup(coverage.SurfaceFact, result.Dialect, u.Edge); ok {
				add(entry.Template)
			} else if edge := collapseIndexes(u.Edge); d.parentOfKeys(result.Dialect, edge) {
				// A map, list or slot that was not read hides every key under it.
				add(edge + ".*")
			}
		}
	}
	return out
}

// parentOfKeys reports whether a fact template of the dialect lies under the
// edge, which has its list indexes collapsed. A "{...}" segment matches any
// one segment, and one ending in "...}" everything from there.
func (d *factDiffer) parentOfKeys(dialect, edge string) bool {
	parts := strings.Split(edge, ".")
	return slices.ContainsFunc(d.catalog.Keys, func(key coverage.FactKey) bool {
		if key.Surface != coverage.SurfaceFact || !slices.Contains(key.Dialects, dialect) {
			return false
		}
		segments := strings.Split(strings.ReplaceAll(key.Template, ".{index}", "[]"), ".")
		for i, part := range parts {
			if i >= len(segments) {
				return false
			}
			if strings.HasSuffix(segments[i], "...}") {
				return true
			}
			want, list := strings.CutSuffix(segments[i], "[]")
			got, indexed := strings.CutSuffix(part, "[]")
			if indexed && !list || got != want && !strings.HasPrefix(want, "{") {
				return false
			}
		}
		return len(parts) < len(segments)
	})
}

// covered reports whether an unknown row speaks for the group.
func covered(gaps []FactUnknown, group factGroup) bool {
	return slices.ContainsFunc(gaps, func(gap FactUnknown) bool {
		if gap.Entity != "" && gap.Entity != group.entity {
			return false
		}
		if under, ok := strings.CutSuffix(gap.Template, ".*"); ok && gap.Template != imageGroup {
			rest, ok := strings.CutPrefix(group.key, under)
			// The class of a slot that is itself unread is still a read fact.
			return ok && rest != ".value_class" && (strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "[]"))
		}
		return gap.Template == group.key
	})
}

var sideNames = [2]string{"old", "new"}

var openAPIOperationEntity = regexp.MustCompile(`^(.*?\.)?(?:GET|PUT|POST|DELETE|OPTIONS|HEAD|PATCH|TRACE) (.*)$`)

var pathParameter = regexp.MustCompile(`\{[^}]*\}`)

// idlRenamedRoutes is the operations that only changed the name of a path
// parameter. OpenAPI reads such paths as one, so they are no change.
func idlRenamedRoutes(pair *[2]*FileResult, sides [2]map[factGroup][]factValue) map[factGroup]bool {
	out := map[factGroup]bool{}
	if dialectOf(pair) != "openapi" {
		return out
	}
	var only [2]map[string][]factGroup
	for i := range sides {
		only[i] = map[string][]factGroup{}
		for group := range sides[i] {
			if _, both := sides[1-i][group]; !both && group.key == "idl.operation" {
				same := pathParameter.ReplaceAllString(group.entity, "{}")
				only[i][same] = append(only[i][same], group)
			}
		}
	}
	for same, old := range only[0] {
		if len(old) == 1 && len(only[1][same]) == 1 {
			out[old[0]], out[only[1][same][0]] = true, true
		}
	}
	return out
}

// idlSides is what each side of an IDL file says it did not read.
type idlSides struct {
	openapi bool
	// marks is the entities that idl.unread names, "" for the whole file.
	marks [2][]string
	// declared is the entities a side states a type or an operation of.
	declared [2]map[string]bool
}

func idlUnreadSides(pair *[2]*FileResult) idlSides {
	out := idlSides{openapi: dialectOf(pair) == "openapi"}
	for i, file := range pair {
		out.declared[i] = map[string]bool{}
		if file == nil {
			continue
		}
		for _, f := range file.Result.Facts {
			switch f.Key {
			case "idl.unread":
				out.marks[i] = append(out.marks[i], f.Entity)
			case "idl.type", "idl.operation":
				out.declared[i][f.Entity] = true
			}
		}
	}
	return out
}

// hides reports whether a fact that side i does not hold may lie in a part of
// it that was not read. A marker covers its entity and what lies below it. A
// section of an OpenAPI document covers only what the side does not declare.
func (s idlSides) hides(i int, group factGroup) bool {
	operation := openAPIOperationEntity.FindStringSubmatch(group.entity)
	return slices.ContainsFunc(s.marks[i], func(mark string) bool {
		if mark == "" || mark == group.entity || strings.HasPrefix(group.entity, mark+".") {
			return true
		}
		if !s.openapi {
			return false
		}
		if operation != nil && (mark == operation[2] || mark == operation[1]+operation[2]) {
			return true
		}
		if s.declared[i][group.entity] {
			return false
		}
		switch mark {
		case "paths", "webhooks":
			return operation != nil
		case "components", "components.schemas", "definitions":
			return operation == nil
		}
		return false
	})
}

const idlSame = "same"

// idlUncompared reads two values of one IDL fact that the plain comparison
// would get wrong. It returns idlSame for no change, the reason they cannot be
// compared, and "" to compare them as written.
func idlUncompared(pair *[2]*FileResult, was, is string) string {
	unknown := func(v string) bool { return v == "unknown" || strings.Contains(v, "<unknown>") }
	switch a, b := unknown(was), unknown(is); {
	case a && !b:
		return "value-unread-old"
	case b && !a:
		return "value-unread-new"
	}
	const mark = "unresolved "
	wasShape, wasName, okWas := strings.Cut(was, mark)
	isShape, isName, okIs := strings.Cut(is, mark)
	if okWas != okIs {
		if okWas {
			return idlResolvedSame(pair, 1, is, 0, was)
		}
		return idlResolvedSame(pair, 0, was, 1, is)
	}
	if !okWas {
		return ""
	}
	wasName, wasMap := strings.CutSuffix(wasName, ">")
	isName, isMap := strings.CutSuffix(isName, ">")
	if wasShape != isShape || wasMap != isMap {
		return ""
	}
	last := func(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }
	switch {
	case wasName == isName && slices.Equal(idlContext(pair[0]), idlContext(pair[1])):
		return idlSame
	case last(wasName) == last(isName):
		return "type-name-unresolved"
	}
	return ""
}

// idlResolvedSame compares a type that side r declares in the file with a name
// that side u cannot resolve. Equal full names are no change. A name that could
// be that type by protobuf's scope rules cannot be compared.
func idlResolvedSame(pair *[2]*FileResult, r int, resolved string, u int, unresolved string) string {
	shape, written, _ := strings.Cut(unresolved, "unresolved ")
	written, isMap := strings.CutSuffix(written, ">")
	local, wasMap := strings.CutSuffix(resolved, ">")
	local, ok := strings.CutPrefix(local, shape)
	if !ok || isMap != wasMap || strings.ContainsAny(local, " ,<") {
		return ""
	}
	pkg := [2]string{}
	for i, file := range pair {
		for _, f := range file.Result.Facts {
			if f.Key == "idl.package" {
				pkg[i] = f.Value
			}
		}
	}
	full := strings.TrimPrefix(pkg[r]+"."+local, ".")
	name, rooted := strings.CutPrefix(written, ".")
	if name == full && (rooted || strings.Contains(name, ".") || pkg[u] == "") {
		return idlSame
	}
	if rooted {
		return ""
	}
	if name == full {
		return "type-name-unresolved"
	}
	// The name is read in the message, its parents and each part of the package.
	outer, ok := strings.CutSuffix(full, "."+name)
	if !ok {
		return ""
	}
	if strings.HasPrefix(pkg[u]+".", outer+".") || pkg[u] == "" || strings.HasPrefix(outer, pkg[u]+".") {
		return "type-name-unresolved"
	}
	return ""
}

// idlContext is what an unresolved name is read against: the package and the
// set of imports.
func idlContext(file *FileResult) []string {
	out := []string{}
	if file == nil {
		return out
	}
	for _, f := range file.Result.Facts {
		if f.Key == "idl.package" || f.Key == "idl.import" {
			out = append(out, f.Key+" "+f.Value)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
