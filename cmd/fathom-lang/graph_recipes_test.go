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
	recipeAbsent = regexp.MustCompile(`(?i)\bNOT\b|\bEXCEPT\b|\bIS\s+NULL\b|'no'`)
	recipeJoin   = regexp.MustCompile(`(?i)\bJOIN\s+graph_coverage\b`)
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
	return recipeAbsent.MatchString(query) && !(recipeJoin.MatchString(query) && strings.Contains(query, ".state"))
}

func TestRecipeNegativeJoinsCoverage(t *testing.T) {
	negatives := 0
	for name, q := range graphRecipes(t) {
		if uncoveredNegative(q) {
			t.Errorf("%s can claim absence and does not join graph_coverage", name)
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
		"SELECT n.id FROM q LEFT JOIN graph_node n ON n.id = q.id WHERE n.id IS NULL;",
	} {
		if !uncoveredNegative(seeded) {
			t.Errorf("the check passes a negative recipe with no coverage join: %s", seeded)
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
	cmd := exec.Command("duckdb", "-csv", "-noheader", "-separator", "|")
	cmd.Stdin = strings.NewReader(script.String())
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("duckdb: %v", err)
	}
	return strings.Fields(string(b))
}

func TestRecipeGraphEqualsClosureSQLite(t *testing.T) { graphRecipesEqualClosure(t, sqliteGraph) }

func TestRecipeGraphEqualsClosureDuckDB(t *testing.T) {
	if _, err := exec.LookPath("duckdb"); err != nil {
		t.Skip("duckdb is not installed")
	}
	graphRecipesEqualClosure(t, duckGraph)
}

func graphRecipesEqualClosure(t *testing.T, engine graphEngine) {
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
				if doc.Complete && strings.Contains(export, `"state":"vouched"`) {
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
				out, _, _ := runGraph(t, "paths", "-root", root, seed, strings.TrimPrefix(to, "f:"))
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
	if answers["unknown"] == 0 || answers["not reached"] == 0 || paths == 0 {
		t.Errorf("the corpus must hold both negative answers and a path: %v, %d paths", answers, paths)
	}
}
