# Plans the whole setup against a fake AWS provider: no credentials, no account, no cost.
# Run: scripts/terraform.sh test
mock_provider "aws" {
  mock_data "aws_availability_zones" {
    defaults = { names = ["us-east-1a", "us-east-1b", "us-east-1c"] }
  }
  mock_data "aws_partition" {
    defaults = { partition = "aws", dns_suffix = "amazonaws.com" }
  }
  mock_data "aws_caller_identity" {
    defaults = { account_id = "123456789012", arn = "arn:aws:iam::123456789012:user/test" }
  }
  mock_data "aws_iam_policy_document" {
    defaults = { json = "{\"Version\":\"2012-10-17\",\"Statement\":[]}" }
  }
  mock_data "aws_iam_session_context" {
    defaults = { issuer_arn = "arn:aws:iam::123456789012:user/test" }
  }
}
mock_provider "tls" {}
mock_provider "time" {}
mock_provider "cloudinit" {}
mock_provider "null" {}

variables {
  api_allowed_cidrs = ["203.0.113.7/32"]
  budget_email      = "owner@example.com"
}

run "small_private_cluster" {
  command = plan

  assert {
    condition     = module.eks.cluster_name == "aether"
    error_message = "cluster name"
  }
  assert {
    condition     = length(module.vpc.natgw_ids) <= 1
    error_message = "one NAT gateway at most (they cost money per hour)"
  }
  assert {
    condition     = keys(module.eks.eks_managed_node_groups) == ["default"]
    error_message = "one node group"
  }
  assert {
    condition     = aws_budgets_budget.monthly.limit_amount == "30" && length(aws_budgets_budget.monthly.notification) == 3
    error_message = "budget with three alerts"
  }
}

run "api_never_open_to_everyone" {
  command = plan
  variables {
    api_allowed_cidrs = ["0.0.0.0/0"]
  }
  expect_failures = [var.api_allowed_cidrs]
}

run "budget_needs_an_email" {
  command = plan
  variables {
    budget_email = "not-an-email"
  }
  expect_failures = [var.budget_email]
}
