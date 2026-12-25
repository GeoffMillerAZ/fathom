package change

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// HazardClass is one of a closed set. Provisional.
type HazardClass string

// The hazard classes. Provisional.
const (
	// PermissionWidened is a workflow job whose token is granted more on the
	// new side. A job block replaces the workflow block, and a scope that a
	// block does not list is none.
	PermissionWidened HazardClass = "permission-widened"
	// PinWeakened is an action that moved from a commit to another written
	// ref, or a base image whose pin class ranks lower.
	PinWeakened HazardClass = "pin-weakened"
	// ReplacementForecasted is what a resource schema states a changed
	// CloudFormation property does to its resource.
	ReplacementForecasted HazardClass = "replacement-forecast"
	// SuppressionAdded is a marker that silences a checker on the new side and
	// did not move there.
	SuppressionAdded HazardClass = "suppression-added"
)

// Hazard is one finding. Job is empty outside a workflow job. Tool, Rule and
// Ungraded are of an added suppression: an empty Rule silences all, and
// Ungraded marks a tool whose answers were not measured. Provisional.
type Hazard struct {
	Class   HazardClass `json:"class"`
	Path    string      `json:"path"`
	Job     string      `json:"job"`
	OldLine int         `json:"old_line"`
	NewLine int         `json:"new_line"`
	Tool    string      `json:"tool,omitempty"`
	Rule    string      `json:"rule,omitempty"`
	// Ungraded is set on a Terraform marker.
	Ungraded bool `json:"ungraded,omitempty"`
}

// HazardUnknown is a place where a class could not be decided. A line is 0
// where that side has no position. The path "." is the whole tree.
// Provisional.
type HazardUnknown struct {
	Class   HazardClass `json:"class"`
	Path    string      `json:"path"`
	Job     string      `json:"job"`
	OldLine int         `json:"old_line"`
	NewLine int         `json:"new_line"`
	Reason  string      `json:"reason"`
}

// HazardJob is a job the old side does not have. A new or renamed job is not
// a widening. Provisional.
type HazardJob struct {
	Path string `json:"path"`
	Job  string `json:"job"`
	Line int    `json:"line"`
}

// Hazards is what ReadHazards found. Provisional.
type Hazards struct {
	Findings []Hazard        `json:"findings"`
	Unknown  []HazardUnknown `json:"unknown"`
	NewJobs  []HazardJob     `json:"new_jobs"`
	// Replacements is one entry per changed CloudFormation property.
	Replacements []Replacement `json:"replacements"`
	// Semver is one entry per changed Go package, filled from ReadSurface.
	Semver []SurfaceChange `json:"semver"`
}

const (
	dialectActions    = "github-actions"
	dialectDockerfile = "dockerfile"

	reasonRepositoryDefault = "repository-default"
	reasonUnsupportedGrant  = "unsupported-permission-grant"
	reasonAmbiguousPair     = "ambiguous-pair"
	reasonTreeIncomplete    = "tree-incomplete"
	reasonDialectNotRead    = "dialect-not-read"
)

// ReadHazards reads the hazards of the changed files of two trees. It reads
// no tree itself. A replacement forecast reads the first catalog given, and
// without one every forecast is unknown. Provisional.
func ReadHazards(in view.ReviewInput, catalog ...*iac.Catalog) Hazards {
	h := Hazards{Findings: []Hazard{}, Unknown: []HazardUnknown{}, NewJobs: []HazardJob{}, Semver: []SurfaceChange{}}
	var schemas *iac.Catalog
	if len(catalog) > 0 {
		schemas = catalog[0]
	}
	h.Replacements = forecastReplacements(in, schemas)
	if !in.Delta.Complete {
		h.fileUnknown(".", reasonTreeIncomplete, PermissionWidened, PinWeakened, ReplacementForecasted, SuppressionAdded)
	}
	h.addedSuppressions(in)
	for _, f := range in.Files {
		h.file(f.Path, f.Path, f.Old, f.New)
	}
	// A move keeps the bytes. Only a file that becomes readable there is new.
	for _, m := range in.Moved {
		if dialectOfRead(m.Old) != dialectOfRead(m.New) {
			h.file(m.From, m.To, nil, m.New)
		}
	}
	slices.SortFunc(h.Findings, func(a, b Hazard) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Class, b.Class), cmp.Compare(a.Job, b.Job),
			cmp.Compare(a.NewLine, b.NewLine), cmp.Compare(a.OldLine, b.OldLine),
			cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Rule, b.Rule))
	})
	slices.SortFunc(h.Unknown, func(a, b HazardUnknown) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Class, b.Class), cmp.Compare(a.Job, b.Job),
			cmp.Compare(a.NewLine, b.NewLine), cmp.Compare(a.OldLine, b.OldLine), cmp.Compare(a.Reason, b.Reason))
	})
	h.Unknown = slices.Compact(h.Unknown)
	slices.SortFunc(h.NewJobs, func(a, b HazardJob) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Job, b.Job))
	})
	return h
}

