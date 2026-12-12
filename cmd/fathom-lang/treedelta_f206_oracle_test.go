package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const f206PairSHA = "28658a854cb7deffe53d477442749bebe6590ee7dd2120232cd0c659ea3999da"

var f206Columns = []string{"repository", "url", "pin", "old", "new", "selection",
	"C3", "C4", "submodule_or_vcs", "other_hidden", "coverage_registered"}

func readF206Pairs(t *testing.T, filename string) []f206Pair {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != f206PairSHA {
		t.Fatalf("unexpected F206 manifest digest %x", digest)
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma, reader.Comment = '\t', '#'
	reader.FieldsPerRecord = len(f206Columns)
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, f206Columns) {
		t.Fatalf("F206 manifest header %v: %v", header, err)
	}
	var pairs []f206Pair
	seen := map[deltaPair]bool{}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		c3, err3 := strconv.Atoi(row[6])
		c4, err4 := strconv.Atoi(row[7])
		if err3 != nil || err4 != nil || c3 < 0 || c4 < 0 {
			t.Fatalf("F206 bad supply at row %d", len(pairs)+1)
		}
		p := f206Pair{deltaPair: deltaPair{repo: row[0], parent: row[3], child: row[4]}, pin: row[2],
			selection: row[5], c3: c3, c4: c4, gitlinkOrVCS: row[8] == "1", otherHidden: row[9] == "1",
			coverage: row[10] == "1"}
		if seen[p.deltaPair] || p.flagged() != (p.gitlinkOrVCS || p.otherHidden) || p.control() != (c3 == 0 && c4 == 0) {
			t.Fatalf("F206 inconsistent pair row %d", len(pairs)+1)
		}
		seen[p.deltaPair] = true
		pairs = append(pairs, p)
	}
	if len(pairs) != 712 {
		t.Fatalf("F206 manifest contains %d pairs", len(pairs))
	}
	return pairs
}

type f206DiskReceipt struct {
	PairSHA, Repos, Temp, GitVersion, Head string
	FreeBefore, FreeAfter, MaxPairBytes    int64
	ObjectStoreBytes, HydratedBlobs        int64
}

