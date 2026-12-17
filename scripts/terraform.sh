#!/usr/bin/env bash
# Runs Terraform or tflint from pinned Docker images, so nothing needs installing.
#   scripts/terraform.sh <terraform args>     e.g. scripts/terraform.sh validate
#   scripts/terraform.sh lint                 tflint with the AWS rules
# AWS credentials are passed in only if they are set in your shell (needed for plan/apply).
set -euo pipefail
cd "$(dirname "$0")/../infrastructure/terraform/aws"

TERRAFORM_IMAGE=hashicorp/terraform:1.17.3
TFLINT_IMAGE=ghcr.io/terraform-linters/tflint:v0.66.0

aws_env=()
for v in AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_PROFILE AWS_REGION; do
  [ -n "${!v:-}" ] && aws_env+=(-e "$v")
done
aws_dir=()
[ -d "$HOME/.aws" ] && aws_dir=(-v "$HOME/.aws:/root/.aws:ro")

if [ "${1:-}" = lint ]; then
  # Plugins are kept in .tflint.d/ (git-ignored) so the second container finds them.
  lint=(docker run --rm -v "$PWD:/data" -w /data -e TFLINT_PLUGIN_DIR=/data/.tflint.d "$TFLINT_IMAGE")
  "${lint[@]}" --init >/dev/null
  exec "${lint[@]}" --format compact --recursive
fi
exec docker run --rm -i -v "$PWD:/w" -w /w -e TF_IN_AUTOMATION=1 \
  ${aws_env[@]+"${aws_env[@]}"} ${aws_dir[@]+"${aws_dir[@]}"} "$TERRAFORM_IMAGE" "$@"
