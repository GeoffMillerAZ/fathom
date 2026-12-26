package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respond(r *http.Request, status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func fetchLock(t *testing.T, rows ...tsengine.GrammarLockRow) []byte {
	t.Helper()
	b, err := json.Marshal(tsengine.GrammarLock{Grammars: rows})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fetchRow(name, tag, body string) tsengine.GrammarLockRow {
	return tsengine.GrammarLockRow{Blob: name, Repo: "fixture/" + name, Tag: tag, Commit: strings.Repeat("a", 40), Licence: "MIT", TarballSHA256: digestOf(body)}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestFetchSourcesUsesLockAddressesAndSkipsRightFiles(t *testing.T) {
	commit := strings.Repeat("b", 40)
	lock := fetchLock(t, fetchRow("beta", commit, "two"), fetchRow("alpha", "v1.0.0", "one"))
	var asked []string
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.String())
		if strings.Contains(r.URL.Path, "/alpha/") {
			return respond(r, 200, "one"), nil
		}
		return respond(r, 200, "two"), nil
	})}
	dir := filepath.Join(t.TempDir(), "sources")
	var out strings.Builder
	if err := FetchSources(lock, dir, client, &out); err != nil {
		t.Fatal(err)
	}
	want := []string{"https://github.com/fixture/alpha/archive/refs/tags/v1.0.0.tar.gz", "https://github.com/fixture/beta/archive/" + commit + ".tar.gz"}
	if !slices.Equal(asked, want) {
		t.Fatalf("asked %v", asked)
	}
	if got := len(dirNames(t, dir)); got != 2 {
		t.Fatalf("files %d", got)
	}
	if !strings.Contains(out.String(), "2 matched (2 fetched, 0 already present)") {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := FetchSources(lock, dir, client, &out); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || !strings.Contains(out.String(), "2 matched (0 fetched, 2 already present)") {
		t.Fatal(asked, out.String())
	}
	// A wrong file under the final name is fetched again.
	if err := os.WriteFile(filepath.Join(dir, digestOf("one")+".tar.gz"), []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := FetchSources(lock, dir, client, &out); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, digestOf("one")+".tar.gz")); err != nil || string(b) != "one" {
		t.Fatal(string(b), err)
	}
}

func TestFetchSourcesFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status, attempts int
	}{
		{"digest differs", "other", "SHA-256 differs", 200, 1},
		{"source gone", "", "status 404", 404, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := 0
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				attempts++
				return respond(r, tc.status, tc.body), nil
			})}
			dir := t.TempDir()
			err := FetchSources(fetchLock(t, fetchRow("alpha", "v1", "one"), fetchRow("beta", "v1", "two")), dir, client, io.Discard)
			if err == nil || !strings.HasPrefix(err.Error(), "alpha: ") || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(err)
			}
			if attempts != tc.attempts || len(dirNames(t, dir)) != 0 {
				t.Fatal(attempts, dirNames(t, dir))
			}
		})
	}
}

func TestFetchSourcesRetriesThreeTimes(t *testing.T) {
	attempts := 0
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if attempts++; attempts < 4 {
			return respond(r, 503, ""), nil
		}
		return respond(r, 200, "one"), nil
	})}
	if err := FetchSources(fetchLock(t, fetchRow("alpha", "v1", "one")), t.TempDir(), client, io.Discard); err != nil || attempts != 4 {
		t.Fatal(attempts, err)
	}
}

func TestFetchSourcesRefusesUnsafeRedirectsAndPins(t *testing.T) {
	for _, location := range []string{"http://codeload.github.com/x", "https://example.invalid/x"} {
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "github.com" {
				t.Fatal("followed", r.URL)
			}
			res := respond(r, 302, "")
			res.Header.Set("Location", location)
			return res, nil
		})}
		if err := FetchSources(fetchLock(t, fetchRow("alpha", "v1", "one")), t.TempDir(), client, io.Discard); err == nil {
			t.Fatal("redirect accepted", location)
		}
	}
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		t.Fatal("asked", r.URL)
		return nil, nil
	})}
	for _, row := range []tsengine.GrammarLockRow{
		fetchRow("alpha", "../v1", "one"),
		fetchRow("alpha", "v1?x", "one"),
		{Blob: "alpha", Repo: "a/b/c", Tag: "v1", Commit: strings.Repeat("a", 40), Licence: "MIT", TarballSHA256: digestOf("one")},
	} {
		if err := FetchSources(fetchLock(t, row), t.TempDir(), client, io.Discard); err == nil {
			t.Fatal("pin accepted", row)
		}
	}
}
