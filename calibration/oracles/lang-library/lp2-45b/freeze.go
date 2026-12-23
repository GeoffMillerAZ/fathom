package main

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
)

// frozen is what was fixed before the first fathom run. The labels were read
// again and frozen again after it, see the reading.
type frozen struct {
	SeedGo       uint64 `json:"seed_go"`
	SeedPython   uint64 `json:"seed_python"`
	Corpus       string `json:"seeded_corpus_sha256"`
	SeededNative string `json:"seeded_native_sha256"`
	Subjects     string `json:"subjects_sha256"`
	// Commits is the digest of the native history with one row for every
	// commit, as it was first frozen. Packed is the digest of native.json.gz,
	// which leaves out the commits without a move.
	Commits string `json:"commits_and_native_moves_sha256"`
	Packed  string `json:"native_packed_sha256"`
	// Labels is the digest of the text inside labels.json.gz.
	Labels string `json:"labels_sha256"`
}

func fileDigest(name string) (string, error) {
	data, err := os.ReadFile(name)
	return digest(string(data)), err
}

func unpack(name string) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

func unpackJSON(name string, v any) error {
	data, err := unpack(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func textDigest(name string) (string, error) {
	data, err := unpack(name)
	return digest(string(data)), err
}

// wholeDigest puts the commits without a move back and digests the result.
func wholeDigest(subjects []subject, clones string) (string, error) {
	var native packed[commitMoves]
	if err := unpackJSON("native.json.gz", &native); err != nil {
		return "", err
	}
	all, lists, err := listCommits(subjects, clones)
	if err != nil {
		return "", err
	}
	if !slices.Equal(lists, native.Commits) {
		return "", errors.New("the clones do not give the listed commits")
	}
	moves := map[string][]move{}
	for _, row := range native.Rows {
		moves[row.Subject+" "+row.Commit] = row.Moves
	}
	var out []commitMoves
	for _, s := range subjects {
		for _, c := range all[s.Name] {
			row := commitMoves{s.Name, c, moves[s.Name+" "+c]}
			if row.Moves == nil {
				row.Moves = []move{}
			}
			out = append(out, row)
		}
	}
	data, err := gzipJSON(out)
	return digest(string(data)), err
}

// seededNative recounts every seeded case.
func seededNative(cases []seededCase, py *python) ([][]move, error) {
	var out [][]move
	for _, c := range cases {
		read := func(tree map[string]string) (snapshot, error) {
			s := snapshot{}
			for name, src := range tree {
				if c.Language == "go" {
					decls, err := goDecls([]byte(src))
					s[name] = parsed{Decls: decls, Error: err != nil}
					continue
				}
				file, err := py.read([]byte(src))
				if err != nil {
					return nil, err
				}
				s[name] = file
			}
			return s, nil
		}
		old, err := read(c.Old)
		if err != nil {
			return nil, err
		}
		new, err := read(c.New)
		if err != nil {
			return nil, err
		}
		out = append(out, nativeMoves(old, new))
	}
	return out, nil
}

func freeze(subjects []subject, clones, interpreter string) error {
	py, err := startPython(interpreter, "pynative.py")
	if err != nil {
		return err
	}
	cases := seededCorpus()
	moves, err := seededNative(cases, py)
	if err != nil {
		return err
	}
	if err := packJSON("seeded-native.json.gz", moves); err != nil {
		return err
	}
	out := frozen{SeedGo: seedGo, SeedPython: seedPython, Corpus: corpusDigest(cases)}
	for name, into := range map[string]*string{
		"seeded-native.json.gz": &out.SeededNative, "subjects.json": &out.Subjects,
		"native.json.gz": &out.Packed,
	} {
		if *into, err = fileDigest(name); err != nil {
			return err
		}
	}
	if out.Commits, err = wholeDigest(subjects, clones); err != nil {
		return err
	}
	if out.Labels, err = textDigest("labels.json.gz"); err != nil {
		return err
	}
	return writeJSON("frozen.json", out)
}
