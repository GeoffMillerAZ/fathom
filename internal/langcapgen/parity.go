package langcapgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const (
	matrixPath = "pkg/lang/capabilities.json"
	debtPath   = "docs/bench/readings/library-excellence/lx-2-debt.json"
	planPath   = "docs/plans/library-excellence.md"
)

type debtEntry struct {
	Dialect    string `json:"dialect"`
	Capability string `json:"capability,omitempty"`
	Row        string `json:"row"`
	Reason     string `json:"reason,omitempty"`
}

// debtFileEntry is one line of the debt file: fact debt, or with View, view
// debt for a view and dialect. A view entry carries no capability.
type debtFileEntry struct {
	debtEntry
	View string `json:"view,omitempty"`
}

type pair struct{ dialect, capability string }

func (p pair) String() string { return p.dialect + "/" + p.capability }

var ringOneLanguages = strings.Fields("c cpp csharp go java javascript python rust typescript")

// The F2 tool rows identify the eight tools and their default closing rows.
var ringOneTools = map[string]string{
	"dockerfile": "LX-20", "docker-compose": "LX-22", "kubernetes": "LX-21",
	"helm": "LX-24", "kustomize": "LX-23", "terraform": "LX-25a",
	"cloudformation": "LX-30", "github-actions": "LX-26",
}

var ringTwo = strings.Fields("ansible bash gitlab-ci jenkinsfile justfile kotlin makefile openapi php protobuf ruby sql swift taskfile")

// Ruled 2026-12-24: the docspan cell of these tool documents may read
// not-applicable, with this reason. Helm is not listed because helm-docs binds
// a comment to a values key.
const noDocBinder = "No native tool binds a documentation comment to an entry."

var docBinderless = strings.Fields("ansible cloudformation docker-compose dockerfile github-actions gitlab-ci kubernetes kustomize")

// Ruled 2026-12-24: the signature cell of these two tool documents may read
// not-applicable, with this reason.
const noEntrySignature = "Extract gives a tool document entry an empty signature by design."

var signatureless = []string{"package-json", "taskfile"}

var planRow = regexp.MustCompile(`(?m)^- \[([ x-])\] (LX-[0-9]+[a-z]?) (.*?)\{id: (LX-[0-9]+[a-z]?)(?:,|\})`)
var parityPair = regexp.MustCompile(`\[parity: ([a-z0-9-]+)/([a-z0-9-]+)\]`)

// CheckParity uses source evidence and the actual shipped matrix, then requires
// exact debt coverage against F2's closing work.
func CheckParity(root fs.FS) (int, error) {
	rows, err := checkParity(func(path string) ([]byte, error) { return fs.ReadFile(root, path) })
	return len(rows), err
}

type readSource func(string) ([]byte, error)

