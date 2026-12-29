package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// treeBound is one flag that changes a limit of a tree read, and the skip
// reason a read stopped by that limit keeps.
type treeBound struct{ flag, reason, usage string }

var treeBounds = []treeBound{
	{"max-entries", "inventory-limit", "most directory entries listed"},
	{"max-files", "file-limit", "most files read"},
	{"max-bytes", "byte-limit", "most bytes read, such as 128MiB"},
	{"deadline", "time-limit", "longest the tree read may take, such as 2m"},
}

const treeBoundsUsage = `
Tree limits (provisional): -max-entries N (200000), -max-files N (65536),
-max-bytes SIZE (512MiB) and -deadline DURATION (10m) change what one read of a
whole tree may take. They apply to affected, callfit, callkeys, closure, commands,
cycles, deps -tree, dossier, envjoin, facts, find, inventory, licences, links,
mentions, occurrences, pack, paths, receipt, review, roles, sbom, stoppers,
tasks and treedelta. annotate takes -max-files and -max-bytes. A read a limit
stopped keeps its reason: inventory-limit, file-limit, byte-limit or
time-limit.
A folder that a .gitignore pattern matches, or that a package manager installs
into, is not walked and is listed as skipped-folder. -include-ignored walks it. treedelta walks every folder.
`

func defaultTreeLimits() linkLimits {
	b := lang.DefaultTreeBounds()
	return linkLimits{entries: b.Entries, files: b.Files, bytes: b.Bytes, fileBytes: lang.DefaultMaxFileBytes, deadline: b.Deadline}
}

// timeout is the deadline of a read under l. An unset one takes the default.
func (l linkLimits) timeout() time.Duration {
	if l.deadline == 0 {
		return linksDeadline
	}
	return l.deadline
}

// value is what flag name holds under l.
func (l linkLimits) value(name string) string {
	switch name {
	case "max-entries":
		return strconv.Itoa(l.entries)
	case "max-files":
		return strconv.Itoa(l.files)
	case "max-bytes":
		return strconv.FormatInt(l.bytes, 10)
	}
	return l.timeout().String()
}

type treeLimitsKey struct{}

// treeLimits is what the running verb bounds its tree reads by.
func treeLimits(ctx context.Context) linkLimits {
	if l, ok := ctx.Value(treeLimitsKey{}).(linkLimits); ok {
		return l
	}
	return defaultTreeLimits()
}

// treeBoundFlags registers the tree limit flags, all of them or those only
// names. After Parse, the returned function puts the flags the caller set on a
// context, over the limits it already carries: dossier runs verbs that parse
// no limit of their own.
func treeBoundFlags(flags *flag.FlagSet, only ...string) treeSettings {
	cache := treeCacheFlag(flags)
	var set [][2]string
	for _, b := range treeBounds {
		if len(only) != 0 && !slices.Contains(only, b.flag) {
			continue
		}
		flags.Func(b.flag, b.usage, func(v string) error {
			set = append(set, [2]string{b.flag, v})
			return new(linkLimits).set(b.flag, v)
		})
	}
	var includeIgnored bool
	if len(only) == 0 {
		flags.BoolVar(&includeIgnored, "include-ignored", false, "walk the folders that git ignores or a package manager installs into")
	}
	return func(ctx context.Context) (context.Context, error) {
		if includeIgnored {
			ctx = lang.IncludeIgnored(ctx)
		}
		limits := treeLimits(ctx)
		for _, s := range set {
			// Parse already refused a value set would refuse here.
			_ = limits.set(s[0], s[1])
		}
		return cache(context.WithValue(ctx, treeLimitsKey{}, limits))
	}
}

func (l *linkLimits) set(name, v string) error {
	var err error
	var n int64
	switch name {
	case "max-entries":
		l.entries, err = strconv.Atoi(v)
		n = int64(l.entries)
	case "max-files":
		l.files, err = strconv.Atoi(v)
		n = int64(l.files)
	case "max-bytes":
		var size uint64
		size, err = parseSize(v)
		l.bytes, n = int64(size), int64(size)
	default:
		l.deadline, err = time.ParseDuration(v)
		n = int64(l.deadline)
	}
	if err != nil || n < 1 {
		return errors.New("needs a positive value")
	}
	return nil
}

// isTreeBound reports whether name is a tree limit flag.
func isTreeBound(name string) bool {
	return slices.ContainsFunc(treeBounds, func(b treeBound) bool { return b.flag == name })
}

// timeLimitError names -deadline on an error that is the deadline passing.
func timeLimitError(ctx context.Context, err error) error {
	if !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w%s", err, stoppedBy(ctx, []linkSkip{{Path: ".", Reason: "time-limit"}}))
}

// stoppedBy names the flag and value of every limit that skipped a path.
func stoppedBy(ctx context.Context, skipped []linkSkip) string {
	limits := treeLimits(ctx)
	var out []string
	for _, b := range treeBounds {
		// ListMaskTasks calls the entry limit entry-limit.
		if slices.ContainsFunc(skipped, func(s linkSkip) bool {
			return s.Reason == b.reason || s.Reason == "entry-limit" && b.flag == "max-entries"
		}) {
			out = append(out, fmt.Sprintf("%s at -%s %s", b.reason, b.flag, limits.value(b.flag)))
		}
	}
	if len(out) == 0 {
		return ""
	}
	return " (" + strings.Join(out, ", ") + ")"
}
