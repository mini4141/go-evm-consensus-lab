provider "azurerm" {
  features {
    resource_group {
      prevent_deletion_if_contains_resources = false
    }
  }
  subscription_id = var.subscription_id
}

provider "azapi" {
  subscription_id = var.subscription_id
}

locals {
  name   = "go-evm-consensus-lab"
  suffix = substr(md5("${var.subscription_id}-${local.name}"), 0, 6)
  tags = {
    Project   = local.name
    Ephemeral = "true"
    ManagedBy = "terraform"
    Owner     = "alvieirvansyah"
  }
  nodes = { for i in range(1, var.node_count + 1) : "node${i}" => i }
  # libp2p: each node's TCP port 4001 is exposed inside the environment on 4000+i (TCP exposed ports are unique per environment).
  peers = { for name, i in local.nodes : name => join(",", [for other, j in local.nodes : "${j}@${other}:${4000 + j}" if j != i]) }
}

resource "azurerm_resource_group" "rg" {
  name     = "rg-${local.name}"
  location = var.location
  tags     = local.tags
}

resource "azurerm_log_analytics_workspace" "law" {
  name                = "law-evmlab-${local.suffix}"
  resource_group_name = azurerm_resource_group.rg.name
  location            = azurerm_resource_group.rg.location
  sku                 = "PerGB2018"
  retention_in_days   = 30 # the minimum for PerGB2018; the workspace is deleted with the group
  daily_quota_gb      = 1
  tags                = local.tags
}

resource "azurerm_container_registry" "acr" {
  name                = "acrevmlab${local.suffix}"
  resource_group_name = azurerm_resource_group.rg.name
  location            = azurerm_resource_group.rg.location
  sku                 = "Basic"
  admin_enabled       = true
  tags                = local.tags
}

resource "azurerm_storage_account" "snapshots" {
  name                            = "stevmlab${local.suffix}"
  resource_group_name             = azurerm_resource_group.rg.name
  location                        = azurerm_resource_group.rg.location
  account_tier                    = "Standard"
  account_replication_type        = "LRS"
  min_tls_version                 = "TLS1_2"
  allow_nested_items_to_be_public = false
  tags                            = local.tags
}

resource "azurerm_storage_container" "snapshots" {
  name                  = "snapshots"
  storage_account_id    = azurerm_storage_account.snapshots.id
  container_access_type = "private"
}

# TCP ingress (libp2p) needs a VNet-integrated environment. No NAT gateway: default outbound access only.
resource "azurerm_virtual_network" "vnet" {
  name                = "vnet-evmlab"
  resource_group_name = azurerm_resource_group.rg.name
  location            = azurerm_resource_group.rg.location
  address_space       = ["10.40.0.0/16"]
  tags                = local.tags
}

resource "azurerm_subnet" "aca" {
  name                 = "snet-aca"
  resource_group_name  = azurerm_resource_group.rg.name
  virtual_network_name = azurerm_virtual_network.vnet.name
  address_prefixes     = ["10.40.0.0/23"]
  delegation {
    name = "aca"
    service_delegation {
      name    = "Microsoft.App/environments"
      actions = ["Microsoft.Network/virtualNetworks/subnets/join/action"]
    }
  }
}

resource "azurerm_container_app_environment" "env" {
  name                       = "cae-evmlab"
  resource_group_name        = azurerm_resource_group.rg.name
  location                   = azurerm_resource_group.rg.location
  logs_destination           = "log-analytics"
  log_analytics_workspace_id = azurerm_log_analytics_workspace.law.id
  infrastructure_subnet_id   = azurerm_subnet.aca.id
  workload_profile {
    name                  = "Consumption"
    workload_profile_type = "Consumption"
  }
  tags = local.tags
  lifecycle {
    ignore_changes = [infrastructure_resource_group_name]
  }
}