func checkParity(read readSource) ([]debtEntry, error) {
	input, err := decodeFile[registry](read, inputPath)
	if err != nil {
		return nil, err
	}
	generated, err := build(read, input)
	if err != nil {
		return nil, err
	}
	matrix, err := read(matrixPath)
	if err != nil {
		return nil, err
	}
	want, err := marshalTable(generated)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(matrix, want) {
		return nil, fmt.Errorf("%s is stale: run go generate ./pkg/lang", matrixPath)
	}

	fileRows, err := decodeFile[[]debtFileEntry](read, debtPath)
	if err != nil {
		return nil, err
	}
	if fileRows == nil {
		return nil, fmt.Errorf("%s must contain a JSON array", debtPath)
	}
	plan, err := read(planPath)
	if err != nil {
		return nil, err
	}
	planRows := map[string]string{}
	ringTwoClosers := map[pair]string{}
	for _, match := range planRow.FindAllStringSubmatch(string(plan), -1) {
		if match[2] != match[4] || planRows[match[2]] != "" {
			return nil, fmt.Errorf("invalid or duplicate plan row %s", match[2])
		}
		planRows[match[2]] = match[1]
		if match[1] != " " {
			continue
		}
		for _, ref := range parityPair.FindAllStringSubmatch(match[3], -1) {
			key := pair{ref[1], ref[2]}
			if !slices.Contains(ringTwo, key.dialect) || ringTwoClosers[key] != "" {
				return nil, fmt.Errorf("%s: invalid or duplicate ring 2 closing authorization", key)
			}
			ringTwoClosers[key] = match[2]
		}
	}
	var rows []debtEntry
	var viewRows []debtFileEntry
	for _, row := range fileRows {
		if row.View != "" || row.Capability == "" {
			viewRows = append(viewRows, row)
		} else {
			rows = append(rows, row.debtEntry)
		}
	}
	debt := map[pair]string{}
	for _, row := range rows {
		key := pair{row.Dialect, row.Capability}
		if _, exists := debt[key]; exists {
			return nil, fmt.Errorf("%s: duplicate debt", key)
		}
		if planRows[row.Row] != " " {
			return nil, fmt.Errorf("%s: %s is not an open closing row", key, row.Row)
		}
		debt[key] = row.Row
	}
	if err := checkRings(read, generated, input, debt, ringTwoClosers); err != nil {
		return nil, err
	}
	for _, row := range rows {
		key := pair{row.Dialect, row.Capability}
		if _, exists := debt[key]; exists {
			return nil, fmt.Errorf("%s: debt does not name an applicable unmeasured pair in an active ring", key)
		}
	}
	if err := checkViewDebt(generated, viewRows, planRows); err != nil {
		return nil, err
	}
	return rows, nil
}

// checkViewDebt holds view debt to its own grammar. Fact debt stays exact on
// its own. A view entry names a view and dialect in the matrix, an open row,
// and a view that is applicable and below proven. Every capped cell needs an
// entry, whether or not its cap changes the derived state, so no reading's
// limit goes unowned. A shipped any-of view that reads proven or partial cites
// a reading for every such cell.
func checkViewDebt(matrix table, rows []debtFileEntry, planRows map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(matrix.ViewFallback)) {
		fallback := matrix.ViewFallback[name]
		if planRows[fallback.Row] != " " {
			return fmt.Errorf("%s: view fallback row %s is not an open closing row", name, fallback.Row)
		}
	}
	owed := map[pair]bool{}
	for _, row := range rows {
		key := pair{row.Dialect, row.View}
		_, known := matrix.viewByName(row.View)
		switch {
		case row.Capability != "" && row.View != "":
			return fmt.Errorf("%s: debt names both a capability and a view", key)
		case row.View == "":
			return fmt.Errorf("%s/%s: debt names neither a capability nor a view", row.Dialect, row.Capability)
		case !known:
			return fmt.Errorf("%s: view debt for an unknown view", key)
		case matrix.Dialects[row.Dialect] == nil:
			return fmt.Errorf("%s: view debt for an unknown dialect", key)
		case row.Row == "":
			return fmt.Errorf("%s: view debt needs a closing row", key)
		case planRows[row.Row] != " ":
			return fmt.Errorf("%s: %s is not an open closing row", key, row.Row)
		case owed[key]:
			return fmt.Errorf("%s: duplicate view debt", key)
		}
		owed[key] = true
		switch matrix.FinalViewState(row.Dialect, row.View) {
		case "proven":
			return fmt.Errorf("%s: view debt on a proven view", key)
		case "not-applicable":
			return fmt.Errorf("%s: view debt on a not-applicable view", key)
		case "ceiling":
			return fmt.Errorf("%s: view debt on a ceiling view", key)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(matrix.ViewEvidence)) {
		for _, e := range matrix.ViewEvidence[id] {
			v, _ := matrix.viewByName(e.View)
			if matrix.derivedViewState(id, v) == "not-applicable" {
				return fmt.Errorf("%s/%s: view evidence on a not-applicable view", id, e.View)
			}
			if e.Cap != "" && !owed[pair{id, e.View}] {
				return fmt.Errorf("%s/%s: a capped view needs view debt", id, e.View)
			}
		}
	}
	for _, v := range matrix.Views {
		if v.Delivery != "shipped" || len(v.AnyOf) == 0 {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(matrix.Dialects)) {
			state := matrix.FinalViewState(id, v.Name)
			if state != "proven" && state != "partial" {
				continue
			}
			if !slices.ContainsFunc(matrix.ViewEvidence[id], func(e viewEvidence) bool { return e.View == v.Name }) {
				return fmt.Errorf("%s/%s: a shipped any-of view at %s needs view evidence", id, v.Name, state)
			}
		}
	}
	return nil
}

