# Install on Debian or Ubuntu

This how-to installs go-webbackup on a real machine, without Docker: the release binary in `/opt/go-webbackup`,
Redis and the dump tools from the distribution's packages, and two systemd services, one for the console and one
for the worker. It was run on Debian 12; the same commands apply to Debian 13 and Ubuntu 22.04 or later. For what
each piece is, see [Install the binary](install-binary.md); with Docker all of this is one container:
[Install with Docker](install-docker.md).

What ends up on the machine:

| Path | What |
|---|---|
| `/opt/go-webbackup/go-webbackup` | The binary (console and worker are the same file) |
| `/opt/go-webbackup/config.toml` | The configuration, readable by root and the service account |
| `/opt/go-webbackup/data/` | The database, the secret key, the generated password, local backups: everything to back up |
| `/etc/systemd/system/go-webbackup.service` | The console (`go-webbackup serve`) |
| `/etc/systemd/system/go-webbackup-worker.service` | The worker and the scheduler (`go-webbackup worker`) |

## 1. Install the packages

```bash
sudo apt update
sudo apt install -y redis-server mariadb-client postgresql-client pigz rclone curl ca-certificates
sudo systemctl enable --now redis-server
```

- `redis-server` is the job queue; the package listens on the loopback address only, which is what is wanted.
- `mariadb-client` brings `mariadb-dump` (it dumps MySQL servers too) and `postgresql-client` brings `pg_dump` and
  `pg_dumpall`. They are needed only for servers registered in **direct** mode; in SSH mode the dump runs with the
  tools of the database server.
- `pg_dump` refuses a server newer than itself. If your PostgreSQL servers are newer than the distribution's
  client, take the client from the PostgreSQL repository instead:

  ```bash
  sudo apt install -y postgresql-common
  sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y
  sudo apt install -y postgresql-client-18
  ```

- `rclone` is needed for S3 and rclone destinations (a local directory needs none). The distribution's package
  works; a provider missing from its list means it is old: install the current `.deb` from
  <https://rclone.org/downloads/>.

## 2. Create the account and the directories

```bash
sudo useradd --system --home-dir /opt/go-webbackup/data --shell /usr/sbin/nologin webbackup
sudo install -d -o root -g root -m 0755 /opt/go-webbackup
sudo install -d -o webbackup -g webbackup -m 0750 /opt/go-webbackup/data
```

The services run as `webbackup`, an account that cannot sign in and owns nothing but the data directory.

## 3. Download the release

```bash
VERSION=0.1.0
ARCH=$(dpkg --print-architecture)
cd /tmp
curl -fsSLO https://github.com/jniltinho/go-webbackup/releases/download/v$VERSION/go-webbackup_${VERSION}_linux_$ARCH.tar.gz
curl -fsSLO https://github.com/jniltinho/go-webbackup/releases/download/v$VERSION/checksums.txt
sha256sum -c checksums.txt --ignore-missing
sudo tar -xzf go-webbackup_${VERSION}_linux_$ARCH.tar.gz -C /opt/go-webbackup --no-same-owner go-webbackup config.toml.example
/opt/go-webbackup/go-webbackup version
```

