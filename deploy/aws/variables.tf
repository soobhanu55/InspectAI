variable "admin_cidr" {
  description = "Your own IP range, for example 203.0.113.7/32. Only this range can reach the cluster's API."
  type        = string
  validation {
    condition     = can(cidrhost(var.admin_cidr, 0)) && !endswith(var.admin_cidr, "/0")
    error_message = "Give a CIDR such as 203.0.113.7/32. Opening the cluster API to the whole internet is not allowed here."
  }
}

variable "budget_email" {
  description = "AWS mails this address at 50% and 100% of budget_usd."
  type        = string
}

variable "budget_usd" {
  type    = number
  default = 20
}

variable "region" {
  type    = string
  default = "eu-central-1"
}

variable "name" {
  type    = string
  default = "inspectai"
}

variable "kubernetes_version" {
  description = "Keep this inside EKS standard support: extended support costs several times more per hour."
  type        = string
  default     = "1.36"
}

variable "instance_types" {
  description = "The API and the worker each load PyTorch, so 8 GiB of memory is the practical minimum."
  type        = list(string)
  default     = ["t3.large", "t3a.large", "m5.large", "m6i.large"]
}

variable "capacity_type" {
  description = "SPOT is cheaper but AWS can take the node back at two minutes' notice."
  type        = string
  default     = "SPOT"
}
