# terraform test: plans against a mocked Azure, so it needs no account and costs nothing.
mock_provider "azurerm" {}

variables { admin_cidr = "203.0.113.7/32" }

run "cheap_and_closed_by_default" {
  command = plan

  assert {
    condition     = azurerm_kubernetes_cluster.this.sku_tier == "Free" && azurerm_kubernetes_cluster.this.default_node_pool[0].node_count == 1
    error_message = "The cluster must use the free control plane and a single node."
  }
  assert {
    condition     = azurerm_kubernetes_cluster.this.api_server_access_profile[0].authorized_ip_ranges == toset(["203.0.113.7/32"])
    error_message = "The cluster API must be reachable from the admin range only."
  }
  assert {
    condition     = azurerm_kubernetes_cluster.this.network_profile[0].network_policy == "cilium"
    error_message = "NetworkPolicies must be enforced."
  }
}

run "refuses_an_open_cluster_api" {
  command = plan
  variables { admin_cidr = "0.0.0.0/0" }
  expect_failures = [var.admin_cidr]
}
