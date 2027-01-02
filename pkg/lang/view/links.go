package view

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// FileResult is the outcome of reading a repository-relative path. Err is
// empty when the reader returned Result, including a skipped or partial read.
type FileResult struct {
	Path   string
	Err    string
	Result lang.Result
	// Src is the file's bytes, read only where NeedsSource reports true.
	Src []byte
}

// LinkEnd names an endpoint. Key is empty for a file-level endpoint.
type LinkEnd struct {
	Path string `json:"path"`
	Key  string `json:"key"`
}

// Link is a cross-file candidate supported by the supplied source results.
// An unknown has a nil To and carries a reason. A linked or candidate link
// names the strategy that found its source evidence. A candidate is a match
// the source does not prove, such as two equal image names. An unmatched link
// has a nil To and says that nothing in the tree fits its source. A missing
// link has a nil To and names in Target the path that was read and holds
// nothing.
type Link struct {
	Family   string      `json:"family"`
	Edge     string      `json:"edge"`
	From     LinkEnd     `json:"from"`
	To       *LinkEnd    `json:"to"`
	Strategy string      `json:"strategy"`
	Line     int         `json:"line"`
	Status   string      `json:"status"`
	Reason   string      `json:"reason,omitempty"`
	Checks   []LinkCheck `json:"checks,omitempty"`
	// Provider is the provider whose blocks a provider link's check examines.
	// Such a link has a nil To.
	Provider string `json:"provider,omitempty"`
	// Operands are the written local path operands the link's target was
	// computed from (LX-55b), in the order the reader combines them, each
	// with its authored byte range or the reason it is withheld. Nil when
	// the link has no local operand (a remote reference) or the family
	// records none (Kubernetes, Kustomize).
	Operands []LinkOperand `json:"operands,omitempty"`
	// Range is the whole link as written, and Fragment reports a fragment in
	// its destination without the text. Only the markdown family sets them.
	Range    *lang.SourceRange `json:"range,omitempty"`
	Fragment bool              `json:"fragment,omitempty"`
	// Target is the path a missing link looked for. Only a missing link has it.
	Target *LinkEnd `json:"target,omitempty"`
	// OffByDefault reports a read that the chart's default values turn off.
	// Only the helm-values family sets it.
	OffByDefault bool `json:"off_by_default,omitempty"`
}

// LinkOperand is one operand of a link. Role is path (an include, an
// extends file, a uses value), context or dockerfile. Exactly one of Range
// and Withheld is set: Range is the operand's authored bytes, between the
// quotes of a quoted scalar, and no operand text is copied (a consumer
// reads the bytes); Withheld is one of the lang.Range reasons.
type LinkOperand struct {
	Role     string            `json:"role"`
	Range    *lang.SourceRange `json:"range,omitempty"`
	Withheld string            `json:"withheld,omitempty"`
}

// linkOperand builds an operand from a reader's carrier, or reports none.
func linkOperand(role string, r *lang.SourceRange, withheld string) (LinkOperand, bool) {
	switch {
	case r != nil:
		return LinkOperand{Role: role, Range: r}, true
	case withheld != "":
		return LinkOperand{Role: role, Withheld: withheld}, true
	}
	return LinkOperand{}, false
}

// LinkCheck records a comparison of named declarations on a linked candidate.
// Its outcome is a source fact. The consumer owns the policy decision.
type LinkCheck struct {
	Subject string `json:"subject"`
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
}

type linkJoiner struct {
	family string
	// optIn keeps a family out of a join that does not name it.
	optIn    bool
	join     func(FileResult, map[string][]FileResult, []Link) []Link
	joinTree func([]FileResult, map[string][]FileResult, []Link) []Link
}

func (j linkJoiner) appendLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	if j.joinTree != nil {
		return j.joinTree(files, byPath, out)
	}
	for _, file := range files {
		if file.Result.Dialect == j.family {
			out = j.join(file, byPath, out)
		}
	}
	return out
}

