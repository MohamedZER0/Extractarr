# Extractarr · 0.1.0 preview

Extract archives from an existing NAS folder using a native web UI. Go runs a single background worker and records jobs in SQLite. React renders live updates from Server-Sent Events. This preview targets Linux AMD64 and disposable data.

![Dashboard](docs/dashboard.png)

## Try it locally

Use Docker Engine with Compose v2 and BuildKit. Start from a fresh checkout. The following creates two **new** directories. Grant user and group 568 access through your dataset ACL instead if appropriate.

```sh
sudo install -d -o 568 -g 568 -m 0750 config sandbox
cp .env.example .env
chmod 600 .env
# Set ADMIN_PASSWORD to a long random value in .env
docker compose up --build -d --wait
```

Compose binds 127.0.0.1:30171. Use HTTPS via a reverse proxy preserving Host and the original Origin header, disable response buffering for /api/events and forward the site at /. For a temporary loopback-only HTTP test set ALLOW_HTTP=true in .env before starting. Sign in with the admin password at http://127.0.0.1:30171 for that test. Keep Secure cookies enabled behind TLS. Do not expose the application directly to the internet.

Place disposable archives in sandbox before testing. Open **Browse files → /games**, click an archive or check several, choose a named subfolder or **Extract here**, and queue. A password applies to the selection. Supply missing passwords from the queue. Passwords are held in server memory until each attempt ends. Restarting invalidates sessions and loses passwords. Use separate requests for different passwords. No originals are deleted.

![File browser](docs/files.png)
![Confirmation](docs/dialog.png)

## TrueNAS SCALE

Build on AMD64 with `docker build -t extractarr:preview .`. Transfer the local image to your Docker host using `docker save` and `docker load` if necessary. No registry image has been published. Create dedicated /mnt/Apps/extractarr/config and /mnt/Apps/extractarr/sandbox datasets with UID/GID 568 read/write access. Edit the empty ADMIN_PASSWORD in [truenas.yaml](truenas.yaml) privately, then use the custom application YAML on Docker-based SCALE. Restrict port 30171 to your TLS proxy. The database belongs on local persistent storage. Back up the config dataset with the app stopped.

Only the disposable dataset is exposed as /games for testing. Later, authorized administrators can bind existing directories to /games and /media and set ROOTS=/games,/media. Never bind host root, a Docker socket, secrets or the config dataset as extraction roots. Use trusted directories without concurrent untrusted writers, nested mounts or hard links to outside data. Set quotas. Do not point this preview at irreplaceable data.

## Engine and safety

The official [7-Zip Linux release](https://github.com/ip7z/7zip/releases/tag/26.07) includes RAR decoding and accepts passwords on stdin. The static 7zzs binary is installed as 7zz. Debian archive packages can omit RAR support. Go's archive/tar gives typed streaming access to tar entries so link and special file types can be rejected. See [upstream license](notices/7zip.txt) including the unRAR restriction. The image includes notices and corresponding upstream source under /app/notices. The unRAR code may not be used to develop a RAR-compatible archiver.

The browser groups filename candidates. Extraction opens regular files relative to a pinned directory descriptor with no symlink traversal. The decoder receives only selected volume descriptors and emits bytes to stdout. Go writes new regular files into a private destination-side staging directory. It checks sizes, available CRCs and decoder exit status before publishing. No archive permissions, owners or link metadata are restored. Publication uses Linux RENAME_NOREPLACE. Subfolders publish in one rename. Extract here preflights conflicts and publishes one top-level entry at a time. A crash or concurrent change can leave partial results. Inspect the destination before retrying. Cancellation stops before publication. Interrupted jobs restart from the beginning only on retry. Inspect hidden .extractarr-* staging directories manually after a crash with the worker stopped.

Limits include one worker, 900 volumes, 100,000 entries, 16 MiB listing, 1 TiB output, a 2000× ratio allowance plus 64 MiB, 512 MiB free-space reserve, 48 hours per job and container resource limits. Compression streams and tar may lack totals. Checks are conservative and cannot guarantee integrity for formats lacking checksums. Multiple nonempty members without independent CRCs, malformed metadata, some exotic filenames, links and unsupported methods may fail. Missing final parts may only be detected during decoding. Treat the native decoder as trusted code and keep it updated. Admin access grants access to all configured roots. The admin environment variable is visible to Docker administrators.

## Development checks

Use Go 1.25 with CGO, GCC, 7zz 26.07 on PATH, Node 22 and npm. Run `go test -race ./...`, `go vet ./...`, `npm ci` and `npm run build`. For integration tests use fresh empty disposable config and sandbox folders writable by UID 568 and by the fixture generator. Export ADMIN_PASSWORD and ALLOW_HTTP=true in the test shell. Run:

```sh
python3 tests/fixtures.py
docker compose up --build -d --wait
bash tests/formats.sh
python3 tests/recovery.py
python3 tests/safety.py
npx playwright install chromium
npm test
docker compose down
```

The format tests use generated data plus libarchive v3.8.1 BSD test archives. They cover ZIP, 7z, encrypted headers, split 7z, tar, tar.gz, tar.bz2, tar.xz, gzip, bzip2, xz, RAR5 and multipart RAR including legacy naming. Legacy naming uses renamed volumes. Playwright exercises a forced ZIP64 local header and closes the tab mid-job. These samples do not establish compatibility with all producers or multi-terabyte archives.

CI builds a preview and SHA tag locally. Reserve semantic tags for approved releases. No automated publication or latest tagging. Custom destinations, archive previews, a vault, advanced queue controls, deletion, storage management and production hardening remain outside this preview.
