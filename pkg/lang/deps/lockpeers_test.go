package deps

import (
	"reflect"
	"testing"
)

func TestReadLockPeers(t *testing.T) {
	want := map[string][]string{"@s/plugin": {"host"}, "host": nil}
	for _, tc := range []struct{ file, src string }{
		{"package-lock.json", `{"lockfileVersion":3,"packages":{"":{},"node_modules/@s/plugin":{"version":"1.0.0","peerDependencies":{"host":"*"}},"node_modules/host":{"version":"1.0.0"}}}`},
		{"pnpm-lock.yaml", "lockfileVersion: '9.0'\npackages:\n  '@s/plugin@1.0.0':\n    peerDependencies: {host: '*'}\n  host@1.0.0: {}\n"},
		{"pnpm-lock.yaml", "lockfileVersion: '6.0'\npackages:\n  /@s/plugin@1.0.0(host@1.0.0):\n    peerDependencies: {host: '*'}\n  /host@1.0.0: {}\n"},
		{"pnpm-lock.yaml", "lockfileVersion: 5.4\npackages:\n  /@s/plugin/1.0.0_host@1.0.0:\n    peerDependencies: {host: '*'}\n  /host/1.0.0: {}\n"},
		{"yarn.lock", "__metadata:\n  version: 8\n\"@s/plugin@npm:^1.0.0\":\n  peerDependencies:\n    host: '*'\n\"host@npm:^1, host@npm:^1.0.0\":\n  version: 1.0.0\n"},
	} {
		got, ok := ReadLockPeers(tc.file, []byte(tc.src))
		if len(got["host"]) == 0 {
			got["host"] = nil
		}
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v %v, want %v", tc.file, got, ok, want)
		}
	}
	for file, src := range map[string]string{
		"yarn.lock":         "# yarn lockfile v1\n\nhost@^1:\n  version \"1.0.0\"\n",
		"pnpm-lock.yaml":    "{",
		"package-lock.json": `{"lockfileVersion":1}`,
		"bun.lock":          "{}",
	} {
		if _, ok := ReadLockPeers(file, []byte(src)); ok {
			t.Errorf("%s read", file)
		}
	}
}
