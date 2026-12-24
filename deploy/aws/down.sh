#!/usr/bin/env bash
# Deletes everything up.sh created, including the data. The volumes go first: Kubernetes created them, so Terraform
# does not know them, and they would stay behind and be billed.
set -euo pipefail
cd "$(dirname "$0")"
export TF_VAR_admin_cidr=${ADMIN_CIDR:-203.0.113.7/32} TF_VAR_budget_email=${BUDGET_EMAIL:-unused@example.com}
export KUBECONFIG="$PWD/kubeconfig"
if [ -f kubeconfig ]; then
  helm uninstall inspectai -n inspectai --ignore-not-found --wait
  kubectl delete namespace inspectai --ignore-not-found --timeout=5m
  for _ in $(seq 60); do
    [ -z "$(kubectl get pv -o name)" ] && break
    sleep 5
  done
  left=$(kubectl get pv -o name)
  [ -z "$left" ] || { echo "Volumes still exist, not destroying the cluster yet: $left"; exit 1; }
fi
terraform destroy
rm -f kubeconfig