`VERSION` is the release without the `v`; the newest one is on the
[releases page](https://github.com/jniltinho/go-webbackup/releases/latest). `sha256sum` must answer `OK`.

## 4. Write the configuration

```bash
sudo tee /opt/go-webbackup/config.toml > /dev/null <<'EOF'
addr = "127.0.0.1:8080"
data_dir = "/opt/go-webbackup/data"
redis_addr = "127.0.0.1:6379"
timezone = "Local"
EOF
sudo chown root:webbackup /opt/go-webbackup/config.toml
sudo chmod 0640 /opt/go-webbackup/config.toml
```

`timezone = "Local"` follows the machine's time zone (`timedatectl`); a name such as `"America/Sao_Paulo"` fixes
it. Every other key is in `/opt/go-webbackup/config.toml.example` and in
[Deployment](deployment.md#configuration-keys).

## 5. Install and start the services

```bash
sudo curl -fsSL -o /etc/systemd/system/go-webbackup.service https://raw.githubusercontent.com/jniltinho/go-webbackup/main/deploy/systemd/go-webbackup.service
sudo curl -fsSL -o /etc/systemd/system/go-webbackup-worker.service https://raw.githubusercontent.com/jniltinho/go-webbackup/main/deploy/systemd/go-webbackup-worker.service
sudo systemctl daemon-reload
sudo systemctl enable --now go-webbackup go-webbackup-worker
```

The two units are in the repository under [`deploy/systemd`](../deploy/systemd). Check them:

```bash
systemctl status go-webbackup go-webbackup-worker --no-pager
sudo -u webbackup /opt/go-webbackup/go-webbackup healthcheck --config /opt/go-webbackup/config.toml && echo healthy
```

`healthcheck` answers only when the console, the database, Redis and the worker are all up.

## 6. Sign in

The console listens on <http://127.0.0.1:8080>. The first start created the user `admin` with a generated password:

```bash
sudo cat /opt/go-webbackup/data/admin-password.txt
```

From here on it is the same as with Docker: [make the first backup](install-docker.md#3-make-the-first-backup).

To reach the console from other machines, either put a reverse proxy in front of it
([Behind a reverse proxy](reverse-proxy.md)) or let it serve HTTPS itself
([Standalone HTTPS](standalone-https.md)): set `addr = "0.0.0.0:8443"` and `tls_mode = "self-signed"` in
`config.toml`, then `sudo systemctl restart go-webbackup`. For a port below 1024, remove the `#` from the
`AmbientCapabilities` line of `go-webbackup.service`.

## Backups in a local directory

The units let the services write **only** inside `/opt/go-webbackup/data` (`ProtectSystem=strict`). A
local-directory destination under it, such as `/opt/go-webbackup/data/backups`, works as it is. For a directory
elsewhere, create it for the service account and open it to both units:

```bash
sudo install -d -o webbackup -g webbackup -m 0750 /srv/backups
for u in go-webbackup go-webbackup-worker; do
  sudo install -d /etc/systemd/system/$u.service.d
  printf '[Service]\nReadWritePaths=/srv/backups\n' | sudo tee /etc/systemd/system/$u.service.d/backups.conf > /dev/null
done
sudo systemctl daemon-reload
sudo systemctl restart go-webbackup go-webbackup-worker
```

Without this, the destination's test fails with a read-only file system error.

## Day to day

| | |
|---|---|
| Follow the logs | `journalctl -u go-webbackup -u go-webbackup-worker -f` |
| Restart after a change of `config.toml` | `sudo systemctl restart go-webbackup go-webbackup-worker` |
| Stop | `sudo systemctl stop go-webbackup-worker go-webbackup` |
| List the users | `sudo -u webbackup /opt/go-webbackup/go-webbackup user list --config /opt/go-webbackup/config.toml` |
| Reset a password | `sudo -u webbackup /opt/go-webbackup/go-webbackup user passwd admin --config /opt/go-webbackup/config.toml` |

Always run the command line as `webbackup` (`sudo -u webbackup`): a file created in the data directory by root
would stop the services from reading it. Stopping the worker waits up to a minute for the dump in progress to be
handed back to the queue; it resumes at the next start.

**Back up the console itself**: stop the two services, copy `/opt/go-webbackup/data` and `config.toml`, start
them again. The database and the secret key must be kept together ([Deployment](deployment.md)).

**Upgrade**: stop the two services, extract the new archive over the binary as in step 3, start them. The
database is migrated by the first start.

**Remove**:

```bash
sudo systemctl disable --now go-webbackup-worker go-webbackup
sudo rm -f /etc/systemd/system/go-webbackup.service /etc/systemd/system/go-webbackup-worker.service
sudo rm -rf /etc/systemd/system/go-webbackup.service.d /etc/systemd/system/go-webbackup-worker.service.d
sudo systemctl daemon-reload
```

`/opt/go-webbackup` (with every credential and local backup in `data/`) and the account `webbackup` are left for
you to remove.