var linkJoiners = [...]linkJoiner{
	{family: ansibleFamily, joinTree: ansibleLinks},
	{family: "bash", joinTree: shellLinks},
	{family: checkovResourceFamily, joinTree: checkovResourceLinks},
	{family: "cloudformation", join: cloudFormationLinks},
	{family: containerImageFamily, joinTree: containerImageLinks},
	{family: cssClassFamily, optIn: true, joinTree: cssClassLinks},
	{family: cssFamily, joinTree: cssVarLinks},
	{family: "docker-compose", joinTree: composeTreeLinks},
	{family: "github-actions", join: githubActionsLinks},
	{family: goTemplateFamily, joinTree: goTemplateLinks},
	{family: helmValuesFamily, joinTree: helmValuesLinks},
	{family: htmlFamily, joinTree: htmlPageLinks},
	{family: "kubernetes", join: kubernetesLinks},
	{family: "kustomize", join: kustomizeLinks},
	{family: makefileFamily, joinTree: makefileLinks},
	{family: manifestFamily, joinTree: manifestPathLinks},
	{family: "markdown", joinTree: markdownLinks},
	{family: taskfileFamily, joinTree: taskfileLinks},
	{family: "terraform", joinTree: terraformLinks},
}

// LinkFamilies lists the implemented family joiners.
func LinkFamilies() []string {
	families := make([]string, 0, len(linkJoiners))
	for _, joiner := range linkJoiners {
		families = append(families, joiner.family)
	}
	slices.Sort(families)
	return families
}

// Links joins the results from one tree without reading files. It does not
// mutate the input. Output order is independent of the order of files.
func Links(files []FileResult) []Link {
	return finishLinks(joinLinks(files), files)
}

// joinLinks is Links before the gate on missing targets.
func joinLinks(files []FileResult) []Link {
	byPath := make(map[string][]FileResult, len(files))
	for _, file := range files {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	out := []Link{}
	for _, joiner := range linkJoiners {
		if joiner.optIn {
			continue
		}
		out = joiner.appendLinks(files, byPath, out)
	}
	slices.SortFunc(out, compareLinks)
	return out
}

// TreeLinksWith is TreeLinks with the named opt-in families joined too. A
// name that is not an opt-in family adds nothing. No opt-in family reads a
// skipped folder, so none takes that reason. Provisional.
func TreeLinksWith(files []FileResult, families ...string) []Link {
	byPath := make(map[string][]FileResult, len(files))
	for _, file := range files {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	out := TreeLinks(files)
	for _, joiner := range linkJoiners {
		if joiner.optIn && slices.Contains(families, joiner.family) {
			out = joiner.appendLinks(files, byPath, out)
		}
	}
	slices.SortFunc(out, compareLinks)
	return out
}

func finishLinks(out []Link, files []FileResult) []Link {
	out = GateMissingLinks(out, files)
	for i := range out {
		slices.SortFunc(out[i].Checks, compareLinkChecks)
	}
	slices.SortFunc(out, compareLinks)
	return out
}

func compareLinks(a, b Link) int {
	var at, bt, am, bm LinkEnd
	if a.Target != nil {
		am = *a.Target
	}
	if b.Target != nil {
		bm = *b.Target
	}
	if a.To != nil {
		at = *a.To
	}
	if b.To != nil {
		bt = *b.To
	}
	return cmp.Or(
		cmp.Compare(a.From.Path, b.From.Path), cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.From.Key, b.From.Key), cmp.Compare(a.Family, b.Family),
		cmp.Compare(a.Edge, b.Edge), cmp.Compare(a.Strategy, b.Strategy),
		cmp.Compare(a.Status, b.Status), cmp.Compare(a.Reason, b.Reason),
		cmp.Compare(at.Path, bt.Path), cmp.Compare(at.Key, bt.Key),
		cmp.Compare(am.Path, bm.Path), cmp.Compare(am.Key, bm.Key),
		cmp.Compare(a.Provider, b.Provider),
		slices.CompareFunc(a.Checks, b.Checks, compareLinkChecks),
		compareFirstOperand(a.Operands, b.Operands), compareStart(a.Range, b.Range),
	)
}

// compareStart orders two links of one line by their first byte.
func compareStart(a, b *lang.SourceRange) int {
	if a == nil || b == nil {
		return 0
	}
	return cmp.Compare(a.StartByte, b.StartByte)
}

// compareFirstOperand breaks a tie on the first operand's start byte, then
// its role, so two equal links on one line keep a stable order.
func compareFirstOperand(a, b []LinkOperand) int {
	start := func(ops []LinkOperand) (int, string) {
		if len(ops) == 0 {
			return -1, ""
		}
		if ops[0].Range == nil {
			return -1, ops[0].Role
		}
		return ops[0].Range.StartByte, ops[0].Role
	}
	as, ar := start(a)
	bs, br := start(b)
	return cmp.Or(cmp.Compare(as, bs), cmp.Compare(ar, br))
}

func compareLinkChecks(a, b LinkCheck) int {
	return cmp.Or(cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Outcome, b.Outcome))
}

func composeIncludeLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	document, _ := composeIncludeTarget([]FileResult{file})
	for _, ref := range file.Result.References {
		if ref.Edge != "includes" || ref.Strategy != "repo-path" {
			continue
		}
		source := ref.Raw
		if source == "" {
			source = ref.To
		}
		link := composeIncludeLink(file, document, byPath, ref.From, source, ref.To, ref.Line)
		out = append(out, withPathOperand(link, ref.Range, ref.RangeWithheld))
	}
	for _, unresolved := range file.Result.Unresolved {
		if unresolved.Edge == "includes" && unresolved.Reason == "no-target" {
			link := composeIncludeLink(file, document, byPath, unresolved.From, unresolved.Raw, "", unresolved.Line)
			out = append(out, withPathOperand(link, unresolved.Range, unresolved.RangeWithheld))
		}
	}
	return out
}

// withPathOperand adds the reader's path operand to a link whose one
// operand is its path. A remote link has none.
func withPathOperand(link Link, r *lang.SourceRange, withheld string) Link {
	if link.Reason == "remote" {
		return link
	}
	if op, ok := linkOperand("path", r, withheld); ok {
		link.Operands = []LinkOperand{op}
	}
	return link
}

func composeIncludeLink(file FileResult, document *LinkEnd, byPath map[string][]FileResult, from, source, target string, line int) Link {
	link := Link{
		Family: "docker-compose", Edge: "includes", From: LinkEnd{Path: file.Path, Key: from},
		Strategy: "repo-path", Line: line, Status: "unknown",
	}
	if link.From.Key == "" && document != nil {
		link.From.Key = document.Key
	}
	switch {
	case unreadableLinkFile(file):
		link.Reason = "unreadable"
	case strings.Contains(source, "$"):
		link.Reason = "needs-render"
	case rootedComposeInclude(source) || escapesTree(path.Dir(file.Path), source):
		link.Reason = "outside-tree"
	case strings.Contains(source, "://") || strings.HasPrefix(source, "git@"):
		link.Reason = "remote"
	case !fs.ValidPath(target):
		link.Reason = "target-not-in-tree"
	default:
		link.To, link.Reason = composeIncludeTarget(byPath[target])
		if link.Reason == "target-not-in-tree" && unreadableLinkParent(byPath, target) {
			link.Reason = "unreadable"
		}
		if link.To != nil {
			link.Status = "linked"
		}
		link.missingIfAbsent(byPath, target)
	}
	return link
}

// escapesTree reports that a relative path written in dir leaves the tree.
func escapesTree(dir, written string) bool {
	joined := path.Join(dir, written)
	return joined == ".." || strings.HasPrefix(joined, "../")
}

func rootedComposeInclude(source string) bool {
	if strings.HasPrefix(source, "/") || strings.HasPrefix(source, "\\") {
		return true
	}
	if len(source) < 3 || source[1] != ':' || (source[2] != '/' && source[2] != '\\') {
		return false
	}
	drive := source[0] | 0x20
	return drive >= 'a' && drive <= 'z'
}

func unreadableLinkFile(file FileResult) bool {
	return file.Err != "" || file.Result.Incomplete || file.Result.Skipped != ""
}

// An inventory can identify an unreadable directory without seeing any of its files.
func unreadableLinkParent(byPath map[string][]FileResult, name string) bool {
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		for _, file := range byPath[dir] {
			if unreadableLinkFile(file) {
				return true
			}
		}
		if dir == "." {
			return false
		}
	}
}

func composeIncludeTarget(matches []FileResult) (*LinkEnd, string) {
	switch len(matches) {
	case 0:
		return nil, "target-not-in-tree"
	case 1:
		file := matches[0]
		if unreadableLinkFile(file) || file.Result.Dialect != "docker-compose" {
			return nil, "unreadable"
		}
		var target *LinkEnd
		for _, symbol := range file.Result.Symbols {
			if symbol.Kind == "ComposeFile" {
				if target != nil {
					return nil, "ambiguous"
				}
				target = &LinkEnd{Path: file.Path, Key: symbol.Key}
			}
		}
		if target != nil {
			return target, ""
		}
		return nil, "unreadable"
	default:
		return nil, "ambiguous"
	}
}
