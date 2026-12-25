package main

import (
	"slices"
	"strings"
	"testing"
)

const reviewValuesK8s = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  annotations: {owner: blue, tier: "front"}
  labels:
    app: web
spec:
  replicas: 2
  minReadySeconds: 5
  revisionHistoryLimit: 3
  selector:
    matchLabels: {app: web}
  template:
    spec:
      serviceAccountName: runner
      terminationGracePeriodSeconds: 30
      containers:
        - name: main
          image: "nginx:1.2"
          command: [serve]
          args:
            - --port=80
            - --verbose
          env:
            - name: MODE
              value: fast
            - name: TOKEN
              valueFrom: {secretKeyRef: {name: creds, key: token}}
          envFrom:
            - configMapRef: {name: settings}
          ports:
            - containerPort: 80
          resources:
            limits:
              cpu: 1
              memory: 64Mi
      volumes:
        - name: data
          configMap: {name: files}
`

const reviewValuesTF = `resource "aws_instance" "web" {
  ami           = "ami-one"
  count         = 2
  monitoring    = true
  volume_size   = 20
  subnet_id     = aws_subnet.a.id
  user_data     = "boot-one"
  cidrs         = ["10.0.0.0/16", "10.1.0.0/16"]
  groups        = [aws_security_group.a.id, aws_security_group.b.id]
  tags = {
    team = "blue"
    env  = "prod"
  }
  root_block_device {
    size = 8
    type = "gp3"
  }
}

