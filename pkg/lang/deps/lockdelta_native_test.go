package deps

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

type nativePackage struct {
	Location  string  `json:"location"`
	Name      string  `json:"name"`
	Version   string  `json:"version"`
	Source    *string `json:"source"`
	Resolved  *string `json:"resolved"`
	Integrity string  `json:"integrity"`
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// nativeDifference is the packages of a that b holds fewer copies of, as "name version" lines.
func nativeDifference(a, b []nativePackage) []string {
	left := map[string]int{}
	for _, p := range b {
		left[p.Name+" "+p.Version]++
	}
	var out []string
	for _, p := range a {
		key := p.Name + " " + p.Version
		if left[key] == 0 {
			out = append(out, key)
		}
		left[key]--
	}
	slices.Sort(out)
	return out
}

// rowLines writes the package rows of a delta as the lost and gained "name version" lines they stand for.
func rowLines(d LockfileDelta) (lost, gained []string) {
	add := func(into *[]string, name, version string, copies int) {
		for range max(copies, 1) {
			*into = append(*into, name+" "+version)
		}
	}
	for _, p := range d.Removed {
		add(&lost, p.Name, p.Version, p.Copies)
	}
	for _, p := range d.Added {
		add(&gained, p.Name, p.Version, p.Copies)
	}
	for _, c := range d.Changed {
		add(&lost, c.Name, c.From, c.FromCopies)
		add(&gained, c.Name, c.To, c.ToCopies)
	}
	slices.Sort(lost)
	slices.Sort(gained)
	return lost, gained
}

// testdata/lockdelta holds an old and a new project per ecosystem. The .json beside them is `npm query '*'
// --package-lock-only` without its links, and `cargo metadata --locked --all-features` cut to name, version and
// source. The difference here is taken from those lists alone.
func TestLockfileDeltaAgreesWithNativeListings(t *testing.T) {
	for ecosystem, file := range map[string]string{"npm": "package-lock.json", "cargo": "Cargo.lock"} {
		t.Run(ecosystem, func(t *testing.T) {
			dir := "testdata/lockdelta/" + ecosystem + "/"
			var old, cur []nativePackage
			for side, into := range map[string]*[]nativePackage{"old": &old, "new": &cur} {
				if err := json.Unmarshal(readFile(t, dir+side+".json"), into); err != nil {
					t.Fatal(err)
				}
			}
			got := DiffLockfiles(file, readFile(t, dir+"old/"+file), readFile(t, dir+"new/"+file))
			if got.Unknown != "" || len(got.Uncompared) != 0 {
				t.Fatalf("not compared: %+v", got)
			}
			lost, gained := rowLines(got)
			if want := nativeDifference(old, cur); len(want) == 0 || !slices.Equal(lost, want) {
				t.Errorf("lost\n got %v\nwant %v", lost, want)
			}
			if want := nativeDifference(cur, old); len(want) == 0 || !slices.Equal(gained, want) {
				t.Errorf("gained\n got %v\nwant %v", gained, want)
			}
		})
	}
	// The fixtures hold one git source and, for npm, one dropped integrity mark, both on a version that stays.
	read := func(ecosystem, file string) LockfileDelta {
		dir := "testdata/lockdelta/" + ecosystem + "/"
		return DiffLockfiles(file, readFile(t, dir+"old/"+file), readFile(t, dir+"new/"+file))
	}
	for ecosystem, tc := range map[string]struct{ file, name, lost string }{
		"npm": {"package-lock.json", "sourced", "sourced unsigned"}, "cargo": {"Cargo.lock", "memchr", "memchr"},
	} {
		got := read(ecosystem, tc.file)
		if len(got.SourceChanged) != 1 || got.SourceChanged[0].Name != tc.name || got.SourceChanged[0].To != LockSourceGit {
			t.Errorf("%s: source changes %+v", ecosystem, got.SourceChanged)
		}
		var names []string
		for _, p := range got.IntegrityRemoved {
			names = append(names, p.Name)
		}
		if strings.Join(names, " ") != tc.lost {
			t.Errorf("%s: integrity removed %v", ecosystem, names)
		}
	}
}
