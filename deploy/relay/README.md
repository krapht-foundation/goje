# Relay deployment files

These files run `cmd/relay` for a studio. The [relay hosting guide](../../docs/relay-hosting.md) explains every choice and flag, and the [M51 specification](../../specs/relay-m51.md) defines the behavior.

| File | Purpose |
| --- | --- |
| `Dockerfile` | Builds a small image holding only the relay, run as a non-root user. Build it from the repository root with `make relay-image` or `docker build -f deploy/relay/Dockerfile -t goje-relay .`. The image listens on port 8080 and takes further flags after the image name. |
| `relay.service` | A hardened `systemd` unit that runs the relay behind a proxy on the loopback address. |
| `Caddyfile` | A Caddy reverse proxy that terminates TLS. |
| `nginx.conf` | An nginx reverse proxy that terminates TLS. |

Both proxy examples set `X-Real-IP` to the client address, so start the relay with `-proxy-header X-Real-IP` and let it accept connections only from the proxy.
