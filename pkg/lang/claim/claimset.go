package claim

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The limits of a claim-set document. Leaves are counted after forall is expanded.
const (
	MaxClaimSetBytes = 1 << 20
	maxClaimDepth    = 8
	maxClaimLeaves   = 4096
)

// SetSpec names the files of a set: those under a directory whose names end with Suffix.
type SetSpec struct {
	Under  string `json:"under"`
	Suffix string `json:"suffix,omitempty"`
}

// Members is what the caller read of a set. Whole says that no file of the set can be missing from Files.
type Members struct {
	Files []string
	Whole bool
}

// claimNode is one of all, any, not, forall and a claim.
type claimNode struct {
	Claim
	All    []*claimNode `json:"all"`
	Any    []*claimNode `json:"any"`
	Not    *claimNode   `json:"not"`
	Forall *struct {
		Set   string     `json:"set"`
		Claim *claimNode `json:"claim"`
	} `json:"forall"`
}

// ClaimSet is a parsed claim-set document. It has no variables and no recursion: a claim under forall that names no
// path is about each file of the set.
type ClaimSet struct {
	sets map[string]SetSpec
	root *claimNode
}

// ParseClaimSet reads a closed JSON document of at most MaxClaimSetBytes. Errors name no value of the document.
func ParseClaimSet(data []byte) (ClaimSet, error) {
	var doc struct {
		SchemaVersion int                `json:"schema_version"`
		Sets          map[string]SetSpec `json:"sets"`
		Claim         *claimNode         `json:"claim"`
	}
	if len(data) > MaxClaimSetBytes || !utf8.Valid(data) || !closedJSON(json.NewDecoder(bytes.NewReader(data)), 0) {
		return ClaimSet{}, errors.New("claim set: want one JSON object of at most 1 MiB with unique, lowercase fields and no null")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return ClaimSet{}, errors.New("claim set: unexpected field or value type")
	}
	if doc.SchemaVersion != 1 || doc.Claim == nil {
		return ClaimSet{}, errors.New("claim set: want schema_version 1 and a claim")
	}
	for _, spec := range doc.Sets {
		if !fs.ValidPath(spec.Under) {
			return ClaimSet{}, errors.New("claim set: a set needs a clean slash path as under")
		}
	}
	set := ClaimSet{sets: doc.Sets, root: doc.Claim}
	if err := set.check(set.root, 1, false); err != nil {
		return ClaimSet{}, fmt.Errorf("claim set: %w", err)
	}
	// With one stand-in member for every set, the leaf limit holds for the claims that are written.
	one := map[string]Members{}
	for name := range set.sets {
		one[name] = Members{Files: []string{"x"}}
	}
	if _, err := set.Claims(one); err != nil {
		return ClaimSet{}, err
	}
	return set, nil
}

var claimField = regexp.MustCompile(`^[a-z][a-z_]*$`)

// encoding/json otherwise accepts duplicate keys, case aliases and null.
func closedJSON(dec *json.Decoder, depth int) bool {
	if depth > 4*maxClaimDepth {
		return false
	}
	token, err := dec.Token()
	if err != nil || token == nil {
		return false
	}
	switch token {
	case json.Delim('{'):
		fields := map[string]bool{}
		for dec.More() {
			token, err := dec.Token()
			key, ok := token.(string)
			if err != nil || !ok || !claimField.MatchString(key) || fields[key] || !closedJSON(dec, depth+1) {
				return false
			}
			fields[key] = true
		}
	case json.Delim('['):
		for dec.More() {
			if !closedJSON(dec, depth+1) {
				return false
			}
		}
	default:
		return depth != 0
	}
	if _, err := dec.Token(); err != nil {
		return false
	}
	if depth != 0 {
		return true
	}
	_, err = dec.Token()
	return token == json.Delim('{') && err == io.EOF
}

// metKinds say that something is met. That is a judgement, and no read of files answers it.
var metKinds = []Kind{"requirement", "control", "policy"}

