# Screenshots

Every screen of the console, taken from the demo with fictitious data (`docker/demo/compose.yaml`), in the default
light theme (Steel) unless the name says otherwise. 1600 × 900 at twice the density (the run in progress: 1920 × 1080).

| | |
|---|---|
| **Sign in**<br>![Sign in](01-login.png) | **Dashboard**<br>![Dashboard](02-dashboard.png) |
| **Servers**<br>![Servers](03-servers.png) | **New server**<br>![New server](04-new-server.png) |
| **Storage destinations**<br>![Storage](05-storage.png) | **New destination (rclone)**<br>![New destination](06-new-destination.png) |
| **Jobs and runs**<br>![Jobs and runs](07-jobs.png) | **New job**<br>![New job](08-new-job.png) |
| **A run in progress**<br>![A run in progress](09-job-running.png) | **Run detail and log**<br>![Run detail](10-run-detail.png) |
| **Backups**<br>![Backups](11-backups.png) | **Audit**<br>![Audit](12-audit.png) |
| **Audit entry**<br>![Audit entry](13-audit-entry.png) | **Users**<br>![Users](14-users.png) |
| **Settings**<br>![Settings](15-settings.png) | **Settings: e-mail**<br>![Settings: e-mail](16-settings-mail.png) |
| **Theme menu**<br>![Theme menu](17-themes.png) | **Portuguese (pt-BR)**<br>![Portuguese](18-portuguese.png) |
| **Windows XP theme**<br>![Windows XP](19-theme-windows-xp.png) | **Mac OS Dark theme**<br>![Mac OS Dark](20-theme-macos-dark.png) |
| **Matrix theme**<br>![Matrix](21-theme-matrix.png) | **Windows 98 theme**<br>![Windows 98](22-theme-windows-98.png) |

## Taking them again

The pictures come from a throwaway demo: the console, a MariaDB, a MySQL and a PostgreSQL server and an S3 store, all
on this machine, filled with sample data. Google Chrome must be installed (the script drives it with Playwright).

```bash
VERSION=0.1.0 docker compose -f docker/demo/compose.yaml up -d --build
scripts/demo-seed.sh                                   # sample databases, servers, destinations, jobs and runs
cd frontend && npm ci
node tests/visual/docs-shots.mjs ../docs/screenshots   # a second argument picks another main theme
docker compose -f docker/demo/compose.yaml down -v
```

The run in progress (`09`) is drawn from a fixture inside the script: the demo's databases are dumped too fast to
catch one on the way.
