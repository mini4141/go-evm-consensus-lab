output "resource_group" { value = azurerm_resource_group.rg.name }
output "acr_login_server" { value = azurerm_container_registry.acr.login_server }
output "acr_name" { value = azurerm_container_registry.acr.name }
output "storage_account" { value = azurerm_storage_account.snapshots.name }
output "environment" { value = azurerm_container_app_environment.env.name }
output "log_analytics_workspace" { value = azurerm_log_analytics_workspace.law.name }
output "rpc_url" { value = var.deploy_apps ? "https://${azurerm_container_app.rpc[0].ingress[0].fqdn}" : "" }
output "grafana_url" { value = var.deploy_apps ? "https://${azurerm_container_app.grafana[0].ingress[0].fqdn}" : "" }
