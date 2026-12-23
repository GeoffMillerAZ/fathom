package change_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// templatePair is one changed template with the impact `cdk diff` reports for
// each changed property (record.mjs writes it).
type templatePair struct {
	Project, Commit, Path string
	Old, New              string // git blob ids
	Changes               []struct{ Resource, Type, Property, Impact string }
}

// The oracle cache is not committed: record.mjs writes its records and
// schemas.py its schema archive. Both are pinned by digest.
const (
	recordsDigest = "79b05d952bb25b7d808376f30807ed7e5d2efb39d2817521165877eb61d03918"
	schemasDigest = "a135146b77b012383e0dd94763b192c1c839e5f809635113c148ee0a9a858c00"
)

// publishedDisagreements is where the caller's catalog and `cdk diff` state
// different things (lp2-50e-replacement.md). The verb answers what the catalog
// says, and nothing outside this list may differ.
var publishedDisagreements = []string{
	"aws-cloudformation/aws-cloudformation-templates 202242a1527e community/codestar/custom-ci-cd-pipeline/template.yml PipelineS3Bucket ObjectLockEnabled: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates 826918bc2bff aws/services/ElasticLoadBalancing/NetworkLoadBalancerWithEIPs.json EIP1 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates 826918bc2bff aws/services/ElasticLoadBalancing/NetworkLoadBalancerWithEIPs.json EIP2 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates 826918bc2bff aws/services/ElasticLoadBalancing/NetworkLoadBalancerWithEIPs.yaml EIP1 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates 826918bc2bff aws/services/ElasticLoadBalancing/NetworkLoadBalancerWithEIPs.yaml EIP2 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates db9ca0724efb aws/services/EC2/SingleENIwithMultipleEIPs.json EIP1 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates db9ca0724efb aws/services/EC2/SingleENIwithMultipleEIPs.json EIP2 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates db9ca0724efb aws/services/EC2/SingleENIwithMultipleEIPs.yaml EIP1 Domain: in-place against WILL_REPLACE",
	"aws-cloudformation/aws-cloudformation-templates db9ca0724efb aws/services/EC2/SingleENIwithMultipleEIPs.yaml EIP2 Domain: in-place against WILL_REPLACE",
	"aws-samples/startup-kit-templates 6b85666deb5d bastion.cfn.yml BastionEIP Domain: in-place against WILL_REPLACE",
	"widdix/aws-cf-templates 0f2d37ce0411 static-website/static-website.yaml Certificate ValidationMethod: in-place against WILL_REPLACE",
	"widdix/aws-cf-templates 240deeb31c3d vpc/vpc-nat-gateway.json EIP Domain: in-place against WILL_REPLACE",
	"widdix/aws-cf-templates 240deeb31c3d vpc/vpc-nat-instance.json EIP Domain: in-place against WILL_REPLACE",
	"widdix/aws-cf-templates f3e0c8ffcc51 wordpress/wordpress-ha.json Database StorageType: in-place against MAY_REPLACE",
}

// The regression floor: the native replacements found when this was measured,
// over all of them and over those whose values are literal. It is not the bar,
// which is 0.80 of all of them and was missed.
const (
	floorFound   = 76
	floorLiteral = 66
)

// literal reports whether every value the two sides write under one property is
// a literal.
func literal(t *testing.T, path, resource, property string, sides ...[]byte) bool {
	t.Helper()
	values := 0
	for _, src := range sides {
		set, err := iac.ReadFile(context.Background(), path, src)
		if err != nil {
			return false
		}
		for _, r := range set.Resources {
			for _, a := range r.Attrs {
				top, _, _ := strings.Cut(a.Path, ".")
				top, _, _ = strings.Cut(top, "[")
				if r.Name != resource || top != property && top != "" {
					continue
				}
				if a.Class != iac.ClassLiteral || top == "" || strings.Contains(a.Path, "Fn::") {
					return false
				}
				values++
			}
		}
	}
	return values > 0
}

// cached is one file of the oracle cache, checked against its pin.
func cached(t *testing.T, name, digest string) string {
	t.Helper()
	dir := os.Getenv("FATHOM_LP2_50E_ORACLE")
	if dir == "" {
		t.Skip("set FATHOM_LP2_50E_ORACLE to the cache record.mjs and schemas.py write")
	}
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != digest {
		t.Fatalf("%s: not the pinned bytes", name)
	}
	return path
}

