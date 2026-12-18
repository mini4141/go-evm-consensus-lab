variable "subscription_id" {
  type        = string
  description = "Subscription from `az account show`, passed by scripts/deploy.sh."
}

variable "location" {
  type    = string
  default = "southeastasia"
}

variable "deploy_apps" {
  type        = bool
  default     = false
  description = "Stage 1 (false) creates the platform; stage 2 (true) adds the apps once images are in ACR."
}

variable "image_tag" {
  type    = string
  default = "v1"
}

variable "genesis_alloc" {
  type        = string
  default     = ""
  description = "Funded test address(es) of the private chain."
}

variable "node_count" {
  type    = number
  default = 5
}
