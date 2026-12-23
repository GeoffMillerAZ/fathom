package iacfacts

import (
	"bytes"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"
)

// This file reads IAM policy statements from a bare JSON policy document and from the policy properties of a
// CloudFormation or SAM template. policy_terraform.go reads the Terraform forms with the same rules.
// It returns positions, names and classes: no value, no condition value and no
// text of a resource or principal. A policy document is known by its shape, a Statement whose members have an
// Effect. An action pattern and a condition key are returned only in the service:Name form.

// ErrNotPolicySource is returned for an input that is neither a policy document nor a CloudFormation template.
var ErrNotPolicySource = errors.New("iacfacts: not a policy document, a CloudFormation template or a Terraform file")

// Classes of a statement member. ClassReference and ClassExpression are shared with attributes.
const (
	PolicyAll      = "all"
	PolicyPatternC = "pattern"
	PolicyExact    = "exact"
	PolicyWithheld = "withheld"
	PolicyKey      = "named"
)

// PolicySet is the statements of one file.
type PolicySet struct {
	Statements   []PolicyStatement
	Unread       []PolicyGap
	SyntaxErrors int
	Complete     bool
}

// PolicyStatement is one statement. Complete is false when a member was not read, and Incomplete names it.
type PolicyStatement struct {
	Span                                             Span
	Resource, Property                               string
	Effect                                           string
	ActionElement, ResourceElement, PrincipalElement string
	Actions                                          []PolicyMember
	Resources                                        []PolicyMember
	Principals                                       []PolicyMember
	Conditions                                       []PolicyCondition
	Complete                                         bool
	Incomplete                                       []PolicyGap
}

// PolicyMember is one action, resource or principal. Pattern is set for an action pattern only, and Type for a
// principal under a principal type.
type PolicyMember struct {
	Class, Type, Pattern string
}

// PolicyCondition is one condition operator and its keys. Operator is empty when it is not an IAM operator.
type PolicyCondition struct {
	Operator string
	Keys     []PolicyConditionKey
}

// PolicyConditionKey is one condition key. Cut says a variable part of it was removed.
type PolicyConditionKey struct {
	Class, Key string
	Cut        bool
}

// PolicyGap is something not read: the member or place, why, and the intrinsic that computes it.
type PolicyGap struct {
	Member, Reason, Intrinsic string
	Span                      Span
}

var (
	actionPattern  = regexp.MustCompile(`^[A-Za-z0-9-]+:[A-Za-z0-9*?]+$`)
	policyOperator = regexp.MustCompile(`^(ForAllValues:|ForAnyValue:)?(Null|((String(Not)?(Equals|EqualsIgnoreCase|Like))|(Numeric(Equals|NotEquals|LessThan|LessThanEquals|GreaterThan|GreaterThanEquals))|(Date(Equals|NotEquals|LessThan|LessThanEquals|GreaterThan|GreaterThanEquals))|Bool|BinaryEquals|IpAddress|NotIpAddress|(Arn(Not)?(Equals|Like)))(IfExists)?)$`)
	keyName        = regexp.MustCompile(`^[A-Za-z0-9-]+:[A-Za-z0-9-]+$`)
	pathSegment    = regexp.MustCompile(`^[A-Za-z0-9]+$`)
)

type policyReader struct {
	set      *PolicySet
	template bool
	resource string
	property string
	// kind is the CloudFormation type of the resource being read.
	kind string
}

func (r *policyReader) gap(n *node, member, reason string) {
	g := PolicyGap{Member: member, Reason: reason, Span: n.span}
	if name, _, ok := intrinsic(n); ok && r.template {
		g.Intrinsic = intrinsicName(name)
	}
	if n.tag == tagTFComputed || n.tag == tagTFRef {
		g.Reason = n.value
	}
	r.set.Unread = append(r.set.Unread, g)
}

// intrinsicName names an intrinsic from a closed set, since a custom tag is source text.
func intrinsicName(name string) string {
	switch name {
	case "Ref", "Condition":
		return name
	case "And", "Base64", "Cidr", "Equals", "FindInMap", "ForEach", "GetAtt", "GetAZs", "GetStackOutput", "If",
		"ImportValue", "Join", "Length", "Not", "Or", "Select", "Split", "Sub", "ToJsonString", "Transform":
		return "Fn::" + name
	}
	return "unknown-function"
}