func (s ClaimSet) check(n *claimNode, depth int, inSet bool) error {
	if depth > maxClaimDepth {
		return fmt.Errorf("claims nest more than %d deep", maxClaimDepth)
	}
	forms := 0
	for _, has := range []bool{n.All != nil, n.Any != nil, n.Not != nil, n.Forall != nil, n.Claim != (Claim{})} {
		if has {
			forms++
		}
	}
	if forms != 1 || n.All != nil && len(n.All) == 0 || n.Any != nil && len(n.Any) == 0 {
		return errors.New("a claim is one of all or any with members, not, forall or a kind with its fields")
	}
	switch {
	case n.Forall != nil:
		if _, ok := s.sets[n.Forall.Set]; !ok || inSet || n.Forall.Claim == nil {
			return errors.New("forall needs a declared set and a claim, and does not nest")
		}
		return s.check(n.Forall.Claim, depth+1, true)
	case n.Not != nil:
		return s.check(n.Not, depth+1, inSet)
	case n.All != nil || n.Any != nil:
		for _, child := range append(n.All, n.Any...) {
			if err := s.check(child, depth+1, inSet); err != nil {
				return err
			}
		}
		return nil
	case slices.Contains(metKinds, n.Kind):
		return errors.New("refused kind: a claim that a requirement, control or policy is met is not answered")
	}
	c := n.Claim
	if inSet {
		c = ofMember(c, "x")
	}
	_, err := c.Path()
	return err
}

// ofMember is the claim about one file of a set. A claim that names its own path stays as it is.
func ofMember(c Claim, file string) Claim {
	switch {
	case (c.Kind == Defines || c.Kind == Encloses) && len(c.Subject) > 0 && c.Subject[0] == '#':
		c.Subject = lang.FormatSymbolAddress(file, "", "") + c.Subject[1:]
	case (c.Kind == Imports || c.Kind == Occurs) && c.Subject == "":
		c.Subject = file
	}
	return c
}

// Sets returns the sets that forall names.
func (s ClaimSet) Sets() map[string]SetSpec {
	used := map[string]SetSpec{}
	var walk func(*claimNode)
	walk = func(n *claimNode) {
		if n.Forall != nil {
			used[n.Forall.Set] = s.sets[n.Forall.Set]
			return
		}
		if n.Not != nil {
			walk(n.Not)
		}
		for _, child := range append(n.All, n.Any...) {
			walk(child)
		}
	}
	walk(s.root)
	return used
}

// claimTree is the document with each forall expanded to an all over its members. A node with no op is the leaf at
// index leaf, or the unknown member of a set that was not read whole when leaf is -1.
type claimTree struct {
	op       byte // 'a' all, 'o' any, 'n' not
	children []claimTree
	leaf     int
}

func (s ClaimSet) expand(members map[string]Members) (claimTree, []Claim, error) {
	var leaves []Claim
	var build func(*claimNode, string) (claimTree, error)
	build = func(n *claimNode, member string) (claimTree, error) {
		t := claimTree{op: 'a'}
		list := n.All
		switch {
		case n.Forall != nil:
			m, ok := members[n.Forall.Set]
			if !ok {
				return t, errors.New("claim set: a set was not given")
			}
			for _, file := range slices.Compact(slices.Sorted(slices.Values(m.Files))) {
				child, err := build(n.Forall.Claim, file)
				if err != nil {
					return t, err
				}
				t.children = append(t.children, child)
			}
			if !m.Whole {
				t.children = append(t.children, claimTree{leaf: -1})
			}
			return t, nil
		case n.Not != nil:
			t.op, list = 'n', []*claimNode{n.Not}
		case n.Any != nil:
			t.op, list = 'o', n.Any
		case n.All == nil:
			if len(leaves) == maxClaimLeaves {
				return t, fmt.Errorf("claim set: more than %d leaves", maxClaimLeaves)
			}
			c := n.Claim
			if member != "" {
				c = ofMember(c, member)
			}
			leaves = append(leaves, c)
			return claimTree{leaf: len(leaves) - 1}, nil
		}
		for _, child := range list {
			built, err := build(child, member)
			if err != nil {
				return t, err
			}
			t.children = append(t.children, built)
		}
		return t, nil
	}
	tree, err := build(s.root, "")
	return tree, leaves, err
}

