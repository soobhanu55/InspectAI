terraform {
  required_version = ">= 1.11"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 6.0" }
  }
  # State is local by default. For more than one person, add an S3 backend with use_lockfile = true.
}

provider "aws" {
  region = var.region
  default_tags { tags = { project = var.name, managed-by = "terraform" } }
}