func isNoValue(n *node) bool {
	name, arg, ok := intrinsic(n)
	return ok && name == "Ref" && arg.value == "AWS::NoValue"
}

// branches calls fn for n, or for each branch of an Fn::If around it. AWS::NoValue is nothing.
func (r *policyReader) branches(n *node, depth int, fn func(*node, bool)) {
	r.branch(n, depth, false, fn)
}

func (r *policyReader) branch(n *node, depth int, conditional bool, fn func(*node, bool)) {
	if n == nil || depth > MaxDepth {
		return
	}
	if r.template {
		if isNoValue(n) {
			return
		}
		if name, arg, ok := intrinsic(n); ok && name == "If" && arg.kind == nodeSeq && len(arg.items) == 3 {
			r.branch(arg.items[1], depth+1, true, fn)
			r.branch(arg.items[2], depth+1, true, fn)
			return
		}
	}
	fn(n, conditional)
}

// computed reports a node the reader cannot see into: an intrinsic in a template, or a YAML alias.
func (r *policyReader) computed(n *node) bool {
	_, _, ok := intrinsic(n)
	return n.kind == nodeAlias || (r.template && ok)
}

func (r *policyReader) document(n *node, conditional bool) {
	if n.hasMerge() && !r.template {
		r.gap(n, "document", "merge-key")
	}
	r.branches(n.get("Statement"), 0, func(l *node, c bool) {
		if l.kind != nodeSeq || r.computed(l) {
			r.statement(l, conditional || c)
			return
		}
		for _, it := range l.items {
			r.branches(it, 0, func(s *node, ci bool) { r.statement(s, conditional || c || ci) })
		}
	})
}

func (r *policyReader) statement(n *node, conditional bool) {
	if r.computed(n) || n.kind != nodeMap {
		reason := "unreadable"
		if r.computed(n) {
			reason = "computed"
		}
		r.gap(n, "statement", reason)
		return
	}
	s := PolicyStatement{Span: n.span, Resource: r.resource, Property: r.property}
	miss := func(at *node, member, reason string) {
		g := PolicyGap{Member: member, Reason: reason, Span: at.span}
		if name, _, ok := intrinsic(at); ok && r.template {
			g.Intrinsic, g.Reason = intrinsicName(name), "computed"
		}
		if at.tag == tagTFComputed || at.tag == tagTFRef {
			g.Reason = at.value
		}
		s.Incomplete = append(s.Incomplete, g)
	}
	if conditional {
		miss(n, "statement", "conditional")
	}
	if n.hasMerge() {
		miss(n, "statement", "merge-key")
	}
	if countDupKeys(n.pairs) > 0 {
		miss(n, "statement", "duplicate-key")
	}
	for _, p := range n.pairs {
		key, v := p.key.value, p.val
		switch key {
		case "Sid":
			if !v.isStr() || r.computed(v) {
				miss(v, "sid", "unreadable")
			}
		case "Effect":
			if v.isStr() && !r.computed(v) && (v.value == "Allow" || v.value == "Deny") {
				s.Effect = v.value
			} else {
				miss(v, "effect", "unreadable")
			}
		case "Action", "NotAction":
			if s.ActionElement != "" {
				miss(v, "action", "both-forms")
			}
			s.ActionElement = key
			s.Actions = append(s.Actions, r.members(v, "action", miss)...)
		case "Resource", "NotResource":
			if s.ResourceElement != "" {
				miss(v, "resource", "both-forms")
			}
			s.ResourceElement = key
			s.Resources = append(s.Resources, r.members(v, "resource", miss)...)
		case "Principal", "NotPrincipal":
			if s.PrincipalElement != "" {
				miss(v, "principal", "both-forms")
			}
			s.PrincipalElement = key
			s.Principals = append(s.Principals, r.principals(v, miss)...)
		case "Condition":
			s.Conditions = r.conditions(v, miss)
		case "<<":
		default:
			miss(p.key, "statement", "unknown-member")
		}
	}
	if n.get("Effect") == nil {
		miss(n, "effect", "missing")
	}
	if s.ActionElement == "" {
		miss(n, "action", "missing")
	}
	sortMembers(s.Actions)
	sortMembers(s.Resources)
	sortMembers(s.Principals)
	s.Complete = len(s.Incomplete) == 0
	r.set.Statements = append(r.set.Statements, s)
}

func sortMembers(m []PolicyMember) {
	slices.SortFunc(m, func(a, b PolicyMember) int {
		return strings.Compare(a.Type+"\x00"+a.Class+"\x00"+a.Pattern, b.Type+"\x00"+b.Class+"\x00"+b.Pattern)
	})
}

