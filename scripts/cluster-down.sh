#!/usr/bin/env bash
# Deletes the local Kind cluster and Aether's copy of its read-only credentials.
set -euo pipefail
cd "$(dirname "$0")/.."
kind delete cluster --name aether
rm -f .aether/k8s/token .aether/k8s/ca.crt
