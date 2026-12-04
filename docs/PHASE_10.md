# Phase 10 · Linux staging and release preparation

This runbook covers the Windows checkout, the private GitLab project, the existing Linux Docker VM, and the private Harbor project. The existing VPS and production Nginx are outside the staging run. The **CONDITIONAL GO** from Phase 9 applies to an isolated rehearsal. [Audit](AUDIT.md) · [Staging acceptance gates](STAGING.md)

## Execution record

| Evidence | Status |
| --- | --- |
| Phase 10 Windows checkout | Reviewed the release docs, source, Dockerfile, Compose, Bash entrypoints, and CI configuration. Before these documentation edits, the application checkout was clean at `6361275`, following `1d18176`, with no Git remote configured. Git Bash parsed the four operations scripts successfully. |
| Phase 9 baseline | Go, race, browser, native recovery and Compose configuration checks are already recorded. That Compose check rendered configuration and did not start a container. [Previous evidence](PERFORMANCE.md) |
| Owner actions | All startup, GitLab, Linux and Harbor commands below are for the owner to run. No Phase 10 push, owner initialization, private service change, Linux container run or Docker measurement has been performed. |

**Suggested order.** Create the GitLab project in section 2, attach and push from section 1 when approved, then run the local image rehearsal in section 3. Set up the Harbor robots and GitLab variables before manually starting CI publication. The manual Linux build can run before Harbor or GitLab Runner is ready.

## 1. Windows PowerShell 7 · Owner runs manually

### Start a personal CMS with a separate database

The preview at `127.0.0.1:18181` displays **Alex Morgan** because it was initialized with `seed --demo`. Demo projects, skills and contact fields are synthetic as well. Use this separate local database to prepare a **Kyet Tran** portfolio. The plain seed writes drafts and currently uses the spelling **Kiet Tran** in the profile and SEO drafts.

~~~powershell
Set-Location -LiteralPath 'C:\Users\KIET\Desktop\projects\kiettran-portfolio'
$env:APP_ENV = 'development'
$env:APP_HOST = '127.0.0.1'
$env:APP_PORT = '18182'
$env:APP_BASE_URL = 'http://127.0.0.1:18182'
$env:DATA_DIR = Join-Path $PWD.Path '.work\phase10-owner'
$env:DATABASE_PATH = Join-Path $env:DATA_DIR 'portfolio.db'
$env:MEDIA_PATH = Join-Path $env:DATA_DIR 'media'
$env:PRIVATE_UPLOAD_PATH = Join-Path $env:DATA_DIR 'private'
$env:BACKUP_PATH = Join-Path $env:DATA_DIR 'backups'
$env:AI_ENABLED = 'false'
go version
go run ./cmd/cli migrate
if ($LASTEXITCODE -ne 0) { throw 'Database migration failed' }
go run ./cmd/cli seed
if ($LASTEXITCODE -ne 0) { throw 'Owner drafts could not be seeded' }

$portfolioPassword = Read-Host -MaskInput 'Choose a local owner password (at least 15 characters)'
try {
    $portfolioPassword | go run ./cmd/cli owner set kyet
    if ($LASTEXITCODE -ne 0) { throw 'Local owner initialization failed' }
} finally {
    Remove-Variable portfolioPassword -ErrorAction SilentlyContinue
}
go run ./cmd/server
~~~

