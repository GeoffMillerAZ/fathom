package view_test

import (
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestReadDeclaredVersionsManagedAndNative(t *testing.T) {
	csproj := `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <TargetFrameworks>net8.0; netstandard2.0;$(Extra);</TargetFrameworks>
    <LangVersion>latest</LangVersion>
  </PropertyGroup>
  <PropertyGroup Condition="'$(A)'==''"><TargetFramework>net6.0</TargetFramework></PropertyGroup>
  <PropertyGroup><LangVersion Condition="'$(B)'==''">12.0</LangVersion></PropertyGroup>
  <Choose><Otherwise><PropertyGroup><TargetFramework>net48</TargetFramework></PropertyGroup></Otherwise></Choose>
  <ItemGroup><A><LangVersion>9</LangVersion></A></ItemGroup>
</Project>`
	gemspec := `Gem::Specification.new do |s|
  s.description = <<~TEXT
    end
  TEXT
  s.required_ruby_version = [">= 2.7", '< 4'.freeze]
  if ENV["OLD"]
    s.required_ruby_version = ">= 2.0"
  end
  s.required_ruby_version = ">= 3.0" if RUBY_PLATFORM
  s.required_ruby_version = MINIMUM
  s.required_ruby_version = Gem::Requirement.new(">= 2.5.0.pre1")
  # s.required_ruby_version = ">= 1.0"
end
`
	cmake := `# set(CMAKE_C_STANDARD 90)
#[[ set(CMAKE_C_STANDARD 89) ]]
set(CMAKE_C_STANDARD 11)
SET(CMAKE_CXX_STANDARD "17" CACHE STRING "a )")
if(NOT X)
  set(CMAKE_CXX_STANDARD 20)
endif()
set(CMAKE_CXX_STANDARD ${STD})
target_compile_features(a PUBLIC cxx_std_14 $<$<CONFIG:Debug>:cxx_std_23> PRIVATE c_std_99)
set_target_properties(a PROPERTIES CXX_STANDARD 11)
`
	for name, c := range map[string]struct {
		file view.VersionFile
		want []string
	}{
		"csproj": {vf("a/A.csproj", "msbuild", csproj), []string{
			"csharp TargetFrameworks=net8.0", "csharp TargetFrameworks=netstandard2.0",
			"csharp TargetFrameworks!not-a-version-literal", "csharp LangVersion=latest",
			"csharp TargetFramework!conditional", "csharp LangVersion!conditional", "csharp TargetFramework!conditional"}},
		"props": {vf("Directory.Build.props", "", "<Project><PropertyGroup><TargetFramework>$(Tfm)</TargetFramework></PropertyGroup></Project>"),
			[]string{"csharp TargetFramework!not-a-version-literal"}},
		"framework": {vf("b.csproj", "", "<Project><PropertyGroup><TargetFrameworkVersion>v4.7.2</TargetFrameworkVersion></PropertyGroup></Project>"),
			[]string{"csharp TargetFrameworkVersion=v4.7.2"}},
		"imports": {vf("b.csproj", "", `<Project><Import Project="x.props"/></Project>`), []string{"csharp !inherited-config"}},
		"xml":     {vf("b.csproj", "", "<Project>"), []string{"csharp !parse-error"}},
		"global": {vf("global.json", "", "{\n // c\n \"sdk\": {\"version\": \"8.0.100\"}\n}"),
			[]string{"csharp sdk.version=8.0.100"}},
		"composer": {vf("composer.json", "", `{"require":{"php":"^7.4 | ^8.0"},"require-dev":{"php":"1"},"config":{"platform":{"php":"8.1.2"}}}`),
			[]string{"php require.php=^7.4 | ^8.0", "php config.platform.php=8.1.2"}},
		"composer text": {vf("composer.json", "", `{"require":{"php":"see notes"}}`), []string{"php require.php!not-a-version-literal"}},
		"ruby-version":  {vf(".ruby-version", "", "ruby-3.3.0-rc1\n"), []string{"ruby ruby-version=ruby-3.3.0-rc1"}},
		"gemspec": {vf("a.gemspec", "", gemspec), []string{
			"ruby required_ruby_version=>= 2.7", "ruby required_ruby_version=< 4",
			"ruby required_ruby_version!conditional", "ruby required_ruby_version!conditional",
			"ruby required_ruby_version!not-a-version-literal", "ruby required_ruby_version=>= 2.5.0.pre1"}},
		"gemfile": {vf("Gemfile", "", "ruby '~> 3.1', '>= 3.1.2', engine: 'jruby', engine_version: '9.4'\nruby RUBY_VERSION\nruby file: '.ruby-version'\ngroup :a do\n  ruby \"3.0\"\nend\ngem 'ruby'\n"),
			[]string{"ruby ruby=~> 3.1", "ruby ruby=>= 3.1.2", "ruby ruby!not-a-version-literal", "ruby ruby!not-a-version-literal", "ruby ruby!conditional"}},
		"cmake": {vf("CMakeLists.txt", "cmake", cmake), []string{
			"c CMAKE_C_STANDARD=11", "c c_std=99",
			"cpp CMAKE_CXX_STANDARD=17", "cpp CMAKE_CXX_STANDARD!conditional", "cpp CMAKE_CXX_STANDARD!not-a-version-literal",
			"cpp cxx_std=14", "cpp cxx_std!conditional", "cpp CXX_STANDARD!unread-form"}},
		"cmake module": {vf("cmake/a.cmake", "cmake", "function(f)\n set(CMAKE_C_STANDARD 99)\nendfunction()\n"),
			[]string{"c CMAKE_C_STANDARD!conditional"}},
		"cmake open": {vf("CMakeLists.txt", "cmake", "set(CMAKE_C_STANDARD \"11)\n"), []string{"c,cpp !parse-error"}},
	} {
		if got := declared(t, c.file); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
	for dialect, path := range map[string]string{"csharp": "A.cs", "php": "a.php", "ruby": "a.rb", "c": "a.c", "cpp": "a.cc"} {
		want := []string{dialect + " !undeclared"}
		if got := declared(t, vf(path, dialect, "")); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q", dialect, got, want)
		}
	}
}