// Claims returns the leaf claims in document order, so that the caller knows which files to read.
func (s ClaimSet) Claims(members map[string]Members) ([]Claim, error) {
	_, leaves, err := s.expand(members)
	return leaves, err
}

// The three-valued connectives. All over an empty set holds and any over an empty set does not.
func not(a Answer) Answer {
	switch a {
	case Yes:
		return No
	case No:
		return Yes
	}
	return Unknown
}

func all(members []Answer) Answer {
	switch {
	case slices.Contains(members, No):
		return No
	case slices.ContainsFunc(members, func(a Answer) bool { return a != Yes }):
		return Unknown
	}
	return Yes
}

func anyOf(members []Answer) Answer {
	negated := make([]Answer, len(members))
	for i, a := range members {
		negated[i] = not(a)
	}
	return not(all(negated))
}

func (t claimTree) value(leaves []Answer) Answer {
	if t.op == 0 {
		if t.leaf < 0 {
			return Unknown
		}
		return leaves[t.leaf]
	}
	values := make([]Answer, len(t.children))
	for i, child := range t.children {
		values[i] = child.value(leaves)
	}
	switch t.op {
	case 'n':
		return not(values[0])
	case 'o':
		return anyOf(values)
	}
	return all(values)
}

// Leaf is the answer to one leaf claim. Leaf is its position in document order, from 1.
type Leaf struct {
	Leaf int `json:"leaf"`
	Cited
}

// SetRead says how much of a set was read. Empty is said only of a set that was read whole.
type SetRead struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
	Whole bool   `json:"whole"`
	Empty bool   `json:"empty"`
}

// ClaimSetAnswer is the answer to a claim set. DecidedBy are positions of leaves that give the answer when every
// other leaf is unknown. No one of them can be left out. It is empty when the answer needs no leaf.
type ClaimSetAnswer struct {
	Answer    Answer    `json:"answer"`
	DecidedBy []int     `json:"decided_by"`
	Leaves    []Leaf    `json:"leaves"`
	Sets      []SetRead `json:"sets"`
}

// EvaluateClaimSet answers each leaf as CiteClaims does and joins the answers. A set that was not read whole has one
// more member that is unknown.
func EvaluateClaimSet(set ClaimSet, members map[string]Members, files []File) (ClaimSetAnswer, error) {
	out := ClaimSetAnswer{DecidedBy: []int{}, Leaves: []Leaf{}, Sets: []SetRead{}}
	if set.root == nil {
		return out, errors.New("claim set: not parsed")
	}
	tree, claims, err := set.expand(members)
	if err != nil {
		return out, err
	}
	cited, err := CiteClaims(claims, files)
	if err != nil {
		return out, err
	}
	byClaim := make(map[Claim]Cited, len(cited))
	for _, c := range cited {
		byClaim[c.Claim] = c
	}
	answers := make([]Answer, len(claims))
	for i, c := range claims {
		out.Leaves = append(out.Leaves, Leaf{Leaf: i + 1, Cited: byClaim[c]})
		answers[i] = byClaim[c].Answer
	}
	out.Answer = tree.value(answers)
	// Each leaf is dropped, last first, when the answer stands without it. The connectives are monotone, so one pass
	// leaves a minimal set.
	kept := slices.Clone(answers)
	for i := len(kept) - 1; i >= 0; i-- {
		was := kept[i]
		kept[i] = Unknown
		if tree.value(kept) != out.Answer {
			kept[i] = was
		}
	}
	for i, a := range kept {
		if a != Unknown {
			out.DecidedBy = append(out.DecidedBy, i+1)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(set.Sets())) {
		m := members[name]
		n := len(slices.Compact(slices.Sorted(slices.Values(m.Files))))
		out.Sets = append(out.Sets, SetRead{Name: name, Files: n, Whole: m.Whole, Empty: m.Whole && n == 0})
	}
	return out, nil
}