resource "aws_s3_bucket" "logs" {
  bucket     = "logs-one"
  retention  = 30
  owner      = var.owner
  kms_key_id = aws_kms_key.a.arn
  prefixes   = ["in", "out"]
}
`

// reviewValueRows runs review over one file and returns each resource row as
// type, name, status and the attribute paths, plus the raw report.
func reviewValueRows(t *testing.T, name, old, next string) ([]string, []byte) {
	t.Helper()
	rep, raw, _ := runReview(t, map[string]string{name: old}, map[string]string{name: next})
	if len(rep.ResourcesUnknown) != 0 {
		t.Errorf("resources_unknown %+v", rep.ResourcesUnknown)
	}
	rows := []string{}
	for _, r := range rep.Resources {
		paths := []string{}
		for _, a := range r.Attrs {
			paths = append(paths, a.Path)
		}
		rows = append(rows, r.Name+" "+r.Status+" "+strings.Join(paths, ","))
	}
	return rows, raw
}

func reviewEdit(t *testing.T, src, from, to string) string {
	t.Helper()
	if strings.Count(src, from) != 1 {
		t.Fatalf("edit %q matches %d times", from, strings.Count(src, from))
	}
	return strings.Replace(src, from, to, 1)
}

func TestReviewListsValueChanges(t *testing.T) {
	const c = "spec.template.spec.containers[*]."
	k8s := []struct{ from, to, paths string }{
		{"replicas: 2", "replicas: 0", "spec.replicas"},
		{"minReadySeconds: 5", "minReadySeconds: 6", "spec.minReadySeconds"},
		{"revisionHistoryLimit: 3", "revisionHistoryLimit: 4", "spec.revisionHistoryLimit"},
		{"terminationGracePeriodSeconds: 30", "terminationGracePeriodSeconds: 1", "spec.template.spec.terminationGracePeriodSeconds"},
		{"containerPort: 80", "containerPort: 81", c + "ports[*].containerPort"},
		{"cpu: 1", "cpu: 2", c + "resources.limits.cpu"},
		{"memory: 64Mi", "memory: 65Mi", c + "resources.limits.memory"},
		{"owner: blue", "owner: green", "metadata.annotations.owner"},
		{`tier: "front"`, `tier: "back"`, "metadata.annotations.tier"},
		{"    app: web\nspec", "    app: api\nspec", "metadata.labels.app"},
		{"matchLabels: {app: web}", "matchLabels: {app: api}", "spec.selector.matchLabels.app"},
		{"serviceAccountName: runner", "serviceAccountName: other", "spec.template.spec.serviceAccountName"},
		{"nginx:1.2", "nginx:1.3", c + "image," + c + "image.tag"},
		{"[serve]", "[stop]", c + "command[*]"},
		{"--port=80", "--port=81", c + "args[*]"},
		{"--verbose", "--quiet", c + "args[*]"},
		{"            - --verbose\n", "            - --verbose\n            - --more\n", c + "args[*]"},
		{"            - --port=80\n            - --verbose", "            - --verbose\n            - --port=80", c + "args[*]"},
		{"value: fast", "value: slow", c + "env[*].value"},
		{"name: MODE", "name: KIND", c + "env[*].name"},
		{"name: creds", "name: other", c + "env[*].valueFrom.secretKeyRef," + c + "env[*].valueFrom.secretKeyRef.name"},
		{"key: token", "key: other", c + "env[*].valueFrom.secretKeyRef," + c + "env[*].valueFrom.secretKeyRef.key"},
		{"name: settings", "name: other", c + "envFrom[*].configMapRef," + c + "envFrom[*].configMapRef.name"},
		{"name: files", "name: other", "spec.template.spec.volumes[*].configMap,spec.template.spec.volumes[*].configMap.name"},
		{"- name: data", "- name: cache", "spec.template.spec.volumes[*].name"},
		{"- name: main", "- name: side", c + "name"},
	}
	tf := []struct{ from, to, row string }{
		{`"ami-one"`, `"ami-two"`, "web changed ami"},
		{"count         = 2", "count         = 0", "web changed count"},
		{"= true", "= false", "web changed monitoring"},
		{"volume_size   = 20", "volume_size   = 40", "web changed volume_size"},
		{"aws_subnet.a.id", "aws_subnet.b.id", "web changed subnet_id"},
		{"boot-one", "boot-two", "web changed user_data"},
		{`"10.1.0.0/16"`, `"10.2.0.0/16"`, "web changed cidrs"},
		{"aws_security_group.b.id", "aws_security_group.c.id", "web changed groups"},
		{`team = "blue"`, `team = "red"`, "web changed tags"},
		{"size = 8", "size = 9", "web changed root_block_device[*].size"},
		{`"gp3"`, `"gp2"`, "web changed root_block_device[*].type"},
		{`"logs-one"`, `"logs-two"`, "logs changed bucket"},
		{"= 30", "= 1", "logs changed retention"},
		{"var.owner", "var.team", "logs changed owner"},
		{"aws_kms_key.a.arn", "aws_kms_key.b.arn", "logs changed kms_key_id"},
		{`"out"]`, `"err"]`, "logs changed prefixes"},
	}
	if len(k8s)+len(tf) < 40 {
		t.Fatalf("%d edits", len(k8s)+len(tf))
	}
	for _, e := range k8s {
		got, raw := reviewValueRows(t, "web.yaml", reviewValuesK8s, reviewEdit(t, reviewValuesK8s, e.from, e.to))
		if want := []string{"web changed " + e.paths}; !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", e.to, got, want)
		}
		for _, value := range []string{"nginx:1", "--port", "creds", "fast", "slow", "64Mi"} {
			if strings.Contains(string(raw), value) {
				t.Errorf("%q: the report carries %q", e.to, value)
			}
		}
	}
	for _, e := range tf {
		got, raw := reviewValueRows(t, "main.tf", reviewValuesTF, reviewEdit(t, reviewValuesTF, e.from, e.to))
		if want := []string{e.row}; !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", e.to, got, want)
		}
		for _, value := range []string{"ami-", "boot-", "logs-", "10.0.0.0"} {
			if strings.Contains(string(raw), value) {
				t.Errorf("%q: the report carries %q", e.to, value)
			}
		}
	}
}

func TestReviewIgnoresFormatOnlyEdits(t *testing.T) {
	k8s := [][2]string{
		{`"nginx:1.2"`, "nginx:1.2"},
		{`"nginx:1.2"`, "'nginx:1.2'"},
		{"value: fast", `value: "fast"`},
		{"- --verbose", `- "--verbose"`},
		{"value: fast", "value: fast # note"},
		{"replicas: 2", "replicas: 2 # note"},
		{"serviceAccountName: runner", "# note\n      serviceAccountName: runner"},
		{"[serve]", `[ "serve" ]`},
		{"{owner: blue, tier: \"front\"}", "{tier: front, owner: blue}"},
		{"{secretKeyRef: {name: creds, key: token}}", "{secretKeyRef: {key: token, name: creds}}"},
		{"valueFrom: {secretKeyRef: {name: creds, key: token}}", "valueFrom:\n                secretKeyRef:\n                  key: token # note\n                  name: creds"},
		{"  replicas: 2\n  minReadySeconds: 5\n", "  minReadySeconds: 5\n  replicas: 2\n"},
		{"      volumes:\n        - name: data\n          configMap: {name: files}\n", "      volumes:\n      - configMap:\n          name: 'files'\n        name: data\n"},
	}
	tf := [][2]string{
		{`ami           = "ami-one"`, `ami = "ami-one" # note`},
		{"aws_subnet.a.id", "aws_subnet.a.id // note"},
		{"var.owner", "var.owner /* note */"},
		{`["10.0.0.0/16", "10.1.0.0/16"]`, "[\n    \"10.0.0.0/16\", # note\n    \"10.1.0.0/16\"\n  ]"},
		{"[aws_security_group.a.id, aws_security_group.b.id]", "[\n    aws_security_group.a.id, # note\n    aws_security_group.b.id\n  ]"},
		{"    team = \"blue\"\n    env  = \"prod\"\n", "    env = \"prod\"\n    team = \"blue\"\n"},
		{"  monitoring    = true\n  volume_size   = 20\n", "  volume_size = 20\n  monitoring = true\n"},
	}
	if len(k8s)+len(tf) < 20 {
		t.Fatalf("%d edits", len(k8s)+len(tf))
	}
	for name, edits := range map[string][][2]string{"web.yaml": k8s, "main.tf": tf} {
		src := map[string]string{"web.yaml": reviewValuesK8s, "main.tf": reviewValuesTF}[name]
		for _, e := range edits {
			if got, _ := reviewValueRows(t, name, src, reviewEdit(t, src, e[0], e[1])); len(got) != 0 {
				t.Errorf("%q: %q", e[1], got)
			}
		}
	}
}