func decodeFile[T any](read readSource, path string) (T, error) {
	var value T
	b, err := read(path)
	if err != nil {
		return value, err
	}
	var raw json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return value, fmt.Errorf("%s: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&value); err != nil {
		return value, fmt.Errorf("%s: %w", path, err)
	}
	return value, nil
}

func checkRings(read readSource, matrix table, input registry, debt, ringTwoClosers map[pair]string) error {
	ringOne := slices.Clone(ringOneLanguages)
	for id := range ringOneTools {
		ringOne = append(ringOne, id)
	}
	slices.Sort(ringOne)
	if len(matrix.Rings) != 2 || matrix.Rings[0].Number != 1 || matrix.Rings[1].Number != 2 ||
		!slices.Equal(matrix.Rings[0].Dialects, ringOne) || !slices.Equal(matrix.Rings[1].Dialects, ringTwo) {
		return fmt.Errorf("matrix rings differ from LX-D4")
	}
	// Defaults supply existing F2 states. New facts need explicit states per
	// dialect, so expanding the registry cannot silently create blanket debt.
	explicit := map[pair]bool{}
	for _, r := range input.Evidence {
		for _, id := range r.Dialects {
			explicit[pair{id, r.Name}] = true
		}
	}
	for _, name := range strings.Fields("check deps docspan inputs links read refline resources signature span unresolved") {
		if !slices.Contains(matrix.Facts, name) {
			return fmt.Errorf("missing F2 fact %s", name)
		}
	}
	if err := checkRing(read, matrix, ringOne, true, explicit, debt, nil); err != nil {
		return err
	}
	for _, id := range ringOne {
		if slices.ContainsFunc(matrix.Dialects[id], func(f fact) bool {
			return f.Name != "module" && f.State == "unmeasured"
		}) {
			return nil
		}
	}
	return checkRing(read, matrix, ringTwo, false, explicit, debt, ringTwoClosers)
}

func checkRing(read readSource, matrix table, dialects []string, first bool, explicit map[pair]bool, debt, closers map[pair]string) error {
	for _, id := range dialects {
		for _, f := range matrix.Dialects[id] {
			if f.Name == "module" {
				continue
			}
			key := pair{id, f.Name}
			applicable, known, closer := f2(key)
			exempt := f.Name == "docspan" && f.State == "not-applicable" &&
				f.Reason == noDocBinder && slices.Contains(docBinderless, id)
			exempt = exempt || f.Name == "signature" && f.State == "not-applicable" &&
				f.Reason == noEntrySignature && slices.Contains(signatureless, id)
			if !first {
				closer = closers[key]
				if f.State == "not-applicable" && !exempt {
					return fmt.Errorf("%s: ring 2 requires an applicable state", key)
				}
				applicable = true // Ring 2 has no approved applicability exclusions yet.
			}
			switch {
			case !known && !explicit[key]:
				return fmt.Errorf("%s: missing explicit state for new fact", key)
			case known && applicable && f.State == "not-applicable" && !exempt:
				return fmt.Errorf("%s: F2 requires an applicable state", key)
			case known && !applicable && f.State != "not-applicable":
				return fmt.Errorf("%s: F2 requires not-applicable", key)
			}
			if f.State == "ceiling" && first {
				if err := checkCensus(read, f, closer); err != nil {
					return fmt.Errorf("%s: %w", key, err)
				}
			}
			if f.State != "unmeasured" {
				continue
			}
			row, exists := debt[key]
			if !exists {
				return fmt.Errorf("%s: unlisted unmeasured pair", key)
			}
			if closer == "" {
				return fmt.Errorf("%s: no approved closing row", key)
			}
			if row != closer {
				return fmt.Errorf("%s: closing row %s, want %s", key, row, closer)
			}
			delete(debt, key)
		}
	}
	return nil
}

