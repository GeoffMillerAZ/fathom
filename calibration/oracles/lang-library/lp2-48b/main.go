// Command lp2-48b compares the Compose environment facts fathom-lang prints
// with what compose-go reads from the same files, with interpolation, extends
// and include off. It never uses fathom's code. --checkouts holds one Git
// checkout per subject in subjects.json, named for the subject, at its
// revision.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/template"
	"github.com/compose-spec/compose-go/v2/types"
	"github.com/sirupsen/logrus"
)

type slot struct{ class, path string }

// The corpus measured 37056 definite of 37064 native entries. That is the
// regression floor. It is not the row's bar of 0.90.
const floorDefinite, floorNative = 37056, 37064

// class reads one scalar with compose-go's template package.
func class(value any) string {
	if value == nil {
		return "inherited"
	}
	s, ok := value.(string)
	if !ok {
		return "literal"
	}
	var invalid *template.InvalidTemplateError
	if _, err := template.Substitute(s, func(string) (string, bool) { return "", false }); errors.As(err, &invalid) {
		return "unknown"
	}
	variables := template.ExtractVariables(map[string]any{"v": s}, nil)
	for name, v := range variables {
		// An empty default reads as no default in Variable.
		if v.DefaultValue == "" && !strings.Contains(s, "${"+name+":-") && !strings.Contains(s, "${"+name+"-") {
			return "expression"
		}
	}
	if len(variables) > 0 {
		return "defaulted"
	}
	return "literal"
}

// native is the slots compose-go reads, keyed `env <service> <name>` or
// `envfile <service> <index>`.
func native(path string, content []byte) (map[string]slot, error) {
	model, err := loader.LoadModelWithContext(context.Background(), types.ConfigDetails{
		WorkingDir:  filepath.Dir(path),
		ConfigFiles: []types.ConfigFile{{Filename: path, Content: content}},
		Environment: types.Mapping{},
	}, func(o *loader.Options) {
		o.SkipInterpolation, o.SkipExtends, o.SkipInclude = true, true, true
		o.SkipResolveEnvironment, o.SkipValidation, o.SkipNormalization = true, true, true
		o.SkipConsistencyCheck, o.ResolvePaths = true, false
		o.SetProjectName("oracle", true)
	})
	if err != nil {
		return nil, err
	}
	out := map[string]slot{}
	services, _ := model["services"].(map[string]any)
	for name, raw := range services {
		service, _ := raw.(map[string]any)
		switch env := service["environment"].(type) {
		case map[string]any:
			for key, value := range env {
				out["env "+name+" "+key] = slot{class: class(value)}
			}
		case []any:
			for _, item := range env {
				key, value, written := strings.Cut(fmt.Sprint(item), "=")
				if written {
					out["env "+name+" "+key] = slot{class: class(value)}
				} else {
					out["env "+name+" "+key] = slot{class: "inherited"}
				}
			}
		}
		files, _ := service["env_file"].([]any)
		if one, ok := service["env_file"].(string); ok {
			files = []any{one}
		}
		for i, item := range files {
			if m, ok := item.(map[string]any); ok {
				item = m["path"]
			}
			s := slot{class: class(item)}
			if s.class == "literal" {
				s.path = strings.ReplaceAll(fmt.Sprint(item), "$$", "$")
			}
			out["envfile "+name+" "+strconv.Itoa(i)] = s
		}
	}
	return out, nil
}

type report struct {
	Files []struct {
		Path, Dialect, Error, Skipped string
		Incomplete                    bool
		Result                        struct {
			Dialect, Skipped string
			Incomplete       bool
			Facts            []struct{ Entity, Key, Value string }
			Unresolved       []struct{ From, Edge, Reason string }
		}
	}
}

// service drops the package prefix, the file's base name, from a fact's entity.
func service(path, entity string) string {
	base := filepath.Base(path)
	return strings.TrimPrefix(entity, strings.TrimSuffix(base, filepath.Ext(base))+".")
}

