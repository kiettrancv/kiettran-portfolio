#!/usr/bin/env bash
set -euo pipefail
default_root=$(cd -- "$(dirname -- "$0")/.." && pwd -P)
source "$default_root/scripts/ops.sh"
[[ $# == 1 ]] || die "usage: restore.sh /absolute/path/portfolio-archive.tar.gz"
[[ $1 == /* && -f $1 && -f "$1.sha256" ]] || die "Expected an absolute archive path and adjacent .sha256 file."
initialize
initialize_storage
export PORTFOLIO_IMAGE
PORTFOLIO_IMAGE=$(image_reference)
recovery=$(mktemp -d "$root/.release/restore.XXXXXXXX")
chmod 0700 "$recovery"
chown 65532:65532 "$recovery"
install -m 0600 -o 65532 -g 65532 -- "$1" "$recovery/backup.tar.gz"
trap 'rm -f -- "$recovery/backup.tar.gz"' EXIT
digest=$(cat -- "$1.sha256")
compose run --rm --no-deps -T --volume "$recovery:/restore" --entrypoint /app/portfolio-archive portfolio \
    unpack /restore/backup.tar.gz "$digest" /restore/data
compose run --rm --no-deps -T --volume "$recovery:/restore" --entrypoint /app/portfolio-cli portfolio \
    verify-db /restore/data/portfolio.db
printf 'Verified restore at %s/data\n' "$recovery"
printf 'Recorded image: '
head -n 1 "$recovery/data/release.txt"
