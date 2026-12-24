variable "admin_cidr" {
  description = "Your own IP range, for example 203.0.113.7/32. Only this range can reach the cluster's API."
  type        = string
  validation {
    condition     = can(cidrhost(var.admin_cidr, 0)) && !endswith(var.admin_cidr, "/0")
    error_message = "Give a CIDR such as 203.0.113.7/32. Opening the cluster API to the whole internet is not allowed here."
  }
}

variable "location" {
  description = "Student subscriptions may only use a few regions, listed in the portal under Policy > Assignments. If Azure answers RequestDisallowedByAzure, pick one of those."
  type        = string
  default     = "denmarkeast"
}

variable "name" {
  type    = string
  default = "inspectai"
}

variable "vm_size" {
  description = "The API and the worker each load PyTorch, so 8 GiB of memory is the practical minimum."
  type        = string
  default     = "Standard_B2s_v2" # 2 vCPU, 8 GiB
}