// read turns one file's facts into the native shape. The last entry of a name
// wins, as in Compose.
func read(path string, facts []struct{ Entity, Key, Value string }) map[string]slot {
	out := map[string]slot{}
	type index struct {
		at    int
		class string
	}
	last := map[string]index{}
	paths := map[string]string{}
	for _, f := range facts {
		f.Entity = service(path, f.Entity)
		parts := strings.Split(f.Key, ".")
		if len(parts) < 4 || parts[0] != "compose" {
			continue
		}
		at, _ := strconv.Atoi(parts[2])
		tail := parts[len(parts)-1]
		switch {
		case parts[1] == "env" && tail == "value_class":
			key := "env " + f.Entity + " " + strings.Join(parts[3:len(parts)-1], ".")
			if old, ok := last[key]; !ok || at >= old.at {
				last[key] = index{at, f.Value}
			}
		case parts[1] == "envfile" && tail == "value_class":
			last["envfile "+f.Entity+" "+parts[2]] = index{at, f.Value}
		case parts[1] == "envfile" && tail == "path":
			paths["envfile "+f.Entity+" "+parts[2]] = f.Value
		}
	}
	for key, v := range last {
		out[key] = slot{v.class, paths[key]}
	}
	return out
}

type tally struct {
	Files, Native, Variable, Defaulted, Inherited, EnvFiles     int
	Definite, Wrong, Absent, AbsentUnknown, NameWithheld, Extra int
	NotReadFiles, NotReadNative, NotLoaded, NotLoadedWithFacts  int
}

func (t *tally) add(o tally) {
	t.Files += o.Files
	t.Native += o.Native
	t.Variable += o.Variable
	t.Defaulted += o.Defaulted
	t.Inherited += o.Inherited
	t.EnvFiles += o.EnvFiles
	t.Definite += o.Definite
	t.Wrong += o.Wrong
	t.Absent += o.Absent
	t.AbsentUnknown += o.AbsentUnknown
	t.NameWithheld += o.NameWithheld
	t.Extra += o.Extra
	t.NotReadFiles += o.NotReadFiles
	t.NotReadNative += o.NotReadNative
	t.NotLoaded += o.NotLoaded
	t.NotLoadedWithFacts += o.NotLoadedWithFacts
}

func output(dir, name string, args ...string) []byte {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1 && len(out) > 0) {
		log.Fatalf("%s %s: %v", filepath.Base(name), args[0], err)
	}
	return out
}

// record writes the slots compose-go reads from each fixture in dir.
func record(dir string) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(files) == 0 {
		log.Fatalf("no fixtures: %v", err)
	}
	var out []string
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			log.Fatal(err)
		}
		slots, err := native(file, src)
		if err != nil {
			log.Fatalf("%s: %v", filepath.Base(file), err)
		}
		for key, s := range slots {
			row := filepath.Base(file) + " " + key + " " + s.class
			if s.path != "" {
				row += " path=" + s.path
			}
			out = append(out, row)
		}
	}
	slices.Sort(out)
	if err := os.WriteFile(filepath.Join(dir, "composego.txt"), []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}
}

