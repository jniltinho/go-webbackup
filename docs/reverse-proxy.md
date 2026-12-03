# Behind a reverse proxy

This page explains how to put go-webbackup behind a reverse proxy that ends HTTPS: the three settings on the
go-webbackup side, the one thing the proxy must not change (the `Host` header), working examples for nginx and
Caddy, and what the console cannot know behind a proxy. To serve HTTPS from go-webbackup itself, see
[Standalone HTTPS](standalone-https.md).

![The browser speaks HTTPS to the proxy; the proxy speaks HTTP to go-webbackup on the loopback address, with the Host header unchanged](images/diagram-deploy-reverse-proxy.png)

## On the go-webbackup side

| Key | Value | Why |
|---|---|---|
| `tls_mode` | `off` | The proxy ends HTTPS; the console speaks HTTP to it |
| `addr` | `127.0.0.1:8080`, or the port published on the host's loopback address with Docker | Only the proxy should reach the console's port |
| `secure_cookie` | `true` | The console cannot see that the browser used HTTPS, so it has to be told to mark the session cookie `Secure` |

With the image:

```bash
docker run -d --name go-webbackup -p 127.0.0.1:8080:8080 -e GO_WEBBACKUP_SECURE_COOKIE=true -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
```

## What the proxy must do

- **Pass the `Host` header unchanged**, port included. Every request that changes something is checked: when the
  browser sends an `Origin` header, its host must be equal to the `Host` the console receives. A proxy that
  rewrites `Host` to the upstream's address makes every save, run and sign-out fail with
  `403 cross-origin request`.
- Pass the path unchanged, at the root of the site. The console and its API (`/api/…`) expect to be served from
  `/`: a sub-path such as `/backup/` is not supported.
- Allow long responses without buffering them to disk when backups are downloaded through the console: a download
  is a stream that lasts as long as the file.

No WebSocket and no special header are needed: the console polls the API with ordinary requests.

## nginx

```nginx
server {
    listen 443 ssl;
    server_name backup.example.com;

    ssl_certificate     /etc/ssl/backup.example.com/fullchain.pem;
    ssl_certificate_key /etc/ssl/backup.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $http_host;
        proxy_http_version 1.1;
        proxy_buffering off;
        proxy_read_timeout 3600s;
    }
}
```

`$http_host` is the header exactly as the browser sent it, which is what the check compares; `$host` drops the
port and breaks it when the site is not on port 443.

## Caddy

```caddyfile
backup.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Caddy passes `Host` unchanged by default and gets the certificate itself.

## Limits

- **There is no trusted-proxy setting.** The console does not read `X-Forwarded-For` or `X-Forwarded-Proto`: the
  address it records is the one of the connection. Behind a proxy, the audit trail shows the proxy's address for
  every entry, and the sign-in throttle that counts failures per address counts them all on that one address (20
  failed sign-ins a minute from all users together then answer 429). The per-user-name limit (5 a minute) is not
  affected.
- The console's security headers (`Content-Security-Policy`, `X-Frame-Options: DENY`,
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`) are sent by go-webbackup; it sends no
  `Strict-Transport-Security`, so add that one at the proxy.
- No sub-path, as said above.
- The health check of the image talks to the console directly on the loopback address and is not affected by the
  proxy.
