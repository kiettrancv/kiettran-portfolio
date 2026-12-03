# Operations runbook

## Daily checks

- Probe `GET /healthz` for process liveness and `GET /readyz` for SQLite readiness. Monitor the public origin from outside the VPS and the loopback origin on the host.
- Check structured logs for request ID, route, duration, status, and error class. Use an operator-only log location and review log rotation. Keep request bodies, authentication material, and source documents out of incident messages.
- Check the age of the last successful backup and the date of the last successful isolated restore. Record release digest, restore source, date, and outcome in the operations record.

## Incident triage

| Symptom | First checks | Recovery |
| --- | --- | --- |
| Startup failure | Inspect configuration, container exit status, mount ownership, and migration error class. | Validate the candidate with the same configuration and volume permissions before restarting. Preserve the failed release logs. |
| Database unavailable | Confirm readiness, free space and inodes, data mount, and directory ownership. | Stop writers before repairing or restoring. Verify a copy with SQLite integrity and foreign-key checks. |
| Persistent SQLite contention | Check longer-running queries, repeated mutation retries, a large WAL, and duplicate writers. | Stop unintended writers, let in-flight operations finish, and review contention before changing the busy timeout. Preserve existing WAL files. |
| Import failure | Check the job status, file-format guidance, and input and resource limits. | Use the bounded retry workflow where source retention allows it. Convert unsupported files to a documented format locally. |
| Upload failure | Check the rejected type, per-file size, request limit at Nginx and in Go, and available storage. | Re-encode or reduce the file, or correct the inconsistent proxy limit. |
| Authentication issue | Check TLS, direct proxy trust, server clock, cookie flags, and rate-limit events. | Use the authorized owner-reset CLI through server access. Password changes revoke sessions. |
| Low disk | Measure application data, Docker data, logs, WAL, and backup directories separately. | Apply documented retention and remove expendable images after recording rollback references. Preserve active SQLite files. |
| High memory or restarts | Check container `OOMKilled`, current RSS, request traffic, upload limits, and parser concurrency. | Pause imports and collect evidence before retuning limits. Recover with the last healthy compatible release if needed. |
| Nginx 502 or 504 | Check `nginx -t`, the loopback port, local readiness, and proxy timeouts. | Restore the reviewed proxy configuration or restart the compatible app release after resolving the underlying failure. |
| Backup failure | Check operator permissions, lock state, storage, container state, and snapshot validation. | Resolve the error and rerun the coordinated backup. Confirm the service is healthy whether the backup succeeds or fails. |

## Backup and recovery procedure

Schedule a single host job. Quiesce app writes for a consistent SQLite snapshot and matching copy of uploaded media and retained private sources. Include the current image reference and the information required to recover the associated deployment configuration. Use SQLite’s snapshot mechanism while accessing the database through SQLite. Keep secrets in a separately managed, access-controlled copy. [SQLite backup API](https://sqlite.org/backup.html), [SQLite VACUUM](https://sqlite.org/lang_vacuum.html)

Keep one set per daily, weekly, and monthly bucket with starting retention of seven daily, four weekly, and three monthly sets. Keep the backup root access restricted. Where available, copy encrypted backups to existing off-site storage and protect access to keys separately. Verify archive hashes and the restored SQLite integrity and foreign-key state. Restore regularly onto a fresh isolated data directory with the recorded release, then test readiness, a known published page, and a referenced media download. Both archive directions cap the uncompressed file payload at 8 GiB by default and the regular-file count at 100,000. Set `BACKUP_MAX_BYTES` in the deployment `.env` after checking staging disk capacity if the dataset requires a different byte ceiling.

For production recovery, identify the approved source archive and compatible runtime. Preserve the affected data directory and release metadata before using the restore tool. Keep the app stopped while switching data directories. Verify the recovered application against the loopback origin before resuming public traffic. Record the recovery in the app’s audit log and the operations record.

## Backup commands

```sh
sudo bash /srv/kiettran/scripts/backup.sh
sudo bash /srv/kiettran/scripts/restore.sh /srv/kiettran/backups/portfolio-TIMESTAMP-ID.tar.gz
```

The backup script quiesces the service and resumes it even if capture fails. It archives a verified SQLite snapshot and the corresponding media and private files, stores the active image reference and Compose definition, and writes a SHA-256 sidecar. The default timer runs at 20:00 UTC. Install the provided service and timer for a deployment at `/srv/kiettran`, or update both installation paths for another location. Set `BACKUP_DAILY`, `BACKUP_WEEKLY` and `BACKUP_MONTHLY` on the host timer service to change retention. Keep routine backups and their integrity sidecars together. The backup excludes environment secrets and temporary import data, which have separate handling.

The restore command leaves the active service serving its current data and extracts a verified set under `.release/restore.*/data`. It checks the sidecar before extracting, accepts regular entries within the expected paths, and runs both SQLite integrity and foreign-key validation. Review the reported image and saved Compose configuration. Test the extracted set on a separate port or isolated host before authorizing a production data switch.

## Install a verified restore

Select the exact restore path printed by the command. The data switch below requires an authorized maintenance window and exclusive operator access. Verify registry access for the recorded digest before stopping the active service. Preserve the prior data directory for recovery.

```sh
cd /srv/kiettran
restored=/srv/kiettran/.release/restore.ID/data
image=$(sudo cat "$restored/release.txt")
sudo docker pull "$image"
sudo docker compose stop portfolio
sudo mv data "data-before-restore-$(date -u +%Y%m%dT%H%M%SZ)"
sudo mv "$restored" data
sudo install -d -m 0700 -o 65532 -g 65532 data/tmp
sudo env PORTFOLIO_IMAGE="$image" docker compose run --rm --no-deps -T \
  --entrypoint /app/portfolio-cli portfolio audit restore
sudo env PORTFOLIO_IMAGE="$image" docker compose up -d --no-build --wait portfolio
curl --fail --silent --show-error http://127.0.0.1:8080/readyz
```

Replace the example probe port with the actual `PORTFOLIO_PORT`. Check a known public page, published media and the owner login. On validation, update `.release/current-image` to the restored digest and record the date and archive in the host’s operations record. For any failed verification, leave the restored directory available for diagnosis, return the preserved data directory and old image to service, and investigate before repeating the cutover.