func checkF206Drives(t *testing.T, filename, repos string) f206DiskReceipt {
	t.Helper()
	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	var receipt f206DiskReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	version, err := exec.Command("git", "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := gitBytes(t, ".", nil, "rev-parse", "HEAD")
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if receipt.PairSHA != f206PairSHA || receipt.Repos != repos || receipt.Temp != temp ||
		receipt.GitVersion != strings.TrimSpace(string(version)) || receipt.Head != strings.TrimSpace(string(head)) ||
		receipt.MaxPairBytes <= 0 || receipt.FreeAfter-receipt.MaxPairBytes < 45<<30 {
		t.Fatalf("F206 disk receipt does not bind this run or reserve the disk floor: %+v", receipt)
	}
	return receipt
}

type f206PairReceipt struct {
	Repo, Old, New, Selection string
	Coverage                  bool
	Read                      f206Read
	Native                    []f206NativeIdentity
	Paths                     deltaGrade
	Issues                    []f206Issue
	Examples, Hidden          []string
	Refusal                   string
	C3Credit, C4Credit        int
}

type f206RepeatReceipt struct {
	Repo, Old, New string
	Coverage       bool
	Read           f206Read
	Mismatch       bool
	TimeDifference bool
}

type f206Bar struct {
	Verdict  string
	Failures int
}

type f206Summary struct {
	Pairs, Read, Refused, Hidden, Flagged, Oversize          int
	OraclePaths, B1Matched, B1Residual, B2Paths, B2Explained int
	CappedC3, CappedC4                                       int
	B1, B2, B3, B4, B5                                       f206Bar
	TimeDifferences                                          int
	RefusalClasses, HiddenClasses                            map[string]int
}

func f206Verdict(failures int, enough bool) f206Bar {
	switch {
	case failures != 0:
		return f206Bar{"FAIL", failures}
	case enough:
		return f206Bar{"PASS", 0}
	default:
		return f206Bar{"not measured", 0}
	}
}

func summarizeF206(first []f206PairReceipt, second []f206RepeatReceipt, withoutCoverage bool) f206Summary {
	s := f206Summary{RefusalClasses: map[string]int{}, HiddenClasses: map[string]int{}}
	c3, c4 := map[string]int{}, map[string]int{}
	var b1, b2, b3, b4, b5 int
	for _, p := range first {
		if withoutCoverage && p.Coverage {
			continue
		}
		s.Pairs++
		s.Read += p.Paths.PairsRead
		s.OraclePaths += p.Paths.ReadOraclePaths
		s.B1Matched += p.Paths.B1Matched
		s.B1Residual += p.Paths.B1Residual
		s.B2Paths += p.Paths.B2Paths
		s.B2Explained += p.Paths.B2Explained
		if p.Refusal != "" {
			s.Refused++
			s.RefusalClasses[p.Refusal]++
		}
		if strings.HasPrefix(p.Selection, "flagged-") {
			s.Flagged++
		} else if len(p.Hidden) != 0 {
			s.Hidden++
			for _, class := range p.Hidden {
				s.HiddenClasses[class]++
			}
		}
		for _, identity := range p.Native {
			if strings.HasSuffix(identity.Class, "-oversize") {
				s.Oversize++
			}
		}
		b1 += p.Paths.B1Disagree + p.Paths.B1Unclaimed
		b2 += p.Paths.B2Unexplained + p.Paths.B2Extra + p.Paths.B2Twice
		for _, issue := range p.Issues {
			switch issue.Bar {
			case "B3":
				b3++
			case "B4":
				b4++
			}
		}
		c3[p.Repo] += min(p.C3Credit, 5)
		c4[p.Repo] += min(p.C4Credit, 2)
	}
	for _, count := range c3 {
		s.CappedC3 += min(count, 12)
	}
	for _, count := range c4 {
		s.CappedC4 += min(count, 5)
	}
	var repeats int
	for _, p := range second {
		if withoutCoverage && p.Coverage {
			continue
		}
		repeats++
		if p.TimeDifference {
			s.TimeDifferences++
		} else if p.Mismatch {
			b5++
		}
	}
	s.B1 = f206Verdict(b1, s.Read >= 200 && s.OraclePaths >= 2000)
	s.B2 = f206Verdict(b2, s.Read >= 200)
	s.B3 = f206Verdict(b3, s.CappedC3 >= 50)
	s.B4 = f206Verdict(b4, s.CappedC4 >= 20)
	s.B5 = f206Verdict(b5, repeats == s.Pairs && s.TimeDifferences == 0)
	if b5 == 0 && s.TimeDifferences != 0 {
		s.B5.Verdict = "time-budget difference"
	}
	return s
}

func readF206Trees(t *testing.T, repo string, p f206Pair, workers int, snapshot f206Snapshot) (f206Read, f206Assessment, []f206NativeIdentity) {
	t.Helper()
	// The helper cleans up even on t.Fatal so the next pair cannot retain these roots.
	base, err := os.MkdirTemp("", "lx42-f206-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.RemoveAll(base); err != nil {
			t.Fatal(err)
		}
	}()
	oldRoot, newRoot := filepath.Join(base, "old"), filepath.Join(base, "new")
	var expected f206Expected
	if workers == 1 {
		expected = deriveF206Expected(t, repo, p, snapshot)
	}
	for _, side := range []struct {
		root string
		rows []treeRow
	}{{oldRoot, snapshot.old}, {newRoot, snapshot.new}} {
		if err := os.Mkdir(side.root, 0o755); err != nil {
			t.Fatal(err)
		}
		materializeDeltaRows(t, repo, side.root, side.rows)
	}
	start := time.Now()
	result := treeDelta(context.Background(), oldRoot, newRoot, true, workers)
	elapsed := time.Since(start)
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	read := f206Read{Digest: hex.EncodeToString(digest[:]), Millis: elapsed.Milliseconds(),
		OldRefusal: result.Old.Refused, NewRefusal: result.New.Refused}
	var grade f206Assessment
	if workers == 1 {
		grade = gradeF206Pair(p, snapshot, expected, result)
	}
	return read, grade, expected.identities
}

func openF206Ledger(t *testing.T, path string) *json.Encoder {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	return json.NewEncoder(file)
}

func appendF206(t *testing.T, ledger *json.Encoder, row any) {
	t.Helper()
	if err := ledger.Encode(row); err != nil {
		t.Fatal(err)
	}
}

