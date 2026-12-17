#!/usr/bin/env bash
# Copies the generic Helm chart into the GitOps repository (charts/app). Aether then adds one
# apps/<namespace>/values.yaml per project when it deploys. Run again after changing the chart.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -f .env ] && { set -a; source .env; set +a; }
: "${GITOPS_REPO:?Set GITOPS_REPO=owner/name in .env}"
branch="${GITOPS_BRANCH:-main}"

work=$(mktemp -d)
[ -d "$work" ] || exit 1
trap 'rm -r -f -- "$work"' EXIT
git clone -q --branch "$branch" "https://github.com/${GITOPS_REPO}.git" "$work/repo"
repo="$work/repo"

mkdir -p "$repo/charts/app" "$repo/apps"
# Replace the chart with this repository's copy (git tracks removed files through `add -A`).
git -C "$repo" rm -r -q --ignore-unmatch charts/app
mkdir -p "$repo/charts/app"
cp -R infrastructure/helm/app/. "$repo/charts/app/"
[ -n "$(ls -A "$repo/apps")" ] || touch "$repo/apps/.gitkeep"
cat > "$repo/README.md" <<'MD'
# GitOps repository for Aether

Argo CD makes the Kubernetes cluster match this repository.

- `charts/app/`: the Helm chart every app uses (one Deployment and one Service).
- `apps/<namespace>/values.yaml`: one folder per Aether project. **Aether writes these**: every
  deploy or rollback is a commit that changes `image.tag`. The Git history is the deployment
  history.

Nothing secret belongs here: the values are image names, ports and resource sizes.
MD

git -C "$repo" add -A
if git -C "$repo" diff --cached --quiet; then
  echo "GitOps repo already up to date."
else
  git -C "$repo" commit -q -m "Add the Aether app chart"
  git -C "$repo" push -q origin "$branch"
  echo "Pushed charts/app to ${GITOPS_REPO}."
fi
