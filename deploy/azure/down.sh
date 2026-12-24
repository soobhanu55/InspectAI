#!/usr/bin/env bash
# Deletes the resource group, and with it the cluster, its disks and all data. Works even if the Terraform state is lost.
set -euo pipefail
cd "$(dirname "$0")"
az group delete --name "${NAME:-inspectai}"   # asks before it deletes
rm -f kubeconfig terraform.tfstate terraform.tfstate.backup
