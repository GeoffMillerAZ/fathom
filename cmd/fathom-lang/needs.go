package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// defaultNeedsDeadline is how long the needs view may walk and read.
const defaultNeedsDeadline = 2 * time.Minute

// needsReport is the needs view's JSON: the report with its schema version.
type needsReport struct {
	SchemaVersion int `json:"schema_version"`
	deps.NeedsReport
	Deadline string `json:"deadline"`
}

// needsTargetReport is the JSON of needs -target.
type needsTargetReport struct {
	SchemaVersion int `json:"schema_version"`
	compose.Needed
}

// needsTarget is LP2-66a: the tree files one TypeScript or JavaScript file
// needs, over the composed graph. It exits 1 when the set is unproven.
func needsTarget(ctx context.Context, root, target, maxMemory string, deadline time.Duration, out io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	loaded, err := loadGraph(ctx, graphRun{root: root, maxMemory: maxMemory, kinds: compose.NeededKinds()})
	if err != nil {
		return err
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("opening needs root: cannot open")
	}
	defer repo.Close()
	needed, err := compose.ComputeNeeded(repo.FS(), loaded.tree, loaded.build, target)
	if err != nil {
		return inputUsage(err)
	}
	if err := writeDocument(out, "needs-target", needsTargetReport{SchemaVersion: deps.NeedsSchemaVersion, Needed: needed}); err != nil {
		return err
	}
	if needed.Set != compose.NeededComplete {
		return errUnreadable
	}
	return nil
}

