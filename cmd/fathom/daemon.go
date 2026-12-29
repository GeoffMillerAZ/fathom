package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/console"
	"github.com/geoffmilleraz/fathom/internal/fathomhome"
	"github.com/geoffmilleraz/fathom/internal/fusion"
	"github.com/geoffmilleraz/fathom/internal/tenancy"
)

// daemon.go — `fathom daemon install|status|uninstall`.
//
// The gap this closes (2026-09-01, found by running the adoption path as a
// new user on a clean machine): every user-facing "the daemon is down"
// message named ONE launchd label — `com.geoffmilleraz.fathom-http` — which
// exists on exactly one machine in the world. The SessionStart hook fires in
// every session of every adopter, and told all of them to run:
//
//	launchctl kickstart -k gui/$(id -u)/com.geoffmilleraz.fathom-http
//
// which fails with "Could not find service" for anyone who is not its
// author. Installing the daemon at all was a documented copy-paste of a
// plist with paths to hand-edit — the single manual step in adoption, and
// the one most likely to be done wrong.
//
// So: fathom writes the plist itself, with the adopter's own paths, and
// every hint names the label ACTUALLY installed on this machine.

// defaultDaemonLabel is the label fathom installs under. Deliberately
// vendor-neutral: the pre-existing com.geoffmilleraz.* label stays valid
// because labelInstalled() discovers whatever is there rather than assuming.
const defaultDaemonLabel = "dev.fathom.serve-http"

// launchAgentsDir is ~/Library/LaunchAgents, or "" when HOME is unresolvable.
func launchAgentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, "Library", "LaunchAgents")
}

// labelInstalled returns the launchd label of an INSTALLED fathom serve-http
// agent on this machine, or "" if there is none. It reads the plists rather
// than assuming a label, which is the whole point: a hint that names someone
// else's service is worse than no hint, because it looks authoritative.
// It is the plist's file stem (callers open <label>.plist); serve-http's
// managed detection matches XPC_SERVICE_NAME against the plists' Label keys
// instead (installedAgentLabels, killswitch.go).
func labelInstalled() string {
	dir := launchAgentsDir()
	if dir == "" || runtime.GOOS != "darwin" {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".plist") {
			continue
		}
		body, readErr := readAgentPlist(filepath.Join(dir, e.Name()))
		if readErr != nil {
			continue // skippedAgentPlists reports a fathom-named one
		}
		text := string(body)
		if !strings.Contains(text, "serve-http") || !strings.Contains(text, "fathom") {
			continue
		}
		found = append(found, strings.TrimSuffix(e.Name(), ".plist"))
	}
	sort.Strings(found)
	if len(found) == 0 {
		return ""
	}
	return found[0]
}

