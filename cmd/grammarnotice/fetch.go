package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

const fetchRetries = 3
const maxSourceBytes = 512 << 20

var (
	lockRepo = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]*/[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)
	lockTag  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)
)

var errDigest = errors.New("downloaded archive SHA-256 differs from lock")

// FetchSources fills the source cache from the addresses the lock names, the
// same ones grammars/build.sh reads. A file gets its final name only after its
// SHA-256 matches the lock. Nothing is unpacked or executed.
func FetchSources(lockBytes []byte, cache string, client *http.Client, out io.Writer) error {
	lock, err := tsengine.ParseGrammarLock(lockBytes)
	if err != nil {
		return err
	}
	if len(lock.Grammars) == 0 {
		return errors.New("empty grammar inventory")
	}
	slices.SortFunc(lock.Grammars, func(a, b tsengine.GrammarLockRow) int { return strings.Compare(a.Blob, b.Blob) })
	for _, row := range lock.Grammars {
		if !lockRepo.MatchString(row.Repo) || !lockTag.MatchString(row.Tag) || strings.Contains(row.Tag, "..") || !isHex(row.TarballSHA256, 64) {
			return fmt.Errorf("%s: invalid source pin", row.Blob)
		}
	}
	if err := os.MkdirAll(cache, 0755); err != nil {
		return err
	}
	// GitHub answers an archive address with a redirect to its download host.
	safe := *client
	safe.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || (req.URL.Host != "github.com" && req.URL.Host != "codeload.github.com") || len(via) > 4 {
			return errors.New("refused redirect")
		}
		return nil
	}
	fetched, present := 0, 0
	for _, row := range lock.Grammars {
		file := filepath.Join(cache, row.TarballSHA256+".tar.gz")
		if sourceMatches(file, row.TarballSHA256) {
			present++
			fmt.Fprintf(out, "%s: already present\n", row.Blob)
			continue
		}
		ref := "refs/tags/" + row.Tag
		if isHex(row.Tag, 40) {
			ref = row.Tag
		}
		address := "https://github.com/" + row.Repo + "/archive/" + ref + ".tar.gz"
		for attempt := 0; ; attempt++ {
			err = download(&safe, address, file, row.TarballSHA256)
			if err == nil || errors.Is(err, errDigest) || attempt == fetchRetries {
				break
			}
			time.Sleep(time.Duration(attempt) * time.Second)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", row.Blob, err)
		}
		fetched++
		fmt.Fprintf(out, "%s: fetched\n", row.Blob)
	}
	fmt.Fprintf(out, "grammar sources: %d matched (%d fetched, %d already present)\n", fetched+present, fetched, present)
	return nil
}

func sourceMatches(file, digest string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	return err == nil && hex.EncodeToString(hash.Sum(nil)) == digest
}

func download(client *http.Client, address, file, digest string) error {
	res, err := client.Get(address)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed with status %d", res.StatusCode)
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "partial-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(res.Body, maxSourceBytes+1))
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	if n > maxSourceBytes {
		return errors.New("source archive exceeds size limit")
	}
	if hex.EncodeToString(hash.Sum(nil)) != digest {
		return errDigest
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
