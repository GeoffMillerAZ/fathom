package langcapgen

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const preLibraryTag = "v0.26.0"

var oid = regexp.MustCompile(`^[0-9a-f]{40}(?:[0-9a-f]{24})?$`)
var changelogVersion = regexp.MustCompile(`(?m)^## \[([0-9][^\]\r\n]*)\](?:[ \t]+[—-][ \t]+([0-9]{4}-[0-9]{2}-[0-9]{2}))?`)

type releaseTag struct{ name, object string }

func isReleaseTag(tag string) bool {
	return semver.IsValid(tag) && semver.Canonical(tag) == tag
}

// CheckRelease checks an artifact build's exact tag against the advertised release
// refs. HEAD must be that tag's commit before the artifact builder runs.
func CheckRelease(tag, remote string) error {
	if !isReleaseTag(tag) {
		return fmt.Errorf("invalid release tag")
	}
	object, err := gitID("rev-parse", "--verify", "refs/tags/"+tag)
	if err != nil {
		return fmt.Errorf("%s: release tag is missing locally", tag)
	}
	commit, err := peel(object)
	head, headErr := gitID("rev-parse", "--verify", "HEAD")
	if err != nil || headErr != nil || head != commit {
		return fmt.Errorf("%s: release tag does not match the checkout HEAD", tag)
	}
	return checkReleases(remote, []releaseTag{{tag, object}}, nil, true)
}

// CheckReleasePush checks destination-tag identity and the exact object from the
// Git pre-push stream against the release refs that would survive the push.
func CheckReleasePush(remote string, refs io.Reader) error {
	var targets []releaseTag
	var deletions []string
	scanner := bufio.NewScanner(refs)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 4 || !strings.HasPrefix(fields[2], "refs/tags/") {
			continue
		}
		tag := strings.TrimPrefix(fields[2], "refs/tags/")
		if !isReleaseTag(tag) {
			continue
		}
		if !oid.MatchString(fields[1]) {
			return fmt.Errorf("%s: invalid release object from pre-push", tag)
		}
		if strings.Trim(fields[1], "0") == "" {
			deletions = append(deletions, tag)
			continue
		}
		targets = append(targets, releaseTag{tag, fields[1]})
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(targets) == 0 {
		return nil
	}
	// Git accepts explicit URLs as well as named remotes. Prefer the named
	// remote's push URL if configured. Keep URL and Git stderr out of diagnostics.
	if b, err := git("remote", "get-url", "--push", "--all", "--", remote); err == nil {
		urls := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		if len(urls) != 1 {
			return fmt.Errorf("release tag push needs a remote with one push URL; push to each destination separately")
		}
		remote = urls[0]
	}
	return checkReleases(remote, targets, deletions, false)
}

func checkReleases(remote string, targets []releaseTag, deletions []string, requirePublished bool) error {
	shallow, err := git("rev-parse", "--is-shallow-repository")
	if err != nil || strings.TrimSpace(string(shallow)) != "false" {
		return fmt.Errorf("release history requires a full, non-shallow clone and complete tags")
	}
	refs, err := git("ls-remote", "--refs", "--tags", "--", remote)
	if err != nil {
		return fmt.Errorf("cannot read release tags from the remote; verify remote access and retry")
	}
	advertised := map[string]string{}
	for _, line := range strings.Split(string(refs), "\n") {
		object, ref, ok := strings.Cut(line, "\trefs/tags/")
		if ok && isReleaseTag(ref) {
			if !oid.MatchString(object) {
				return fmt.Errorf("%s: invalid advertised release object", ref)
			}
			advertised[ref] = object
		}
	}
	history := maps.Clone(advertised)
	for _, tag := range deletions {
		delete(history, tag)
	}
	for _, target := range targets {
		current := advertised[target.name]
		if (requirePublished || current != "") && current != target.object {
			return fmt.Errorf("%s: local target does not match the remote release tag", target.name)
		}
		history[target.name] = target.object
	}
	baseline, err := peel(advertised[preLibraryTag])
	if history[preLibraryTag] == "" || err != nil {
		return fmt.Errorf("release history is incomplete: fetch and retain the published baseline tag %s", preLibraryTag)
	}
	versions := slices.SortedFunc(maps.Keys(history), semver.Compare)
	slices.SortFunc(targets, func(a, b releaseTag) int { return semver.Compare(a.name, b.name) })
	for _, target := range targets {
		if err := checkRelease(target, versions, history, advertised, baseline); err != nil {
			return err
		}
	}
	for _, target := range targets {
		fmt.Printf("library parity: release %s passed\n", target.name)
	}
	return nil
}