// readAgentPlist reads a LaunchAgents plist and checks it parses as XML:
// labelInstalled skips one that fails, and skippedAgentPlists reports it.
func readAgentPlist(path string) ([]byte, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Keys []string `xml:"dict>key"`
		Strs []string `xml:"dict>string"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	return body, nil
}

// skippedPlist is a LaunchAgents plist labelInstalled could not judge.
type skippedPlist struct{ Path, Err string }

// skippedAgentPlists are the LaunchAgents plists whose file name names
// fathom but which labelInstalled skips because they cannot be read or
// XML-parsed, sorted by path, so doctor can say so rather than pass on
// input it never read (I38). Nil off macOS or without the directory.
func skippedAgentPlists() []skippedPlist {
	dir := launchAgentsDir()
	if dir == "" || runtime.GOOS != "darwin" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []skippedPlist
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".plist") || !strings.Contains(strings.ToLower(e.Name()), "fathom") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if _, err := readAgentPlist(path); err != nil {
			out = append(out, skippedPlist{Path: path, Err: err.Error()})
		}
	}
	return out
}

// restartHintNow is daemonRestartHint's clock (a timed stop's expiry).
var restartHintNow = time.Now

// daemonRestartHint is the ONE place that renders "how do I get the daemon
// back". Every caller (doctor, the session hook, init) uses it, so no
// adopter is ever handed another machine's service name.
//
// A set kill switch comes first: the daemon is down because the operator
// stopped it, not because it failed, and a kickstart would only produce
// another exit 0 (and wedges when an agent runs it). The hint is then
// `fathom daemon start` with the switch's own reason.
func daemonRestartHint(storeHint string) string {
	if dir, err := daemonStateDir(); err == nil {
		switch v := readKillSwitch(dir, restartHintNow()); v.Action {
		case tenancy.ActionExitStay, tenancy.ActionExitRetry:
			return "fathom daemon start   # stopped on purpose, not a fault — " + strings.TrimPrefix(v.Message, "fathom: ")
		}
	}
	if storeHint == "" {
		storeHint = "workspace/db/fathom.sqlite"
	}
	if label := labelInstalled(); label != "" {
		return fmt.Sprintf("launchctl kickstart -k gui/$(id -u)/%s", label)
	}
	if runtime.GOOS == "darwin" {
		return fmt.Sprintf("fathom daemon install   # writes the launchd agent and starts it (or run it in the foreground: fathom serve-http --store %s)", storeHint)
	}
	return fmt.Sprintf("fathom serve-http --store %s --addr %s   # no launchd on this platform; run it under your own supervisor", storeHint, defaultDaemonAddr)
}

func cmdDaemon(args []string, stdout, stderr io.Writer) int {
	const subs = "install|status|uninstall|stop|start|pause|resume|ps|reap|deploy-intent"
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: fathom daemon "+subs)
		return 2
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "install":
		if hasFlag(rest, "reconcile") {
			return runDaemonReconcile(rest, stdout, stderr, realDaemonOps{})
		}
		return cmdDaemonInstall(rest, stdout, stderr)
	case "status":
		return cmdDaemonStatus(rest, stdout, stderr)
	case "uninstall":
		return cmdDaemonUninstall(rest, stdout, stderr)
	case "stop":
		return cmdDaemonStop(rest, stdout, stderr)
	case "start":
		return cmdDaemonStart(rest, stdout, stderr)
	case "pause":
		return runDaemonPause(true, rest, stdout, stderr, realDaemonOps{})
	case "resume":
		return runDaemonPause(false, rest, stdout, stderr, realDaemonOps{})
	case "ps":
		return cmdDaemonPs(rest, stdout, stderr)
	case "reap":
		return cmdDaemonReap(rest, stdout, stderr)
	case "deploy-intent":
		return runDaemonDeployIntent(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "error: unknown daemon subcommand %q (%s)\n", sub, subs)
		return 2
	}
}

// plistBody renders the launchd agent, schema 2 (design §8.1, RT-13).
// RunAtLoad because the daemon is meant to be always-there; a fathom that
// needs starting by hand is a fathom the agent silently stops using. But
// always-there is not always-relaunched (INC-23): KeepAlive relaunches only
// an UNSUCCESSFUL exit, so exit 0 (the kill switch, a breaker stop, a
// drained SIGTERM) stays down; ThrottleInterval 60 bounds a crash loop and
// gives hook breakers time to open; ProcessType Background, low-priority
// I/O and Nice 5 put the daemon (and the git/go children it spawns) in the
// class Apple gives indexing, not the operator's foreground; ExitTimeOut 20
// covers the 12 s drain. `--managed` is what makes this process obey
// ~/.fathom/daemon/disabled.json. The keys schema 2 owns are
// plistTenancyKeys (plist_posture.go); `daemon install --reconcile`
// rewrites only those in an installed plist.
// hasFlag reports whether args carry --name (or -name, --name=true).
func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		n, v, hasV := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if strings.HasPrefix(a, "-") && n == name && (!hasV || v == "true" || v == "1") {
			return true
		}
	}
	return false
}

// plistBody renders the launchd agent (schema 2, documented above hasFlag).
// The program is the launcher beside bin (launcher.go), never bin itself:
// macOS tracks the agent by its program's hash, and a deploy changes only
// bin. WorkingDirectory is the fathom home that holds logDir: launchd
// enters it and opens the logs there before the launcher runs, so the spawn
// needs no other volume.
func plistBody(label, bin, store, addr, logDir, callLog, pathEnv string, goEnv []string) string {
	return renderPlist(label, launcherPathFor(bin), filepath.Dir(logDir), store, addr, logDir, callLog, pathEnv, goEnv)
}

// plistBodyDirect is `daemon install --direct`: the agent runs bin itself
// and sets no WorkingDirectory, the shape before the launcher.
func plistBodyDirect(label, bin, store, addr, logDir, callLog, pathEnv string, goEnv []string) string {
	return renderPlist(label, bin, "", store, addr, logDir, callLog, pathEnv, goEnv)
}

// installPlistBody is the plist `daemon install` writes for exe: with the
// launcher (written beside exe when absent or of another protocol), or
// direct. launcher is "" for direct.
func installPlistBody(direct bool, label, exe, store, addr, logDir, callLog, pathEnv string, goEnv []string) (body, launcher string, wrote bool, err error) {
	if direct {
		return plistBodyDirect(label, exe, store, addr, logDir, callLog, pathEnv, goEnv), "", false, nil
	}
	launcher, wrote, err = ensureLauncher(exe)
	if err != nil {
		return "", "", false, err
	}
	return plistBody(label, exe, store, addr, logDir, callLog, pathEnv, goEnv), launcher, wrote, nil
}

func renderPlist(label, program, workDir, store, addr, logDir, callLog, pathEnv string, goEnv []string) string {
	workDirXML := ""
	if workDir != "" {
		workDirXML = "\n  <key>WorkingDirectory</key>" + plistStringXML(workDir)
	}
	var goEnvXML strings.Builder
	for _, kv := range goEnv {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || v == "" {
			continue
		}
		fmt.Fprintf(&goEnvXML, "\n    <key>%s</key><string>%s</string>", k, v)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  %s
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>serve-http</string>
    <string>--managed</string>
    <string>--store</string><string>%s</string>
    <string>--addr</string><string>%s</string>
    <string>--call-log</string><string>%s</string>
  </array>
  <key>EnvironmentVariables</key><dict>
    <!-- go must be on PATH: daemon-side auto-refresh shells out to "go list"
         for typed-edge enrichment on Go services. Without it refreshes fall
         back to syntax-only edges SILENTLY, which is the kind of quiet
         downgrade fathom exists to refuse. -->
    <key>PATH</key><string>%s</string>
    <!-- BP-37: PATH alone was not enough. launchd does not hand an agent a
         login shell's environment, so GOPATH arrived UNSET and go resolved
         its default to the literal, unexpanded "$HOME/go" — refusing every
         command with "GOPATH entry is relative". Every daemon-side ingest of
         a Go service fell back to syntax-only edges (2026-09-12). Absolute
         values, written at install time from this shell's own go env. -->%s
  </dict>%s
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
  <key>ThrottleInterval</key><integer>60</integer>
  <key>ProcessType</key><string>Background</string>
  <key>LowPriorityIO</key><true/>
  <key>LowPriorityBackgroundIO</key><true/>
  <key>Nice</key><integer>5</integer>
  <key>ExitTimeOut</key><integer>20</integer>
  <key>StandardOutPath</key><string>%s/fathom-http.log</string>
  <key>StandardErrorPath</key><string>%s/fathom-http.err</string>
</dict></plist>
`, plistSchemaMarker, label, program, store, addr, callLog, pathEnv, goEnvXML.String(), workDirXML, logDir, logDir)
}