type missFunc func(at *node, member, reason string)

// members reads a string or a list of strings.
func (r *policyReader) members(v *node, member string, miss missFunc) []PolicyMember {
	if v.kind == nodeSeq && !r.computed(v) {
		out := []PolicyMember{}
		for _, it := range v.items {
			out = append(out, r.member(it, member, miss))
		}
		return out
	}
	if v.tag == tagTFRef && member != "action" && v.typ != tfOne {
		v = tfComputed("reference-list", v.span)
	}
	return []PolicyMember{r.member(v, member, miss)}
}

func (r *policyReader) member(v *node, member string, miss missFunc) PolicyMember {
	if r.computed(v) {
		if member != "action" && (r.template && plainReference(v) || v.tag == tagTFRef) {
			return PolicyMember{Class: string(ClassReference)}
		}
		miss(v, member, "computed")
		return PolicyMember{Class: string(ClassExpression)}
	}
	if !v.isStr() {
		miss(v, member, "unreadable")
		return PolicyMember{Class: string(ClassExpression)}
	}
	switch {
	case v.value == "*":
		return PolicyMember{Class: PolicyAll}
	case member == "action":
		if actionPattern.MatchString(v.value) {
			return PolicyMember{Class: PolicyPatternC, Pattern: v.value}
		}
		return PolicyMember{Class: PolicyWithheld}
	case strings.ContainsAny(v.value, "*?") || strings.Contains(v.value, "${"):
		return PolicyMember{Class: PolicyPatternC}
	}
	return PolicyMember{Class: PolicyExact}
}

// plainReference reports a Ref or GetAtt that names what it reads in plain text.
func plainReference(v *node) bool {
	name, arg, ok := intrinsic(v)
	if !ok || isNoValue(v) {
		return false
	}
	switch name {
	case "Ref":
		return arg.isStr()
	case "GetAtt":
		if arg.kind == nodeSeq {
			return len(arg.items) == 2 && arg.items[0].isStr() && arg.items[0].tag == "" && arg.items[1].isStr() && arg.items[1].tag == ""
		}
		return arg.isStr()
	}
	return false
}

func (r *policyReader) principals(v *node, miss missFunc) []PolicyMember {
	if v.tag == tagTFRef { // a whole principal may be a map of several
		miss(v, "principal", "computed")
		return []PolicyMember{{Class: string(ClassExpression)}}
	}
	if v.kind != nodeMap || r.computed(v) {
		return []PolicyMember{r.member(v, "principal", miss)}
	}
	if v.hasMerge() || countDupKeys(v.pairs) > 0 {
		miss(v, "principal", "unreadable")
	}
	out := []PolicyMember{}
	for _, p := range v.pairs {
		switch p.key.value {
		case "AWS", "Service", "Federated", "CanonicalUser":
			for _, m := range r.members(p.val, "principal", miss) {
				m.Type = p.key.value
				out = append(out, m)
			}
		default:
			miss(p.key, "principal", "unknown-member")
		}
	}
	return out
}

func (r *policyReader) conditions(v *node, miss missFunc) []PolicyCondition {
	if v.kind != nodeMap || r.computed(v) {
		miss(v, "condition", "unreadable")
		return nil
	}
	if v.hasMerge() || countDupKeys(v.pairs) > 0 {
		miss(v, "condition", "unreadable")
	}
	var out []PolicyCondition
	for _, op := range v.pairs {
		c := PolicyCondition{}
		if policyOperator.MatchString(op.key.value) {
			c.Operator = op.key.value
		} else {
			miss(op.key, "condition", "unknown-operator")
		}
		if op.val.kind != nodeMap || r.computed(op.val) {
			miss(op.val, "condition", "unreadable")
			out = append(out, c)
			continue
		}
		if op.val.hasMerge() || countDupKeys(op.val.pairs) > 0 {
			miss(op.val, "condition", "unreadable")
		}
		for _, k := range op.val.pairs {
			if k.key.value == "<<" {
				continue
			}
			if k.key.tag == tagTFComputed {
				miss(k.key, "condition", "computed")
			}
			c.Keys = append(c.Keys, conditionKey(k.key.value))
			values := []*node{k.val}
			if k.val.kind == nodeSeq && !r.computed(k.val) {
				values = k.val.items
			}
			for _, val := range values {
				if r.computed(val) || val.kind != nodeScalar {
					miss(val, "condition", "unreadable")
				}
			}
		}
		slices.SortFunc(c.Keys, func(a, b PolicyConditionKey) int {
			return strings.Compare(a.Class+"\x00"+a.Key, b.Class+"\x00"+b.Key)
		})
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b PolicyCondition) int { return strings.Compare(a.Operator, b.Operator) })
	return out
}

