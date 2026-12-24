# terraform test: plans against a mocked AWS, so it needs no account and costs nothing.
mock_provider "aws" {
  mock_data "aws_availability_zones" {
    defaults = { names = ["eu-central-1a", "eu-central-1b", "eu-central-1c"] }
  }
}

variables {
  admin_cidr   = "203.0.113.7/32"
  budget_email = "alerts@example.com"
}

run "safe_and_cheap_defaults" {
  command = plan

  assert {
    condition     = aws_eks_cluster.this.vpc_config[0].public_access_cidrs == toset(["203.0.113.7/32"])
    error_message = "The cluster API must be reachable from the admin range only."
  }
  assert {
    condition     = aws_eks_cluster.this.upgrade_policy[0].support_type == "STANDARD"
    error_message = "The cluster must not slide into extended support."
  }
  assert {
    condition     = aws_eks_node_group.this.scaling_config[0].max_size <= 2 && aws_eks_node_group.this.capacity_type == "SPOT"
    error_message = "The node group must stay small and use spot capacity."
  }
  assert {
    condition     = jsondecode(aws_eks_addon.before_nodes["vpc-cni"].configuration_values).enableNetworkPolicy == "true"
    error_message = "NetworkPolicies must be enforced."
  }
  assert {
    condition     = length(aws_budgets_budget.this.notification) == 2
    error_message = "The cost alarm must exist."
  }
}

run "refuses_an_open_cluster_api" {
  command = plan
  variables { admin_cidr = "0.0.0.0/0" }
  expect_failures = [var.admin_cidr]
}