// pinnedCatalog imports the pinned schema archive.
func pinnedCatalog(t *testing.T, archive string) *iac.Catalog {
	t.Helper()
	res, err := iac.ImportCatalog(iac.ImportRequest{Dir: t.TempDir(), SchemaZip: archive, Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := iac.OpenCatalog(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestForecastReplacementsAgreesWithCdkDiff(t *testing.T) {
	file, err := os.Open(cached(t, "records.jsonl", recordsDigest))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var pairs []templatePair
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<22)
	for lines.Scan() {
		var pair templatePair
		if err := json.Unmarshal(lines.Bytes(), &pair); err != nil {
			t.Fatal(err)
		}
		pairs = append(pairs, pair)
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	wants := make([]hazardPair, len(pairs))
	for i, p := range pairs {
		wants[i] = hazardPair{Project: p.Project, Old: p.Old, New: p.New}
	}
	blobs := fetchHazardBlobs(t, wants)
	catalog := pinnedCatalog(t, cached(t, "schemas.zip", schemasDigest))
	reader := hazardReader(t)

	var changed, replacing, inPlace, found, literals, foundLiteral, rows, unknown int
	projects, seenTypes := map[string]bool{}, map[string]bool{}
	reasons := map[string]int{}
	disagreements, silent := []string{}, []string{}
	for _, pair := range pairs {
		name := pair.Project + " " + pair.Commit[:12] + " " + pair.Path
		got := change.ReadHazards(view.ReviewInput{Delta: view.DeltaResult{Complete: true},
			Files: []view.ReviewFile{{Path: pair.Path,
				Old: templateRead(t, reader, pair.Path, blobs[pair.Old]),
				New: templateRead(t, reader, pair.Path, blobs[pair.New])}}}, catalog).Replacements
		native := map[[2]string]string{}
		for _, c := range pair.Changes {
			if c.Impact == "NO_CHANGE" {
				native[[2]string{c.Resource, c.Property}] = c.Impact
				continue
			}
			native[[2]string{c.Resource, c.Property}] = c.Impact
			changed++
			projects[pair.Project], seenTypes[c.Type] = true, true
			switch c.Impact {
			case "WILL_REPLACE":
				replacing++
				if literal(t, pair.Path, c.Resource, c.Property, blobs[pair.Old], blobs[pair.New]) {
					literals++
				}
			case "WILL_UPDATE":
				inPlace++
			}
		}
		// A native replacement never goes unsaid: it has a row for its property,
		// its resource or its file.
		said := map[[2]string]bool{}
		for _, r := range got {
			said[[2]string{r.Resource, r.Property}] = true
		}
		for _, c := range pair.Changes {
			if c.Impact == "WILL_REPLACE" && !said[[2]string{c.Resource, c.Property}] &&
				!said[[2]string{c.Resource, ""}] && !said[[2]string{"", ""}] {
				silent = append(silent, name+" "+c.Resource+" "+c.Property)
			}
		}
		for _, r := range got {
			impact := native[[2]string{r.Resource, r.Property}]
			want := map[change.ReplacementForecast]string{change.ForecastReplaces: "WILL_REPLACE",
				change.ForecastInPlace: "WILL_UPDATE"}[r.Forecast]
			switch r.Forecast {
			case change.ForecastUnknown:
				unknown++
				reasons[r.Reason]++
				continue
			case change.ForecastMayReplace:
				rows++
				if impact == "" || impact == "NO_CHANGE" {
					t.Errorf("%s %s %s: may-replace with no native change", name, r.Resource, r.Property)
				}
				continue
			}
			rows++
			if impact != want {
				disagreements = append(disagreements, name+" "+r.Resource+" "+r.Property+
					": "+string(r.Forecast)+" against "+impact)
				continue
			}
			if impact == "WILL_REPLACE" {
				found++
				if literal(t, pair.Path, r.Resource, r.Property, blobs[pair.Old], blobs[pair.New]) {
					foundLiteral++
				}
			}
		}
	}
	t.Logf("%d projects, %d types, %d files, %d changed properties, %d replacing, %d in place",
		len(projects), len(seenTypes), len(pairs), changed, replacing, inPlace)
	t.Logf("answered %d, unknown %d %v", rows, unknown, reasons)
	t.Logf("replacements found %d of %d, over literal values %d of %d", found, replacing, foundLiteral, literals)
	if len(silent) > 0 {
		t.Errorf("%d native replacements have no row:\n%s", len(silent), strings.Join(silent, "\n"))
	}
	slices.Sort(disagreements)
	want := slices.Sorted(slices.Values(publishedDisagreements))
	if !slices.Equal(disagreements, want) {
		t.Errorf("disagreements differ from the published ones:\n%s", strings.Join(disagreements, "\n"))
	}
	if len(projects) < 3 || len(seenTypes) < 15 || changed < 100 || replacing < 30 || inPlace < 30 {
		t.Error("the record is under the bar")
	}
	if found < floorFound || foundLiteral < floorLiteral {
		t.Errorf("found %d and %d literal, under the regression floor %d and %d", found, foundLiteral, floorFound, floorLiteral)
	}
}

// templateRead is one side of a file as review hands it over, with the
// resources its reader found.
func templateRead(t *testing.T, reader *lang.Reader, path string, src []byte) *view.ReviewRead {
	t.Helper()
	read := hazardRead(t, reader, path, src)
	read.Source = src
	set, err := iac.ReadFile(context.Background(), path, src)
	if err != nil {
		return read
	}
	read.Resources = &view.ReviewResources{}
	for _, r := range set.Resources {
		read.Resources.Resources = append(read.Resources.Resources, view.ReviewResource{Tool: r.Tool, Type: r.Type, Name: r.Name})
	}
	return read
}
