package extractor

import "bytes"

// tsextract_javavarargs.go — the java dialect's preprocess key
// "java-varargs-annotations". javac accepts a type annotation between a
// parameter's type and "..." (`Object @Nullable ... args`, JLS 8.4.1) and the
// pinned grammar does not. The rewrite blanks those marker annotations at equal
// byte length, so names, signatures and fingerprints are still cut from the
// file as written.

// javaVarargsTexts returns src with each marker annotation that stands between
// a type and "..." blanked, or nothing when it holds none. An annotation with
// no type before it stays, so that file keeps its error.
func javaVarargsTexts(src []byte) [][]byte {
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
