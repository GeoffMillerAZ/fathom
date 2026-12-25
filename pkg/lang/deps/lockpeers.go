package deps

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// ReadLockPeers returns, for each package an npm, pnpm or Yarn Berry lockfile
// holds, the sorted names it asks for as peers. A package is listed under its
// own name and its install name, with the peers of every version held. name is
// the lockfile's base name. ok is false when the file was not read: it is too
// large, does not parse, or its format records no peers, as Yarn 1 does not.
func ReadLockPeers(name string, src []byte) (peers map[string][]string, ok bool) {
	if len(src) > MaxLockfileBytes {
		return nil, false
	}
	held := lockPeerSet{}
	switch name {
	case "package-lock.json", "npm-shrinkwrap.json":
		ok = held.npm(src)
	case "pnpm-lock.yaml":
		ok = held.yaml(src, false)
	case "yarn.lock":
		ok = held.yaml(src, true)
	}
	if !ok {
		return nil, false
	}
	peers = map[string][]string{}
	for pkg, asks := range held {
		peers[pkg] = slices.Sorted(maps.Keys(asks))
	}
	return peers, true
}

type lockPeerSet map[string]map[string]bool

func (s lockPeerSet) hold(name string, peers map[string]any) {
	if name == "" {
		return
	}
	if s[name] == nil {
		s[name] = map[string]bool{}
	}
	for peer := range peers {
		s[name][peer] = true
	}
}

func (s lockPeerSet) npm(src []byte) bool {
	if ReadLockfile(src).Refused != "" {
		return false
	}
	type entry struct {
		Name             string         `json:"name"`
		Resolved         string         `json:"resolved"`
		Link             bool           `json:"link"`
		PeerDependencies map[string]any `json:"peerDependencies"`
	}
	var file struct {
		Packages map[string]entry `json:"packages"`
	}
	if json.Unmarshal(src, &file) != nil {
		return false
	}
	for key, e := range file.Packages {
		folder, installed := lockFolder(key)
		if !installed {
			continue
		}
		if e.Link {
			target, ok := file.Packages[e.Resolved]
			if !ok {
				continue
			}
			e = target
		}
		s.hold(folder, e.PeerDependencies)
		if e.Name != folder {
			s.hold(e.Name, e.PeerDependencies)
		}
	}
	return true
}

// yaml reads every document: pnpm may write more than one.
func (s lockPeerSet) yaml(src []byte, yarn bool) bool {
	type entry struct {
		Name             string         `yaml:"name"`
		PeerDependencies map[string]any `yaml:"peerDependencies"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(src))
	read := false
	for {
		var doc map[string]yaml.Node
		if err := decoder.Decode(&doc); errors.Is(err, io.EOF) {
			return read
		} else if err != nil {
			return false
		}
		if yarn {
			// Only Berry writes __metadata, and only Berry records peers.
			if _, ok := doc["__metadata"]; !ok {
				return false
			}
			read = true
			for key, node := range doc {
				var e entry
				if key == "__metadata" {
					continue
				}
				if node.Decode(&e) != nil {
					return false
				}
				for _, descriptor := range strings.Split(key, ", ") {
					if at := strings.LastIndex(descriptor, "@npm:"); at > 0 {
						s.hold(descriptor[:at], e.PeerDependencies)
					} else if at := strings.Index(descriptor[min(1, len(descriptor)):], "@"); at >= 0 {
						s.hold(descriptor[:at+1], e.PeerDependencies)
					}
				}
			}
			continue
		}
		version, ok := doc["lockfileVersion"]
		if !ok {
			continue
		}
		read = true
		var packages map[string]entry
		if node, ok := doc["packages"]; ok && node.Decode(&packages) != nil {
			return false
		}
		for key, e := range packages {
			name := e.Name
			if name == "" {
				name = pnpmKeyName(key, strings.HasPrefix(version.Value, "5"))
			}
			s.hold(name, e.PeerDependencies)
		}
	}
}

// pnpmKeyName is the name in a packages key: name@version, /name@version, or
// /name/version in lockfile version 5.
func pnpmKeyName(key string, slashed bool) string {
	key = strings.TrimPrefix(key, "/")
	if slashed {
		return path.Dir(key)
	}
	key, _, _ = strings.Cut(key, "(")
	if at := strings.Index(key[min(1, len(key)):], "@"); at >= 0 {
		return key[:at+1]
	}
	return ""
}
