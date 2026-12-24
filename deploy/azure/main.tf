terraform {
  required_version = ">= 1.11"
  required_providers {
    azurerm = { source = "hashicorp/azurerm", version = "~> 4.0" }
  }
}

provider "azurerm" {
  features {}
  resource_provider_registrations = "none" # up.sh registers the one provider this needs
}

resource "azurerm_resource_group" "this" {
  name     = var.name
  location = var.location
}

resource "azurerm_kubernetes_cluster" "this" {
  name                      = var.name
  resource_group_name       = azurerm_resource_group.this.name
  location                  = azurerm_resource_group.this.location
  dns_prefix                = var.name
  sku_tier                  = "Free" # the control plane costs nothing, only the node does
  automatic_upgrade_channel = "patch"

  default_node_pool {
    name            = "main"
    vm_size         = var.vm_size
    node_count      = 1  # a student subscription allows about 4 vCPUs per region
    os_disk_size_gb = 64 # the application image carries PyTorch and the models
    upgrade_settings { max_surge = "1" }
  }

  identity { type = "SystemAssigned" } # no stored passwords or keys

  network_profile {
    network_plugin      = "azure"
    network_plugin_mode = "overlay"
    network_policy      = "cilium" # enforces the chart's NetworkPolicies
    network_data_plane  = "cilium"
  }

  api_server_access_profile { authorized_ip_ranges = [var.admin_cidr] }
}