// These rows call for a census before a ceiling. Use the plan's named
// reading and its recorded verdict, so a citation to adjacent work, or to a
// draft at the right path, does not clear the debt.
func checkCensus(read readSource, f fact, row string) error {
	readings := map[string]string{
		"LX-10": "lx-10-refline.md", "LX-11": "lx-11-span.md",
		"LX-12": "lx-12-unresolved.md", "LX-13": "lx-13-go-deps.md",
		"LX-14": "lx-14-rust-deps.md", "LX-15": "lx-15-java-deps.md",
		"LX-16": "lx-16-deps-census.md", "LX-24": "lx-24-helm.md",
		"LX-28": "lx-28-tool-spans.md", "LX-31": "lx-31-tool-deps.md",
		"LX-32": "lx-32-kubernetes-resources.md",
	}
	path, required := readings[row]
	if !required {
		return nil
	}
	path = "docs/bench/readings/library-excellence/" + path
	if slices.Contains(f.Evidence, citation{Path: path}) {
		b, err := read(path)
		if err != nil {
			return err
		}
		for line := range strings.Lines(string(b)) {
			verdict, ok := strings.CutPrefix(strings.TrimSpace(line), row+" verdict: ")
			if ok && (verdict == "PASS" || verdict == "CEILING" || (row == "LX-16" && verdict == "CENSUS COMPLETE")) {
				return nil
			}
		}
	}
	return fmt.Errorf("ceiling needs %s census evidence in %s", row, path)
}

func f2(key pair) (applicable, known bool, closer string) {
	tool := ringOneTools[key.dialect]
	switch key.capability {
	case "read":
		return true, true, ""
	case "span":
		switch key.dialect {
		case "c", "cpp", "csharp", "typescript":
			return true, true, "LX-11"
		case "docker-compose", "kubernetes", "helm", "kustomize", "cloudformation", "github-actions":
			return true, true, "LX-28"
		default:
			return true, true, ""
		}
	case "signature":
		return tool == "" || key.dialect == "terraform", true, ""
	case "fingerprint":
		return tool == "", true, "LX-54"
	case "refline":
		// F5-R4 assigns these routes to the rows that deliver them.
		if key.dialect == "kubernetes" || key.dialect == "helm" {
			return true, true, tool
		}
		return true, true, "LX-10"
	case "unresolved":
		return true, true, "LX-12"
	case "check":
		return true, true, "LX-3"
	case "docspan":
		if tool != "" {
			return true, true, "LX-29"
		}
		return true, true, "LX-6"
	case "links", "inputs":
		if key == (pair{dialect: "terraform", capability: "links"}) {
			return true, true, "LX-50" // T20 scopes graph admission to the graph consumer.
		}
		return tool != "", true, tool
	case "deps":
		var row string
		switch key.dialect {
		case "kubernetes":
			// T12 keeps cluster object coupling in links.
			return false, true, ""
		case "docker-compose", "github-actions", "kustomize":
			// T22 keeps tool file loads in links.
			return false, true, ""
		case "go":
			row = "LX-13"
		case "rust":
			row = "LX-14"
		case "java":
			row = "LX-15"
		case "c", "cpp", "csharp":
			row = "LX-16"
		case "dockerfile", "python", "javascript", "typescript":
			// Already measured under F2, with no debt authorized.
		default:
			row = "LX-31"
		}
		return true, true, row
	case "unit":
		// LX-41 D4: membership for each ring 1 language with a dependency
		// reader, and Helm charts by location (T18-R4). Languages without a
		// reader close with that reader's row. The other tools are matrix
		// debt on LX-41 itself, since several tool rows are already closed.
		switch key.dialect {
		case "rust":
			return true, true, "LX-14"
		case "java":
			return true, true, "LX-15"
		case "c", "cpp", "csharp":
			return true, true, "LX-16"
		}
		return true, true, "LX-41"
	case "resources":
		if key.dialect == "kubernetes" {
			return true, true, "LX-32"
		}
		return key.dialect == "terraform" || key.dialect == "cloudformation", true, ""
	default:
		return false, false, ""
	}
}