type releaseHeading struct{ tag, date string }

func readReleaseHeadings(read readSource) ([]releaseHeading, error) {
	b, err := read("CHANGELOG.md")
	if err != nil {
		return nil, err
	}
	var headings []releaseHeading
	for _, match := range changelogVersion.FindAllStringSubmatch(string(b), -1) {
		date := match[2]
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			date = ""
		}
		headings = append(headings, releaseHeading{"v" + match[1], date})
	}
	return headings, nil
}

func hasLibrary(commit string) (bool, error) {
	b, err := git("ls-tree", commit, "--", "pkg/lang")
	return len(b) > 0, err
}

func checkRelease(target releaseTag, versions []string, history, advertised map[string]string, baseline string) error {
	published := advertised[target.name] == target.object
	commit, err := peel(target.object)
	if err != nil {
		return fmt.Errorf("%s: release target is not an available commit", target.name)
	}
	read := gitReader(commit)
	headings, err := readReleaseHeadings(read)
	if err != nil {
		return fmt.Errorf("%s: cannot read its release record: %w", target.name, err)
	}
	if len(headings) == 0 {
		return fmt.Errorf("%s: target CHANGELOG.md has no release heading", target.name)
	}
	if headings[0].tag != target.name {
		return fmt.Errorf("%s: target CHANGELOG.md latest release heading is %s", target.name, headings[0].tag)
	}
	library, err := hasLibrary(commit)
	if err != nil {
		return fmt.Errorf("%s: cannot inspect release tree for pkg/lang", target.name)
	}
	if published && !library && semver.Compare(target.name, preLibraryTag) <= 0 {
		if _, err := git("merge-base", "--is-ancestor", commit, baseline); err == nil {
			return nil
		}
	}
	earlier := map[string]bool{}
	for _, heading := range headings[1:] {
		tag := heading.tag
		if !isReleaseTag(tag) {
			continue
		}
		earlier[tag] = true
		if semver.Compare(tag, preLibraryTag) > 0 && history[tag] == "" {
			return fmt.Errorf("%s: release history is incomplete: recorded tag %s is missing from the remote and push", target.name, tag)
		}
	}
	debt, err := checkParity(read)
	if err != nil {
		return fmt.Errorf("%s: %w", target.name, err)
	}
	if len(debt) == 0 {
		return nil
	}
	shipped, ambiguous := map[string]string{}, map[string]string{}
	for _, tag := range versions {
		if tag == target.name {
			continue
		}
		if advertised[tag] == "" && (published || (!earlier[tag] && semver.Compare(tag, target.name) > 0)) {
			// Other new tags follow release order within a single push.
			// A published target precedes all of them.
			continue
		}
		commit, err := peel(history[tag])
		if err != nil {
			return fmt.Errorf("release history is incomplete: fetch the objects for %s", tag)
		}
		library, err := hasLibrary(commit)
		if err != nil {
			return fmt.Errorf("%s: cannot inspect release tree for pkg/lang", tag)
		}
		if !library {
			continue
		}

		releaseRead := gitReader(commit)
		facts := shipped
		if published && !earlier[tag] {
			// Git refs do not record when they were first advertised. A
			// retry can use the rolled records, including their dates.
			switch recordedOrder(releaseRead, tag, headings[0]) {
			case 1:
				continue
			case 0:
				facts = ambiguous
			}
		}
		if err := recordShipped(releaseRead, tag, facts); err != nil {
			return err
		}
	}
	for _, row := range debt {
		if tag := shipped[row.Capability]; tag != "" {
			return fmt.Errorf("%s: %s/%s still owes %s; fact shipped in %s", target.name, row.Dialect, row.Capability, row.Row, tag)
		}
	}
	for _, row := range debt {
		if tag := ambiguous[row.Capability]; tag != "" {
			return fmt.Errorf("%s: cannot establish publication order for %s from the release records; %s/%s still owes %s", target.name, tag, row.Dialect, row.Capability, row.Row)
		}
	}
	return nil
}