func TestLX42F206Oracle(t *testing.T) {
	manifest := os.Getenv("FATHOM_LX42_F205_MANIFEST")
	if manifest == "" {
		t.Skip("FATHOM_LX42_F205_MANIFEST not set")
	}
	repos := os.Getenv("FATHOM_LX42_F205_REPOS")
	out := os.Getenv("FATHOM_LX42_F205_OUT")
	disk := os.Getenv("FATHOM_LX42_F205_DISK")
	if !filepath.IsAbs(repos) || !filepath.IsAbs(out) || !filepath.IsAbs(disk) || !filepath.IsAbs(manifest) {
		t.Fatal("set the absolute F206 manifest, repository, output, and disk-receipt paths")
	}
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	pairs := readF206Pairs(t, manifest)
	receipt := checkF206Drives(t, disk, repos)
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	attempts := openF206Ledger(t, filepath.Join(out, "started.jsonl"))
	firstLedger := openF206Ledger(t, filepath.Join(out, "first.jsonl"))
	secondLedger := openF206Ledger(t, filepath.Join(out, "second.jsonl"))
	verifiedPins := map[string]string{}
	for _, pair := range pairs {
		if _, ok := verifiedPins[pair.repo]; ok {
			continue
		}
		repo := filepath.Join(repos, pair.repo+".git")
		pin := strings.TrimSpace(string(gitBytes(t, repo, nil, "rev-parse", "--verify", pair.pin)))
		if pin != pair.pin {
			t.Fatalf("%s: pin %q differs from %s", pair.repo, pin, pair.pin)
		}
		verifiedPins[pair.repo] = pin
	}
	if len(verifiedPins) != 25 {
		t.Fatalf("F206 verified %d repositories", len(verifiedPins))
	}

	first := make([]f206PairReceipt, 0, len(pairs))
	byPair := make(map[deltaPair]f206Read, len(pairs))
	for _, p := range pairs {
		appendF206(t, attempts, []string{"first", p.repo, p.parent, p.child})
		repo := filepath.Join(repos, p.repo+".git")
		snapshot := f206Snapshot{old: lsTree(t, repo, p.parent), new: lsTree(t, repo, p.child),
			diffA: gitDiff(t, repo, p.deltaPair, "--no-renames")}
		read, grade, identities := readF206Trees(t, repo, p, 1, snapshot)
		row := f206PairReceipt{
			Repo: p.repo, Old: p.parent, New: p.child, Selection: p.selection, Coverage: p.coverage, Read: read,
			Native: identities, Paths: grade.paths, Issues: grade.issues, Examples: grade.examples, Hidden: grade.hidden,
			Refusal: grade.refusal, C3Credit: grade.c3, C4Credit: grade.c4,
		}
		first = append(first, row)
		byPair[p.deltaPair] = read
		appendF206(t, firstLedger, row)
	}

	shuffled := slices.Clone(pairs)
	rand.New(rand.NewPCG(42, 42)).Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	second := make([]f206RepeatReceipt, 0, len(pairs))
	for _, p := range shuffled {
		appendF206(t, attempts, []string{"second", p.repo, p.parent, p.child})
		repo := filepath.Join(repos, p.repo+".git")
		snapshot := f206Snapshot{old: lsTree(t, repo, p.parent), new: lsTree(t, repo, p.child)}
		read, _, _ := readF206Trees(t, repo, p, 4, snapshot)
		previous := byPair[p.deltaPair]
		row := f206RepeatReceipt{Repo: p.repo, Old: p.parent, New: p.child, Read: read, Coverage: p.coverage,
			Mismatch: previous.Digest != read.Digest, TimeDifference: previous.timeRefused() != read.timeRefused()}
		second = append(second, row)
		appendF206(t, secondLedger, row)
	}
	all, without := summarizeF206(first, second, false), summarizeF206(first, second, true)
	summary := struct {
		Disk             f206DiskReceipt
		All, WithoutFive f206Summary
	}{receipt, all, without}
	raw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "summary.json"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("F206 primary verdicts: B1 %s, B2 %s, B3 %s, B4 %s, B5 %s", all.B1.Verdict,
		all.B2.Verdict, all.B3.Verdict, all.B4.Verdict, all.B5.Verdict)
	if all.B1.Failures+all.B2.Failures+all.B3.Failures+all.B4.Failures+all.B5.Failures != 0 || all.TimeDifferences != 0 {
		t.Error("F206 disagreements or time-budget differences recorded in summary.json")
	}
}
