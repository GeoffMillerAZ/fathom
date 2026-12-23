data "aws_iam_policy_document" "access" {
  statement {
    sid       = "Read"
    actions   = ["s3:GetObject", "s3:List*"]
    resources = [aws_s3_bucket.logs.arn, "arn:aws:s3:::fixture/&{aws:username}/*", "arn:aws:s3:::fixture"]

    principals {
      type        = "AWS"
      identifiers = [var.role_arn]
    }

    condition {
      test     = "StringEquals"
      variable = "aws:PrincipalTag/team"
      values   = ["a"]
    }
    condition {
      test     = "StringEquals"
      variable = "idp.example.com:sub"
      values   = ["b"]
    }
  }

  statement {
    effect        = "Deny"
    not_actions   = ["iam:*"]
    not_resources = ["*"]
    not_principals {
      type        = "*"
      identifiers = ["*"]
    }
  }
}

data "aws_iam_policy_document" "open" {
  statement {
    actions   = ["sqs:SendMessage"]
    resources = var.queue_arns
  }
}

data "aws_iam_policy_document" "repeats" {
  statement {
    actions   = ["s3:GetObject", "s3:GetObject", "bare", "bare"]
    resources = ["arn:aws:s3:::a", "arn:aws:s3:::a", "arn:aws:s3:::b", aws_s3_bucket.a.arn, aws_s3_bucket.b.arn]
    principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::111122223333:root", "arn:aws:iam::111122223333:root"]
    }
    principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::111122223333:root", var.role_arn]
    }
  }
}