func (h *Hazards) fileUnknown(name, reason string, classes ...HazardClass) {
	for _, class := range classes {
		h.Unknown = append(h.Unknown, HazardUnknown{Class: class, Path: name, Reason: reason})
	}
}

func dialectOfRead(r *view.ReviewRead) string {
	if r == nil {
		return ""
	}
	return r.Result.Dialect
}

// hazardClasses is the classes a file can carry, by its dialect or its name.
func hazardClasses(name string, r *view.ReviewRead) []HazardClass {
	base, ext := path.Base(name), path.Ext(name)
	yaml := ext == ".yml" || ext == ".yaml"
	switch {
	case r.Result.Dialect == dialectActions, yaml && strings.HasSuffix("/"+path.Dir(name), "/.github/workflows"):
		return []HazardClass{PermissionWidened, PinWeakened}
	case r.Result.Dialect == dialectDockerfile, yaml && strings.TrimSuffix(base, ext) == "action",
		base == "Dockerfile", suffixedDockerfile(name), ext == ".dockerfile":
		return []HazardClass{PinWeakened}
	}
	return nil
}

// unread is why one side of a file that can carry a hazard was not read.
func unread(r *view.ReviewRead) string {
	switch {
	case r.Err != "":
		return r.Err
	case r.Result.Skipped != "":
		return r.Result.Skipped
	case r.Result.Dialect != dialectActions && r.Result.Dialect != dialectDockerfile:
		return reasonDialectNotRead
	case r.Result.Incomplete:
		return "incomplete"
	// A count with no positions is a grammar that rejects valid text.
	case r.Result.SyntaxErrorCount > 0 && r.Result.SyntaxErrors != nil:
		return "syntax-error"
	}
	return ""
}

// file compares one file. A side the tree lacks is nil.
func (h *Hazards) file(oldName, newName string, before, after *view.ReviewRead) {
	if after == nil {
		return
	}
	readable := true
	for _, s := range []struct {
		name string
		read *view.ReviewRead
	}{{oldName, before}, {newName, after}} {
		if s.read == nil {
			continue
		}
		if classes := hazardClasses(s.name, s.read); classes != nil {
			if reason := unread(s.read); reason != "" {
				h.fileUnknown(newName, reason, classes...)
				readable = false
			}
		}
	}
	if !readable {
		return
	}
	var old hazardSide
	if before != nil {
		old = readSide(before)
	}
	side := readSide(after)
	h.permissions(newName, old, side)
	if before != nil {
		h.pins(newName, old, side)
	}
}

// grants is one permissions block. Levels are 0 none, 1 read, 2 write.
type grants struct {
	line, base  int
	scopes      map[string]int
	unsupported bool
}

func (g *grants) level(scope string) int {
	if level, ok := g.scopes[scope]; ok {
		return level
	}
	return g.base
}

// wider reports whether after grants a scope more than before does.
func wider(before, after *grants) bool {
	if after.base > before.base {
		return true
	}
	for _, scopes := range []map[string]int{before.scopes, after.scopes} {
		for scope := range scopes {
			if after.level(scope) > before.level(scope) {
				return true
			}
		}
	}
	return false
}

type hazardJob struct {
	line  int
	block *grants
}

// pinSite is one written use of an action or an image. A reason says the pin
// was not read.
type pinSite struct {
	job, id, ref, class, reason string
	kind                        view.InputKind
	line                        int
}

type hazardSide struct {
	workflow *grants
	jobs     map[string]hazardJob
	pins     []pinSite
}

