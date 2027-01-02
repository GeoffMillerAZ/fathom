package main

import (
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	recipeBlock  = regexp.MustCompile("(?s)```sql recipe=(sql-graph-[a-z-]+)\n(.*?)```")
	recipeAbsent = regexp.MustCompile(`(?i)\bNOT\b|\bEXCEPT\b|\bIS\s+NULL\b|'(?:no|unreached|not reached)'|\bcount\s*\(\s*\*\s*\)\s*=\s*0\b`)
	recipeJoin   = regexp.MustCompile(`(?i)\bJOIN\s+graph_coverage\s+(?:AS\s+)?(\w+)\b`)
	recipeGuard  = regexp.MustCompile(`(?i)\bWHEN\s+(\w+)\.state\s*=\s*'vouched'\s+THEN\s+'(?:no|unreached|not reached)'\s+ELSE\s+'unknown'\s+END\b`)
)

func graphRecipes(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "use-cases", "library-agent-cookbook.md"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range recipeBlock.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = m[2]
	}
	if len(out) != 5 {
		t.Fatalf("the cookbook has %d graph recipes, want 5", len(out))
	}
	return out
}

// uncoveredNegative says a graph recipe can claim absence without reading the coverage rows.
func uncoveredNegative(query string) bool {
	if !recipeAbsent.MatchString(query) {
		return false
	}
	join, guard := recipeJoin.FindStringSubmatch(query), recipeGuard.FindStringSubmatch(query)
	return join == nil || guard == nil || !strings.EqualFold(join[1], guard[1])
}

func TestRecipeNegativeJoinsCoverage(t *testing.T) {
	negatives := 0
	for name, q := range graphRecipes(t) {
		if uncoveredNegative(q) {
			t.Errorf("%s can claim absence and does not guard the answer with graph_coverage", name)
		}
		if recipeAbsent.MatchString(q) {
			negatives++
		}
	}
	if negatives == 0 {
		t.Error("the cookbook has no negative graph recipe")
	}
	for _, seeded := range []string{
		"SELECT CASE WHEN NOT EXISTS (SELECT 1 FROM graph_node WHERE id = 'a') THEN 'not reached' END;",
		"SELECT id FROM graph_arc EXCEPT SELECT id FROM graph_node;",
		"SELECT CASE WHEN n.state = 'vouched' THEN 'no' ELSE 'unknown' END FROM graph_node n JOIN graph_coverage c ON c.family = 'closure';",
		"SELECT CASE WHEN count(*) = 0 THEN 'unreached' ELSE 'reached' END FROM graph_node;",
		"SELECT c.state, CASE WHEN n.id IS NULL THEN 'no' END FROM graph_node n JOIN graph_coverage c ON c.family = 'closure';",
		"SELECT n.id FROM q LEFT JOIN graph_node n ON n.id = q.id WHERE n.id IS NULL;",
	} {
		if !uncoveredNegative(seeded) {
			t.Errorf("the check passes a negative recipe without a coverage guard: %s", seeded)
		}
	}
}

// graphEngine loads one export and returns the rows of a recipe, columns joined by "|".
type graphEngine func(t *testing.T, export, query string) []string

