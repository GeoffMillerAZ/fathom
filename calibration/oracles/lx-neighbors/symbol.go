package main

import "strings"

// descriptor is one SCIP descriptor: its name and its suffix kind
// ('/' namespace, '#' type, '.' term, ':' meta, 'm' method, '!' macro,
// 'p' parameter, 't' type parameter).
type descriptor struct {
	name string
	kind byte
}

// parseSymbol splits a global SCIP symbol into its package prefix (scheme,
// manager, package name and version) and its descriptors. A local symbol
// ("local N") and a malformed one return ok false.
func parseSymbol(sym string) (prefix string, ds []descriptor, ok bool) {
	if sym == "" || strings.HasPrefix(sym, "local ") {
		return "", nil, false
	}
	// Four space-separated header fields; a doubled space escapes a space.
	i, fields := 0, 0
	for i < len(sym) && fields < 4 {
		if sym[i] == ' ' {
			if i+1 < len(sym) && sym[i+1] == ' ' {
				i += 2
				continue
			}
			fields++
		}
		i++
	}
	if fields < 4 {
		return "", nil, false
	}
	prefix, rest := sym[:i], sym[i:]
	for len(rest) > 0 {
		var name string
		switch rest[0] {
		case '(':
			end := strings.IndexByte(rest, ')')
			if end < 0 {
				return "", nil, false
			}
			ds = append(ds, descriptor{rest[1:end], 'p'})
			rest = rest[end+1:]
			continue
		case '[':
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				return "", nil, false
			}
			ds = append(ds, descriptor{rest[1:end], 't'})
			rest = rest[end+1:]
			continue
		case '`':
			j := 1
			for {
				k := strings.IndexByte(rest[j:], '`')
				if k < 0 {
					return "", nil, false
				}
				j += k
				if j+1 < len(rest) && rest[j+1] == '`' { // an escaped backtick
					j += 2
					continue
				}
				break
			}
			name = strings.ReplaceAll(rest[1:j], "``", "`")
			rest = rest[j+1:]
		default:
			j := 0
			for j < len(rest) && isIdentByte(rest[j]) {
				j++
			}
			if j == 0 {
				return "", nil, false
			}
			name, rest = rest[:j], rest[j:]
		}
		if len(rest) == 0 {
			return "", nil, false
		}
		switch rest[0] {
		case '/', '#', '.', ':', '!':
			ds = append(ds, descriptor{name, rest[0]})
			rest = rest[1:]
		case '(':
			end := strings.Index(rest, ").")
			if end < 0 {
				return "", nil, false
			}
			ds = append(ds, descriptor{name, 'm'})
			rest = rest[end+2:]
		default:
			return "", nil, false
		}
	}
	return prefix, ds, len(ds) > 0
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '+' || c == '-' || c == '$' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// defName is the name a definition is written with in source, and whether
// the symbol names a definition the census counts: a namespace (a package or
// module), a parameter, a type parameter and a meta descriptor are not. A
// constructor (`<constructor>`, `<init>`, `.ctor`) is named by
// its class, as a call to it is written; an accessor (`<get>x`) is x.
func defName(sym string) (string, bool) {
	_, ds, ok := parseSymbol(sym)
	if !ok {
		return "", false
	}
	last := ds[len(ds)-1]
	switch last.kind {
	case '/', 'p', 't', ':':
		return "", false
	}
	name := last.name
	switch {
	case name == "<constructor>" || name == "<init>" || name == ".ctor":
		if len(ds) < 2 {
			return "", false
		}
		name = ds[len(ds)-2].name
	case strings.HasPrefix(name, "<get>"), strings.HasPrefix(name, "<set>"):
		name = name[len("<get>"):]
	}
	if name == "" {
		return "", false
	}
	return name, true
}

// packageOf is the symbol's package: its prefix and every leading namespace
// descriptor (Go's import path, written as one namespace).
func packageOf(sym string) string {
	prefix, ds, ok := parseSymbol(sym)
	if !ok {
		return ""
	}
	var b strings.Builder
	b.WriteString(prefix)
	for _, d := range ds {
		if d.kind != '/' {
			break
		}
		b.WriteString(d.name)
		b.WriteByte('/')
	}
	return b.String()
}