// daemonPathEnv builds the PATH launchd gives the daemon. launchd starts
// agents with a minimal PATH, so `go` must be named explicitly or typed-edge
// enrichment degrades without saying so. Resolved from THIS shell's go, then
// the usual install locations.
func daemonPathEnv() string {
	seen := map[string]bool{}
	var dirs []string
	add := func(d string) {
		if d != "" && !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	if goBin, err := exec.LookPath("go"); err == nil {
		add(filepath.Dir(goBin))
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, "go", "bin"))
		add(filepath.Join(home, ".local", "bin"))
	}
	for _, d := range []string{"/opt/homebrew/bin", "/usr/local/go/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		add(d)
	}
	return strings.Join(dirs, ":")
}

// daemonGoEnvKeys is the ordered set of Go toolchain variables the plist
// carries beside PATH (BP-37). Pinned as a list so a test can assert the
// plist declares exactly these, and so the status verb prints the same ones.
var daemonGoEnvKeys = []string{"GOPATH", "GOCACHE", "GOMODCACHE"}

// daemonGoEnv resolves absolute values for daemonGoEnvKeys from THIS
// shell's environment, falling back to saved Go settings and then to local
// defaults — the same repair ladder the typed-edge loader itself walks
// (internal/fusion.ToolchainPathEnv), applied once at install time so the
// daemon never has to.
//
// Returns "KEY=VALUE" entries for every key that resolved, in
// daemonGoEnvKeys order. A key that resolves to nothing is omitted rather
// than written empty: an empty GOPATH in the plist is exactly the state
// this row exists to prevent.
func daemonGoEnv() []string {
	env := fusion.ToolchainPathEnv()
	resolved := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			resolved[k] = v // later entries win, exactly as exec does
		}
	}
	out := make([]string, 0, len(daemonGoEnvKeys))
	for _, k := range daemonGoEnvKeys {
		if v := resolved[k]; v != "" && filepath.IsAbs(v) {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// daemonInstallLaunchctl runs one launchctl command for `daemon install`
// and returns its combined output; a test replaces it (launchctl run from an
// agent's shell wedges).
var daemonInstallLaunchctl = func(args ...string) ([]byte, error) {
	//fathom:tenancy-allow exec-noctx one-shot CLI verb with no request context; the git/child call ends with the process
	return exec.Command("launchctl", args...).CombinedOutput()
}

func cmdDaemonInstall(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("daemon install", stderr)
	label := fs.String("label", defaultDaemonLabel, "launchd label")
	store := fs.String("store", "", "store path (default: ~/.fathom/db/fathom.sqlite — the shared fleet store)")
	addr := fs.String("addr", defaultDaemonAddr, "listen address; loopback only: "+remoteServingReason)
	binPath := fs.String("bin", "", "fathom binary to run (default: this executable, symlink-resolved)")
	force := fs.Bool("force", false, "overwrite an existing agent with the same label")
	direct := fs.Bool("direct", false, "run the binary itself as the agent's program instead of the fathomd launcher beside it (the earlier shape: on macOS every deploy then changes the program launchd tracks)")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	// ADR-083: the daemon has no authentication, so a wide --addr is
	// refused here, before anything is written (serve-http would bind
	// loopback in its place).
	if !hostIsLoopback(*addr) {
		fmt.Fprintln(stderr, "fathom daemon install: "+nonLoopbackInstallRefusal(*addr))
		return 2
	}
	if runtime.GOOS != "darwin" {
		fmt.Fprintf(stderr, "fathom daemon install is launchd-only (this is %s).\n", runtime.GOOS)
		fmt.Fprintf(stderr, "Run it under your own supervisor instead:\n  fathom serve-http --store <path> --addr %s\n", *addr)
		return 2
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "error: cannot resolve home directory: %v\n", err)
		return 1
	}

	// The binary launchd runs must be a STABLE path, not a build output that
	// `go build` will truncate under a running process (O25). Resolve
	// symlinks so the shim in ~/.local/bin does not become the answer.
	exe := *binPath
	if exe == "" {
		self, exeErr := os.Executable()
		if exeErr != nil {
			fmt.Fprintf(stderr, "error: cannot resolve this executable: %v\n", exeErr)
			return 1
		}
		if resolved, linkErr := filepath.EvalSymlinks(self); linkErr == nil {
			self = resolved
		}
		exe = self
	}
	if _, statErr := os.Stat(exe); statErr != nil {
		fmt.Fprintf(stderr, "error: binary %s is not usable: %v\n", exe, statErr)
		return 1
	}

	storePath := *store
	if storePath == "" {
		storePath = filepath.Join(fathomhome.Under(home), "db", "fathom.sqlite")
	}
	if err := os.MkdirAll(filepath.Dir(storePath), 0o700); err != nil {
		fmt.Fprintf(stderr, "error: cannot create store directory: %v\n", err)
		return 1
	}
	logDir := filepath.Join(fathomhome.Under(home), "logs")
	callLog := filepath.Join(logDir, "mcp-calls.jsonl")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "error: cannot create log directory: %v\n", err)
		return 1
	}

	dir := launchAgentsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(stderr, "error: cannot create %s: %v\n", dir, err)
		return 1
	}
	plistPath := filepath.Join(dir, *label+".plist")

	// Never silently replace a service someone else (or an earlier fathom)
	// installed — an overwrite here can point launchd at a different binary.
	if _, statErr := os.Stat(plistPath); statErr == nil && !*force {
		fmt.Fprintf(stderr, "fathom daemon install: %s already exists — re-run with --force to replace it, or `fathom daemon status` to see what it runs\n", plistPath)
		return 1
	}
	if existing := labelInstalled(); existing != "" && existing != *label && !*force {
		fmt.Fprintf(stderr, "fathom daemon install: a fathom agent is already installed as %q — installing a second one would leave two daemons fighting for %s.\n", existing, *addr)
		fmt.Fprintf(stderr, "  keep it:    launchctl kickstart -k gui/$(id -u)/%s\n  replace it: fathom daemon uninstall --label %s && fathom daemon install\n", existing, existing)
		return 1
	}

	pathEnv := daemonPathEnv()
	goEnv := daemonGoEnv()
	body, launcher, wroteLauncher, err := installPlistBody(*direct, *label, exe, storePath, *addr, logDir, callLog, pathEnv, goEnv)
	if err != nil {
		fmt.Fprintf(stderr, "fathom daemon install: %v (or re-run with --direct to run the binary itself)\n", err)
		return 1
	}
	if err := os.WriteFile(plistPath, []byte(body), 0o644); err != nil {
		fmt.Fprintf(stderr, "error: writing %s: %v\n", plistPath, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote %s\n  binary   %s\n", plistPath, exe)
	if launcher != "" {
		state := "kept, current"
		if wroteLauncher {
			state = "written, a copy of the binary"
		}
		fmt.Fprintf(stdout, "  launcher %s (%s; deploys replace only the binary)\n", launcher, state)
	}
	fmt.Fprintf(stdout, "  store    %s\n  addr     %s\n  call log %s\n  PATH     %s\n", storePath, *addr, callLog, pathEnv)
	for _, kv := range goEnv {
		k, v, _ := strings.Cut(kv, "=")
		fmt.Fprintf(stdout, "  %-8s %s\n", k, v)
	}
	if len(goEnv) < len(daemonGoEnvKeys) {
		fmt.Fprintf(stdout, "  NOTE: only %d of %d Go toolchain variables (%s) resolved to absolute paths — typed-edge enrichment may fall back to syntax-only edges\n",
			len(goEnv), len(daemonGoEnvKeys), strings.Join(daemonGoEnvKeys, ", "))
	}
	if !strings.Contains(pathEnv, "go/bin") && !strings.Contains(pathEnv, "/usr/local/go") {
		fmt.Fprintln(stdout, "  NOTE: no Go toolchain found on PATH — typed-edge enrichment for Go services will fall back to syntax-only edges")
	}

	uid := os.Getuid()
	// bootout first so a re-install replaces rather than stacks; a missing
	// service makes bootout fail, which is fine and not worth reporting.
	_, _ = daemonInstallLaunchctl("bootout", fmt.Sprintf("gui/%d/%s", uid, *label))
	out, bootErr := daemonInstallLaunchctl("bootstrap", fmt.Sprintf("gui/%d", uid), plistPath)
	if bootErr != nil {
		fmt.Fprintf(stderr, "fathom daemon install: wrote the agent but launchctl bootstrap failed: %v\n%s\n", bootErr, strings.TrimSpace(string(out)))
		fmt.Fprintf(stderr, "  start it by hand: launchctl bootstrap gui/%d %s\n", uid, plistPath)
		return 1
	}
	fmt.Fprintf(stdout, "bootstrapped %s\n", *label)
	fmt.Fprintf(stdout, "verify: fathom daemon status   ·   register the MCP server: docs/adoption/claude-code.md (Register the tools with Claude Code)\n")
	return 0
}

func cmdDaemonStatus(args []string, stdout, stderr io.Writer) int {
	return runDaemonStatus(args, stdout, stderr, realDaemonOps{})
}

// runDaemonStatus is `fathom daemon status`: the installed agent, its
// launchd posture (RT-15), the kill switch, the running binary's signature
// (RT-148) and reachability.
func runDaemonStatus(args []string, stdout, stderr io.Writer, ops daemonOps) int {
	fs := newFlagSet("daemon status", stderr)
	url := fs.String("url", defaultFathomURL(), "fathom serve-http base URL")
	jsonOut := fs.Bool("json", false, "emit label, plist, posture, switch, signature, reachability and the remedy as JSON")
	if err := fs.Parse(args); err != nil {
		return 1
	}

	label, plistPath, post, postOK := installedPosture("")
	var postureLine, postureFix string
	if postOK {
		if len(postureDrift(post)) == 0 {
			postureLine = fmt.Sprintf("schema %d (exit 0 stays down, 60 s throttle, Background)", post.Schema)
		} else {
			postureLine = postureReason(post)
			postureFix = postureRemedy(label, plistPath, post)
		}
	}
	switchLine := ""
	if dir, err := daemonStateDir(); err == nil {
		if v := readKillSwitch(dir, ops.Now()); v.Message != "" {
			switchLine = v.Message
		}
	}
	var signing *signingIdentity
	if addr, err := console.DaemonAddrFromURL(*url); err == nil && runtime.GOOS == "darwin" {
		if target, source, _ := runningDaemonBinary(ops, addr, post.Binary); target != "" {
			si := binarySigningIdentityOf(ops, target, source)
			signing = &si
		}
	}

	if *jsonOut { // RP-17: daemon_json.go
		st := daemonStatusJSON{Platform: runtime.GOOS, Label: label, URL: *url, Switch: switchLine, Signing: signing}
		if label != "" {
			st.Plist = filepath.Join(launchAgentsDir(), label+".plist")
		}
		if postOK {
			st.PlistSchema = post.Schema
			st.PostureDrift = postureDrift(post)
			st.PostureRemedy = postureFix
		}
		st.Reachable, st.Detail = daemonHealthy(*url)
		if !st.Reachable {
			st.Remedy = daemonRestartHint("")
		}
		return renderDaemonStatusJSON(stdout, st)
	}
	switch {
	case label != "":
		fmt.Fprintf(stdout, "launchd agent: %s (%s)\n", label, filepath.Join(launchAgentsDir(), label+".plist"))
		// BP-37: what the daemon's Go environment actually is, read back
		// from the installed plist — not what this shell's environment
		// would be. A plist missing these is the 2026-09-12 defect still
		// present, and the reader must be able to see that from here.
		printPlistGoEnv(stdout, filepath.Join(launchAgentsDir(), label+".plist"))
		if postureLine != "" {
			fmt.Fprintf(stdout, "posture:       %s\n", postureLine)
		}
		if postureFix != "" {
			fmt.Fprintf(stdout, "reconcile:     %s\n", postureFix)
		}
	case runtime.GOOS == "darwin":
		fmt.Fprintln(stdout, "launchd agent: none installed — `fathom daemon install` writes one")
	default:
		fmt.Fprintf(stdout, "launchd agent: n/a on %s — run `fathom serve-http` under your own supervisor\n", runtime.GOOS)
	}
	if switchLine != "" {
		fmt.Fprintf(stdout, "switch:        %s\n", switchLine)
	}
	if signing != nil {
		fmt.Fprintf(stdout, "signing:       %s\n", signing.String())
	}

	// Reachability is the fact that matters; an installed agent that is not
	// serving is worse than none, because everything downstream assumes it.
	if healthy, detail := daemonHealthy(*url); healthy {
		fmt.Fprintf(stdout, "daemon:        reachable at %s (%s)\n", *url, detail)
		return 0
	} else {
		fmt.Fprintf(stdout, "daemon:        NOT reachable at %s (%s)\n", *url, detail)
		fmt.Fprintf(stdout, "remedy:        %s\n", daemonRestartHint(""))
		return 1
	}
}

func cmdDaemonUninstall(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("daemon uninstall", stderr)
	label := fs.String("label", "", "launchd label (default: the installed fathom agent)")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if runtime.GOOS != "darwin" {
		fmt.Fprintf(stderr, "fathom daemon uninstall is launchd-only (this is %s)\n", runtime.GOOS)
		return 2
	}
	target := *label
	if target == "" {
		target = labelInstalled()
	}
	if target == "" {
		fmt.Fprintln(stdout, "no fathom launchd agent installed — nothing to remove")
		return 0
	}
	plistPath := filepath.Join(launchAgentsDir(), target+".plist")
	//fathom:tenancy-allow exec-noctx one-shot CLI verb with no request context; the git/child call ends with the process
	_ = exec.Command("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), target)).Run()
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "error: removing %s: %v\n", plistPath, err)
		return 1
	}
	fmt.Fprintf(stdout, "removed %s (%s)\n", target, plistPath)
	fmt.Fprintln(stdout, "the store and logs under ~/.fathom are untouched")
	return 0
}