func readSide(r *view.ReviewRead) hazardSide {
	side := hazardSide{jobs: map[string]hazardJob{}}
	names := map[string]string{}
	for _, s := range r.Result.Symbols {
		if s.Kind == "GHAJob" {
			names[s.Key] = s.Name
			side.jobs[s.Name] = hazardJob{line: s.Line}
		}
	}
	type site struct {
		entity string
		line   int
	}
	blocks := map[string]*grants{}
	block := func(entity, key string, line int) *grants {
		id := entity + "\x00" + key
		if blocks[id] == nil {
			blocks[id] = &grants{line: line, scopes: map[string]int{}}
		}
		return blocks[id]
	}
	reasons := map[site]string{}
	for _, u := range r.Result.Unresolved {
		switch u.Edge {
		case "gha.workflow.permissions", "gha.job.permissions":
			block(u.From, u.Edge, u.Line).unsupported = true
		case "gha.uses.pin_class", "runs", "docker.from":
			reasons[site{u.From, u.Line}] = u.Reason
		}
	}
	levels := map[string]int{"none": 0, "read": 1, "write": 2, "read-all": 1, "write-all": 2}
	uses := map[site]int{}
	var images []map[string]string
	var imageSites []site
	open := map[site]int{}
	for _, f := range r.Result.Facts {
		at := site{f.Entity, f.Line}
		switch {
		case f.Key == "gha.workflow.permissions", f.Key == "gha.job.permissions":
			g := block(f.Entity, f.Key, f.Line)
			g.line, g.base = f.Line, levels[f.Value]
		case strings.HasSuffix(f.Key, ".grant"):
			key, scope, ok := strings.Cut(strings.TrimSuffix(f.Key, ".grant"), ".permissions.")
			if ok {
				block(f.Entity, key+".permissions", f.Line).scopes[scope] = levels[f.Value]
			}
		case f.Key == "gha.uses.pin_class":
			// A local or container use has no reference and no ref to move.
			p := pinSite{job: names[f.Entity], class: f.Value, kind: view.InputGitHubActionsUse, line: f.Line}
			switch reason := reasons[at]; {
			case reason == "tag-or-branch":
				p.class = "ref"
			case f.Value == "unknown":
				p.reason = cmp.Or(reason, "unknown")
			}
			uses[at] = len(side.pins)
			side.pins = append(side.pins, p)
		case f.Key == "gha.uses.reference":
			if i, ok := uses[at]; ok {
				name, _, _ := strings.Cut(f.Value, "@")
				side.pins[i].id, side.pins[i].ref = strings.ToLower(name), f.Value
			}
		case strings.HasPrefix(f.Key, "image."):
			key := strings.TrimPrefix(f.Key, "image.")
			i, ok := open[at]
			if ok {
				_, ok = images[i][key]
				ok = !ok
			}
			if !ok {
				i = len(images)
				open[at] = i
				images = append(images, map[string]string{})
				imageSites = append(imageSites, at)
			}
			images[i][key] = f.Value
		}
	}
	for i, image := range images {
		at := imageSites[i]
		// "none" is scratch or an earlier stage, which pins nothing.
		if image["pin_class"] == "none" {
			continue
		}
		p := pinSite{job: names[at.entity], class: image["pin_class"], kind: view.InputImage, line: at.line}
		if p.class == "unknown" {
			p.reason = cmp.Or(reasons[at], image["value_class"], "unknown")
		} else {
			p.id = "image:" + image["registry"] + "/" + image["repository"]
			p.ref = p.id + ":" + image["tag"] + "@" + image["digest"]
		}
		side.pins = append(side.pins, p)
	}
	slices.SortStableFunc(side.pins, func(a, b pinSite) int { return cmp.Compare(a.line, b.line) })
	for entity, name := range names {
		job := side.jobs[name]
		job.block = blocks[entity+"\x00gha.job.permissions"]
		side.jobs[name] = job
	}
	for _, s := range r.Result.Symbols {
		if s.Kind == "GHAWorkflow" {
			side.workflow = blocks[s.Key+"\x00gha.workflow.permissions"]
		}
	}
	return side
}

// permissions compares the effective block of each job both sides have.
func (h *Hazards) permissions(name string, old, side hazardSide) {
	for job, now := range side.jobs {
		was, ok := old.jobs[job]
		if !ok {
			h.NewJobs = append(h.NewJobs, HazardJob{Path: name, Job: job, Line: now.line})
			continue
		}
		before, after := cmp.Or(was.block, old.workflow), cmp.Or(now.block, side.workflow)
		reason, oldLine, newLine := "", was.line, now.line
		for _, g := range []struct {
			block *grants
			line  *int
		}{{before, &oldLine}, {after, &newLine}} {
			switch {
			case g.block == nil:
				reason = reasonRepositoryDefault
			case g.block.unsupported:
				*g.line, reason = g.block.line, reasonUnsupportedGrant
			default:
				*g.line = g.block.line
			}
		}
		switch {
		case reason != "":
			h.Unknown = append(h.Unknown, HazardUnknown{Class: PermissionWidened, Path: name, Job: job,
				OldLine: oldLine, NewLine: newLine, Reason: reason})
		case wider(before, after):
			h.Findings = append(h.Findings, Hazard{Class: PermissionWidened, Path: name, Job: job,
				OldLine: oldLine, NewLine: newLine})
		}
	}
}

func weakens(before, after pinSite) bool {
	if before.kind == view.InputImage {
		return view.ReviewWeakened(before.kind, before.class, after.class) == view.ReviewYes
	}
	return before.class == "commit" && after.class != "commit"
}

