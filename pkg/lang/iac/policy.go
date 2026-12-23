package iac

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"

	"github.com/geoffmilleraz/fathom/internal/iacfacts"
	"github.com/geoffmilleraz/fathom/internal/readlimit"
)

// PolicySet is the IAM policy statements of one file. Complete is false when a policy, or part of the file, was
// not read, and Unread or SyntaxErrors says so.
type PolicySet struct {
	Statements   []PolicyStatement `json:"statements"`
	Unread       []PolicyGap       `json:"unread"`
	SyntaxErrors int               `json:"syntax_errors"`
	Complete     bool              `json:"complete"`
}

// PolicyStatement is one statement, by position. Resource is the template's logical id and Property the property
// that holds the policy, both empty for a policy document. In Terraform they are the block address and the
// attribute path. Complete is false when a member was not read.
type PolicyStatement struct {
	Span             Span              `json:"span"`
	Resource         string            `json:"resource,omitempty"`
	Property         string            `json:"property,omitempty"`
	Effect           string            `json:"effect,omitempty"`
	ActionElement    string            `json:"action_element,omitempty"`
	Actions          []PolicyMember    `json:"actions"`
	ResourceElement  string            `json:"resource_element,omitempty"`
	Resources        []PolicyMember    `json:"resources"`
	PrincipalElement string            `json:"principal_element,omitempty"`
	Principals       []PolicyMember    `json:"principals"`
	Conditions       []PolicyCondition `json:"conditions"`
	Complete         bool              `json:"complete"`
	Incomplete       []PolicyGap       `json:"incomplete"`
}

// PolicyMember is one action, resource or principal. Class is all, pattern, exact, reference, expression or, for
// an action not in the service:Name form, withheld. Pattern is set for an action pattern only.
type PolicyMember struct {
	Class   string `json:"class"`
	Type    string `json:"type,omitempty"`
	Pattern string `json:"pattern,omitempty"`
}

// PolicyCondition is one condition operator and its keys. Operator is empty when it is not an IAM operator. No
// condition value is read out.
type PolicyCondition struct {
	Operator string               `json:"operator,omitempty"`
	Keys     []PolicyConditionKey `json:"keys"`
}

// PolicyConditionKey is one condition key: named, when it has the service:Name form, or withheld. Cut says that
// what followed a slash was removed.
type PolicyConditionKey struct {
	Class string `json:"class"`
	Key   string `json:"key,omitempty"`
	Cut   bool   `json:"cut,omitempty"`
}

// PolicyGap is something not read: the member, why, and the intrinsic function that computes it.
type PolicyGap struct {
	Member    string `json:"member"`
	Reason    string `json:"reason"`
	Intrinsic string `json:"intrinsic,omitempty"`
	Span      Span   `json:"span"`
}

// ReadPolicyStatements reads the IAM policy statements of a JSON policy document, a CloudFormation or SAM
// template, or a Terraform or OpenTofu file (.tf, .tofu). A policy is known by its shape, a Statement whose members have an Effect, so one computed as a whole
// is not found. In Terraform it reads the aws_iam_policy_document data source, a jsonencode object and a heredoc
// of plain JSON, one file at a time. Any other input returns a *NoReaderError. The path, size, deadline, busy and
// context rules are ReadFile's. No option makes it return a value.
func ReadPolicyStatements(ctx context.Context, filePath string, src []byte, opts ...Option) (*PolicySet, error) {
	c, err := newConfig(opts)
	if err != nil {
		return nil, err
	}
	if filePath == "" {
		return nil, errors.New("iac: path is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if abandoned.Saturated(runtime.GOMAXPROCS(0)) {
		return nil, ErrBusy
	}
	p := filepath.ToSlash(filePath)
	set, out, err := readlimit.Run(ctx, &abandoned, c.deadline, func() (*iacfacts.PolicySet, error) {
		return iacfacts.ReadPolicyFile(p, src)
	})
	switch out {
	case readlimit.DeadlineExceeded:
		return nil, ErrDeadline
	case readlimit.Canceled:
		return nil, err
	}
	var pe *readlimit.PanicError
	switch {
	case errors.As(err, &pe):
		return nil, errors.New("iac: the reader failed on this input") // the panic's text may hold source text
	case errors.Is(err, iacfacts.ErrNotPolicySource):
		return nil, &NoReaderError{Path: filePath}
	case err != nil:
		return nil, err
	}
	return convertPolicies(set), nil
}

func convertPolicies(in *iacfacts.PolicySet) *PolicySet {
	out := &PolicySet{Statements: []PolicyStatement{}, Unread: convertGaps(in.Unread),
		SyntaxErrors: in.SyntaxErrors, Complete: in.Complete}
	for _, s := range in.Statements {
		st := PolicyStatement{
			Span: Span(s.Span), Resource: s.Resource, Property: s.Property, Effect: s.Effect,
			ActionElement: s.ActionElement, Actions: convertMembers(s.Actions),
			ResourceElement: s.ResourceElement, Resources: convertMembers(s.Resources),
			PrincipalElement: s.PrincipalElement, Principals: convertMembers(s.Principals),
			Conditions: []PolicyCondition{}, Complete: s.Complete, Incomplete: convertGaps(s.Incomplete),
		}
		for _, c := range s.Conditions {
			keys := []PolicyConditionKey{}
			for _, k := range c.Keys {
				keys = append(keys, PolicyConditionKey(k))
			}
			st.Conditions = append(st.Conditions, PolicyCondition{Operator: c.Operator, Keys: keys})
		}
		out.Statements = append(out.Statements, st)
	}
	return out
}

func convertMembers(in []iacfacts.PolicyMember) []PolicyMember {
	out := []PolicyMember{}
	for _, m := range in {
		out = append(out, PolicyMember(m))
	}
	return out
}

func convertGaps(in []iacfacts.PolicyGap) []PolicyGap {
	out := []PolicyGap{}
	for _, g := range in {
		out = append(out, PolicyGap{Member: g.Member, Reason: g.Reason, Intrinsic: g.Intrinsic, Span: Span(g.Span)})
	}
	return out
}
