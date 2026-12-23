package extractor

import (
	"slices"
	"testing"
)

// A ProjectReference is definite only where the file alone decides it. A
// wildcard, a property, a condition or a later Remove leaves it unresolved
// with that reason, and a list names each of its projects.
func TestMSBuildProjectReferenceUnknowns(t *testing.T) {
	src := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <ProjectReference Include="..\a\a.csproj;..\b\b.csproj" />
    <ProjectReference Include="..\libs\**\*.csproj" />
    <ProjectReference Include="$(Root)\c\c.csproj" />
    <ProjectReference Include="..\d\d.csproj" Condition="'$(X)' == '1'" />
    <ProjectReference Include="..\e\e.csproj" />
  </ItemGroup>
  <ItemGroup Condition="'$(TargetFramework)' == 'net48'">
    <ProjectReference Include="..\f\f.csproj" />
  </ItemGroup>
  <Choose>
    <When Condition="'$(A)' == 'b'">
      <ItemGroup><ProjectReference Include="..\g\g.csproj" /></ItemGroup>
    </When>
    <Otherwise>
      <ItemGroup><ProjectReference Include="..\h\h.csproj" /></ItemGroup>
    </Otherwise>
  </Choose>
  <ItemGroup><ProjectReference Remove="..\e\e.csproj" /></ItemGroup>
</Project>`
	res, err := loadMSBuildExtractor(t).ExtractDoc("svc", "p/p.csproj", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var definite, unknown []string
	for _, c := range res.CrossFile {
		definite = append(definite, c.Target)
	}
	for _, u := range res.Unresolved {
		unknown = append(unknown, u.Reason+" "+u.Raw)
	}
	slices.Sort(definite)
	slices.Sort(unknown)
	if want := []string{"a/a.csproj", "b/b.csproj"}; !slices.Equal(definite, want) {
		t.Errorf("definite = %v, want %v", definite, want)
	}
	want := []string{
		`conditional ..\d\d.csproj`, `conditional ..\f\f.csproj`, `conditional ..\g\g.csproj`, `conditional ..\h\h.csproj`,
		`msbuild-expression $(Root)\c\c.csproj`, `removed ..\e\e.csproj`, `wildcard ..\libs\**\*.csproj`,
	}
	if !slices.Equal(unknown, want) {
		t.Errorf("unresolved = %q, want %q", unknown, want)
	}
	if !slices.ContainsFunc(res.Notes, func(n string) bool { return n == msbuildImportsNote }) {
		t.Errorf("a project file must say that imported references are not read, notes = %q", res.Notes)
	}
}

// MSBuild matches a Remove without regard to case, a Choose may nest, and a
// rooted path names no file of the repository.
func TestMSBuildProjectReferenceEdges(t *testing.T) {
	src := `<Project>
  <ItemGroup>
    <ProjectReference Include="..\e\e.csproj" />
    <ProjectReference Remove="..\E\E.csproj" />
    <ProjectReference Include="C:\x\y.csproj;/abs/z.csproj" />
  </ItemGroup>
  <Choose><When Condition="a"><Choose><When Condition="b">
    <ItemGroup><ProjectReference Include="..\n\n.csproj" /></ItemGroup>
  </When></Choose></When></Choose>
</Project>`
	res, err := loadMSBuildExtractor(t).ExtractDoc("svc", "p/p.csproj", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var unknown []string
	for _, u := range res.Unresolved {
		unknown = append(unknown, u.Reason+" "+u.Raw)
	}
	slices.Sort(unknown)
	want := []string{`conditional ..\n\n.csproj`, `no-target /abs/z.csproj`, `no-target C:\x\y.csproj`, `removed ..\e\e.csproj`}
	if len(res.CrossFile) != 0 || !slices.Equal(unknown, want) {
		t.Errorf("definite = %+v, unresolved = %q, want %q", res.CrossFile, unknown, want)
	}
}
