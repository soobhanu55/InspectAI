#!/usr/bin/env bash
# Creates the cluster, pushes both images, installs the chart and runs its pipeline test. Costs money until down.sh.
#   ADMIN_CIDR=203.0.113.7/32 BUDGET_EMAIL=you@example.com ./up.sh
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd ../.. && pwd)
export TF_VAR_admin_cidr=${ADMIN_CIDR:?set ADMIN_CIDR to your own IP, for example 203.0.113.7/32}
export TF_VAR_budget_email=${BUDGET_EMAIL:?set BUDGET_EMAIL}

terraform init -input=false
terraform apply   # shows the plan and asks before it creates anything

region=$(terraform output -raw region)
cluster=$(terraform output -raw cluster)
app=$(terraform output -raw app_repository)
bridge=$(terraform output -raw bridge_repository)
tag=$(git -C "$root" rev-parse --short HEAD)-$(date +%s)

aws ecr get-login-password --region "$region" | docker login --username AWS --password-stdin "${app%%/*}"
docker build --platform linux/amd64 -t "$app:$tag" "$root"
docker build --platform linux/amd64 -t "$bridge:$tag" "$root/bridge-go"
docker push "$app:$tag"
docker push "$bridge:$tag"

export KUBECONFIG="$PWD/kubeconfig"   # its own file, so your default kubectl context stays as it is
aws eks update-kubeconfig --region "$region" --name "$cluster"
kubectl create namespace inspectai --dry-run=client -o yaml | kubectl apply -f -
kubectl -n inspectai get secret timescaledb-credentials >/dev/null 2>&1 ||
  kubectl -n inspectai create secret generic timescaledb-credentials --from-literal=password="$(openssl rand -hex 16)"
helm upgrade --install inspectai "$root/deploy/helm/inspectai" -n inspectai -f values-aws.yaml \
  --set image.repository="$app" --set image.tag="$tag" \
  --set bridge.goImage.repository="$bridge" --set bridge.goImage.tag="$tag" --wait --timeout 15m
helm test inspectai -n inspectai --logs
echo "Running. Remove everything with ./down.sh when you are done: the cluster is billed by the hour."