// printPlistGoEnv reports the Go toolchain variables the installed plist
// declares (BP-37). A key the plist does not carry is named as MISSING with
// the remedy: an absent GOPATH is what made every daemon-side ingest of a
// Go service fall back to syntax-only edges while reporting success.
func printPlistGoEnv(stdout io.Writer, plistPath string) {
	raw, err := os.ReadFile(plistPath)
	if err != nil {
		fmt.Fprintf(stdout, "go env:        unreadable plist (%v)\n", err)
		return
	}
	body := string(raw)
	var missing []string
	for _, k := range daemonGoEnvKeys {
		if strings.Contains(body, "<key>"+k+"</key>") {
			continue
		}
		missing = append(missing, k)
	}
	if len(missing) == 0 {
		fmt.Fprintf(stdout, "go env:        plist declares %s\n", strings.Join(daemonGoEnvKeys, ", "))
		return
	}
	fmt.Fprintf(stdout, "go env:        MISSING %s from the plist environment — typed-edge enrichment for Go services will fall back to syntax-only edges silently\n", strings.Join(missing, ", "))
	fmt.Fprintf(stdout, "remedy:        fathom daemon install --force\n")
}

// daemonHealthy probes /healthz and returns a short human detail either way.
// Short timeout: a status verb that hangs on a wedged daemon teaches people
// not to run it.
func daemonHealthy(baseURL string) (bool, string) {
	hc := &http.Client{Timeout: 2 * time.Second}
	resp, err := hc.Get(strings.TrimRight(baseURL, "/") + "/healthz")
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return true, strings.TrimSpace(string(body))
}

// daemonRunner runs `fathom daemon` (registered below; EW-45).
type daemonRunner struct{}

func (daemonRunner) execVerb(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return cmdDaemon(args, stdout, stderr)
}

func init() {
	declareVerb(verb{Name: "daemon", Group: "operate", Order: 30, Run: daemonRunner{},
		Summary: "The serve-http launchd agent: install (writes the plist with YOUR paths and starts it; --reconcile migrates an installed one) | status | stop (the kill switch) | start | pause | resume | uninstall"})
}