// conditionKey applies the key rule: what follows a slash is cut, and only a service:Name form is returned.
func conditionKey(written string) PolicyConditionKey {
	name, _, cut := strings.Cut(written, "/")
	if !keyName.MatchString(name) {
		return PolicyConditionKey{Class: PolicyWithheld}
	}
	return PolicyConditionKey{Class: PolicyKey, Key: name, Cut: cut}
}

// ReadPolicyFile reads the policy statements of a JSON policy document, a CloudFormation template or a Terraform
// or OpenTofu file.
func ReadPolicyFile(filePath string, src []byte) (*PolicySet, error) {
	if err := checkSize(filePath, len(src)); err != nil {
		return nil, err
	}
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".tf", ".tofu":
		return readTerraformPolicies(filePath, src)
	case ".json", ".yaml", ".yml", ".template":
	default:
		return nil, ErrNotPolicySource
	}
	set := &PolicySet{}
	r := &policyReader{set: set, template: LooksLikeCloudFormation(src)}
	var root *node
	var info tmplInfo
	var err error
	if r.template {
		root, info, err = parseTemplate(filePath, src)
	} else if ext == ".json" {
		ix := newSrcIndex(filePath, bytes.TrimPrefix(src, []byte("\xef\xbb\xbf")), false)
		root, info.dupKeys, err = parseJSON(ix)
		if errors.Is(err, errSyntax) && !(bytes.Contains(src, []byte(`"Statement"`)) && bytes.Contains(src, []byte(`"Effect"`))) {
			return nil, ErrNotPolicySource
		}
	} else {
		return nil, ErrNotPolicySource
	}
	if errors.Is(err, errSyntax) {
		set.SyntaxErrors = 1
		return set, nil
	}
	if err != nil {
		return nil, err
	}
	set.SyntaxErrors = info.syntaxErrors()
	switch {
	case r.template:
		r.readTemplate(root)
	default:
		list := root.get("Statement")
		if list == nil {
			return nil, ErrNotPolicySource
		}
		if effect, _ := r.shape(list); !effect {
			return nil, ErrNotPolicySource
		}
		r.document(root, false)
	}
	finishPolicies(set)
	return set, nil
}

func finishPolicies(set *PolicySet) {
	slices.SortStableFunc(set.Statements, func(a, b PolicyStatement) int { return spanCompare(a.Span, b.Span) })
	slices.SortStableFunc(set.Unread, func(a, b PolicyGap) int { return spanCompare(a.Span, b.Span) })
	set.Complete = set.SyntaxErrors == 0 && len(set.Unread) == 0
}

func spanCompare(a, b Span) int {
	switch {
	case a.less(b):
		return -1
	case b.less(a):
		return 1
	}
	return 0
}

func (r *policyReader) readTemplate(root *node) {
	if root == nil {
		return
	}
	if root.hasMerge() {
		r.gap(root, "template", "merge-key")
	}
	// Globals give every API, an implicit one too, its properties.
	for _, api := range []string{"Api", "HttpApi"} {
		r.shorthand(root.get("Globals"), []string{api, "Auth", "ResourcePolicy"})
	}
	res := root.get("Resources")
	if res == nil {
		return
	}
	if res.kind != nodeMap || r.computed(res) {
		r.gap(res, "resources", "unreadable")
		return
	}
	for _, p := range res.pairs {
		var typ, props *node
		if p.val.kind == nodeMap {
			typ, props = p.val.get("Type"), p.val.get("Properties")
		}
		if typ == nil || !typ.isStr() || p.val.hasMerge() {
			r.gap(p.key, "resource", "unsupported-form")
			if typ == nil || !typ.isStr() {
				continue
			}
		}
		r.resource, r.kind = p.key.value, typ.value
		// A SAM connector writes statements that the template does not.
		if c := p.val.get("Connectors"); c != nil {
			r.gap(c, "resource", "sam-shorthand")
		}
		serverless := typ.value == "AWS::Serverless::Function" || typ.value == "AWS::Serverless::StateMachine"
		switch typ.value {
		case "AWS::Serverless::Connector":
			r.gap(p.key, "resource", "sam-shorthand")
		case "AWS::Serverless::Api", "AWS::Serverless::HttpApi":
			r.shorthand(props, []string{"Auth", "ResourcePolicy"})
		}
		r.property = ""
		r.find(props, "", false, 0)
		if serverless {
			r.property = "Policies"
			r.samPolicies(props)
		}
	}
}

