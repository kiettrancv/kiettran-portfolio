#!/usr/bin/env bash
set -euo pipefail
default_root=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
source "$default_root/scripts/ops.sh"
[[ $# == 0 ]] || die "usage: backup.sh (optional PORTFOLIO_DEPLOY_DIR environment variable)"
initialize
initialize_storage
export PORTFOLIO_IMAGE
PORTFOLIO_IMAGE=$(image_reference)
[[ -f "$root/data/portfolio.db" ]] || die "There is no application database to back up."
if [[ -n "$(compose ps --status running -q portfolio)" ]]; then
    trap 'status=$?; compose up -d --no-build --wait portfolio || status=1; exit "$status"' EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
    compose stop portfolio
fi
backup_capture "$PORTFOLIO_IMAGE"
rotate_backups
