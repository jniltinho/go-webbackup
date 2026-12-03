# Standalone HTTPS

This page explains how go-webbackup serves HTTPS by itself, with no proxy in front: the two modes (`self-signed`
and `cert`), the keys each one needs, what is generated and where, and what it does not do. To let nginx or Caddy
end HTTPS instead, see [Behind a reverse proxy](reverse-proxy.md).

![The browser reaches go-webbackup over HTTPS directly; the certificate is either generated on the first start or the one you give](images/diagram-deploy-standalone-https.png)

## The modes

`tls_mode` (variable `GO_WEBBACKUP_TLS_MODE`) decides what the console's port speaks.

| `tls_mode` | The port speaks | Certificate |
|---|---|---|
| `off` (default) | HTTP | none; use it on the loopback address or behind a proxy that ends HTTPS |
| `self-signed` | HTTPS | generated on the first start and reused afterwards; browsers show a warning to accept |
| `cert` | HTTPS | yours: `tls_cert_file` and `tls_key_file` |

With either HTTPS mode the session cookie is marked `Secure` automatically; `secure_cookie` needs no setting. TLS
1.2 is the oldest version accepted.

## A self-signed certificate

```bash
docker run -d --name go-webbackup -p 8443:8080 -e GO_WEBBACKUP_TLS_MODE=self-signed -e GO_WEBBACKUP_TLS_HOSTS=backup.example.com -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
```

Open `https://backup.example.com:8443` and accept the certificate.

| | |
|---|---|
| Files | `tls-cert.pem` and `tls-key.pem` in the data directory, the key readable by the process's account only |
| Key | ECDSA P-256 |
| Validity | five years from the day it was generated |
| Names in it | `localhost`, `127.0.0.1`, `::1`, the host name of the machine (or container), and every entry of `tls_hosts` |

`tls_hosts` (variable `GO_WEBBACKUP_TLS_HOSTS`) is a comma-separated list of extra names and addresses, for example
`backup.example.com,192.0.2.10`.

The certificate is generated **once**. A later change to `tls_hosts` does not rewrite it: delete `tls-cert.pem`
and `tls-key.pem` from the data directory and restart, and a new one is generated with the new names. The same
applies when it expires.

## Your own certificate

In `config.toml`:

```toml
addr = "0.0.0.0:8443"
tls_mode = "cert"
tls_cert_file = "/etc/go-webbackup/fullchain.pem"
tls_key_file = "/etc/go-webbackup/privkey.pem"
```

or with the image, the two files mounted read-only:

```bash
docker run -d --name go-webbackup -p 443:8080 -e GO_WEBBACKUP_TLS_MODE=cert -e GO_WEBBACKUP_TLS_CERT_FILE=/certs/fullchain.pem -e GO_WEBBACKUP_TLS_KEY_FILE=/certs/privkey.pem -v /etc/ssl/backup:/certs:ro -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
```

Both files are PEM, and both keys are required: the start is refused when one is missing. The files must be
readable by the account that runs `serve` (uid 10001 in the image). The certificate is read when `serve` starts, so
restart it after a renewal.

## The health check

`go-webbackup healthcheck` follows `tls_mode`: it asks `https://127.0.0.1:<port>/api/health` when HTTPS is on, and
accepts the console's own certificate there, since its name cannot be checked on the loopback address. The image's
health check therefore keeps working in every mode.

## Limits

- One port, one protocol: with HTTPS on there is no HTTP listener, and no redirect from HTTP to HTTPS.
- No ACME: go-webbackup does not ask Let's Encrypt (or anyone) for a certificate, and does not renew one. Use
  `cert` with files another tool renews, or a reverse proxy that does it.
- No `Strict-Transport-Security` header is sent; a proxy can add it.
- This is the console's HTTPS only. The connection to each database server has its own TLS setting, per server:
  see [Servers and jobs](servers-and-jobs.md#tls-to-the-database).