// holdsPolicyText reports a string that may be a policy written as text.
func holdsPolicyText(n *node) bool {
	return n.isStr() && strings.Contains(n.value, "Statement") && strings.Contains(n.value, "Effect")
}

// joinedPolicyText reports the arguments of an Fn::Join whose literal fragments, joined, may be a policy written as
// text. A fragment that is computed adds nothing.
func joinedPolicyText(arg *node) bool {
	if arg.kind != nodeSeq || len(arg.items) != 2 {
		return false
	}
	var parts []string
	var collect func(n *node, depth int)
	collect = func(n *node, depth int) {
		if n == nil || depth > MaxDepth {
			return
		}
		if n.isStr() {
			parts = append(parts, n.value)
		}
		for _, it := range n.items {
			collect(it, depth+1)
		}
		for _, p := range n.pairs {
			collect(p.val, depth+1)
		}
	}
	collect(arg.items[1], 0)
	sep := ""
	if arg.items[0].isStr() {
		sep = arg.items[0].value
	}
	text := strings.Join(parts, sep)
	return strings.Contains(text, "Statement") && strings.Contains(text, "Effect")
}

// shape reports whether a Statement value has a member with an Effect, and whether it has one that is computed.
func (r *policyReader) shape(list *node) (effect, opaque bool) {
	look := func(s *node, _ bool) {
		switch {
		case r.computed(s):
			opaque = true
		case s.get("Effect") != nil:
			effect = true
		}
	}
	r.branches(list, 0, func(l *node, _ bool) {
		if l.kind != nodeSeq || r.computed(l) {
			look(l, false)
			return
		}
		for _, it := range l.items {
			r.branches(it, 0, look)
		}
	})
	return effect, opaque
}

// cfnPolicyProperties is the policy document property of types whose name for it says little.
var cfnPolicyProperties = map[string]string{
	"AWS::S3::MultiRegionAccessPointPolicy":      "Policy",
	"AWS::S3Outposts::AccessPoint":               "Policy",
	"AWS::S3Express::AccessPoint":                "Policy",
	"AWS::Lex::ResourcePolicy":                   "Policy",
	"AWS::SSM::ResourcePolicy":                   "Policy",
	"AWS::S3Tables::TableBucketPolicy":           "ResourcePolicy",
	"AWS::S3Tables::TablePolicy":                 "ResourcePolicy",
	"AWS::Backup::LogicallyAirGappedBackupVault": "AccessPolicy",
	"AWS::Redshift::Cluster":                     "NamespaceResourcePolicy",
	"AWS::ECR::Repository":                       "RepositoryPolicyText",
	"AWS::ECR::PublicRepository":                 "RepositoryPolicyText",
	"AWS::ECR::RegistryPolicy":                   "PolicyText",
	"AWS::ECR::RepositoryCreationTemplate":       "RepositoryPolicy",
	"AWS::SecretsManager::ResourcePolicy":        "ResourcePolicy",
	"AWS::Kinesis::ResourcePolicy":               "ResourcePolicy",
	"AWS::CloudTrail::ResourcePolicy":            "ResourcePolicy",
	"AWS::SSO::PermissionSet":                    "InlinePolicy",
	"AWS::EFS::FileSystem":                       "FileSystemPolicy",
	"AWS::OpenSearchService::Domain":             "AccessPolicies",
	"AWS::Elasticsearch::Domain":                 "AccessPolicies",
	"AWS::Glacier::Vault":                        "AccessPolicy",
	"AWS::Backup::BackupVault":                   "AccessPolicy",
	"AWS::Logs::Destination":                     "DestinationPolicy",
	"AWS::S3::AccessPoint":                       "Policy",
	"AWS::ApiGateway::RestApi":                   "Policy",
	"AWS::MediaStore::Container":                 "Policy",
	"AWS::Transfer::User":                        "Policy",
	"AWS::Transfer::Access":                      "Policy",
	"AWS::VpcLattice::AuthPolicy":                "Policy",
	"AWS::VpcLattice::ResourcePolicy":            "Policy",
	"AWS::MSK::ClusterPolicy":                    "Policy",
	"AWS::Events::EventBus":                      "Policy",
	"AWS::EventSchemas::RegistryPolicy":          "Policy",
	"AWS::Organizations::Policy":                 "Content",
	"AWS::Organizations::ResourcePolicy":         "Content",
	"AWS::CodeArtifact::Domain":                  "PermissionsPolicyDocument",
	"AWS::CodeArtifact::Repository":              "PermissionsPolicyDocument",
}