// An interpolation leaves the Terraform read incomplete, so the change is
// named unknown and no resource list claims it.
func TestReviewValueChangeOfAnIncompleteReadIsUnknown(t *testing.T) {
	old := "resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"${var.p}-one\"\n}\n"
	rep, _, _ := runReview(t, map[string]string{"main.tf": old}, map[string]string{"main.tf": strings.Replace(old, "-one", "-two", 1)})
	if len(rep.Resources) != 0 || len(rep.ResourcesUnknown) != 2 {
		t.Errorf("resources %+v unknown %+v", rep.Resources, rep.ResourcesUnknown)
	}
}

// assertNoMarks fails when a report carries a mark of either side or a Marks field.
func assertNoMarks(t *testing.T, name, old, next string, raw []byte) {
	t.Helper()
	marks := 0
	for _, src := range []string{old, next} {
		for _, r := range reviewResourceRead(t.Context(), name, []byte(src)).Resources {
			for path, mark := range r.Marks {
				for i := 0; i+64 <= len(mark); i += 64 {
					marks++
					if strings.Contains(string(raw), mark[i:i+64]) {
						t.Errorf("%s: the report carries the digest of %s", name, path)
					}
				}
			}
		}
	}
	if marks == 0 || strings.Contains(strings.ToLower(string(raw)), `"marks"`) {
		t.Errorf("%s: %d marks read, report %s", name, marks, raw)
	}
}

func TestReviewListsWithheldValueChanges(t *testing.T) {
	const secret = "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\ndata:\n  token: Zm9v\nstringData:\n  password: hunter-one\n  cert: |\n    line-one\n    line-two\n"
	const configMap = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: settings\ndata:\n  app.conf: |\n    mode=one\n    level=two\n"
	const sensitive = "resource \"aws_db_instance\" \"db\" {\n  password = \"hunter-one\"\n}\n"
	const noEcho = "Parameters:\n  P:\n    Type: String\n    NoEcho: true\n    Default: hunter-one\nResources:\n  Db:\n    Type: AWS::RDS::DBInstance\n    Properties:\n      Engine: postgres\n      MasterUserPassword: !Ref P\n"
	for _, e := range []struct{ name, src, from, to, row string }{
		{"s.yaml", secret, "Zm9v", "YmFy", "creds changed data.token"},
		{"s.yaml", secret, "password: hunter-one", "password: hunter-two", "creds changed stringData.password"},
		{"s.yaml", secret, "line-two", "line-six", "creds changed stringData.cert"},
		{"c.yaml", configMap, "mode=one", "mode=six", `settings changed data["app.conf"]`},
		{"m.tf", sensitive, "hunter-one", "hunter-two", "db changed password"},
		// The default of a NoEcho parameter is withheld, so it reads unknown.
		{"t.yaml", noEcho, "hunter-one", "hunter-two", "Db changed MasterUserPassword"},
	} {
		next := reviewEdit(t, e.src, e.from, e.to)
		got, raw := reviewValueRows(t, e.name, e.src, next)
		if want := []string{e.row}; !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", e.to, got, want)
		}
		for _, value := range []string{"Zm9v", "YmFy", "hunter", "line-", "mode="} {
			if strings.Contains(string(raw), value) {
				t.Errorf("%q: the report carries %q", e.to, value)
			}
		}
		assertNoMarks(t, e.name, e.src, next, raw)
	}
}

// A value past the bound of a read with values leaves the classes and the
// resource list to the value-free read, and what was not compared reads unknown.
func TestReviewValuesPastTheBoundKeepTheRows(t *testing.T) {
	big := "[\n" + strings.Repeat("\""+strings.Repeat("x", 99)+"\",\n", 11000) + "]"
	resource := func(name, body string) string {
		return "resource \"aws_s3_bucket\" \"" + name + "\" {\n" + body + "}\n"
	}
	old := resource("b", "  bucket = "+big+"\n  acl = \"private\"\n") + resource("gone", "  acl = \"a\"\n")
	next := resource("b", "  bucket = "+big+"\n  acl = var.acl\n") + resource("new", "  acl = \"a\"\n")
	rep, raw, _ := runReview(t, map[string]string{"main.tf": old}, map[string]string{"main.tf": next})
	got := []string{}
	for _, r := range rep.Resources {
		row := r.Name + " " + r.Status
		for _, a := range r.Attrs {
			row += " " + a.Path + ":" + a.ClassBefore + ">" + a.ClassAfter
		}
		got = append(got, row)
	}
	want := []string{"b changed acl:literal>reference bucket:unknown>unknown", "gone removed", "new added"}
	if !slices.Equal(got, want) || len(rep.ResourcesUnknown) != 0 {
		t.Errorf("rows %q unknown %+v", got, rep.ResourcesUnknown)
	}
	if strings.Contains(string(raw), "xxxx") {
		t.Error("the report carries the value")
	}
}
