package extractor

import (
	"bytes"
	"strings"
)

// tsextract_javavarargs.go — the java dialect's preprocess key
// "java-varargs-annotations". javac accepts a type annotation between a
// parameter's type and "..." (`Object @Nullable ... args`, JLS 8.4.1) and the
// pinned grammar does not. The rewrite blanks those marker annotations at equal
// byte length, so names, signatures and fingerprints are still cut from the
// file as written. The same step blanks a file of bare marker annotations.

// javaVarargsTexts returns src with each marker annotation that stands between
// a type and "..." blanked, or nothing when it holds none. An annotation with
// no type before it stays, so that file keeps its error.
func javaVarargsTexts(src []byte) [][]byte {
	if blank := javaBareAnnotations(src); blank != nil {
		return [][]byte{blank}
	}
	if !bytes.Contains(src, []byte("...")) {
		return nil
	}
	tokens, ok := scanJavaTokens(src)
	if !ok {
		return nil
	}
	text := func(i int) string { return string(src[tokens[i].start:tokens[i].end]) }
	name := func(i int) bool {
		s := []rune(text(i))
		return javaIdentifierRune(s[0], true)
	}
	var out []byte
	for i := range tokens {
		if text(i) != "..." {
			continue
		}
		// Walk back over "@ Name { . Name }" groups.
		first := i
		for k := first - 1; k >= 1 && name(k); k = first - 1 {
			for k >= 2 && text(k-1) == "." && name(k-2) {
				k -= 2
			}
			if k < 1 || text(k-1) != "@" {
				break
			}
			first = k - 1
		}
		if first == i || first == 0 {
			continue
		}
		if t := text(first - 1); !name(first-1) && t != "]" && t != ">" && t != ">>" && t != ">>>" {
			continue
		}
		if out == nil {
			out = bytes.Clone(src)
		}
		for j := first; j < i; j++ {
			for b := tokens[j].start; b < tokens[j].end; b++ {
				out[b] = ' '
			}
		}
	}
	if out == nil {
		return nil
	}
	return [][]byte{out}
}

// javaReserved holds the words of JLS 3.9 that name no annotation.
var javaReserved = func() map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.Fields("abstract assert boolean break byte case catch char class const continue default do double else enum extends false final finally float for goto if implements import instanceof int interface long native new null package private protected public return short static strictfp super switch synchronized this throw throws transient true try void volatile while _") {
		words[w] = true
	}
	return words
}()

// javaBareAnnotations returns src blanked when its tokens are marker
// annotations and nothing else, or nil. javac's parser reads annotations with
// no declaration after them as an empty unit and the pinned grammar does not.
// An annotation with arguments keeps its error, as the arguments are not read.
func javaBareAnnotations(src []byte) []byte {
	if !bytes.Contains(src, []byte("@")) {
		return nil
	}
	tokens, ok := scanJavaTokens(src)
	if !ok || len(tokens) == 0 {
		return nil
	}
	text := func(i int) string {
		if i >= len(tokens) {
			return ""
		}
		return string(src[tokens[i].start:tokens[i].end])
	}
	name := func(i int) bool {
		s := text(i)
		return s != "" && !javaReserved[s] && javaIdentifierRune([]rune(s)[0], true)
	}
	for i := 0; i < len(tokens); i++ {
		if text(i) != "@" || !name(i+1) {
			return nil
		}
		for i++; text(i+1) == "."; i += 2 {
			if !name(i + 2) {
				return nil
			}
		}
	}
	out := bytes.Clone(src)
	for _, t := range tokens {
		for b := t.start; b < t.end; b++ {
			out[b] = ' '
		}
	}
	return out
}