func main() {
	logrus.SetOutput(io.Discard)
	binary := flag.String("fathom-lang", "", "fathom-lang binary")
	checkouts := flag.String("checkouts", "", "directory of subject checkouts")
	verbose := flag.Bool("v", false, "print each difference")
	fixtures := flag.String("record", "", "fixture directory to write composego.txt into, then stop")
	flag.Parse()
	if *fixtures != "" {
		record(*fixtures)
		return
	}
	raw, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []struct{ Subject, Revision string }
	if err := json.Unmarshal(raw, &subjects); err != nil {
		log.Fatal(err)
	}
	var total tally
	for _, s := range subjects {
		root := filepath.Join(*checkouts, s.Subject)
		if got := strings.TrimSpace(string(output(root, "git", "rev-parse", "HEAD"))); got != s.Revision {
			log.Fatalf("%s is at %s", s.Subject, got)
		}
		var paths []string
		for _, path := range strings.Split(string(output(root, "git", "ls-files", "-z")), "\x00") {
			ext := filepath.Ext(path)
			if info, err := os.Lstat(filepath.Join(root, path)); err == nil && info.Mode().IsRegular() && (ext == ".yaml" || ext == ".yml") {
				paths = append(paths, path)
			}
		}
		var t tally
		for batch := range slices.Chunk(paths, 100) {
			var r report
			args := append([]string{"extract", "-root", "."}, batch...)
			if err := json.Unmarshal(output(root, *binary, args...), &r); err != nil {
				log.Fatal(err)
			}
			for _, file := range r.Files {
				if file.Result.Dialect != "docker-compose" {
					continue
				}
				src, err := os.ReadFile(filepath.Join(root, file.Path))
				if err != nil {
					log.Fatal(err)
				}
				want, err := native(filepath.Join(root, file.Path), src)
				got := read(file.Path, file.Result.Facts)
				switch {
				case err != nil:
					t.NotLoaded++
					if len(got) > 0 {
						t.NotLoadedWithFacts++
					}
					if *verbose {
						fmt.Println("not loaded", s.Subject, file.Path)
					}
					continue
				case file.Result.Incomplete || file.Error != "" || file.Result.Skipped != "":
					t.NotReadFiles++
					t.NotReadNative += len(want)
					continue
				}
				if len(want) == 0 && len(got) == 0 {
					continue
				}
				t.Files++
				unknown := map[string]bool{}
				// A withheld name has an indexed unknown and no name to match,
				// so each one covers one absent entry of its service.
				withheld := map[string]int{}
				for _, u := range file.Result.Unresolved {
					if u.Edge == "compose.env" || u.Edge == "compose.envfile" {
						unknown[u.Edge+" "+service(file.Path, u.From)] = true
					}
					if u.Reason == "name-withheld" && strings.HasPrefix(u.Edge, "compose.env.") {
						withheld[service(file.Path, u.From)]++
					}
				}
				for _, key := range slices.Sorted(maps.Keys(want)) {
					n := want[key]
					t.Native++
					fields := strings.SplitN(key, " ", 3)
					if fields[0] == "envfile" {
						t.EnvFiles++
					}
					switch n.class {
					case "expression":
						t.Variable++
					case "defaulted":
						t.Variable++
						t.Defaulted++
					case "inherited":
						t.Inherited++
					}
					g, ok := got[key]
					switch {
					case !ok:
						switch {
						case unknown["compose."+fields[0]+" "+fields[1]]:
							t.AbsentUnknown++
						case fields[0] == "env" && strings.Contains(fields[2], "$") && withheld[fields[1]] > 0:
							withheld[fields[1]]--
							t.NameWithheld++
						default:
							t.Absent++
						}
					case g.class == "unknown":
					default:
						t.Definite++
						if g != n {
							t.Wrong++
						}
					}
					if *verbose && (!ok || g.class != "unknown" && g != n) {
						fmt.Println("differs", s.Subject, file.Path, key, "native="+n.class, "fathom="+g.class)
					}
				}
				for _, key := range slices.Sorted(maps.Keys(got)) {
					if _, ok := want[key]; !ok {
						t.Extra++
						if *verbose {
							fmt.Println("extra", s.Subject, file.Path, key)
						}
					}
				}
			}
		}
		line, _ := json.Marshal(t)
		fmt.Println(s.Subject, string(line))
		total.add(t)
	}
	line, _ := json.Marshal(total)
	fmt.Println("total", string(line))
	if total.Wrong+total.Absent+total.Extra+total.NotLoadedWithFacts > 0 {
		log.Fatal("a wrong, absent or extra entry")
	}
	if total.Native == 0 || total.Definite*floorNative < floorDefinite*total.Native {
		log.Fatal("the definite share is under the regression floor")
	}
}
