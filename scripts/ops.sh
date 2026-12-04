#!/usr/bin/env bash
# Shared Linux host operations. Source this file from the operator entrypoints.

die() { printf '%s\n' "$*" >&2; exit 1; }

initialize() {
    root=$(cd -- "${PORTFOLIO_DEPLOY_DIR:-$default_root}" && pwd -P)
    [[ -f "$root/compose.yaml" && -f "$root/.env" ]] || die "Expected compose.yaml and a restricted .env in $root."
    umask 077
    install -d -m 0700 "$root/.release"
    exec 9>"$root/.release/operation.lock"
    flock -n 9 || die "Another portfolio operation is in progress."
}

compose() {
    docker compose --project-directory "$root" --env-file "$root/.env" --file "$root/compose.yaml" "$@"
}

initialize_storage() {
    [[ ! -L "$root/data" && ! -L "$root/data/tmp" && ! -L "$root/backups" ]] || die "Data and backup directories must be real directories."
    install -d -m 0700 -o 65532 -g 65532 "$root/data"
    install -d -m 0700 -o 65532 -g 65532 "$root/data/tmp"
    install -d -m 0750 -o root -g 65532 "$root/backups"
}

image_reference() {
    if [[ -s "$root/.release/current-image" ]]; then
        cat "$root/.release/current-image"
    else
        compose config --images
    fi
}

valid_release() {
    local project=kietcv
    if [[ ${2:-} == recorded ]]; then
        project='(kietcv|portfolio)'
    fi
    [[ "$1" =~ ^registry\.kiettran\.site/$project/kiettran-site@sha256:[0-9a-f]{64}$ ]]
}

cli() {
    compose run --rm --no-deps -T --entrypoint /app/portfolio-cli portfolio "$@"
}

smoke() {
    local authority route
    authority=$(compose port portfolio 8080)
    [[ "$authority" =~ ^127\.0\.0\.1:[0-9]+$ ]] || { printf '%s\n' "Expected the portfolio on a loopback-only port." >&2; return 1; }
    for route in /healthz /readyz / /about /projects /experience /skills /resume /contact /admin/login; do
        curl --fail --silent --show-error --max-time 10 --output /dev/null "http://$authority$route" || return 1
    done
}

backup_capture() (
    release=$1
    stamp=$(date -u +%Y%m%dT%H%M%SZ)
    stage=$(mktemp -d "$root/data/.backup.XXXXXXXX")
    delivery=""
    trap 'rm -f -- "$stage/snapshot.db" "$stage/compose.yaml" "$stage/archive.tar.gz"; rmdir -- "$stage"; if [[ -n "$delivery" ]]; then rm -f -- "$delivery/archive.tar.gz" "$delivery/checksum"; rmdir -- "$delivery"; fi' EXIT
    chown 65532:65532 "$stage"
    install -m 0600 -o 65532 -g 65532 "$root/compose.yaml" "$stage/compose.yaml"
    container_stage="/data/${stage##*/}"
    cli snapshot "$container_stage/snapshot.db"
    compose run --rm --no-deps -T --entrypoint /app/portfolio-archive portfolio \
        pack /data "$container_stage/snapshot.db" "$container_stage/archive.tar.gz" "$release" "$container_stage/compose.yaml"
    digest=$(sha256sum "$stage/archive.tar.gz")
    delivery=$(mktemp -d "$root/backups/.delivery.XXXXXXXX")
    printf '%s\n' "${digest%% *}" > "$delivery/checksum"
    archive="$root/backups/portfolio-$stamp-${stage##*.}.tar.gz"
    chown root:root "$stage/archive.tar.gz"
    mv -- "$stage/archive.tar.gz" "$delivery/archive.tar.gz"
    mv -- "$delivery/checksum" "$archive.sha256"
    mv -- "$delivery/archive.tar.gz" "$archive"
    cli audit backup
    printf 'Created %s\n' "$archive"
)

rotate_backups() {
    local daily=${BACKUP_DAILY:-7} weekly=${BACKUP_WEEKLY:-4} monthly=${BACKUP_MONTHLY:-3}
    local archive stamp instant day week month keep index
    local -a archives
    declare -A days=() weeks=() months=()
    [[ "$daily" =~ ^[0-9]{1,3}$ && "$weekly" =~ ^[0-9]{1,3}$ && "$monthly" =~ ^[0-9]{1,3}$ ]] || die "Retention values must be integers from 0 through 999."
    daily=$((10#$daily)); weekly=$((10#$weekly)); monthly=$((10#$monthly))
    ((daily + weekly + monthly > 0)) || die "At least one backup must be retained."
    shopt -s nullglob
    archives=("$root"/backups/portfolio-*.tar.gz)
    for ((index=${#archives[@]}-1; index>=0; index--)); do
        archive=${archives[index]}
        [[ "${archive##*/}" =~ ^portfolio-([0-9]{8}T[0-9]{6}Z)-[A-Za-z0-9]+\.tar\.gz$ && -f "$archive.sha256" ]] || continue
        stamp=${BASH_REMATCH[1]}
        instant="${stamp:0:4}-${stamp:4:2}-${stamp:6:2} ${stamp:9:2}:${stamp:11:2}:${stamp:13:2} UTC"
        read -r day week month <<< "$(date -u -d "$instant" '+%F %G-%V %Y-%m')"
        keep=0
        if [[ ! ${days[$day]+present} ]] && ((${#days[@]} < daily)); then days[$day]=1; keep=1; fi
        if [[ ! ${weeks[$week]+present} ]] && ((${#weeks[@]} < weekly)); then weeks[$week]=1; keep=1; fi
        if [[ ! ${months[$month]+present} ]] && ((${#months[@]} < monthly)); then months[$month]=1; keep=1; fi
        if ((keep == 0)); then rm -f -- "$archive" "$archive.sha256"; fi
    done
}
