package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

const (
	seedGo     uint64 = 45201
	seedPython uint64 = 45202
)

// The case classes. Every class but classMove is a decoy.
const (
	classMove       = "move"
	classToken      = "changed-token"
	classStays      = "copy-stays"
	classSecond     = "second-body"
	classUnreadable = "unreadable-holder"
)

type seededCase struct {
	Language string
	Class    string
	Old, New map[string]string
}

// seededCorpus is 200 move cases and 40 of each decoy class per language.
func seededCorpus() []seededCase {
	var out []seededCase
	for _, lang := range []struct {
		name string
		seed uint64
	}{{"go", seedGo}, {"python", seedPython}} {
		for i := range 360 {
			class := classMove
			if i >= 200 {
				class = []string{classToken, classStays, classSecond, classUnreadable}[(i-200)/40]
			}
			r := rand.New(rand.NewPCG(lang.seed, uint64(i)))
			out = append(out, seedCase(r, lang.name, class, i))
		}
	}
	return out
}

// declaration builds one declaration. The same r state and token give the
// same text.
func declaration(language string, shape, i, a, b int, op string) (text, owner string) {
	name := fmt.Sprintf("Item%d", i)
	if language == "go" {
		switch shape {
		case 0:
			return fmt.Sprintf("func %s(x int) int {\n\ty := x %s %d\n\treturn y * %d\n}\n", name, op, a, b), ""
		case 1:
			return fmt.Sprintf("func (h *Holder) %s(x int) int {\n\treturn h.n %s x %s %d\n}\n", name, op, op, a), ""
		case 2:
			return fmt.Sprintf("type %s struct {\n\tA int\n\tB [%d]byte\n\tC [%d %s 1]int\n}\n", name, a, b, op), ""
		case 3:
			return fmt.Sprintf("const %s = %d %s %d\n", name, a, op, b), ""
		default:
			return fmt.Sprintf("var %s = []int{%d, %d %s 2}\n", name, a, b, op), ""
		}
	}
	switch shape {
	case 0:
		return fmt.Sprintf("def %s(x):\n    y = x %s %d\n    return y * %d\n", name, op, a, b), ""
	case 1:
		return fmt.Sprintf("@wraps(%d)\nasync def %s(x, y=%d):\n    if x:\n        return await y %s x\n    return None\n", a, name, b, op), ""
	case 2:
		return fmt.Sprintf("class %s(Base):\n    size = %d\n\n    def run(self):\n        return self.size %s %d\n", name, a, op, b), ""
	case 3:
		return fmt.Sprintf("    def %s(self, x):\n        total = x %s %d\n        return total - %d\n", name, op, a, b), "Holder"
	default:
		return fmt.Sprintf("%s = [%d, %d %s 2]\n", strings.ToUpper(name), a, b, op), ""
	}
}

func seedCase(r *rand.Rand, language, class string, i int) seededCase {
	shape, a, b := r.IntN(5), 3+r.IntN(900), 3+r.IntN(900)
	ops := []string{"+", "-", "*"}
	op := ops[r.IntN(len(ops))]
	decl, owner := declaration(language, shape, i, a, b, op)
	filler := 0
	file := func(dir string, parts ...string) string {
		filler++
		if language == "go" {
			return "package " + dir + "\n\n" + fmt.Sprintf("func keep%d_%d() {}\n\n", i, filler) + strings.Join(parts, "\n")
		}
		head := fmt.Sprintf("def keep%d_%d():\n    pass\n\n\n", i, filler)
		if owner != "" {
			return head + "class " + owner + ":\n    base = " + fmt.Sprint(filler) + "\n\n" + strings.Join(parts, "\n")
		}
		return head + strings.Join(parts, "\n\n")
	}
	ext := ".go"
	if language == "python" {
		ext = ".py"
	}
	from, to, other := "a/from"+ext, "b/to"+ext, "c/other"+ext
	if r.IntN(3) == 0 {
		to = "a/to" + ext // a move within one directory
	}
	dirOf := func(p string) string { d, _, _ := strings.Cut(p, "/"); return d }
	c := seededCase{Language: language, Class: class, Old: map[string]string{}, New: map[string]string{}}
	c.Old[from] = file(dirOf(from), decl)
	c.New[from] = file(dirOf(from))
	if r.IntN(2) == 0 {
		c.Old[to] = file(dirOf(to))
	}
	c.New[to] = file(dirOf(to), decl)
	switch class {
	case classMove:
		if extra := r.IntN(3); extra > 0 && owner == "" {
			second, _ := declaration(language, (shape+extra)%3, i+1000, a, b, op)
			if language == "go" || (shape+extra)%3 != 3 {
				c.Old[from] += "\n\n" + second
				c.New[to] += "\n\n" + second
			}
		}
	case classToken:
		x, y, o := a, b, op
		edit := r.IntN(3)
		if language == "python" && shape == 2 && edit == 0 {
			edit = 1 // a changes outside the method, which then truly moves
		}
		switch edit {
		case 0:
			x++
		case 1:
			// Shape 1 writes b in its signature, the others in their body.
			y++
		default:
			o = ops[(slices.Index(ops, op)+1)%len(ops)]
		}
		changed, _ := declaration(language, shape, i, x, y, o)
		if changed == decl {
			changed, _ = declaration(language, shape, i, a+1, b+1, op)
		}
		c.New[to] = file(dirOf(to), changed)
	case classStays:
		if r.IntN(2) == 0 {
			c.New[from] = file(dirOf(from), decl) // still declared where it was
		} else {
			c.Old[other] = file(dirOf(other), decl)
			c.New[other] = c.Old[other]
		}
	case classSecond:
		c.New[other] = file(dirOf(other), decl)
	case classUnreadable:
		broken, tail := "package c\n\nfunc broken( {\n", "func broken( {\n"
		if language == "python" {
			broken, tail = "def broken(:\n    pass\n", "def broken(:\n    pass\n"
		}
		switch r.IntN(3) {
		case 0:
			c.New[to] += "\n" + tail
		case 1:
			c.New[other] = broken
		default:
			c.Old[other] = broken
		}
	}
	return c
}

func corpusDigest(cases []seededCase) string {
	var all strings.Builder
	for _, c := range cases {
		all.WriteString(c.Language + "\x00" + c.Class + "\x00")
		for side, tree := range []map[string]string{c.Old, c.New} {
			names := make([]string, 0, len(tree))
			for name := range tree {
				names = append(names, name)
			}
			slices.Sort(names)
			for _, name := range names {
				fmt.Fprintf(&all, "%d\x00%s\x00%s\x00", side, name, tree[name])
			}
		}
	}
	return digest(all.String())
}