type pinGroup struct{ job, id string }

// pins pairs the uses of one action or image in one job, and in line order.
// Equal refs are set aside first. What a removed job and a new job leave is
// then paired across them, since a job may be renamed.
func (h *Hazards) pins(name string, old, side hazardSide) {
	h.unreadPins(name, old.pins, side.pins)
	var sides [2]map[pinGroup][]pinSite
	for i, pins := range [2][]pinSite{old.pins, side.pins} {
		sides[i] = map[pinGroup][]pinSite{}
		for _, p := range pins {
			if p.id != "" && p.reason == "" {
				key := pinGroup{p.job, p.id}
				sides[i][key] = append(sides[i][key], p)
			}
		}
	}
	var renamed [2]map[pinGroup][]pinSite
	renamed[0], renamed[1] = map[pinGroup][]pinSite{}, map[pinGroup][]pinSite{}
	groups := map[pinGroup]bool{}
	for _, s := range sides {
		for g := range s {
			groups[g] = true
		}
	}
	for g := range groups {
		before, after := unequal(sides[0][g], sides[1][g])
		h.pair(name, before, after)
		_, inOld := old.jobs[g.job]
		_, inNew := side.jobs[g.job]
		key := pinGroup{id: g.id}
		if inOld && !inNew {
			renamed[0][key] = append(renamed[0][key], before...)
		}
		if inNew && !inOld {
			renamed[1][key] = append(renamed[1][key], after...)
		}
	}
	for g, before := range renamed[0] {
		after := renamed[1][g]
		for _, pins := range [][]pinSite{before, after} {
			slices.SortFunc(pins, func(a, b pinSite) int { return cmp.Compare(a.line, b.line) })
		}
		h.pair(name, before, after)
	}
}

// unequal drops the refs both sides write, one for one.
func unequal(before, after []pinSite) (removed, added []pinSite) {
	left := map[string]int{}
	for _, p := range after {
		left[p.ref]++
	}
	matched := map[string]int{}
	for _, p := range before {
		if left[p.ref] > 0 {
			left[p.ref]--
			matched[p.ref]++
		} else {
			removed = append(removed, p)
		}
	}
	for _, p := range after {
		if matched[p.ref] > 0 {
			matched[p.ref]--
		} else {
			added = append(added, p)
		}
	}
	return removed, added
}

// pair pairs in line order. It reads unknown where another pairing could
// answer differently: both sides hold unlike pins, or one side does and the
// counts differ.
func (h *Hazards) pair(name string, before, after []pinSite) {
	n := min(len(before), len(after))
	if n == 0 {
		return
	}
	// A side is unlike when which of its sites is taken changes an answer.
	var unlikeBefore, unlikeAfter bool
	for _, b := range before {
		for _, a := range after {
			unlikeBefore = unlikeBefore || weakens(b, a) != weakens(before[0], a)
			unlikeAfter = unlikeAfter || weakens(b, a) != weakens(b, after[0])
		}
	}
	if unlikeBefore && unlikeAfter || len(before) != len(after) && (unlikeBefore || unlikeAfter) {
		h.Unknown = append(h.Unknown, HazardUnknown{Class: PinWeakened, Path: name, Job: after[0].job,
			OldLine: before[0].line, NewLine: after[0].line, Reason: reasonAmbiguousPair})
		return
	}
	for i := range n {
		if weakens(before[i], after[i]) {
			h.Findings = append(h.Findings, Hazard{Class: PinWeakened, Path: name, Job: after[i].job,
				OldLine: before[i].line, NewLine: after[i].line})
		}
	}
}

// unreadPins states each use whose pin was not read, pairing the two sides of
// one job and reason in line order.
func (h *Hazards) unreadPins(name string, before, after []pinSite) {
	type key struct{ job, reason string }
	lines := map[key]*[2][]int{}
	for i, pins := range [2][]pinSite{before, after} {
		for _, p := range pins {
			if p.reason == "" {
				continue
			}
			k := key{p.job, p.reason}
			if lines[k] == nil {
				lines[k] = &[2][]int{}
			}
			lines[k][i] = append(lines[k][i], p.line)
		}
	}
	at := func(list []int, i int) int {
		if i < len(list) {
			return list[i]
		}
		return 0
	}
	for k, l := range lines {
		for i := range max(len(l[0]), len(l[1])) {
			h.Unknown = append(h.Unknown, HazardUnknown{Class: PinWeakened, Path: name, Job: k.job,
				OldLine: at(l[0], i), NewLine: at(l[1], i), Reason: k.reason})
		}
	}
}
