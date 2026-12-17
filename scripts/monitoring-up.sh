#!/usr/bin/env bash
# Installs Prometheus and Grafana (kube-prometheus-stack) into the local Kind cluster, adds
# Aether's Grafana dashboard and lets Aether query Prometheus (read-only). Safe to run again.
# Free: runs in Docker. Needs about 1 GB more memory for Docker.
set -euo pipefail
cd "$(dirname "$0")/.."

KPS_CHART_VERSION=96.5.0   # kube-prometheus-stack (Prometheus operator v0.95.2)
CTX=${KUBE_CONTEXT:-kind-aether} # or another cluster, e.g. KUBE_CONTEXT=aether-eks

kubectl --context "$CTX" get --raw /readyz >/dev/null 2>&1 || { echo "Can't reach cluster context $CTX: run make cluster-up first" >&2; exit 1; }

kubectl --context "$CTX" create namespace monitoring --dry-run=client -o yaml | kubectl --context "$CTX" apply -f -

# Grafana's admin password: random, created once, kept only in the cluster.
if ! kubectl --context "$CTX" -n monitoring get secret grafana-admin >/dev/null 2>&1; then
  kubectl --context "$CTX" -n monitoring create secret generic grafana-admin \
    --from-literal=admin-user=admin \
    --from-literal=admin-password="$(openssl rand -base64 18)" >/dev/null
fi

echo "==> Installing kube-prometheus-stack (chart ${KPS_CHART_VERSION})"
helm upgrade --install kps kube-prometheus-stack --kube-context "$CTX" \
  --repo https://prometheus-community.github.io/helm-charts --version "$KPS_CHART_VERSION" \
  --namespace monitoring -f infrastructure/monitoring/values.yaml --wait --timeout 10m

echo "==> Adding Aether's dashboard and metrics access"
kubectl --context "$CTX" apply -f infrastructure/monitoring/dashboard.yaml
kubectl --context "$CTX" apply -f infrastructure/monitoring/aether-metrics-reader.yaml

echo
echo "Monitoring ready. Grafana:  make grafana-ui"