func sqliteGraph(t *testing.T, export, query string) []string {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE graph_rows (doc TEXT)`); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(export, "\n"), "\n") {
		if _, err := db.Exec(`INSERT INTO graph_rows (doc) VALUES (?)`, line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(graphRecipes(t)["sql-graph-setup"]); err != nil {
		t.Fatal(err)
	}
	return queryRows(t, db, query)
}

func duckGraph(t *testing.T, export, query string) []string {
	t.Helper()
	var script strings.Builder
	script.WriteString("CREATE TABLE graph_rows (doc VARCHAR);\n")
	for _, line := range strings.Split(strings.TrimSuffix(export, "\n"), "\n") {
		script.WriteString("INSERT INTO graph_rows VALUES (" + sqlString(line) + ");\n")
	}
	script.WriteString(graphRecipes(t)["sql-graph-setup"] + query)
	cmd := exec.Command("duckdb", "-init", os.DevNull, "-csv", "-noheader", "-separator", "|")
	cmd.Stdin = strings.NewReader(script.String())
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("duckdb: %v: %s", err, b)
	}
	return strings.Fields(string(b))
}

func TestRecipeGraphEqualsClosureSQLite(t *testing.T) { graphRecipesEqualClosure(t, sqliteGraph) }

func TestRecipeGraphEqualsClosureDuckDB(t *testing.T) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("duckdb is not installed")
	}
	const pin = kitDuckDBPin
	version, err := exec.Command("duckdb", "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(version)); got != pin {
		// Keep exercising other installed versions without counting them as proof.
		t.Run("unpinned", func(t *testing.T) { graphRecipesEqualClosure(t, duckGraph) })
		t.Skipf("LP2-24 needs %s, found %s", pin, got)
	}
	t.Logf("DuckDB %s", pin)
	graphRecipesEqualClosure(t, duckGraph)
}

func graphRecipesEqualClosure(t *testing.T, engine graphEngine) {
	t.Run("family-coverage", func(t *testing.T) { recipeFamilyCoverage(t, engine) })
	t.Run("skipped", func(t *testing.T) { recipeSkippedFile(t, engine) })
	t.Run("side-branch", func(t *testing.T) { recipePathExcludesSideBranch(t, engine) })
	t.Run("default", func(t *testing.T) { recipeWalks(t, engine, false) })
	t.Run("imports", func(t *testing.T) { recipeWalks(t, engine, true) })
}

func recipeWalks(t *testing.T, engine graphEngine, importsOnly bool) {
	recipes := graphRecipes(t)
	answers := map[string]int{}
	paths := 0
	for _, root := range []string{graphRoot, tsconfigRoot, outsideTreeRoot, cookbookTree(t)} {
		var files []string
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if err == nil && d.Name() == ".git" {
					return fs.SkipDir
				}
				return err
			}
			rel, err := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, seed := range files {
			for _, reverse := range []bool{false, true} {
				args := []string{"closure", "-root", root}
				if importsOnly {
					args = append(args, "-deps-kinds", "import")
				}
				recipe := "sql-graph-closure"
				if reverse {
					args, recipe = append(args, "-reverse"), "sql-graph-reverse"
				}
				nested, _, code := runGraph(t, append(args, seed)...)
				export, _, rowsCode := runGraph(t, append(args, "-rows", seed)...)
				if code != rowsCode {
					t.Fatalf("%s %s: exit %d, with -rows %d", root, seed, code, rowsCode)
				}
				if nested == "" {
					continue
				}
				if err := validateRows(validator(t, "closure-rows"), export); err != nil {
					t.Fatalf("%s %s: %v", root, seed, err)
				}
				var doc graphDoc
				if err := json.Unmarshal([]byte(nested), &doc); err != nil {
					t.Fatal(err)
				}
				var want []string
				for _, n := range doc.Nodes {
					want = append(want, n.ID)
				}
				if got := engine(t, export, recipes[recipe]); !reflect.DeepEqual(got, want) {
					t.Errorf("%s %v %s: recipe %v, verb %v", root, reverse, seed, got, want)
				}
				absent := strings.Replace(recipes["sql-graph-not-reached"], "'f:pkg/a.go'", "'f:no/such/file'", 1)
				wantAnswer := "unknown"
				// These walks have no depth bound. Imports alone are measured.
				// Derive the expectation independently of the exported state.
				if importsOnly && doc.Complete {
					wantAnswer = "not reached"
				}
				got := engine(t, export, absent)
				if strings.Trim(strings.Join(got, " "), `"`) != wantAnswer {
					t.Errorf("%s %s: absent file answers %q, want %q", root, seed, got, wantAnswer)
				}
				answers[wantAnswer]++
				if reverse || len(want) < 2 {
					continue
				}
				from, to := doc.Nodes[0].ID, ""
				for _, n := range doc.Nodes {
					if n.Depth == 0 {
						from = n.ID
					}
				}
				for _, n := range doc.Nodes {
					if n.Depth > 0 && strings.HasPrefix(n.ID, "f:") {
						to = n.ID
					}
				}
				if to == "" {
					continue
				}
				pathArgs := append([]string{"paths"}, args[1:]...)
				out, _, _ := runGraph(t, append(pathArgs, seed, strings.TrimPrefix(to, "f:"))...)
				var path graphDoc
				if err := json.Unmarshal([]byte(out), &path); err != nil || !path.Found {
					continue
				}
				q := strings.NewReplacer("'f:web/index.ts'", sqlString(from), "'f:web/lib.ts'", sqlString(to)).Replace(recipes["sql-graph-path"])
				onPath := engine(t, export, q)
				if want := strconv.Itoa(len(path.Arcs)) + "|" + to; len(onPath) == 0 || onPath[len(onPath)-1] != want {
					t.Errorf("%s %s to %s: recipe %q, paths length %d", root, from, to, onPath, len(path.Arcs))
					continue
				}
				for i, arc := range path.Arcs {
					if !slices.Contains(onPath, strconv.Itoa(i)+"|"+arc.From) {
						t.Errorf("%s %s to %s: the recipe lacks step %d %s of the paths verb", root, from, to, i, arc.From)
					}
				}
				paths++
			}
		}
	}
	t.Logf("negative answers %v, %d paths", answers, paths)
	if answers["unknown"] == 0 || (answers["not reached"] > 0) != importsOnly || paths == 0 {
		t.Errorf("unexpected coverage or no path: %v, %d paths", answers, paths)
	}
}