type needsRequest struct {
	Options  deps.NeedsOptions `json:"options"`
	Deadline time.Duration     `json:"deadline"`
	Memory   uint64            `json:"memory"`
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// cmdNeeds is LX-67: the provider files a consumer needs, for Go, over every
// build configuration at once (docs/design/minimal-vendoring-needs-go.md). It
// reads in a supervised child under a memory ceiling and a deadline.
func cmdNeeds(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("needs", flag.ContinueOnError)
	root := flags.String("root", ".", "module root (the directory holding go.mod)")
	provider := flags.String("provider", "", "provider directory or exact local Go replace target, relative to -root")
	var consumers stringList
	flags.Var(&consumers, "consumer", "consumer package directory, or DIR/... for a subtree (repeatable; default: every package outside the provider)")
	noTests := flags.Bool("no-tests", false, "leave the consumer's test files out of the roots")
	onUnknown := flags.String("on-unknown", deps.NeedsRefuse, "refuse (keep nothing more) or widen (keep the smallest unit that holds every possible target, without proof)")
	maxFiles := flags.Int("max-files", deps.DefaultNeedsMaxFiles, "walk limit; reaching it is a stopper")
	deadline := flags.Duration("deadline", defaultNeedsDeadline, "how long the view may walk and read; reaching it is a stopper")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process")
	var entries stringList
	flags.Var(&entries, "entry", "a package directory inside the provider that nothing imports, seeded as a needed directory (repeatable)")
	packagePath := flags.String("package-record", "", "strict vendor package record for a local replacement module")
	declaredFile := flags.String("declared", "", "a file of provider paths kept by declaration, each a tab and a reason (needs -check)")
	check := flags.Bool("check", false, "check the provider as it is: every file proven, declared or unexplained (exit 0 only on pass)")
	exposure := flags.Bool("exposure", false, "report provider directories, proofs and written Go names (needs -check)")
	written := flags.Bool("written", false, "also read every file outside the provider and keep each non-Go provider file one names from the root (a written path: named, not shown to be used)")
	var writtenExclude stringList
	flags.Var(&writtenExclude, "written-exclude", "a file or directory, relative to -root, the -written walk does not read (repeatable; exclude any file that lists the provider's files)")
	target := flags.String("target", "", "a TypeScript or JavaScript file, relative to -root: list the tree files it needs (not with -provider)")
	child := flags.Bool("supervised-child", false, "run as the supervised child (internal)")
	cache := treeCacheFlag(flags)
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := cache(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *child {
		return runNeedsChild(ctx, rootAbs, memory, in, unredacted(out))
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("needs takes no PATH: name the provider with -provider")}
	}
	if *target != "" {
		var other []string
		flags.Visit(func(f *flag.Flag) {
			if !slices.Contains([]string{"root", "target", "deadline", "max-memory", "result-cache"}, f.Name) {
				other = append(other, "-"+f.Name)
			}
		})
		if len(other) > 0 {
			return usageError{fmt.Errorf("needs -target does not take %s", strings.Join(other, " "))}
		}
		if *deadline <= 0 {
			return usageError{errors.New("-deadline must be positive")}
		}
		return needsTarget(ctx, rootAbs, *target, *maxMemory, *deadline, out)
	}
	if *provider == "" {
		return usageError{errors.New("needs requires -provider or -target")}
	}
	if *deadline <= 0 || *maxFiles <= 0 {
		return usageError{errors.New("-deadline and -max-files must be positive")}
	}
	if *exposure && !*check {
		return usageError{errors.New("-exposure needs -check")}
	}
	if *packagePath != "" && *noTests {
		return usageError{errors.New("-no-tests cannot be used with -package-record")}
	}
	var record *deps.NeedsPackageRecordInput
	if *packagePath != "" {
		record = readNeedsPackageRecord(*packagePath)
	}
	var declared []byte
	if *declaredFile != "" {
		if !*check {
			return usageError{errors.New("-declared needs -check")}
		}
		if declared, err = readDeclared(*declaredFile); err != nil {
			return usageError{err}
		}
	}
	for i, e := range entries {
		entries[i] = filepath.ToSlash(e)
	}
	if len(writtenExclude) > 0 && !*written {
		return usageError{errors.New("-written-exclude needs -written")}
	}
	for i, e := range writtenExclude {
		writtenExclude[i] = filepath.ToSlash(e)
	}
	req := needsRequest{Options: deps.NeedsOptions{Provider: filepath.ToSlash(*provider), Consumer: consumers,
		NoTests: *noTests, OnUnknown: *onUnknown, MaxFiles: *maxFiles, Entries: entries, Declared: declared, Check: *check,
		Exposure: *exposure, Written: *written, WrittenExclude: writtenExclude, PackageRecord: record},
		Deadline: *deadline, Memory: memory}
	if req.Options.OnUnknown != deps.NeedsRefuse && req.Options.OnUnknown != deps.NeedsWiden {
		return usageError{errors.New("-on-unknown is refuse or widen")}
	}
	if info, err := os.Stat(rootAbs); err != nil || !info.IsDir() {
		return fmt.Errorf("opening needs root: not a directory")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	sup := &supervisor[*needsReport]{
		root: rootAbs, deadline: *deadline, memory: memory,
		task: task[*needsReport]{
			childArgs: func(root string, memory uint64) []string {
				return []string{"needs", "-supervised-child", "-root", root, "-max-memory", strconv.FormatUint(memory, 10)}
			},
			killed: func(path, reason string) entry[*needsReport] {
				return entry[*needsReport]{Path: path, Result: needsKilled(req, reason)}
			},
			abandoned: func(entry[*needsReport]) bool { return false },
		},
	}
	defer sup.stop()
	result, err := sup.readInput(ctx, string(payload), ".")
	if err != nil {
		return err
	}
	if result.Error != "" {
		if strings.HasPrefix(result.Error, deps.ErrNeedsInput.Error()) {
			return usageError{errors.New(result.Error)}
		}
		return errors.New(result.Error)
	}
	if result.Result == nil {
		return errors.New("the needs reader answered without a result")
	}
	if err := writeDocument(out, "needs", result.Result); err != nil {
		return err
	}
	if c := result.Result.Check; c != nil {
		if c.Verdict != deps.NeedsPass {
			// The reason is the verdict, never an unread file it did not see.
			return fmt.Errorf("needs -check: the verdict is %s; see check and stoppers", c.Verdict)
		}
		return nil
	}
	if !result.Result.Complete {
		return errUnreadable
	}
	return nil
}

// readDeclared reads a -declared file under the reader's byte bound.
func readDeclared(name string) ([]byte, error) {
	f, err := openNeedsInput(declaredInput, name)
	if err != nil {
		return nil, fmt.Errorf("-declared: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(deps.NeedsMaxFileBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("-declared: %w", err)
	}
	if len(b) > deps.NeedsMaxFileBytes {
		return nil, fmt.Errorf("-declared: the file is over %d bytes", deps.NeedsMaxFileBytes)
	}
	return b, nil
}

// needsKilled is the report of a child that was killed: not complete, with
// the limit that ended it as a stopper. Under -on-unknown widen the unit is
// the provider and nothing of it was listed, which a widen-incomplete
// stopper states.
func needsKilled(req needsRequest, reason string) *needsReport {
	limit := "deadline"
	if strings.Contains(reason, "memory") {
		limit = "max_memory"
	}
	stoppers := []deps.NeedsStopper{{Cause: deps.NeedsU7Limit, Detail: limit + ": " + reason}}
	if req.Options.OnUnknown == deps.NeedsWiden {
		stoppers = append(stoppers, deps.NeedsStopper{Cause: deps.NeedsWidenIncomplete, File: req.Options.Provider,
			Detail: limit + ": the reader was stopped and the unit was not listed"})
	}
	rep := deps.NeedsReport{Provider: req.Options.Provider, Consumer: req.Options.Consumer, NoTests: req.Options.NoTests,
		OnUnknown: req.Options.OnUnknown, Needed: []string{}, Kept: []deps.NeedsKept{},
		Stoppers:         stoppers,
		UnresolvedListed: []deps.NeedsStopper{}, KeptWithoutProof: []deps.NeedsWidened{}, Reaches: []deps.NeedsReach{},
		ConsumerDirs: []string{}, PassedThrough: []string{}, OutsideModules: []deps.NeedsOutsideModule{}, Skipped: []deps.NeedsSkip{},
		Limits: deps.NeedsLimits{MaxFiles: req.Options.MaxFiles, MaxFileBytes: deps.NeedsMaxFileBytes,
			MaxDirectoryEntries: deps.NeedsMaxDirectoryEntries, MaxMemoryBytes: req.Memory, Reached: []string{limit}}}
	if rep.Consumer == nil {
		rep.Consumer = []string{}
	}
	if req.Options.Check {
		rep.Check = &deps.NeedsCheck{Verdict: deps.NeedsUnproven, Unexplained: []string{}, Absent: []deps.NeedsAbsent{},
			Declared: []deps.NeedsDeclaration{}, DeclaredGo: []string{}, RedundantDeclarations: []deps.NeedsDeclaration{},
			FailedDeclarations: []deps.NeedsFailedDeclaration{}}
		if req.Options.Exposure {
			rep.Exposure = &deps.NeedsExposure{Withheld: deps.NeedsUnproven}
		}
		if req.Options.Written {
			zero := 0
			rep.Check.Counts.ProvenWritten = &zero
		}
	}
	if req.Options.Written {
		// The child was stopped: nothing it read is reported, so the written
		// walk read nothing.
		exclude := req.Options.WrittenExclude
		if exclude == nil {
			exclude = []string{}
		}
		rep.NeedsWritten = &deps.NeedsWritten{WrittenExclude: exclude,
			WrittenRead: deps.NeedsWrittenRead{Scope: "nothing: the reader was stopped"},
			WrittenGo:   []deps.NeedsWrittenName{}, WrittenDirectories: []deps.NeedsWrittenName{},
			WrittenPatterns: []deps.NeedsWrittenName{}, WrittenMissing: []deps.NeedsWrittenName{},
			WrittenLinks: []deps.NeedsWrittenName{}, WrittenUnread: []deps.NeedsSkip{}}
	}
	return &needsReport{SchemaVersion: deps.NeedsSchemaVersion, NeedsReport: rep, Deadline: req.Deadline.String()}
}

func runNeedsChild(ctx context.Context, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(_ childHeader) (
		func(context.Context, string) (entry[*needsReport], error), func(), error,
	) {
		repo, err := os.OpenRoot(root)
		if err != nil {
			return nil, nil, fmt.Errorf("opening needs root: %w", lang.PublicReadError(root, err))
		}
		read := func(ctx context.Context, payload string) (entry[*needsReport], error) {
			var req needsRequest
			if err := json.Unmarshal([]byte(payload), &req); err != nil {
				return entry[*needsReport]{}, errors.New("invalid needs request")
			}
			ctx, cancel := context.WithTimeout(ctx, req.Deadline)
			defer cancel()
			fsys := repo.FS()
			rep, err := deps.Needs(ctx, fsys, req.Options)
			if err != nil {
				return entry[*needsReport]{Path: ".", Error: lang.PublicReadError(root, err).Error()}, nil
			}
			rep.Limits.MaxMemoryBytes = memory
			if rep.Consumer == nil {
				rep.Consumer = []string{}
			}
			return entry[*needsReport]{Path: ".", Result: &needsReport{SchemaVersion: deps.NeedsSchemaVersion, NeedsReport: rep,
				Deadline: req.Deadline.String()}}, nil
		}
		return read, func() { repo.Close() }, nil
	})
}
