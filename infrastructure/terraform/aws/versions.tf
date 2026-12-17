terraform {
  required_version = ">= 1.10"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75"
    }
  }

  # State stays on your machine (terraform.tfstate, git-ignored): one owner, one laptop.
  # For a team, move it to S3 with locking:
  #   backend "s3" { bucket = "<bucket>" key = "aether/terraform.tfstate" region = "us-east-1" use_lockfile = true }
}

provider "aws" {
  region = var.region

  # Every resource gets these tags, so the AWS bill and console show what Aether created.
  default_tags {
    tags = {
      Project   = "aether"
      ManagedBy = "terraform"
    }
  }
}
