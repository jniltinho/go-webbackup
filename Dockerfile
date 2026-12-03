# syntax=docker/dockerfile:1
# go-webbackup all-in-one: the console, the worker and Redis under supervisord, with the dump tools and rclone.

# the two build stages run on the builder's own platform and cross-compile: no emulation for arm64
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN mkdir -p ../web/dist && npx vp build

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/web/dist ./web/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X go-webbackup/internal/server.Version=${VERSION}" -o /out/go-webbackup .

FROM rclone/rclone:1 AS rclone

FROM debian:bookworm-slim
# mariadb-client dumps MySQL and MariaDB; pg_dump comes from PGDG so the newest server version can be dumped
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl tzdata redis-server supervisor mariadb-client pigz \
 && install -d /usr/share/postgresql-common/pgdg \
 && curl -fsSL -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc https://www.postgresql.org/media/keys/ACCC4CF8.asc \
 && echo "deb [signed-by=/usr/share/postgresql-common/pgdg/apt.postgresql.org.asc] https://apt.postgresql.org/pub/repos/apt bookworm-pgdg main" > /etc/apt/sources.list.d/pgdg.list \
 && apt-get update \
 && apt-get install -y --no-install-recommends postgresql-client-18 \
 && apt-get purge -y curl && apt-get autoremove -y && rm -rf /var/lib/apt/lists/* \
 && useradd --uid 10001 --home-dir /data --shell /usr/sbin/nologin webbackup \
 && install -d -o webbackup -g webbackup /data
COPY --from=rclone /usr/local/bin/rclone /usr/local/bin/rclone
COPY --from=build /out/go-webbackup /usr/local/bin/go-webbackup
COPY docker/supervisord.conf /etc/go-webbackup/supervisord.conf
COPY --chmod=755 docker/entrypoint.sh /usr/local/bin/entrypoint.sh

ENV GO_WEBBACKUP_ADDR=0.0.0.0:8080 \
    GO_WEBBACKUP_DATA_DIR=/data \
    GO_WEBBACKUP_REDIS_ADDR=127.0.0.1:6379
USER webbackup
WORKDIR /data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=6s --start-period=20s --retries=3 CMD ["go-webbackup", "healthcheck"]
ENTRYPOINT ["entrypoint.sh"]
