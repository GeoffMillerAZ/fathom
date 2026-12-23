package deps

import (
	"context"
	"encoding/csv"
	"regexp"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

type dockerRead struct {
	ctx  context.Context
	repo repositoryFS
	// src is the tree local sources resolve in: repo, or the declared build
	// context. base is that context's path in repo, and empty without one.
	src        repositoryFS
	base       string
	ignoreName string
	out        *result
	resolver   Resolver
	stages     int
	aliases    map[string]int
	ignore     []dockerPattern
	blocked    bool
	visits     int
}

var (
	dockerfileName = regexp.MustCompile(`(?i)^(?:(?:docker|container)file(?:\.[^/]*)?|[^/]+\.(?:docker|container)file)$`)
	dockerAlias    = regexp.MustCompile(`^[a-z][a-z0-9_.-]*$`)
	dockerDigest   = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	dockerImage    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(?::[0-9]+)?(?:/[a-z0-9][a-z0-9._-]*)*$`)
	dockerTag      = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
)

func init() {
	// DEP-M3 had no complete files with oracle coverage.
	admissions["dockerfile"] = detectOnly
}

func readDockerfileDependencies(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	d := dockerRead{ctx: ctx, repo: repo, src: repo, out: out, resolver: resolver, aliases: make(map[string]int)}
	d.read(src)
}

func (d *dockerRead) read(src []byte) {
	d.readIgnore()
	parser := extractor.NewDockerParser(src)
	for d.ctx.Err() == nil && parser.Next() {
		in := parser.Instruction
		if in.Name == "FROM" {
			d.from(in)
			continue
		}
		if d.stages == 0 && in.Name != "ARG" {
			d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
		}
		switch in.Name {
		case "COPY", "ADD":
			d.copy(in)
		case "RUN":
			d.run(in)
		case "ARG", "CMD", "ENTRYPOINT", "ENV", "EXPOSE", "HEALTHCHECK", "LABEL",
			"MAINTAINER", "SHELL", "STOPSIGNAL", "USER", "VOLUME", "WORKDIR":
			if in.Args == "" || len(in.Flags) != 0 && in.Name != "HEALTHCHECK" {
				d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
			}
		default:
			// ONBUILD children have deferred instructions. Future instructions
			// might also introduce a new source kind.
			d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
		}
	}
	if parser.Failed != 0 {
		d.unknown(UnknownParseError, "", parser.Failed, DecideToolchain)
	} else if d.stages == 0 {
		d.unknown(UnknownParseError, "", 0, DecideToolchain)
	}
	if parser.Frontend != "" {
		d.image(KindConfigRef, parser.Frontend, parser.FrontendLine)
		// The explicit frontend can have a different instruction set.
		d.unknown(UnknownUnsupportedConstruct, "", parser.FrontendLine, DecideToolchain)
	}
}

func (d *dockerRead) unknown(code UnknownCode, raw string, line int, by ...DecidableBy) {
	d.out.addUnknown(Unknown{Code: code, Raw: raw, Line: line, DecidableBy: by})
}

func (d *dockerRead) edge(kind Kind, raw, to string, res Resolution, version string, line int) {
	d.out.addEdge(Edge{Kind: kind, Raw: raw, To: to, Resolution: res, Version: version, Line: line, Provenance: ProvenanceBuiltin})
}

func (d *dockerRead) from(in extractor.DockerInstruction) {
	words := strings.Fields(in.Args)
	if len(words) != 1 && (len(words) != 3 || !strings.EqualFold(words[1], "as")) {
		d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
		return
	}
	name := ""
	if len(words) == 3 {
		name = strings.ToLower(words[2])
		if !dockerAlias.MatchString(name) || name == "scratch" || d.stageNamed(name) {
			d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
			return
		}
	}
	for _, flag := range in.Flags {
		if flag.Key != "platform" || flag.Value == "" {
			d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
		} else if strings.Contains(flag.Value, "$") {
			d.unknown(UnknownComputedPath, flag.Value, in.Line, DecideConfigFile)
		} else if !strings.HasPrefix(flag.Value, "linux/") {
			d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
			d.blocked = true
		}
	}
	base := words[0]
	if strings.Contains(base, "$") {
		d.unknown(UnknownComputedPath, base, in.Line, DecideConfigFile)
	} else if base != "scratch" && !d.stageNamed(base) {
		d.image(KindBuildInput, base, in.Line)
		// An image's inherited ONBUILD commands and a named context override
		// cannot be read from the Dockerfile bytes.
		d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain, DecideConfigFile)
	}
	if name != "" {
		d.aliases[name] = d.stages
	}
	d.stages++
}

func (d *dockerRead) stageNamed(name string) bool {
	_, ok := d.aliases[strings.ToLower(name)]
	return ok
}

func (d *dockerRead) image(kind Kind, raw string, line int) {
	if strings.Contains(raw, "$") {
		d.unknown(UnknownComputedPath, raw, line, DecideConfigFile)
		return
	}
	name, digest, hasDigest := strings.Cut(raw, "@")
	if hasDigest && !dockerDigest.MatchString(digest) {
		d.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
		return
	}
	if colon := strings.LastIndexByte(name, ':'); colon > strings.LastIndexByte(name, '/') {
		if !dockerTag.MatchString(name[colon+1:]) {
			d.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
			return
		}
		name = name[:colon]
	}
	if !dockerImage.MatchString(name) {
		d.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
		return
	}
	d.edge(kind, raw, "docker:"+name, ResolvedExternal, digest, line)
}

func (d *dockerRead) otherSource(name string, line int) {
	if strings.Contains(name, "$") {
		d.unknown(UnknownComputedPath, name, line, DecideConfigFile)
		return
	}
	if n, err := strconv.Atoi(name); err == nil {
		if n < 0 || n >= d.stages-1 {
			d.unknown(UnknownUnresolvedAlias, name, line, DecideToolchain)
		}
		return
	}
	if i, ok := d.aliases[strings.ToLower(name)]; ok {
		if i == d.stages-1 {
			d.unknown(UnknownUnresolvedAlias, name, line, DecideToolchain)
		}
		return
	}
	// A name outside the already known stages may be a forward stage, an
	// image or a named context. Only a pinned image spelling merits an edge.
	if strings.Contains(name, "@") {
		d.image(KindBuildInput, name, line)
	}
	d.unknown(UnknownUnresolvedAlias, name, line, DecideConfigFile, DecideToolchain)
}

func (d *dockerRead) copy(in extractor.DockerInstruction) {
	sources, ok := extractor.DockerCopyWords(in.Args, in.Escape)
	if !ok || len(sources) < 2 {
		d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
		return
	}
	var from string
	var excludes []dockerPattern
	for _, flag := range in.Flags {
		switch flag.Key {
		case "chown", "chmod", "link":
		case "keep-git-dir", "checksum", "unpack":
			if in.Name != "ADD" {
				d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
			}
		case "from":
			if in.Name != "COPY" || flag.Value == "" || from != "" {
				d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
				return
			}
			from = flag.Value
		case "exclude":
			if strings.Contains(flag.Value, "$") {
				d.unknown(UnknownComputedPath, flag.Value, in.Line, DecideConfigFile)
				return
			}
			pattern, err := compileDockerPattern(flag.Value)
			if err != nil {
				d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
				return
			}
			excludes = append(excludes, pattern)
		default:
			// --parents changes how source paths and exclusions are rooted.
			d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
			return
		}
	}
	if _, ok := extractor.DockerHeredoc(sources[len(sources)-1]); ok {
		d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
		return
	}
	if from != "" {
		d.otherSource(from, in.Line)
	}
	for _, source := range sources[:len(sources)-1] {
		if _, ok := extractor.DockerHeredoc(source); ok {
			continue
		}
		if strings.Contains(source, "$") {
			d.unknown(UnknownComputedPath, source, in.Line, DecideConfigFile)
		} else if from == "" {
			if in.Name == "ADD" && dockerRemote(source) {
				// Suppress URL userinfo, host and payload. Native ADD can also
				// unpack content whose dependencies are opaque to this view.
				d.unknown(UnknownExternalUnpinned, "", in.Line, DecideLockfile, DecideConfigFile)
			} else {
				d.local(source, excludes, in.Line)
			}
		}
	}
}

func dockerRemote(source string) bool {
	return strings.Contains(source, "://") || strings.Contains(source, "@") && strings.Contains(source, ":")
}

func (d *dockerRead) run(in extractor.DockerInstruction) {
	for _, flag := range in.Flags {
		switch flag.Key {
		case "mount":
			d.mount(flag.Value, in.Line)
		case "network", "security":
		default:
			d.unknown(UnknownUnsupportedConstruct, "", in.Line, DecideToolchain)
		}
	}
	if in.Args == "" {
		d.unknown(UnknownParseError, "", in.Line, DecideToolchain)
	}
}

func (d *dockerRead) mount(raw string, line int) {
	if strings.Contains(raw, "$") {
		d.unknown(UnknownComputedPath, raw, line, DecideConfigFile)
		return
	}
	fields, err := csv.NewReader(strings.NewReader(raw)).Read()
	if err != nil {
		d.unknown(UnknownParseError, "", line, DecideToolchain)
		return
	}
	kind, source, from := "bind", ".", ""
	for _, field := range fields {
		key, value, hasValue := strings.Cut(field, "=")
		switch strings.ToLower(key) {
		case "type":
			kind = strings.ToLower(value)
		case "source", "src":
			if hasValue && value != "" {
				source = value
			}
		case "from":
			from = value
		case "target", "dst", "destination", "readonly", "ro", "readwrite", "rw", "required",
			"id", "sharing", "size", "mode", "uid", "gid", "env":
		default:
			d.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
		}
	}
	switch kind {
	case "bind":
		if from != "" {
			d.otherSource(from, line)
		} else if strings.ContainsAny(source, "*?[") {
			d.unknown(UnknownUnboundedGlob, source, line, DecideToolchain)
		} else {
			d.local(source, nil, line)
		}
	case "cache", "tmpfs":
		if from != "" {
			d.otherSource(from, line)
		}
	case "secret", "ssh":
		d.unknown(UnknownUnsupportedConstruct, "", line, DecideDeclaration, DecideObservation)
	default:
		d.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
	}
}
