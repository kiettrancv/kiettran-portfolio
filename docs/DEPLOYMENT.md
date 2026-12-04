# Deployment plan

Use the [isolated staging checklist](STAGING.md) to verify container behavior and recovery before requesting production approval.

The existing Nginx installation terminates TLS for `kiettran.site`. It proxies to one Linux container through a loopback-only host port. SQLite, uploaded media, and private inputs use a dedicated local data directory. Harbor serves new images at `registry.kiettran.site/kietcv/kiettran-site`. The GitLab pipeline validates the source, builds and scans a Linux amd64 image, and publishes a commit tag on a protected default branch. The manual production job uses the immutable digest published by the same pipeline.

## Preflight

1. On the approved host, inspect listeners with `ss -ltn`, inspect the relevant virtual host with `nginx -T` locally, and choose a free loopback port. Keep the Nginx configuration output on the host.
2. Verify the domain resolves to the intended service, check the certificate and chain for `kiettran.site`, and confirm the current Cloudflare origin settings with the infrastructure owner.
3. Check free disk and inodes for the data, backup, and Docker filesystems. Allow space for a fresh SQLite snapshot, at least one full restore, a retained image, and current uploads. Check available RAM alongside existing services.
4. Create restricted application, deployment, and backup directories. Assign only the data mount to the application UID and reserve the backup destination for the backup operator. Keep SQLite and its WAL on the same local filesystem.
5. Put deployment secrets in restricted host or GitLab variables. Verify Harbor certificate trust and SSH host-key pinning before allowing a rollout.

## Container and proxy

