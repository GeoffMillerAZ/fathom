package iacfacts

import "testing"

func TestPolicyReferenceInTypedAttributeIsUnread(t *testing.T) {
	unread := func(set *PolicySet, want int) bool {
		if set.Complete != (want == 0) || len(set.Unread) != want {
			return false
		}
		for _, g := range set.Unread {
			if g.Member != "document" || g.Reason != "reference" {
				return false
			}
		}
		return true
	}
	for typ, c := range map[string]struct {
		attr string
		want int
	}{
		"aws_ssoadmin_permission_set_inline_policy":         {"inline_policy", 1},
		"aws_cloudwatch_log_resource_policy":                {"policy_document", 1},
		"aws_xray_resource_policy":                          {"policy_document", 1},
		"aws_organizations_policy":                          {"content", 1},
		"aws_organizations_resource_policy":                 {"content", 1},
		"aws_networkmanager_core_network_policy_attachment": {"policy_document", 0},
		"aws_cloudwatch_log_data_protection_policy":         {"policy_document", 0},
		"aws_s3_object":                                     {"content", 0},
		"aws_thing":                                         {"inline_policy", 0},
	} {
		src := `resource "` + typ + `" "p" { ` + c.attr + ` = var.doc }`
		if set := readTF(t, "main.tf", src); !unread(set, c.want) {
			t.Errorf("%s: %+v", src, set)
		}
	}
	for typ, prop := range map[string]string{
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
		"AWS::S3::MultiRegionAccessPointPolicy":      "Policy",
		"AWS::S3Outposts::AccessPoint":               "Policy",
		"AWS::S3Express::AccessPoint":                "Policy",
		"AWS::Lex::ResourcePolicy":                   "Policy",
		"AWS::SSM::ResourcePolicy":                   "Policy",
		"AWS::S3Tables::TableBucketPolicy":           "ResourcePolicy",
		"AWS::S3Tables::TablePolicy":                 "ResourcePolicy",
		"AWS::Backup::LogicallyAirGappedBackupVault": "AccessPolicy",
		"AWS::Redshift::Cluster":                     "NamespaceResourcePolicy",
	} {
		src := "AWSTemplateFormatVersion: \"2010-09-09\"\nResources:\n  R:\n    Type: " + typ + "\n    Properties:\n      " + prop + ": !Ref P\n"
		if set := readTF(t, "t.yaml", src); !unread(set, 1) {
			t.Errorf("%s %s: %+v", typ, prop, set)
		}
	}
	other := "AWSTemplateFormatVersion: \"2010-09-09\"\nResources:\n  R:\n    Type: AWS::Other::Thing\n    Properties: {Policy: !Ref P, Content: !Ref P}\n"
	if set := readTF(t, "t.yaml", other); !unread(set, 0) {
		t.Errorf("other type: %+v", set)
	}
}
