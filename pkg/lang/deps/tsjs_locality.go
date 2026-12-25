package deps

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"path"
	"strings"
)

// A repository inventory belongs to exactly one ReadFile or ReadFiles call.
// Reader options and the caller's FS identity never retain this evidence.
// Batches are read sequentially, so the lazy inventory needs no shared lock.
type tsjsPackageInventory struct {
	ready bool
	names map[string]bool
	// identities lists, by package name, the manifests that declare it.
	identities map[string][]tsjsIdentity
	manifests  []string
	// broken holds the bytes of manifests that are not valid JSON.
	broken [][]byte
	code   UnknownCode
	// links are the symbolic links that may name a folder.
	links []tsjsLink
	// locks holds each lockfile read, by path.
	locks map[string]*tsjsLock
}

// A tsjsLink is a link at dir. target is the folder of the tree it names, and
// is empty where that folder is not known.
type tsjsLink struct{ dir, target string }

type tsjsIdentity struct{ dir, version string }

// packageInventory reads every manifest of the tree once.
func (g *tsjsRead) packageInventory() (*tsjsPackageInventory, UnknownCode) {
	inventory := g.repo.tsPackages
	if inventory == nil {
		return nil, UnknownMissingConfig
	}
	if !inventory.ready {
		inventory.names = make(map[string]bool)
		inventory.identities = make(map[string][]tsjsIdentity)
		inventory.code = inventory.load(g.ctx, g.repo)
		inventory.ready = true
	}
	// These manifests are inputs to the absence proof even when their names
	// differ from the operand. Expose the consulted files as config edges.
	if !g.localityInputs {
		for _, file := range inventory.manifests {
			g.edge(KindConfigRef, file, file, ResolvedFile, "", 0)
		}
		g.localityInputs = true
	}
	return inventory, inventory.code
}

func (g *tsjsRead) provePackageAbsent(pkg string) UnknownCode {
	inventory, code := g.packageInventory()
	if code != "" {
		return code
	}
	if inventory.names[pkg] {
		// Finding a package identity does not establish a supported target.
		// Alias, self-export and visible package resolution already ran.
		return UnknownUnresolvedAlias
	}
	for _, data := range inventory.broken {
		// A broken manifest could declare pkg, plainly or through an escape.
		if bytes.Contains(data, []byte(pkg)) || bytes.IndexByte(data, '\\') >= 0 {
			return UnknownParseError
		}
	}
	return ""
}

func (i *tsjsPackageInventory) load(ctx context.Context, repo repositoryFS) UnknownCode {
	// Bound both traversal and manifest bytes. Reaching a bound cannot prove
	// absence and therefore withholds completeness under the existing sets.
	const maxInventoryEntries = 32 * maxPackageEntries
	const maxInventoryBytes = 32 * maxReadBytes
	dirs := []string{"."}
	entriesSeen, bytesRead, manifestsSeen := 0, 0, 0
	for len(dirs) != 0 {
		if ctx.Err() != nil {
			return UnknownMissingConfig
		}
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		var entries []fs.DirEntry
		var code UnknownCode
		if dir == "." || validTreePath(dir) {
			entries, code = packageEntries(repo, dir)
		} else {
			// A refused name hides nothing when the folder can be listed.
			var err error
			if entries, err = fs.ReadDir(repo.view, dir); err != nil {
				code = UnknownUnsupportedConstruct
			}
		}
		if code != "" {
			return code
		}
		entriesSeen += len(entries)
		if entriesSeen > maxInventoryEntries {
			return UnknownReadLimit
		}
		for _, entry := range entries {
			if ctx.Err() != nil {
				return UnknownMissingConfig
			}
			info, err := entry.Info()
			if err != nil {
				return UnknownMissingConfig
			}
			name := path.Join(dir, entry.Name())
			source := name
			switch info.Mode().Type() {
			case fs.ModeDir:
				dirs = append(dirs, name)
				continue
			case 0:
				if entry.Name() != "package.json" {
					continue
				}
			case fs.ModeSymlink:
				// Every tracked file is walked at its own path, so a link adds
				// nothing to walk. A link is never followed to a folder.
				target, at := tsjsFollow(repo, name)
				if entry.Name() != "package.json" {
					switch {
					case at == nil:
						i.links = append(i.links, tsjsLink{dir: name})
					case at.IsDir():
						i.links = append(i.links, tsjsLink{name, target})
					}
					continue
				}
				if at == nil || !at.Mode().IsRegular() {
					return UnknownUnsupportedConstruct
				}
				source = target
			default:
				return UnknownUnsupportedConstruct
			}
			var data []byte
			if validTreePath(source) {
				data, code = readSource(repo, source)
				i.manifests = append(i.manifests, source)
			} else {
				data, code = tsjsBytes(repo.view, source, maxReadBytes)
			}
			if code != "" {
				return code
			}
			if manifestsSeen++; manifestsSeen > maxPackageEntries {
				return UnknownReadLimit
			}
			if bytesRead += len(data); bytesRead > maxInventoryBytes {
				return UnknownReadLimit
			}
			data = bytes.TrimPrefix(data, []byte("\ufeff"))
			if !json.Valid(data) {
				i.broken = append(i.broken, data)
				continue
			}
			properties, ok := tsjsObject(data)
			if !ok {
				return UnknownParseError
			}
			var version string
			for _, property := range properties {
				if property.key == "version" {
					// A version that is not a string equals no spec.
					_ = json.Unmarshal(property.value, &version)
				}
			}
			for _, property := range properties {
				if property.key != "name" {
					continue
				}
				var identity string
				if !bytes.HasPrefix(bytes.TrimSpace(property.value), []byte{'"'}) || json.Unmarshal(property.value, &identity) != nil {
					return UnknownParseError
				}
				if identity != "" {
					i.names[identity] = true
					i.identities[identity] = append(i.identities[identity], tsjsIdentity{dir, version})
				}
			}
		}
	}
	return ""
}

// tsjsFollow gives what the link at name points at when that is a place of the
// tree reached through no other link. The FileInfo is nil otherwise.
func tsjsFollow(repo repositoryFS, name string) (string, fs.FileInfo) {
	written, err := fs.ReadLink(repo.view, name)
	if err != nil || written == "" || path.IsAbs(written) || strings.Contains(written, `\`) {
		return "", nil
	}
	at := path.Dir(name)
	info, err := repo.Stat(at)
	for _, part := range strings.Split(written, "/") {
		if err != nil || !info.IsDir() {
			return "", nil
		}
		switch part {
		case "", ".":
			continue
		case "..":
			if at == "." {
				return "", nil
			}
			at = path.Dir(at)
		default:
			at = path.Join(at, part)
		}
		info, err = repo.Stat(at)
	}
	if err != nil {
		return "", nil
	}
	return at, info
}

// tsjsBytes reads at most limit bytes of a file.
func tsjsBytes(view fs.FS, name string, limit int64) ([]byte, UnknownCode) {
	f, err := view.Open(name)
	if err != nil {
		return nil, UnknownMissingConfig
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	switch {
	case err != nil:
		return nil, UnknownMissingConfig
	case int64(len(data)) > limit:
		return nil, UnknownReadLimit
	}
	return data, ""
}