func recipeSkippedFile(t *testing.T, engine graphEngine) {
	root := pathsTree(t, map[string]string{"a.ts": "export {};\n"})
	if err := os.Symlink("a.ts", filepath.Join(root, "skip.ts")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	for _, reverse := range []bool{false, true} {
		args := []string{"closure", "-rows", "-root", root, "-deps-kinds", "import"}
		if reverse {
			args = append(args, "-reverse", "a.ts")
		} else {
			args = append(args, "skip.ts")
		}
		rows, stderr, code := runGraph(t, args...)
		if code != 1 || rows == "" {
			t.Fatalf("reverse=%t: exit %d: %s", reverse, code, stderr)
		}
		if err := validateRows(validator(t, "closure-rows"), rows); err != nil {
			t.Fatal(err)
		}
		stops := engine(t, rows, "SELECT doc->>'$.id' FROM graph_rows WHERE (doc->>'$.row')='stopper' AND (doc->>'$.code')='not-read'")
		if !slices.Contains(stops, "f:skip.ts") {
			t.Errorf("reverse=%t: skipped file lost from stops: %s", reverse, rows)
		}
		if got := engine(t, rows, "SELECT state FROM graph_coverage"); !slices.Equal(got, []string{"unvouched"}) {
			t.Errorf("reverse=%t: coverage %v", reverse, got)
		}
		if got := engine(t, rows, graphRecipes(t)["sql-graph-not-reached"]); !slices.Equal(got, []string{"unknown"}) {
			t.Errorf("reverse=%t: negative answer %v", reverse, got)
		}
	}
}

func recipePathExcludesSideBranch(t *testing.T, engine graphEngine) {
	root := pathsTree(t, map[string]string{
		"web/index.ts": "import './mid'; import './side';\n",
		"web/mid.ts":   "import './lib';\n",
		"web/side.ts":  "export {};\n",
		"web/lib.ts":   "export {};\n",
	})
	rows, stderr, code := runGraph(t, "closure", "-root", root, "-rows", "web/index.ts")
	if code != 0 || !strings.Contains(rows, "f:web/side.ts") {
		t.Fatalf("side branch missing, exit %d: %s, %s", code, stderr, rows)
	}
	got := engine(t, rows, graphRecipes(t)["sql-graph-path"])
	if want := []string{"0|f:web/index.ts", "1|f:web/mid.ts", "2|f:web/lib.ts"}; !slices.Equal(got, want) {
		t.Errorf("steps %q, want %q", got, want)
	}
}

// A clean walk on two fully read files has no stoppers. The selected
// readers alone determine if an absent target can be ruled out.
func recipeFamilyCoverage(t *testing.T, engine graphEngine) {
	t.Helper()
	root := pathsTree(t, map[string]string{"a.ts": "export {};\n", "b.ts": "export {};\n"})
	q := strings.Replace(graphRecipes(t)["sql-graph-not-reached"], "'f:pkg/a.go'", "'f:b.ts'", 1)
	for _, tc := range []struct{ kinds, want string }{
		{"import", "not reached"},
		{"import,embed", "unknown"},
		{"exec", "unknown"},
		{"", "unknown"},
	} {
		for _, reverse := range []bool{false, true} {
			args := []string{"closure", "-rows", "-root", root}
			if tc.kinds != "" {
				args = append(args, "-deps-kinds", tc.kinds)
			}
			if reverse {
				args = append(args, "-reverse")
			}
			rows, stderr, code := runGraph(t, append(args, "a.ts")...)
			if code != 0 || !strings.Contains(rows, `"complete":true`) || strings.Contains(rows, `"row":"stopper"`) {
				t.Fatalf("expected a complete walk for %v: exit %d: %s %s", args, code, stderr, rows)
			}
			if got := engine(t, rows, q); strings.Trim(strings.Join(got, " "), `"`) != tc.want {
				t.Errorf("kinds=%q reverse=%t: got %v, want %q", tc.kinds, reverse, got, tc.want)
			}
		}
	}
}
