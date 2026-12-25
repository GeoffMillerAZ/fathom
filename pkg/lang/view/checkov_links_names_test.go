package view

import (
	"slices"
	"testing"
)

// A type list bound once at module level is read. Any use of it that is not a
// plain read keeps the check unknown.
func TestCheckovLinksReadModuleTypeList(t *testing.T) {
	check := func(before, after string) string {
		return "_T = [\n    \"aws_s3_bucket\",  # c\n]\n" + before +
			checkovPy("NAMED", "BaseResourceCheck", "_T") + after
	}
	read := []string{"NAMED linked  main.aws_s3_bucket.a"}
	unread := []string{"NAMED unknown computed-types"}
	for name, tc := range map[string]struct {
		src  string
		want []string
	}{
		"bound":       {check("", ""), read},
		"tuple":       {"_T = ('aws_s3_bucket',)\n" + checkovPy("NAMED", "BaseResourceCheck", "_T"), read},
		"keyword":     {"_T = [\"aws_s3_bucket\"]\nclass C(BaseResourceCheck):\n    def __init__(self):\n        super().__init__(id=\"NAMED\", supported_resources=_T)\n", read},
		"iterated":    {check("", "for t in _T:\n    print(t)\n"), read},
		"rebound":     {check("", "_T = []\n"), unread},
		"extended":    {check("_T += [\"aws_vpc\"]\n", ""), unread},
		"appended":    {check("", "_T.append(\"aws_vpc\")\n"), unread},
		"item":        {check("_T[0] = \"aws_vpc\"\n", ""), unread},
		"aliased":     {check("U = _T\n", ""), unread},
		"passed":      {check("f(_T)\n", ""), unread},
		"loop target": {check("for _T in x:\n    pass\n", ""), unread},
		"formatted":   {check("", "print(f\"{_T.pop()}\")\n"), unread},
		"attribute":   {check("", "        self.supported_resources.append(\"aws_vpc\")\n"), unread},
		"star import": {check("from x import *\n", ""), unread},
		"globals":     {check("globals()[\"_\" + \"T\"] = []\n", ""), unread},
		"computed":    {"_T = [\"aws_s3_bucket\"] + x\n" + checkovPy("NAMED", "BaseResourceCheck", "_T"), unread},
		"string":      {"_T = (\"aws_s3_bucket\")\n" + checkovPy("NAMED", "BaseResourceCheck", "_T"), unread},
		"joined":      {"_T = [\"aws_s3\" \"_bucket\"]\n" + checkovPy("NAMED", "BaseResourceCheck", "_T"), unread},
		"imported":    {"from x import _T\n" + checkovPy("NAMED", "BaseResourceCheck", "_T"), unread},
	} {
		files := checkovRead(t, map[string]string{"main.tf": checkovTF, "checks/resource/c.py": tc.src})
		for i := range files {
			if NeedsSource(files[i].Path) && files[i].Path != "main.tf" {
				files[i].Src = []byte(tc.src)
			}
		}
		if got := checkovRows(Links(files)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

// Only a string shaped like a provider name is printed.
func TestCheckovLinksPrintOnlyProviderNames(t *testing.T) {
	list := "_T = [\"aws\", \"some free text\"]\n" + checkovPy("LIST", "BaseProviderCheck", "_T")
	files := checkovRead(t, map[string]string{
		"checks/provider/list.py":    list,
		"checks/provider/write.py":   checkovPy("WRITE", "BaseProviderCheck", `["some free text"]`),
		"checks/graph_checks/g.yaml": checkovYAML("GRAPH", "[\"provider.some free text\"]"),
	})
	for i := range files {
		if files[i].Path == "checks/provider/list.py" {
			files[i].Src = []byte(list)
		}
	}
	want := []string{"GRAPH unknown computed-types", "LIST unknown computed-types", "WRITE unknown computed-types"}
	if got := checkovRows(Links(files)); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}
