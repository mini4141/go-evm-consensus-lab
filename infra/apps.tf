locals {
  registry = azurerm_container_registry.acr.login_server
  registry_cfg = [{
    server            = local.registry
    username          = azurerm_container_registry.acr.admin_username
    passwordSecretRef = "acr-password"
  }]
  registry_secret = [{ name = "acr-password", value = azurerm_container_registry.acr.admin_password }]
}

# Five validators. azapi because azurerm has no additionalPortMappings: HTTP ingress (internal, port 80 -> 8545)
# carries JSON-RPC and /metrics, and an internal TCP mapping carries libp2p.
resource "azapi_resource" "node" {
  for_each  = var.deploy_apps ? local.nodes : {}
  type      = "Microsoft.App/containerApps@2026-01-01"
  name      = each.key
  parent_id = azurerm_resource_group.rg.id
  location  = azurerm_resource_group.rg.location
  tags      = local.tags
  body = {
    properties = {
      environmentId       = azurerm_container_app_environment.env.id
      workloadProfileName = "Consumption"
      configuration = {
        activeRevisionsMode = "Single"
        secrets             = local.registry_secret
        registries          = local.registry_cfg
        ingress = {
          external      = false
          transport     = "http"
          targetPort    = 8545
          allowInsecure = true
          additionalPortMappings = [{
            external    = false
            targetPort  = 4001
            exposedPort = 4000 + each.value
          }]
        }
      }
      template = {
        containers = [{
          name      = "node"
          image     = "${local.registry}/evmlab/node:${var.image_tag}"
          resources = { cpu = 0.5, memory = "1Gi" }
          env = [
            { name = "NODE_ID", value = tostring(each.value) },
            { name = "NODE_COUNT", value = tostring(var.node_count) },
            { name = "CHAIN_ID", value = "424242" },
            { name = "PEERS", value = local.peers[each.key] },
            { name = "MDNS", value = "false" },
            { name = "GENESIS_ALLOC", value = var.genesis_alloc },
            { name = "BLOCK_INTERVAL", value = "1s" },
            { name = "PROPOSER_TIMEOUT", value = "3s" },
          ]
          probes = [{ type = "Liveness", httpGet = { path = "/healthz", port = 8545 }, periodSeconds = 10 }]
        }]
        scale = { minReplicas = 1, maxReplicas = 1 }
      }
    }
  }
}

resource "azurerm_container_app" "prometheus" {
  count                        = var.deploy_apps ? 1 : 0
  name                         = "prometheus"
  resource_group_name          = azurerm_resource_group.rg.name
  container_app_environment_id = azurerm_container_app_environment.env.id
  revision_mode                = "Single"
  workload_profile_name        = "Consumption"
  tags                         = local.tags
  secret {
    name  = "acr-password"
    value = azurerm_container_registry.acr.admin_password
  }
  registry {
    server               = local.registry
    username             = azurerm_container_registry.acr.admin_username
    password_secret_name = "acr-password"
  }
  ingress {
    external_enabled           = false
    target_port                = 9090
    allow_insecure_connections = true
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
  template {
    min_replicas = 1
    max_replicas = 1
    container {
      name   = "prometheus"
      image  = "${local.registry}/evmlab/prometheus:${var.image_tag}"
      cpu    = 0.25
      memory = "0.5Gi"
      env {
        name  = "PROM_CONFIG"
        value = "cloud"
      }
    }
  }
  depends_on = [azapi_resource.node]
}

resource "azurerm_container_app" "grafana" {
  count                        = var.deploy_apps ? 1 : 0
  name                         = "grafana"
  resource_group_name          = azurerm_resource_group.rg.name
  container_app_environment_id = azurerm_container_app_environment.env.id
  revision_mode                = "Single"
  workload_profile_name        = "Consumption"
  tags                         = local.tags
  secret {
    name  = "acr-password"
    value = azurerm_container_registry.acr.admin_password
  }
  registry {
    server               = local.registry
    username             = azurerm_container_registry.acr.admin_username
    password_secret_name = "acr-password"
  }
  ingress {
    external_enabled = true
    target_port      = 3000
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
  template {
    min_replicas = 1
    max_replicas = 1
    container {
      name   = "grafana"
      image  = "${local.registry}/evmlab/grafana:${var.image_tag}"
      cpu    = 0.25
      memory = "0.5Gi"
      env {
        name  = "PROMETHEUS_URL"
        value = "http://prometheus"
      }
    }
  }
}

# The one public JSON-RPC endpoint: Caddy in front of node1 (and /nodeN/ paths for the cross-node checks).
resource "azurerm_container_app" "rpc" {
  count                        = var.deploy_apps ? 1 : 0
  name                         = "rpc"
  resource_group_name          = azurerm_resource_group.rg.name
  container_app_environment_id = azurerm_container_app_environment.env.id
  revision_mode                = "Single"
  workload_profile_name        = "Consumption"
  tags                         = local.tags
  secret {
    name  = "acr-password"
    value = azurerm_container_registry.acr.admin_password
  }
  registry {
    server               = local.registry
    username             = azurerm_container_registry.acr.admin_username
    password_secret_name = "acr-password"
  }
  ingress {
    external_enabled = true
    target_port      = 8080
    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }
  template {
    min_replicas = 1
    max_replicas = 1
    container {
      name   = "caddy"
      image  = "${local.registry}/evmlab/rpc:${var.image_tag}"
      cpu    = 0.25
      memory = "0.5Gi"
    }
  }
  depends_on = [azapi_resource.node]
}