Use Go 1.27.4 or Go toolchain auto-selection for the version pinned in the repository. Use a unique password. On subsequent launches, keep the same environment block and run only `go run ./cmd/server`. Run `owner set` again only to reset the password. [Go installation](https://go.dev/doc/install)

1. Sign in to the [personal CMS](http://127.0.0.1:18182/admin/login) as `kyet`. In **Profile**, open the **Kiet Tran** draft and set **Title** to **Kyet Tran**. Review the biography, location, availability, external links and contact visibility. Keep the record slug unless you deliberately intend to change it.
2. Use **Save draft → Preview draft → Publish saved draft**. In **SEO**, update the **Site search and sharing** draft’s SEO title and description before publishing it.
3. Verify job history, credentials, skills and project details against your records. Publish entries only when ready. Upload the public résumé PDF under **Media**, approve it for published use, select it in **Résumé**, mark that entry current and publish. Keep private source documents in **Import Studio** and review the resulting drafts before publishing.
4. Check the [personal homepage](http://127.0.0.1:18182/) and [Contact](http://127.0.0.1:18182/contact) signed out. If you already edited the demo database, copy only verified material into this personal workspace. A database marked by the demo seed is rejected in production mode.

### Attach the remote and upload the existing history

After creating the blank private project in section 2, copy its **Clone with SSH** URL. Use an authorized GitLab account and verify the GitLab SSH host key using the instance administrator’s trusted fingerprint. The push is an owner action and requires approval.

~~~powershell
Set-Location -LiteralPath 'C:\Users\KIET\Desktop\projects\kiettran-portfolio'
git status --short --branch
git log -3 --oneline
$gitlabRemote = (Read-Host 'Paste the private project SSH clone URL').Trim()
if (-not $gitlabRemote) { throw 'A GitLab SSH clone URL is required' }

if (@(git remote) -contains 'origin') {
    if ((git remote get-url origin) -ne $gitlabRemote) { throw 'origin already points elsewhere' }
} else {
    git remote add origin $gitlabRemote
    if ($LASTEXITCODE -ne 0) { throw 'Could not add origin' }
}

$existingRefs = @(git ls-remote origin)
if ($LASTEXITCODE -ne 0) { throw 'Could not verify the GitLab remote' }
if ($existingRefs.Count -ne 0) { throw 'Expected a blank repository. Inspect the existing remote history before pushing.' }
git push -o ci.skip -u origin main
if ($LASTEXITCODE -ne 0) { throw 'The push failed. Check project access and GitLab policy.' }
git rev-parse main
git ls-remote origin refs/heads/main
~~~

Compare the local and remote commit hashes. The first push uses `ci.skip` to defer the branch pipeline where the server permits it. If project policy disallows the option, finish the Runner, Harbor and variable setup before approving a normal first push. [GitLab SSH](https://docs.gitlab.com/user/ssh/) · [Skip a pipeline](https://docs.gitlab.com/ci/pipelines/#skip-a-pipeline)

### Open the Linux staging browser and create a test source

Once section 3 has started staging, run the SSH tunnel in a dedicated PowerShell window and keep it open. The first port is for staging and the second is for the recovery rehearsal. Both bind to Windows loopback.

~~~powershell
$linuxSsh = Read-Host 'SSH destination for the Linux staging VM (user@host)'
ssh -o ExitOnForwardFailure=yes -N -L 127.0.0.1:18080:127.0.0.1:18080 -L 127.0.0.1:18081:127.0.0.1:18081 "$linuxSsh"
~~~

In a separate PowerShell window, create a synthetic import file for section 3. The existing rack image in the checkout can serve as the synthetic upload fixture.

~~~powershell
Set-Location -LiteralPath 'C:\Users\KIET\Desktop\projects\kiettran-portfolio'
$fixtureDir = Join-Path $PWD.Path '.work\phase10-fixtures'
New-Item -ItemType Directory -Force -Path $fixtureDir | Out-Null
Set-Content -Encoding utf8NoBOM -LiteralPath (Join-Path $fixtureDir 'staging-import.json') -Value '{"version":1,"records":[{"kind":"projects","title":"Phase 10 staging fixture","slug":"phase10-staging-fixture","summary":"Synthetic staging content for persistence verification."}]}'
Join-Path $fixtureDir 'staging-import.json'
Join-Path $PWD.Path 'internal\public\assets\rack-440.webp'
~~~

## 2. GitLab web interface · Owner runs manually

1. On `gitlab.kiettran.site`, choose **Create new → New project/repository → Create blank project**. Select your private namespace, name the project and slug `kiettran-portfolio`, set **Visibility level: Private**, and leave **Initialize repository with a README** unchecked.
2. Under **Code**, copy **Clone with SSH** for the PowerShell commands. For the VM, authorize an existing appropriate GitLab SSH identity or add a separate **read-only** deploy key through **Settings → Repository → Deploy keys**. Keep the private key on the VM and verify the server fingerprint before authenticating. After the first push, confirm `main` is the default branch and protected. [Create a project](https://docs.gitlab.com/user/project/) · [Deploy keys](https://docs.gitlab.com/user/project/deploy_keys/) · [Protected branches](https://docs.gitlab.com/user/project/repository/branches/protected/)
3. In **Settings → CI/CD → Runners**, use an isolated project Docker executor with protected refs and **Run untagged jobs** enabled. The build and publish jobs need privileged TLS Docker-in-Docker with the shared Runner volume `/certs/client`. They use `docker:2376`, Docker Compose and Buildx. Keep unrelated untrusted jobs out of this runner. The manual VM build in section 3 is available before a Runner is configured. [GitLab Docker-in-Docker with TLS](https://docs.gitlab.com/ci/docker/docker_in_docker/)
4. In **Settings → CI/CD → Variables**, configure the following after creating the Harbor CI robot. Use protected, non-expanded variables. Enter the displayed robot account name exactly, including any dollar sign. [GitLab variable protection and masking](https://docs.gitlab.com/ci/variables/)

| Key | Requirement and settings |
| --- | --- |
| `HARBOR_PUSH_USERNAME` | Required for the publish job. Use the full project CI robot username, protected and scoped to `*`. Disable expansion. Mask if supported. |
| `HARBOR_PUSH_PASSWORD` | Required for the publish job. Use the CI robot secret, protected, masked and hidden where supported, scope `*` and expansion disabled. |
| `GO_BASE_IMAGE`, `RUNTIME_BASE_IMAGE` | Optional digest-pinned base image overrides. Use reviewed image references compatible with the Runner and target Linux architecture. |
| `PORTFOLIO_DEPLOY_DIR` | Future production-only variable. Use a protected variable scoped to `production` once the authorized production shell Runner and installation exist. |
| `HARBOR_REGISTRY`, `HARBOR_REPOSITORY`, `GO_IMAGE`, `DOCKER_IMAGE`, `DOCKER_DIND`, `TRIVY_IMAGE_SEVERITY`, `TRIVY_EXIT_CODE` | Already set in the YAML. Keep the Harbor defaults aligned with the deployment script’s allowed image path. |
| `PUBLISHED_IMAGE` | Generated by the publish job as a GitLab dotenv artifact from the registry manifest digest. Leave it out of manually configured variables. |

5. When private publication is authorized, use **Build → Pipelines → New pipeline** for protected default branch `main`. Review Go, browser, security, build and image scan jobs. On that branch `publish_image` runs automatically on success and pushes the commit SHA tag. Collect `image-size.txt` from `build_image` and the immutable digest from `publish_image`. Keep `deploy_production` unplayed. **Blocked** after a successful publish is expected while the manual production job awaits approval. `verify_production` waits for that deployment. The future `portfolio-production` shell Runner is separate from the Docker build Runner. [GitLab manual jobs](https://docs.gitlab.com/ci/jobs/job_control/)

### Linux compatibility reviewed from source

- The multi-stage Dockerfile uses BuildKit target platform values, pinned Go, CGO disabled, and distroless. The runtime uses UID/GID 65532 and probes through `/app/portfolio-cli`. Compare the built architecture with the owner’s VPS inventory before release. Actual pulls, build, scans and Runner behavior are staging gates.
- Compose binds only host loopback, mounts data and backups separately, and declares a read-only root, capability drop, no-new-privileges, 0.5 CPU and 256 MiB. The host bind paths need to exist with the listed permissions. Use an ordinary local rootful Docker engine for the commands below. If the VM uses rootless Docker, user namespace remapping or mandatory volume labels, verify its UID and storage mapping before using this recipe.
- Operations scripts use Bash and Linux tools including `flock`, GNU `date`, `install`, `sha256sum`, and Compose. The backup wrapper briefly stops and resumes only its configured stack. The restore wrapper extracts into a fresh directory. The deploy wrapper expects the fixed Harbor repository and an immutable digest. Nginx’s checked-in example targets production and is unnecessary for the tunnel. [Docker Compose service settings](https://docs.docker.com/reference/compose-file/services/)

## 3. Linux VM · Owner runs manually

### Clone and build the production Dockerfile

Use a dedicated Bash shell for the Linux blocks so the variables and functions stay available. Confirm that `sudo docker` points to the **local** Docker engine on the staging VM. Commands assume the GNU tools described above, approved Git access, and working DNS/TLS for the image and dependency sources. If either port is occupied, choose two free ports and adjust the tunnel and the remaining examples together. This recipe requires Docker 28.0 or newer for localhost publishing because earlier versions could expose localhost-published ports to hosts on the same L2 segment. [Docker port publishing](https://docs.docker.com/engine/network/port-publishing/)

~~~bash
set -eo pipefail
umask 077
sudo -v
sudo docker context inspect --format '{{.Endpoints.docker.Host}}'
sudo docker version --format '{{.Server.Os}}/{{.Server.Arch}} {{.Server.Version}}'
docker_release=$(sudo docker version --format '{{.Server.Version}}')
if [[ ! "$docker_release" =~ ^([0-9]+)\. ]] || (( BASH_REMATCH[1] < 28 )); then
  printf '%s\n' 'Use an approved isolated staging engine with Docker 28.0 or newer for this loopback recipe.' >&2
  exit 1
fi
sudo docker compose version
if ss -H -ltn | awk '$4 ~ /:(18080|18081)$/ { print; in_use=1 } END { exit !in_use }'; then
  printf '%s\n' 'Staging port in use. Choose two free loopback ports first.' >&2
  exit 1
fi

read -r -p 'Paste the private GitLab SSH clone URL: ' git_url
test -n "$git_url"
work=$(mktemp -d "$HOME/portfolio-phase10.XXXXXX")
repo="$work/source"
git clone --branch main --single-branch "$git_url" "$repo"
commit=$(git -C "$repo" rev-parse HEAD)
git -C "$repo" log -1 --oneline
git -C "$repo" merge-base --is-ancestor 6361275 "$commit"
image="portfolio-staging:$commit"
build_epoch=$(git -C "$repo" show -s --format=%ct "$commit")
sudo docker build --pull --build-arg "VCS_REF=$commit" \
  --build-arg "SOURCE_DATE_EPOCH=$build_epoch" -t "$image" "$repo"
sudo docker image inspect "$image" --format 'platform={{.Os}}/{{.Architecture}} image={{.Id}}'
image_bytes=$(sudo docker image inspect "$image" --format '{{.Size}}')
awk -v bytes="$image_bytes" 'BEGIN { printf "Local image size: %d bytes (%.2f MiB)\n", bytes, bytes/1048576 }'
~~~

Compare the checked-out hash with the approved Windows or GitLab revision before accepting the image. Record `.Size` as the local image size and compare it with the 50 MiB budget. The compressed registry transfer size is a separate metric. [Docker image inspection](https://docs.docker.com/reference/cli/docker/image/inspect/)

### Start isolated staging, initialize the administrator and check health

~~~bash
stage="$work/stage"
recovery="$work/recovery"
stage_project="portfolio-p10-$(basename "$work" | tr '[:upper:]' '[:lower:]' | tr '.' '-')"

write_stage_env() {
  local directory=$1 project=$2 port=$3
  cp -- "$repo/compose.yaml" "$directory/compose.yaml"
  cat > "$directory/.env" <<EOF
COMPOSE_PROJECT_NAME=$project
PORTFOLIO_IMAGE=$image
APP_ENV=development
APP_BASE_URL=http://127.0.0.1:$port
PORTFOLIO_PORT=$port
AI_ENABLED=false
EOF
  chmod 0600 "$directory/.env"
}

compose_at() {
  local directory=$1
  shift
  sudo docker compose --project-directory "$directory" --env-file "$directory/.env" \
    -f "$directory/compose.yaml" "$@"
}

mkdir -m 0700 "$stage"
write_stage_env "$stage" "$stage_project" 18080
sudo install -d -m 0700 -o 65532 -g 65532 "$stage/data" "$stage/data/tmp"
sudo install -d -m 0750 -o root -g 65532 "$stage/backups"
compose_at "$stage" config --quiet
compose_at "$stage" up -d --no-build --pull never --wait --wait-timeout 120 portfolio

sudo -v
IFS= read -r -s -p 'Choose a staging owner password (at least 15 characters): ' stage_password
printf '\n'
if ! printf '%s\n' "$stage_password" | compose_at "$stage" exec -T portfolio \
  /app/portfolio-cli owner set staging-owner; then
  unset stage_password
  exit 1
fi
unset stage_password
compose_at "$stage" exec -T portfolio /app/portfolio-cli seed --demo

base='http://127.0.0.1:18080'
for route in /healthz /readyz / /projects /projects/registry-lab /admin/login; do
  curl -fsS --max-time 10 -o /dev/null "$base$route"
  printf 'OK %s\n' "$route"
done
compose_at "$stage" exec -T portfolio /app/portfolio-cli healthcheck --ready
compose_at "$stage" ps
~~~

The stage uses the production image and container hardening with an HTTP development origin, synthetic data and tunnel access only. The staging credential is separate from the local personal credential. An HTTPS production-mode rehearsal requires a fresh database without a demo marker and a separate approved private TLS setup.

### Verify runtime limits and measure memory

~~~bash
cid=$(compose_at "$stage" ps -q portfolio)
sudo docker inspect "$cid" --format 'uid={{.Config.User}} root_read_only={{.HostConfig.ReadonlyRootfs}} cap_drop={{json .HostConfig.CapDrop}} security={{json .HostConfig.SecurityOpt}} nano_cpus={{.HostConfig.NanoCpus}} memory={{.HostConfig.Memory}} pids={{.HostConfig.PidsLimit}} ports={{json .HostConfig.PortBindings}} mounts={{json .Mounts}}'
test "$(sudo docker inspect "$cid" --format '{{.HostConfig.NanoCpus}} {{.HostConfig.Memory}}')" = '500000000 268435456'
pid=$(sudo docker inspect "$cid" --format '{{.State.Pid}}')
sudo cat "/proc/$pid/cgroup"

if [[ "$(stat -fc %T /sys/fs/cgroup)" == cgroup2fs ]]; then
  cg=$(sudo awk -F: '$1=="0" {print $3}' "/proc/$pid/cgroup")
  if [[ -z "$cg" || "$cg" == / ]]; then exit 1; fi
  sudo cat "/sys/fs/cgroup$cg/cpu.max" "/sys/fs/cgroup$cg/memory.max"
else
  for controller in cpu memory; do
    cg=$(sudo awk -F: -v c="$controller" '$2 ~ ("(^|,)" c "(,|$)") {print $3}' "/proc/$pid/cgroup")
    mnt=$(findmnt -rn -t cgroup -o TARGET,OPTIONS | awk -v c="$controller" '$2 ~ ("(^|,)" c "(,|$)") {print $1; exit}')
    if [[ -z "$cg" || "$cg" == / || -z "$mnt" ]]; then exit 1; fi
    if [[ "$controller" == cpu ]]; then
      sudo cat "$mnt$cg/cpu.cfs_quota_us" "$mnt$cg/cpu.cfs_period_us"
    else
      sudo cat "$mnt$cg/memory.limit_in_bytes"
    fi
  done
fi
~~~

Expect effective quota divided by period to equal **0.5** and the memory limit to equal **268435456**. Confirm UID/GID `65532:65532`, read-only root, dropped capabilities, no-new-privileges, writable `/data`, read-only `/backups`, and host binding `127.0.0.1:18080`. Record what those commands actually return. [Docker cgroup metrics](https://docs.docker.com/engine/containers/runmetrics/)

~~~bash
sleep 15
for ((sample=1; sample<=5; sample++)); do
  date -Is
  sudo docker stats --no-stream --format '{{.CPUPerc}} {{.MemUsage}}' "$cid"
done | tee "$work/idle-stats.txt"

pids=()
for worker in 1 2 3 4; do
  (
    until_time=$((SECONDS + 15))
    while ((SECONDS < until_time)); do
      curl -fsS --max-time 5 -o /dev/null "$base/"
      curl -fsS --max-time 5 -o /dev/null "$base/projects/registry-lab"
    done
  ) &
  pids+=("$!")
done
for ((sample=1; sample<=8; sample++)); do
  date -Is
  sudo docker stats --no-stream --format '{{.CPUPerc}} {{.MemUsage}}' "$cid"
done | tee "$work/browse-stats.txt"
for request_pid in "${pids[@]}"; do wait "$request_pid"; done
~~~

During the CMS login, image upload and import below, take additional samples from a separate VM terminal using `sudo docker stats <container-id>` with the value from `printf '%s\n' "$cid"`. Record peak observed RAM with the workload and fixture size. Compare idle 40 MiB, normal 80 MiB and import 192 MiB targets. Docker CLI memory stats and native Windows working-set measurements describe different environments. [Docker stats](https://docs.docker.com/reference/cli/docker/container/stats/)

### Verify owner access, imports and durable data

Use the [staging CMS](http://127.0.0.1:18080/admin/login) through the Windows tunnel. Sign in as `staging-owner`. Upload the synthetic rack WebP under **Media**, approve it for published use, and keep its media URL for the hash checks.

1. In **Import Studio**, choose **Structured import**, upload `staging-import.json`, check **Retain originals privately** for this synthetic test, then choose **Extract and review**. Verify the proposal and **Download private original** while signed in. Its private download must require authentication in a signed-out browser.
2. Select the proposal and choose **Apply selected as drafts**. In a signed-out context the fixture remains unpublished. In **Projects**, open the draft, set its cover from the approved media, choose **Save draft → Preview draft → Publish saved draft**. Copy the resulting public cover path, such as `/media/<id>`, from the published page.
3. Edit the summary again as a draft and save it. Verify the public page retains the published summary and the editor retains the new draft. Record a revision from the editor so the recovery copy can be checked later.

Before the explicit publish step, run the first command below. Run the remaining commands **after** publication and creation of the second draft.

~~~bash
project_path='/projects/phase10-staging-fixture'
test "$(curl -sS -o /dev/null -w '%{http_code}' "$base$project_path")" = 404
~~~

~~~bash
public_url="$base$project_path"
curl -fsS "$public_url" | grep -F 'Synthetic staging content for persistence verification.' >/dev/null
read -r -p 'Paste the published cover path /media/<id>: ' media_path
[[ "$media_path" =~ ^/media/[A-Za-z0-9_-]+$ ]]
media_hash=$(curl -fsS "$base$media_path" | sha256sum | awk '{print $1}')
printf 'Published media SHA-256 %s\n' "$media_hash"

compose_at "$stage" stop portfolio
compose_at "$stage" logs --no-color --tail 80 portfolio | grep -F 'server shutdown complete'
compose_at "$stage" up -d --no-build --pull never --wait --wait-timeout 120 portfolio
compose_at "$stage" up -d --no-build --pull never --force-recreate --wait --wait-timeout 120 portfolio
new_cid=$(compose_at "$stage" ps -q portfolio)
test "$new_cid" != "$cid"
curl -fsS "$base/readyz"
curl -fsS "$public_url" | grep -F 'Synthetic staging content for persistence verification.' >/dev/null
test "$(curl -fsS "$base$media_path" | sha256sum | awk '{print $1}')" = "$media_hash"
~~~

Reopen the editor after recreation. Verify the unpublished edit, revision, staging owner access and privately retained import. An unchanged hash and unpublished edit after a new container ID prove that the state came from the host mounts.

### Back up and restore into a second isolated stack

~~~bash
backup_log=$(sudo env PORTFOLIO_DEPLOY_DIR="$stage" COMPOSE_PROJECT_NAME="$stage_project" \
  bash "$repo/scripts/backup.sh")
printf '%s\n' "$backup_log"
archive=$(printf '%s\n' "$backup_log" | sed -n 's/^Created //p' | tail -n 1)
[[ "$archive" == "$stage"/backups/portfolio-*.tar.gz ]]
sudo test -s "$archive"
sudo test -s "$archive.sha256"
archive_hash=$(sudo sha256sum -- "$archive")
test "${archive_hash%% *}" = "$(sudo cat -- "$archive.sha256")"
curl -fsS "$base/readyz"

restore_log=$(sudo env PORTFOLIO_DEPLOY_DIR="$stage" COMPOSE_PROJECT_NAME="$stage_project" \
  bash "$repo/scripts/restore.sh" "$archive")
printf '%s\n' "$restore_log"
restored=$(printf '%s\n' "$restore_log" | sed -n 's/^Verified restore at //p' | tail -n 1)
[[ "$restored" == "$stage"/.release/restore.*/data ]]
sudo test -s "$restored/portfolio.db"

mkdir -m 0700 "$recovery"
write_stage_env "$recovery" "$stage_project-recovery" 18081
sudo cp -a -- "$restored" "$recovery/data"
sudo install -d -m 0700 -o 65532 -g 65532 "$recovery/data/tmp"
sudo install -d -m 0750 -o root -g 65532 "$recovery/backups"
compose_at "$recovery" config --quiet
compose_at "$recovery" up -d --no-build --pull never --wait --wait-timeout 120 portfolio

restore_base='http://127.0.0.1:18081'
curl -fsS "$restore_base/readyz"
curl -fsS "$restore_base$project_path" | grep -F 'Synthetic staging content for persistence verification.' >/dev/null
test "$(curl -fsS "$restore_base$media_path" | sha256sum | awk '{print $1}')" = "$media_hash"
~~~

Sign in separately to the [recovery CMS](http://127.0.0.1:18081/admin/login) with the same staging credentials. Check the unpublished edit, previous revision and privately retained import. The restore wrapper checks SQLite integrity and foreign keys before printing the verified directory. Save the archive path, image reference, hash and observed results. Stop only the two verification stacks when finished with `compose_at "$recovery" stop portfolio` and `compose_at "$stage" stop portfolio`.

### Verify Harbor pull-only access once a private digest exists

Optional staging rehearsal after CI publishes. Paste the exact `PUBLISHED_IMAGE` from CI. Use the pull-only robot and a temporary Docker client credential directory. This pulls the private image onto the staging VM and does not start it.

~~~bash
(
  umask 077
  auth_dir=$(mktemp -d)
  trap 'sudo docker --config "$auth_dir" logout registry.kiettran.site >/dev/null 2>&1 || true; rm -f -- "$auth_dir/config.json"; rmdir -- "$auth_dir"' EXIT
  read -r -p 'Paste PUBLISHED_IMAGE: ' published_image
  [[ "$published_image" =~ ^registry\.kiettran\.site/portfolio/kiettran-site@sha256:[a-f0-9]{64}$ ]] || exit 1
  read -r -p 'Full Harbor pull-only robot username: ' harbor_robot
  sudo -v
  IFS= read -r -s -p 'Harbor pull-only robot secret: ' harbor_secret
  printf '\n'
  if ! printf '%s\n' "$harbor_secret" | sudo docker --config "$auth_dir" login \
    registry.kiettran.site --username "$harbor_robot" --password-stdin; then
    unset harbor_secret
    exit 1
  fi
  unset harbor_secret
  sudo docker --config "$auth_dir" pull "$published_image"
  sudo docker image inspect "$published_image" --format 'platform={{.Os}}/{{.Architecture}} size={{.Size}} repo_digests={{json .RepoDigests}}'
)
~~~

## 4. Harbor web interface · Owner runs manually

1. On `registry.kiettran.site`, use **Projects → New Project** to create `portfolio` with **Public** unchecked. If it already exists, confirm it is private and belongs to the intended owner. CI creates `kiettran-site` on its first successful push. [Harbor projects](https://goharbor.io/docs/main/working-with-projects/create-projects/)
2. Under **portfolio → Robot Accounts → New Robot Account**, create a project-scoped CI robot with **Pull Repository** and **Push Repository**. Create a second project robot with **Pull Repository** only. Choose expirations you can monitor and rotate. Copy the exact names and save the one-time secrets separately in your credential store. Use only the CI robot in GitLab. The pull-only credential belongs on an approved destination or a temporary staging credential directory. [Harbor project robot accounts](https://goharbor.io/docs/main/working-with-projects/project-configuration/create-robot-accounts/)
3. Under **Policy → Tag Immutability**, scope the immutability rule to repository `kiettran-site` and its SHA-tagged releases. If that repository is reserved solely for immutable release artifacts, matching all tags within that repository is appropriate. Preserve the current and previous release image references and verify a published SHA tag’s digest in Harbor. For an immutable retry of the same SHA, inspect the existing digest before choosing a retry strategy. [Harbor tag immutability](https://goharbor.io/docs/main/working-with-projects/working-with-images/create-tag-immutability-rules/)

## Linux acceptance checklist

- [ ] Private GitLab project contains the approved commit with both baseline commits preserved.
- [ ] The audited production Dockerfile builds on Linux. Record image architecture, image size in bytes and MiB, and exact commit.
- [ ] The isolated Compose stack is healthy at both endpoints, bound only to loopback, and uses expected filesystem permissions, runtime hardening and verified CPU/memory limits.
- [ ] Staging owner login, private original access, draft preview, explicit publishing, Media, and import review behave as expected.
- [ ] Record idle, concurrent browsing, and admin/upload/import RAM, with actual observations and fixture sizes.
- [ ] Restart and forced recreation keep the published page, unpublished edit, revision, private source and media hash.
- [ ] The coordinated backup restarts staging. A separate recovery stack verifies the database, restored owner access and media hash.
- [ ] GitLab security gates pass, private Harbor publication yields an immutable digest, and the separate pull-only credential can pull it. The production job remains awaiting approval.
