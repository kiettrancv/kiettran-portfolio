#!/usr/bin/env bash
set -euo pipefail
default_root=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
source "$default_root/scripts/ops.sh"
[[ $# == 1 ]] || die "usage: deploy.sh IMAGE@sha256:DIGEST | --rollback"
initialize
candidate=$1
if [[ "$candidate" == --rollback ]]; then
    [[ -s "$root/.release/previous-image" ]] || die "No previous release is recorded."
    candidate=$(cat "$root/.release/previous-image")
    valid_release "$candidate" recorded || die "Invalid previous release reference."
else
    valid_release "$candidate" || die "Expected a kietcv Harbor image reference with a SHA-256 digest."
fi
initialize_storage
previous=""
if [[ -s "$root/.release/current-image" ]]; then
    previous=$(cat "$root/.release/current-image")
    valid_release "$previous" recorded || die "Invalid current release reference."
fi
export PORTFOLIO_IMAGE
PORTFOLIO_IMAGE=$candidate
compose pull portfolio
cli validate

recover_on_failure() {
    local status=$?
    ((status != 0)) || return 0
    printf 'Release failed. Recovering the previous compatible image.\n' >&2
    compose stop portfolio || :
    if [[ -n "$previous" ]]; then
        PORTFOLIO_IMAGE=$previous
        if ! (compose up -d --no-build --wait portfolio && smoke); then
            compose stop portfolio || :
            printf 'Previous image did not pass readiness. Follow the restore procedure.\n' >&2
        fi
    fi
    exit "$status"
}

trap recover_on_failure EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
compose stop portfolio
if [[ -f "$root/data/portfolio.db" ]]; then
    [[ -n "$previous" ]] || die "Record the running database's image before replacing it."
    PORTFOLIO_IMAGE=$previous
    backup_capture "$previous"
fi
PORTFOLIO_IMAGE=$candidate
compose up -d --no-build --wait portfolio
smoke
if [[ -n "$previous" ]]; then
    printf '%s\n' "$previous" > "$root/.release/previous-image.next"
    mv -- "$root/.release/previous-image.next" "$root/.release/previous-image"
fi
printf '%s\n' "$candidate" > "$root/.release/current-image.next"
mv -- "$root/.release/current-image.next" "$root/.release/current-image"
trap - EXIT
printf 'Verified release %s\n' "$candidate"