// policyProperty reports a property path that ends at a property holding a policy document.
func policyProperty(kind, at string) bool {
	if name, ok := cfnPolicyProperties[kind]; ok && at == name {
		return true
	}
	switch at[strings.LastIndexByte(at, '.')+1:] {
	case "PolicyDocument", "AssumeRolePolicyDocument", "KeyPolicy":
		return true
	}
	return false
}

// find walks a value for policy documents. They are known by shape, so no property name is needed. A document
// inside an intrinsic is read as conditional.
func (r *policyReader) find(n *node, at string, conditional bool, depth int) {
	if n == nil || depth > MaxDepth {
		return
	}
	if name, arg, ok := intrinsic(n); ok && r.template {
		switch {
		case isNoValue(n):
		case holdsPolicyText(arg), name == "Join" && joinedPolicyText(arg):
			r.gap(n, "document", "policy-text")
		case policyProperty(r.kind, at) && (name == "Ref" || name == "GetAtt" || name == "ImportValue" || name == "FindInMap"):
			r.gap(n, "document", "reference")
		case name == "If" && arg.kind == nodeSeq && len(arg.items) == 3:
			r.find(arg.items[1], at, true, depth+1)
			r.find(arg.items[2], at, true, depth+1)
		default:
			r.find(arg, at, true, depth+1)
		}
		return
	}
	switch n.kind {
	case nodeScalar:
		if holdsPolicyText(n) {
			r.gap(n, "document", "policy-text")
		}
	case nodeSeq:
		for _, it := range n.items {
			r.find(it, at+"[*]", conditional, depth+1)
		}
	case nodeMap:
		if n.hasMerge() {
			r.gap(n, "property", "merge-key")
		}
		read := false
		if list := n.get("Statement"); list != nil {
			effect, opaque := r.shape(list)
			switch {
			case effect:
				r.property = at
				r.document(n, conditional)
				read = true
			case opaque:
				r.gap(list, "statement", "computed")
				read = true
			}
		}
		for _, p := range n.pairs {
			if read && p.key.value == "Statement" {
				continue
			}
			name := p.key.value
			if !pathSegment.MatchString(name) {
				name = "?"
			}
			if at != "" {
				name = at + "." + name
			}
			r.find(p.val, name, conditional, depth+1)
		}
	}
}

// shorthand records a SAM property that is not expanded, or that a computed or unreadable parent may hold.
func (r *policyReader) shorthand(n *node, segments []string) {
	r.branches(n, 0, func(v *node, _ bool) {
		switch {
		case len(segments) == 0:
			r.gap(v, "resource", "sam-shorthand")
		case r.computed(v):
			r.gap(v, "property", "computed")
		case v.kind == nodeMap:
			if v.hasMerge() {
				r.gap(v, "property", "merge-key")
			}
			r.shorthand(v.get(segments[0]), segments[1:])
		case v.typ != "null":
			r.gap(v, "property", "unreadable")
		}
	})
}

// samPolicies records the entries of a SAM Policies property that are not read. A name or ARN attaches a managed
// policy and writes no statement. A policy template is shorthand that is not expanded. Inline documents are found
// by shape.
func (r *policyReader) samPolicies(props *node) {
	one := func(v *node) {
		switch {
		case r.computed(v):
			r.gap(v, "document", "computed")
		case v.kind == nodeScalar, v.kind == nodeMap && v.get("Statement") != nil:
		default:
			r.gap(v, "document", "sam-shorthand")
		}
	}
	r.branches(props, 0, func(p *node, _ bool) {
		r.branches(p.get("Policies"), 0, func(v *node, _ bool) {
			if v.kind != nodeSeq || r.computed(v) {
				one(v)
				return
			}
			for _, it := range v.items {
				r.branches(it, 0, func(x *node, _ bool) { one(x) })
			}
		})
	})
}
