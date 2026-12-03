#!/usr/bin/env bash
set -euo pipefail
repo=$(cd -- "$(dirname -- "$0")/../.." && pwd -P)
source "$repo/scripts/ops.sh"

root=$(mktemp -d)
mkdir -- "$root/backups"
trap 'rm -f -- "$root"/backups/portfolio-*; rmdir -- "$root/backups" "$root"' EXIT

for stamp in 20261203T220000Z 20261203T120000Z 20261202T220000Z 20261201T220000Z; do
    archive="$root/backups/portfolio-$stamp-complete.tar.gz"
    touch -- "$archive" "$archive.sha256"
done
touch -- "$root/backups/portfolio-20261130T220000Z-incomplete.tar.gz"

BACKUP_DAILY=2 BACKUP_WEEKLY=0 BACKUP_MONTHLY=0 rotate_backups
for stamp in 20261203T220000Z 20261202T220000Z; do
    archive="$root/backups/portfolio-$stamp-complete.tar.gz"
    [[ -f "$archive" && -f "$archive.sha256" ]]
done
for stamp in 20261203T120000Z 20261201T220000Z; do
    archive="$root/backups/portfolio-$stamp-complete.tar.gz"
    [[ ! -e "$archive" && ! -e "$archive.sha256" ]]
done
[[ -f "$root/backups/portfolio-20261130T220000Z-incomplete.tar.gz" ]]
printf '%s\n' 'Passed backup retention rotation against isolated fixtures.'
