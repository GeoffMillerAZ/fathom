package needrecord

import (
	"go/version"
	"strings"
)

var plain = strings.Fields("GOVERSION GOOS GOARCH GOFLAGS GOWORK GOTOOLCHAIN CGO_ENABLED")
var hashed = strings.Fields("GO111MODULE GO386 GOAMD64 GOARM GOARM64 GOMIPS GOMIPS64 GOPPC64 GORISCV64 GOWASM GOEXPERIMENT GOFIPS140 GODEBUG GOMOD GOROOT GOPATH GOMODCACHE GOENV GOCACHE GOTMPDIR GOTOOLDIR")
var redacted = strings.Fields("GOPROXY GOSUMDB GOPRIVATE GONOPROXY GONOSUMDB GOINSECURE GOVCS GOAUTH GOCACHEPROG GOPACKAGESDRIVER AR CC CXX GCCGO PKG_CONFIG CGO_CFLAGS CGO_CPPFLAGS CGO_CXXFLAGS CGO_FFLAGS CGO_LDFLAGS GOGCCFLAGS")

func Normalize(value, scratch string) string {
	if scratch == "" {
		return value
	}
	var out strings.Builder
	for {
		before, after, ok := strings.Cut(value, scratch)
		out.WriteString(before)
		if !ok {
			break
		}
		if after == "" || strings.ContainsRune("/\\:; \t'\"", rune(after[0])) {
			out.WriteString("@scratch")
		} else {
			out.WriteString(scratch)
		}
		value = after
	}
	return out.String()
}

func Project(env map[string]string, scratch string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range plain {
		if v, ok := env[k]; ok {
			out[k] = v
		}
	}
	if !validPlain(out, env["GOVERSION"]) {
		return nil, Fail(Environment, "Go did not report an empty GOFLAGS and strict local workspace-off settings")
	}
	for _, k := range hashed {
		if v, ok := env[k]; ok {
			out[k] = Hash([]byte("fathom-go-env-v1\x00" + k + "\x00" + Normalize(v, scratch)))
		}
	}
	for _, k := range redacted {
		if _, ok := env[k]; ok {
			out[k] = "redacted"
		}
	}
	return out, nil
}

func validPlain(env map[string]string, tool string) bool {
	f, present := env["GOFLAGS"]
	return present && f == "" && env["GOWORK"] == "off" && env["GOTOOLCHAIN"] == "local" &&
		(env["CGO_ENABLED"] == "0" || env["CGO_ENABLED"] == "1") && env["GOVERSION"] == tool && version.IsValid(tool) &&
		target(env["GOOS"]) && target(env["GOARCH"])
}

func target(s string) bool {
	return s != "" && strings.IndexFunc(s, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) == -1
}

func validEnv(env map[string]string, tool string) bool {
	if !validPlain(env, tool) {
		return false
	}
	allowed := map[string]bool{}
	for _, k := range plain {
		allowed[k] = true
	}
	for _, k := range hashed {
		allowed[k] = true
		if v, ok := env[k]; ok && !sumOK(v) {
			return false
		}
	}
	for _, k := range redacted {
		allowed[k] = true
		if v, ok := env[k]; ok && v != "redacted" {
			return false
		}
	}
	for k := range env {
		if !allowed[k] {
			return false
		}
	}
	return true
}
