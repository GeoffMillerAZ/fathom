package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
)

// gone is a symbol fathom read as unknown.
type gone struct {
	Name   string `json:"name"`
	From   string `json:"from"`
	Reason string `json:"reason"`
}

// commitRead is what treedelta -symbols said about one commit.
type commitRead struct {
	Subject string         `json:"subject"`
	Commit  string         `json:"commit"`
	Moved   []move         `json:"moved"`
	Unknown map[string]int `json:"unknown"`
	// Unread counts the paths not read in full, by reason.
	Unread map[string]int `json:"unread"`
	// Gone lists the unknown symbols of a labelled commit only.
	Gone []gone `json:"gone,omitempty"`
}

// says reports whether fathom named any symbol or path for the commit.
func (r commitRead) says() bool { return len(r.Moved)+len(r.Unknown)+len(r.Unread) > 0 }

type labelled struct {
	Subject string `json:"subject"`
	Commit  string `json:"commit"`
	Moves   []struct {
		Name string `json:"name"`
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"moves"`
}

func isLabelled(labels []labelled, commit string) bool {
	return slices.ContainsFunc(labels, func(l labelled) bool { return l.Commit == commit })
}

func treedelta(bin, old, new string, keepGone bool) (commitRead, error) {
	out := commitRead{Moved: []move{}, Unknown: map[string]int{}, Unread: map[string]int{}}
	data, err := exec.Command(bin, "treedelta", "-symbols", old, new).Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return out, err
	}
	type position struct {
		Identity struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"identity"`
		Path string `json:"path"`
	}
	var report struct {
		Symbols *struct {
			Moved   []struct{ From, To position }
			Unknown []struct {
				From   position
				Reason string
			}
			Unread []struct{ Reason string }
		} `json:"symbols"`
	}
	if err := json.Unmarshal(data, &report); err != nil || report.Symbols == nil {
		return out, fmt.Errorf("treedelta gave no symbols: %v", err)
	}
	for _, m := range report.Symbols.Moved {
		out.Moved = append(out.Moved, move{m.From.Identity.Kind, m.From.Identity.Name, m.From.Path, m.To.Path})
	}
	for _, u := range report.Symbols.Unknown {
		out.Unknown[u.Reason]++
		if keepGone {
			out.Gone = append(out.Gone, gone{u.From.Identity.Name, u.From.Path, u.Reason})
		}
	}
	for _, u := range report.Symbols.Unread {
		out.Unread[u.Reason]++
	}
	return out, nil
}

// record runs the fathom-lang binary on every commit's two checkouts. It saves
// each commit under the binary's digest, so a second start goes on from there.
func record(subjects []subject, clones, bin string) error {
	var native packed[commitMoves]
	if err := unpackJSON("native.json.gz", &native); err != nil {
		return err
	}
	all, lists, err := listCommits(subjects, clones)
	if err != nil {
		return err
	}
	if !slices.Equal(lists, native.Commits) {
		return errors.New("the clones do not give the listed commits")
	}
	var labels []labelled
	if err := unpackJSON("labels.json.gz", &labels); err != nil {
		return err
	}
	binary, err := fileDigest(bin)
	if err != nil {
		return err
	}
	saved := filepath.Join(clones, "read-"+binary[:16])
	if err := os.MkdirAll(saved, 0o755); err != nil {
		return err
	}
	out := packed[commitRead]{Commits: lists}
	const workers = 3
	for _, s := range subjects {
		repo := filepath.Join(clones, s.Name)
		list := all[s.Name]
		reads := make([]commitRead, len(list))
		var todo []int
		for i, c := range list {
			if readJSON(filepath.Join(saved, c+".json"), &reads[i]) != nil {
				todo = append(todo, i)
			}
		}
		scratch, err := os.MkdirTemp(clones, "wt-")
		if err != nil {
			return err
		}
		failures := make([]error, workers)
		var wg sync.WaitGroup
		var add sync.Mutex // git worktree add is not safe to run twice at once
		for w := range workers {
			wg.Go(func() {
				old := filepath.Join(scratch, fmt.Sprintf("old%d", w))
				new := filepath.Join(scratch, fmt.Sprintf("new%d", w))
				add.Lock()
				_, err1 := git(repo, "worktree", "add", "-q", "--detach", old, s.Commit)
				_, err2 := git(repo, "worktree", "add", "-q", "--detach", new, s.Commit)
				add.Unlock()
				if failures[w] = errors.Join(err1, err2); failures[w] != nil {
					return
				}
				for j := w; j < len(todo); j += workers {
					i := todo[j]
					c := list[i]
					_, err1 := git(old, "checkout", "-q", "--force", "--detach", c+"^1")
					_, err2 := git(new, "checkout", "-q", "--force", "--detach", c)
					_, err3 := git(old, "clean", "-qfdx")
					_, err4 := git(new, "clean", "-qfdx")
					read, err5 := treedelta(bin, old, new, isLabelled(labels, c))
					if failures[w] = errors.Join(err1, err2, err3, err4, err5); failures[w] != nil {
						return
					}
					read.Subject, read.Commit = s.Name, c
					reads[i] = read
					if failures[w] = writeJSON(filepath.Join(saved, c+".json"), read); failures[w] != nil {
						return
					}
				}
			})
		}
		wg.Wait()
		if err := errors.Join(failures...); err != nil {
			return err
		}
		for _, r := range reads {
			if r.says() || isLabelled(labels, r.Commit) {
				out.Rows = append(out.Rows, r)
			}
		}
		log.Printf("%s: %d commits read", s.Name, len(todo))
	}
	return packJSON("record.json.gz", out)
}
