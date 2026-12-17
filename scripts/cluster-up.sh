#!/usr/bin/env bash
# Creates the local Kind cluster "aether", installs Argo CD, points it at the GitOps repo and
# gives Aether a read-only identity. Safe to run again. Free: everything runs in Docker.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -f .env ] && { set -a; source .env; set +a; }
: "${GITOPS_REPO:?Set GITOPS_REPO=owner/name in .env}"

ARGOCD_CHART_VERSION=10.20.12   # Argo CD v3.6.6
# Another cluster (e.g. EKS from S6): KUBE_CONTEXT=aether-eks ./scripts/cluster-up.sh
CTX=${KUBE_CONTEXT:-kind-aether}
REPO_URL="https://github.com/${GITOPS_REPO}.git"

if [ "$CTX" != kind-aether ]; then
  kubectl --context "$CTX" get --raw /readyz >/dev/null || { echo "Can't reach cluster context $CTX" >&2; exit 1; }
elif ! kind get clusters 2>/dev/null | grep -qx aether; then
  kind create cluster --config infrastructure/kubernetes/kind.yaml --wait 120s
fi

echo "==> Installing Argo CD (chart ${ARGOCD_CHART_VERSION})"
helm upgrade --install argocd argo-cd --kube-context "$CTX" \
  --repo https://argoproj.github.io/argo-helm --version "$ARGOCD_CHART_VERSION" \
  --namespace argocd --create-namespace \
  -f infrastructure/argocd/values.yaml --wait --timeout 10m

echo "==> Pointing Argo CD at ${REPO_URL}"
for f in project applicationset; do
  sed "s|__GITOPS_REPO_URL__|${REPO_URL}|g" "infrastructure/argocd/${f}.yaml" | kubectl --context "$CTX" apply -f -
done

echo "==> Creating Aether's read-only service account"
kubectl --context "$CTX" apply -f infrastructure/kubernetes/aether-reader.yaml
token=""
for _ in $(seq 1 30); do
  token=$(kubectl --context "$CTX" -n aether-system get secret aether-reader-token -o jsonpath='{.data.token}' 2>/dev/null || true)
  [ -n "$token" ] && break
  sleep 1
done
[ -n "$token" ] || { echo "token was not created" >&2; exit 1; }

umask 077
mkdir -p .aether/k8s
echo "$token" | base64 -d > .aether/k8s/token
kubectl --context "$CTX" -n aether-system get secret aether-reader-token -o jsonpath='{.data.ca\.crt}' | base64 -d > .aether/k8s/ca.crt

echo
echo "Cluster ready. Aether's read-only credentials are in .aether/k8s/ (git-ignored)."
[ "$CTX" != kind-aether ] && echo "Set K8S_API_URL=$(kubectl config view --minify --context "$CTX" -o jsonpath='{.clusters[0].cluster.server}') in .env."
echo "Restart the API so it picks them up:  docker compose --profile app up -d --force-recreate api"
echo "Argo CD UI:  make argocd-ui"
