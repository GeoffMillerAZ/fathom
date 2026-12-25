package view

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// bashRenameScripts are seeded scripts. Each writes the name only where it is
// the name, never as plain text, so a whole word replacement is the oracle.
var bashRenameScripts = map[string]string{
	"function": `zz() { printf '%s\n' "$#"; }
zz a b; \zz; time zz >/dev/null
x=$(zz 1); echo "$x $(zz)"
trap zz EXIT
declare -F zz >/dev/null && export -f zz
unset -f zz`,
	"expansion": `zz=(one two)
echo "${#zz}" "${#zz[@]}" "${zz[@]}" "${zz[0]:-x}" $zz ${zz} "a $ ${zz}b"
y=onetwo; echo "${y/$zz/-}" "${y#"$zz"}" "${y%two}" ${y:-a-b}
cat <<E
$zz ${zz} $((${#zz} + 1))
E
cat <<'E'
literal text
E`,
	"arithmetic": `zz=1
echo $((zz+1)) $(( zz * 2 ))
(( zz += 2 )); let zz++
a=(5 6 7 8 9 10 11); echo ${a[zz]} ${a[zz-1]} ${a[$zz]}
for ((i=0; i<zz; i++)); do v=text; done
[[ zz -gt 0 && -v zz ]] && echo yes
s=abcdefgh; echo ${s:zz:zz}
cat <<E
v=$((zz+1))
E`,
	"builtins": `read -r zz <<<in; echo "$zz"
printf -v zz %s out; echo "$zz"
printf -vzz %s joined; echo "$zz"
getopts ab zz -a; echo "$zz"
mapfile -t zz <<<line; echo "${zz[0]}"
unset 'zz[0]'; unset -v zz; echo "${zz:-gone}"
for zz in 1 2; do echo "$zz"; done
f() { local zz=3; declare -i q=zz; echo "$zz"; }; f`,
	"nameref": `zz=before
f() { local -n r=zz; r=after; }
f; echo "$zz"`,
}

// bashPretty gives bash's print of a script and what the script writes. The
// error is that of the print.
func bashPretty(t *testing.T, bash, script string) (string, string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	pretty, err := exec.CommandContext(t.Context(), bash, "--pretty-print", path).Output()
	if err != nil {
		return "", "", err
	}
	// What the script prints. A script may end with a status other than zero.
	printed, _ := exec.CommandContext(t.Context(), bash, "--norc", path).Output()
	return string(pretty), string(printed), nil
}

// LP2-152: renaming exactly the reported ranges changes only the name.
func TestBashOccurrencesRenameAgreesWithBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	word := regexp.MustCompile(`\bzz\b`)
	// -vzz joins the name to its option letter.
	whole := func(s string) string {
		return strings.ReplaceAll(word.ReplaceAllString(s, "zzZzq"), "-vzz ", "-vzzZzq ")
	}
	for name, script := range bashRenameScripts {
		t.Run(name, func(t *testing.T) {
			got := ReadOccurrences(t.Context(), fstest.MapFS{"a.sh": {Data: []byte(script)}}, "zz", TreeOptions{})
			if len(got.Files) != 1 {
				t.Fatalf("result = %+v", got)
			}
			renamed := script
			for _, at := range slices.Backward(got.Files[0].Ranges) {
				renamed = renamed[:at.StartByte] + "zzZzq" + renamed[at.EndByte:]
			}
			pretty, printed, err := bashPretty(t, bash, script)
			if err != nil {
				t.Skipf("bash --pretty-print: %v", err)
			}
			newPretty, newPrinted, err := bashPretty(t, bash, renamed)
			if err != nil {
				t.Fatalf("bash refuses the renamed script: %v\n%s", err, renamed)
			}
			if want := whole(pretty); newPretty != want {
				t.Errorf("pretty print =\n%s\nwant\n%s", newPretty, want)
			}
			if newPrinted != whole(printed) {
				t.Errorf("printed %q, want %q", newPrinted, whole(printed))
			}
		})
	}
}

func TestBashOccurrencesUnknown(t *testing.T) {
	for source, want := range map[string][]string{
		`eval "zz=1"`:             {reasonEvaluated},
		`eval "$cmd"`:             {reasonEvaluated},
		`eval 'other=1'`:          nil,
		`trap 'zz' INT`:           {reasonEvaluated},
		`trap 'other' INT`:        nil,
		`echo "${!ref}"`:          {reasonIndirect},
		`echo "${!pre@}"`:         {reasonIndirect},
		`echo "${!list[@]}"`:      nil,
		`"$cmd" a`:                {reasonComputedName},
		`read -r "$v"`:            {reasonComputedName},
		`local -n r=$1`:           {reasonComputedName},
		`declare -n r="${p}_x"`:   {reasonComputedName},
		`! local -n r=$1`:         {reasonComputedName},
		`local -n r=other`:        nil,
		`declare "$v=1"`:          {reasonComputedName},
		`type zz`:                 {reasonNameArgument},
		`command -v other`:        nil,
		`alias a='zz -l'`:         {reasonAlias},
		`alias a='ls -l'`:         nil,
		`echo zz 'zz' "a zz"`:     nil,
		"cat <<'E'\n${!ref}\nE\n": nil,
	} {
		got := ReadOccurrences(t.Context(), fstest.MapFS{"a.sh": {Data: []byte(source + "\n")}}, "zz", TreeOptions{})
		var reasons []string
		for _, f := range got.Files {
			for _, u := range f.Unknown {
				reasons = append(reasons, u.Reason)
			}
		}
		if len(got.Files) != 1 || !slices.Equal(reasons, want) {
			t.Errorf("%q: %v, want %v (%+v)", source, reasons, want, got)
		}
	}
}
