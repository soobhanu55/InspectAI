#!/usr/bin/env bash
# Creates a one-node AKS cluster, installs the chart and runs its pipeline test. Made for Azure Cloud Shell, where
# every tool is already installed and signed in. The node uses student credit until you run down.sh.
#   ./up.sh                          LOCATION=polandcentral ./up.sh   if the default region is not allowed
set -euo pipefail
cd "$(dirname "$0")"
images=${IMAGES:-ghcr.io/soobhanu55}
tag=${TAG:-latest}

offer=$(az rest --method get --url "https://management.azure.com/subscriptions/$(az account show --query id -o tsv)?api-version=2022-12-01" --query "subscriptionPolicies.spendingLimit" -o tsv)
if [ "$offer" != "On" ] && [ "${ALLOW_BILLING:-no}" != "yes" ]; then
  echo "This subscription has no spending limit, so it could cost real money. Stopping."
  echo "Switch to your Azure for Students subscription, or set ALLOW_BILLING=yes if you accept the cost."
  exit 1
fi

ARM_SUBSCRIPTION_ID=$(az account show --query id -o tsv)
ip=$(curl -fsS https://api.ipify.org)
export ARM_SUBSCRIPTION_ID TF_VAR_admin_cidr="$ip/32" TF_VAR_location="${LOCATION:-swedencentral}"
az provider register --namespace Microsoft.ContainerService --wait

terraform init -input=false
terraform apply   # shows the plan and asks before it creates anything
name=$(terraform output -raw name)

export KUBECONFIG="$PWD/kubeconfig"
az aks get-credentials --resource-group "$name" --name "$name" --file "$KUBECONFIG" --overwrite-existing
kubectl create namespace inspectai --dry-run=client -o yaml | kubectl apply -f -
kubectl -n inspectai get secret timescaledb-credentials >/dev/null 2>&1 ||
  kubectl -n inspectai create secret generic timescaledb-credentials --from-literal=password="$(openssl rand -hex 16)"
helm upgrade --install inspectai ../helm/inspectai -n inspectai \
  --set image.repository="$images/inspectai" --set image.tag="$tag" --set bridge.implementation=go \
  --set bridge.goImage.repository="$images/inspectai-bridge" --set bridge.goImage.tag="$tag" --wait --timeout 20m
helm test inspectai -n inspectai --logs
echo "Running. Take your screenshots, then run ./down.sh to stop using credit."