Build a pure-Go Linux binary with pinned dependency checksums and an explicitly selected Go patch. Use a supported minimal runtime with CA certificates and a non-root user. Use an exec-form entrypoint, a read-only root filesystem, a writable data mount, dropped capabilities, no-new-privileges, and a bounded temporary filesystem where needed. Bind the host port to `127.0.0.1`. Configure 0.5 CPU and 256 MiB for Compose and verify the resulting `HostConfig.NanoCpus`, `HostConfig.Memory`, and port binding through `docker inspect` on the actual target engine. [Compose service configuration](https://docs.docker.com/reference/compose-file/services/)

Set the canonical origin to `https://kiettran.site`. Nginx must overwrite the relevant forwarded values, and the application must trust only the address of the actual direct proxy peer. Measure the peer address at staging because Docker networking can present the bridge gateway. Configure the request-body limit to accommodate the app’s aggregate upload limit and align the proxy and Go timeouts with bounded import processing. Serve every upload and media request through Go’s authorization checks. Use the existing certificate and verify HTTPS before enabling HSTS. [Nginx proxy module](https://nginx.org/en/docs/http/ngx_http_proxy_module.html)

## Release workflow

- Give the private Harbor project `kietcv` a build robot authorized to push and pull images. Use an independent pull-only identity for deployments. Configure immutable commit tags and keep the current and previous digests within registry retention. [Harbor project robot accounts](https://goharbor.io/docs/2.9.0/working-with-projects/project-configuration/create-robot-accounts/)
- Use a protected default branch, protected production variables and runner, a production environment, and a manual production job with serialized deploys. Enable an independent environment approval where the installed GitLab tier supports it. [GitLab deployment approvals](https://docs.gitlab.com/ci/environments/deployment_approvals/)
- Resolve and record the pushed manifest digest. Pull and validate the candidate before taking the service offline. Quiesce the application for the coordinated backup and keep the previous image reference. Bring up the candidate, wait for readiness, smoke-test the routes, and verify persistent data before recording release success.
- In a compatible schema rollback, restore the previous immutable image and re-run smoke checks. A schema-incompatible rollback requires an authorized restore of the coordinated pre-deploy data set. Prefer additive migrations so a routine rollback preserves changes made after release.

## Local toolchain evidence

Phase 0 observed Go 1.26.1 on Windows amd64, Docker CLI 29.9.2, Compose 5.6.1, and Git 2.56.0.windows.4. The Docker Desktop Linux engine did not answer on its named pipe. Go 1.27.4 was the current stable patch in the Go project’s listings on 2026-12-03. Runtime version, image build, container limits, and release timings require execution evidence after implementation. [Go releases](https://go.dev/dl/)

## New Compose installation

Use this procedure when provisioning a new Compose stack. The [aaPanel production integration](#aapanel-production-integration) covers the existing deployment.

Install the reviewed `compose.yaml`, `.env.example`, `scripts/` and Nginx location example in the approved host deployment directory. The example service and timer use `/srv/kiettran`. Keep deployment files root-owned, install the shell entrypoints with mode `0755`, and enable access to Docker only for the deployment operator. Copy the environment example to `.env` with mode `0600`. Set the port and observed direct-proxy CIDR before approving the release.

Authenticate the host’s Docker client using a pull-only robot and standard input or the host credential helper. Use a reviewed pipeline’s `PUBLISHED_IMAGE` digest for the first deploy.

```sh
cd /srv/kiettran
sudo bash scripts/deploy.sh "$PUBLISHED_IMAGE"
image=$(sudo cat .release/current-image)
sudo env PORTFOLIO_IMAGE="$image" docker compose ps
sudo docker inspect --format '{{.HostConfig.NanoCpus}} {{.HostConfig.Memory}} {{json .HostConfig.PortBindings}}' \
  "$(sudo docker compose ps -q portfolio)"
```

Expect the reported limits to be 500000000 nanocpus and 268435456 bytes, with the published address bound to `127.0.0.1`. Include the Nginx location file inside the selected existing HTTPS server. Run `nginx -t` and reload using the host’s approved service workflow. Verify the public TLS chain, readiness, HSTS, admin and upload routes.

Initialize the owner through a newline-terminated standard input. The username is public to other host processes and the password is read without terminal echo. The same CLI rotates the password and revokes previous sessions.

```bash
cd /srv/kiettran
image=$(sudo cat .release/current-image)
IFS= read -rs ADMIN_PASSWORD
printf '%s\n' "$ADMIN_PASSWORD" |
  sudo env PORTFOLIO_IMAGE="$image" docker compose run --rm --no-deps -T \
    --entrypoint /app/portfolio-cli portfolio owner set kiet
unset ADMIN_PASSWORD
sudo env PORTFOLIO_IMAGE="$image" docker compose run --rm --no-deps -T \
  --entrypoint /app/portfolio-cli portfolio seed
```

The seed command creates reviewable drafts. Log in over HTTPS and verify the personal details and attachments before publishing.

## GitLab runner and variables

Use a private GitLab project with a protected default branch and a project Docker runner on an isolated `linux/amd64` host. Enable untagged jobs for this project runner. The build and publish jobs use TLS Docker-in-Docker and require a private `/certs/client` volume. Check storage on the runner before the first build. The GitLab VM previously filled its root filesystem during a direct image build, so allocate enough space for a clean build, its cache and job artifacts. [GitLab Docker-in-Docker with TLS](https://docs.gitlab.com/ci/docker/docker_in_docker/) · [Self-managed runner security](https://docs.gitlab.com/runner/security/)

Set `HARBOR_PUSH_USERNAME` and `HARBOR_PUSH_PASSWORD` as protected CI/CD variables scoped to the `registry` environment. Disable variable expansion. Mask the secret and hide it where supported. Keep the production pull-only credential on the production host. Review the first pipeline's test, security, smoke test and scan results, then record the digest in the `release.env` artifact. [GitLab CI/CD variables](https://docs.gitlab.com/ci/variables/) · [GitLab environment scope](https://docs.gitlab.com/ci/environments/#limit-the-environment-scope-of-a-cicd-variable)

Set `GO_BASE_IMAGE` and `RUNTIME_BASE_IMAGE` to confirmed `image@sha256:…` references to reproduce the container from identical base layers. GitLab records the source revision and commit timestamp during the build. Tags default to the chosen Go release and the supported distroless runtime, and the production job always deploys the output manifest digest. The runtime image includes Go and module license notices under `/app/licenses`. Set `TRIVY_IMAGE_SEVERITY` and `TRIVY_EXIT_CODE` according to the project’s reviewed release thresholds.

## aaPanel production integration

The live aaPanel release uses the `kiettran-portfolio-aa` container, a bind-mounted data directory and Nginx at `127.0.0.1:18082`. Before enabling GitLab deployment, provision and stage-test a root-owned `/usr/local/sbin/kiettran-portfolio-deploy` entrypoint for this layout. It must accept exactly one digest-pinned reference to `registry.kiettran.site/kietcv/kiettran-site`, coordinate the backup of the current data mount, preserve the loopback route, verify the resulting image and readiness, and recover the previous deployment on failure. The generic Compose scripts assume a Compose-managed container. [Production cutover record](../PROGRESS.md#production-cutover-on-aapanel--december-4-2026)

Use a separate protected project shell runner tagged `portfolio-production`. Limit its sudo access to the reviewed root-owned entrypoint. Configure the `production` environment and authorize its manual job. Add a protected project variable `PORTFOLIO_PRODUCTION_READY` with value `true` and scope `*` after the runner and entrypoint pass a staged rehearsal. GitLab evaluates the variable when creating the pipeline and reads the released digest from that pipeline's artifact when the manual job runs. [Protected runners](https://docs.gitlab.com/ci/runners/configure_runners/) · [GitLab manual jobs](https://docs.gitlab.com/ci/jobs/job_control/)

## Rollback

Run `sudo bash /srv/kiettran/scripts/deploy.sh --rollback` for a known schema-compatible prior release. The deploy script backs up the current data, pulls and starts the prior digest, checks readiness and verifies the core routes. Release state is recorded in `.release/current-image` and `.release/previous-image`. If the target binary cannot open the current migration state, use the coordinated restore procedure in the runbook.

Recorded current and previous digests can reference `registry.kiettran.site/portfolio/kiettran-site`. Preserve pull access to that repository while any recorded release depends on it.
