package plan

buckets[r] {
	r := input.resource_changes[_]
	r.type == "aws_s3_bucket"
}

networks[name] {
	some i
	input.resource_changes[i].type == ["aws_vpc", "aws_subnet"][_]
	name := input.resource_changes[i].address
}

assigned {
	wanted := "aws_iam_role"
	input.resource_changes[_].type == wanted
}
