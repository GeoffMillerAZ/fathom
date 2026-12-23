terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}

module "net" {
  source  = "example/net/aws?ref=v1"
  version = "1.0.0"
}