// recordedOrder compares another release with the target. Zero means the
// changelogs do not establish an order, including same-day releases with
// neither recorded in the other's changelog.
func recordedOrder(read readSource, tag string, target releaseHeading) int {
	headings, err := readReleaseHeadings(read)
	if err != nil || len(headings) == 0 || headings[0].tag != tag {
		return 0
	}
	for _, heading := range headings[1:] {
		if heading.tag == target.tag {
			return 1
		}
	}
	if headings[0].date == "" || target.date == "" {
		return 0
	}
	return strings.Compare(headings[0].date, target.date)
}

func recordShipped(read readSource, tag string, shipped map[string]string) error {
	matrix, err := decodeFile[table](read, matrixPath)
	if err != nil {
		return fmt.Errorf("%s: invalid capability record: %w", tag, err)
	}
	if len(matrix.Facts) == 0 || len(matrix.Dialects) == 0 {
		return fmt.Errorf("%s: invalid capability record: empty fact registry or dialect matrix", tag)
	}
	facts := map[string]bool{}
	for _, name := range matrix.Facts {
		if name == "" || facts[name] {
			return fmt.Errorf("%s: invalid capability record: invalid or duplicate fact %q", tag, name)
		}
		facts[name] = true
	}
	dialects := make([]string, 0, len(matrix.Dialects))
	for dialect := range matrix.Dialects {
		dialects = append(dialects, dialect)
	}
	slices.Sort(dialects)
	for _, dialect := range dialects {
		seen := map[string]bool{}
		for _, f := range matrix.Dialects[dialect] {
			if !facts[f.Name] || seen[f.Name] {
				return fmt.Errorf("%s: invalid capability record: %s/%s is unknown or duplicated", tag, dialect, f.Name)
			}
			seen[f.Name] = true
			switch f.State {
			case "proven", "partial":
				if f.Name != "module" && shipped[f.Name] == "" {
					shipped[f.Name] = tag
				}
			case "unmeasured", "not-applicable", "ceiling":
				// Draft observations and absent coverage ship no capability.
			default:
				return fmt.Errorf("%s: invalid capability record: %s/%s has unknown state %q", tag, dialect, f.Name, f.State)
			}
		}
		if len(seen) != len(facts) {
			return fmt.Errorf("%s: invalid capability record: %s lacks fact states", tag, dialect)
		}
	}
	return nil
}

func gitReader(commit string) readSource {
	blobs := map[string][]byte{}
	return func(path string) ([]byte, error) {
		if b, ok := blobs[path]; ok {
			return b, nil
		}
		b, err := git("cat-file", "blob", commit+":"+path)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s from release tree", path)
		}
		blobs[path] = b
		return b, nil
	}
}

func peel(object string) (string, error) { return gitID("rev-parse", "--verify", object+"^{commit}") }

func gitID(args ...string) (string, error) {
	b, err := git(args...)
	value := strings.TrimSpace(string(b))
	if err != nil || !oid.MatchString(value) {
		return "", fmt.Errorf("Git object is unavailable")
	}
	return value, nil
}

func git(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects"}, args...)...).Output()
}
