package iacfacts

import (
	"encoding/json"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// ReadTerraformJSONFile reads one Terraform or OpenTofu JSON-syntax file (.tf.json, .tofu.json). The JSON syntax is
// not read: the file declares blocks this read does not see, so the result holds no resource and lists the file as
// unread. A file that is not JSON also counts one syntax error, as ReadTerraformModule does. A file past
// MaxFileBytes is refused with ErrLimit.
func ReadTerraformJSONFile(filePath string, src []byte, opts ...Option) (*ResourceSet, error) {
	if err := checkSize(filePath, len(src)); err != nil {
		return nil, err
	}
	set := &ResourceSet{Tool: ToolTerraform}
	if !json.Valid(src) {
		set.SyntaxErrors = 1
	}
	set.Evidence = BuildReadEvidence([]ReadObservation{{Path: filePath, Read: true, Complete: false, Unknowns: []UnknownReason{{Code: UnknownUnsupportedForm, Span: Span{File: filePath}, DecidableBy: []DecidableBy{DecidePlan}}}}})
	return set, nil
}

var (
	cfnVersionKey = regexp.MustCompile(`"?AWSTemplateFormatVersion"?[ \t]*:`)
	cfnResources  = regexp.MustCompile(`"?Resources"?[ \t]*:`)
	cfnTypeValue  = regexp.MustCompile(`"?Type"?[ \t]*:[ \t]*['"]?(AWS|Custom|Alexa)::`)
)

// LooksLikeCloudFormation reports whether src reads as a CloudFormation or SAM template: it names the template
// format version, or it has a Resources key and a resource Type in an AWS::, Custom:: or Alexa:: namespace. It is a
// routing sniff over the bytes, not a parse, so a file that passes it can still read with syntax errors.
func LooksLikeCloudFormation(src []byte) bool {
	if cfnVersionKey.Match(src) {
		return true
	}
	return cfnResources.Match(src) && cfnTypeValue.Match(src)
}

func cloudFormationRoot(root *yaml.Node) bool {
	version, _ := kubeField(root, "AWSTemplateFormatVersion")
	if version != nil && version.Kind == yaml.ScalarNode && version.Value == "2010-09-09" {
		return true
	}
	resources, _ := kubeField(root, "Resources")
	if !plainKubeMapping(resources) {
		return false
	}
	for i := 1; i < len(resources.Content); i += 2 {
		kind := kubeScalar(resources.Content[i], "Type")
		if cloudFormationType(kind) {
			return true
		}
	}
	return false
}

func cloudFormationType(kind string) bool {
	return strings.HasPrefix(kind, "AWS::") || strings.HasPrefix(kind, "Custom::") || strings.HasPrefix(kind, "Alexa::")
}
