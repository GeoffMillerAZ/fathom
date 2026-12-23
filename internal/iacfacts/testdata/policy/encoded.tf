resource "aws_iam_role_policy" "writer" {
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect    = "Allow"
        Action    = ["dynamodb:PutItem", "*"]
        Resource  = [aws_dynamodb_table.t.arn, "arn:aws:dynamodb:*:*:table/x"]
        Condition = { Bool = { "aws:SecureTransport" = "true" } }
      },
      { Effect = "Deny", NotAction = "s3:*", NotResource = aws_s3_bucket.b.arn },
    ]
  })
}

resource "aws_iam_role" "r" {
  assume_role_policy = jsonencode({
    Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "lambda.amazonaws.com", AWS = var.account_arn } }]
  })
}

resource "aws_sqs_queue_policy" "q" {
  policy = jsonencode({
    Statement = [{ Effect = "Allow", Action = "sqs:SendMessage", Resource = "${aws_sqs_queue.q.arn}/x" }]
  })
}

resource "aws_iam_policy" "repeats" {
  policy = jsonencode({
    Statement = [{ Effect = "Allow", Action = ["s3:GetObject", "s3:GetObject"], Resource = ["arn:aws:s3:::a", "arn:aws:s3:::a", aws_s3_bucket.a.arn, aws_s3_bucket.a.arn] }]
  })
}

resource "aws_iam_policy" "spliced" {
  policy = <<DOC
{"Statement": ${jsonencode(local.statements)}}
DOC
}
