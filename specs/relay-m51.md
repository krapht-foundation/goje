# Relay hosting and matchmaking, M51

**Status:** Implemented in M51. See [RFC 0051](../rfcs/0051-m51-hosting-and-matchmaking.md).

This specification extends the [M16](relay-m16.md) and [M18](relay-m18.md) relay. Every route, message, and flag that those specifications define keeps its meaning, and a relay started with the old flags behaves as it did, except that the new per-address limits have defaults, which are listed below and can be set to zero to turn them off.

## Scope and ownership

The relay still never reads game messages. It adds knowledge of who is calling, in the form of a client address held in memory and not written to a log, and the key of a quick match. The server is [`cmd/relay/relay`](../cmd/relay/relay) and its program [`cmd/relay`](../cmd/relay/main.go). The client is [`netlink`](../netlink/netlink.go).

## Client address

- The client address is the peer address of the TCP connection. With `-proxy-header NAME`, it is the last comma-separated value of that header, which is the one a trusting proxy appended, when the header is present and is an IP address. If the header is absent or not an address, the peer address is used.
- An IPv4 address is its own key. An IPv6 address is keyed by its /64 prefix. An IPv4-mapped IPv6 address is the IPv4 address.
- Setting `-proxy-header` is a claim that the relay accepts connections only from that proxy. Otherwise a client chooses its own address.

## Per-address limits

All limits are checked before the WebSocket upgrade, and a refusal is an HTTP status with a short text body and a `Retry-After` header in seconds.

| Flag | Default | Limit and refusal |
| --- | --- | --- |
| `-max-conns` | 8192 | Open connections of all kinds on the relay. Beyond it, 503. |
| `-max-conns-per-ip` | 8 | Open connections from one address, spectators and pending resumes included. Beyond it, 429. A pair of players behind one address needs two, a spectator a third. |
| `-open-rate` | 20 | Rooms opened or matches begun per minute from one address, as a token bucket that holds the minute's worth. Beyond it, 429. Joins, watches, and resumes do not count. |
| `-strikes` | 20 | Strikes from one address within `-strike-window` before it is blocked. |
| `-strike-window` | 10m | The time over which strikes count. A strike older than this is forgotten. |
| `-ban` | 15m | How long a blocked address is refused. Refusal is 403. |
| `-block` | none | A CIDR network that is always refused with 403; repeat for more. |
| `-match-same-address` | off | Turns off the two quick-match rules about one address, below. For tests and local networks. |
| `-admin-public` | off | Allows `-admin` to bind an address that is not private. |
| `-track-max` | 65536 | Addresses the relay keeps counters for. When full, the least recently seen address with no open connection and no block is forgotten, and if none qualifies, the new address is refused with 503. |

A value of zero turns `-max-conns`, `-max-conns-per-ip`, `-open-rate`, and `-strikes` off. A static `-block` is checked first, then a block by strikes, then the limits.

Before a request is read, the relay also bounds raw TCP connections that it has accepted but not yet served: at most twice `-max-conns` in all, and, when `-proxy-header` is not set, twice `-max-conns-per-ip` for one peer address. Excess connections are closed at once. Every refusal carries `Connection: close`. A relay that is exposed directly still needs a firewall limit for volume.

### Browsers

A browser page can open a WebSocket to any relay, so the relay never lets a page cost its visitor. When `-origin` is set, a request whose `Origin` is not listed is refused with 403 before the address table is consulted, and costs no strike and no open-rate token. When `-origin` is empty, a request that carries an `Origin` header never earns a strike, for any cause. Programs send no `Origin` and are struck as below, so a program can add a header to avoid strikes when `-origin` is empty. Only a non-empty `-origin` closes that gap.

### Strikes

A strike is counted for the address of a connection when:

- a join, watch, or match request names a room or code that does not exist, or a seat that is taken (404 or 409);
- a resume presents a token that is unknown, or does not present one within 5 seconds, or closes before it does;
- a request fails the WebSocket handshake, such as a missing `Upgrade` header;
- a client breaks the wire contract, including a message that is oversized, empty, or not allowed for its role, or more than 16 control frames in a row;
- a connection is closed by the rate limit.

A connection that closes normally, is lost, or has its room expire is not struck. A strike is not counted for a refusal made by a limit above, so a refused client does not extend its own block. Reaching `-strikes` blocks the address, closes none of its open connections, and refuses new ones for `-ban`.

## Quick match

`GET /v2/match?key=KEY` upgrades to WebSocket as a v2 route. The key is 1 to 64 characters of `A-Z a-z 0-9 . _ - /`, and anything else is a 400.

- If a caller with the same key is waiting, the new caller joins that caller's room as the guest, slot 1, and the relay behaves as for `/v2/join`: both receive their Welcome, and the epoch begins.
- Otherwise the relay opens a v2 room for the caller as the host, slot 0, and lists it as waiting under the key. Waiting callers of one key are served in order of arrival.
- A waiting room stops waiting when its host is lost or leaves, when `-match-wait` (default 60s) passes since its Welcome, or when its guest joins by any route. A room that stops waiting because of time is closed as a room with no guest. A host that is lost while waiting may resume within the hold, as in any v2 room, but is no longer listed.
- A matched room is an ordinary v2 room. It has an invitation code and a spectator code in the Welcome, tokens, epochs, a rejoin hold, and the same timers. It counts against `-max-rooms`, and a match begun beyond it gets 503. A match begun counts against `-open-rate` whether it waits or joins.
- The relay keeps at most `-max-rooms` waiting rooms in total, at most one waiting room for each connection, and at most two for one client address, beyond which a match gets 429.
- A caller is never matched with a waiting room that was opened from its own client address. It waits as a host instead. `-match-same-address` turns this and the cap of two off.
- At most two resumes from one client address may wait for their token at once, beyond which a resume gets 429.

### Client

`netlink.Match(ctx, base, key)` dials `base + "/v2/match?key=" + escaped key`, where `base` is a `ws://` or `wss://` URL without a path, and returns the connection after its Welcome, as `Dial` does for `/v2/new`. `Conn.Slot` says whether the caller is the host or the guest. It works natively and in the browser.

## TLS

With `-tls-cert` and `-tls-key`, the relay serves `wss://` and `https://` on `-addr`. It requires TLS 1.2 or later, offers only HTTP/1.1 so the WebSocket upgrade works, and reads the files once at start. The two flags are given together or not at all. Without them the relay speaks plain `ws://` as before.

## Admin view

With `-admin ADDR`, a second HTTP server listens on ADDR with two routes and no authentication:

- `GET /healthz` returns 200 and `ok` while the relay accepts connections, and 503 once shutdown begins.
- `GET /stats` returns one JSON object: `uptime_seconds`, `rooms`, `waiting`, `connections`, `spectators`, `pending_resumes`, `tracked_addresses`, `blocked_addresses`, `goroutines`, and the counters since the start: `rooms_opened`, `matches_made`, `messages_forwarded`, `bytes_forwarded`, `rooms_closed` by reason (`left`, `lost`, `idle`, `join_window`, `rejoin`, `shutdown`, `violation`), and `refused` by reason (`max_rooms`, `max_conns`, `conns_per_ip`, `open_rate`, `blocked`, `bad_request`, `not_found`, `taken`).

The admin server binds only where the operator says. Its address must be loopback, private, unique-local, or link-local, or `localhost`, and the relay refuses to start otherwise unless `-admin-public` is given. It exposes no message, token, room code, or client address.

## Logging

The log has the events of M16 and M18 and adds: an address blocked, with the number of strikes, a block that ended, and a start line with the effective limits. A room that ends is logged with `reason=` set to the key of `rooms_closed` that counts it (`left`, `lost`, `idle`, `join_window`, `rejoin`, `shutdown`, or `violation`, or `none` for a room that never opened), and with `cause=` when a class of failure refines it: one of `timeout`, `reset`, `eof`, `violation`, `closed`, `other`, or a short phrase such as `rate limit`. A player that is lost or a spectator that leaves is logged with the same `cause=` classes. None of them is the text of a network error, which contains addresses. A refusal is logged as `request refused` with `reason=` set to the key of `refused`, for the first refusal of each reason in every 10 seconds, with `suppressed=` and the number of refusals of that reason since the last line when there were any; the check uses atomic counters and takes no lock, so a flood of refused requests cannot flood the log. The HTTP server's own error log is discarded. The log contains no address unless `-log-addr` is set, which adds the address to the block and unblock lines only. It never contains a token or a message.

## Load tool

`cmd/relayload` is a program that opens rooms on a relay and measures it. It has three modes:

- `-mode rooms`: `-rooms N` pairs of players, each sending `-rate` messages per second of `-size` bytes for `-duration`. A message carries a sequence number and the send time. The tool reports, over all rooms, messages sent and received, any lost, repeated, or reordered, connect time, and the 50th, 99th, and 99.9th percentile and maximum of the time from send to receipt.
- `-mode abuse`: one address that floods the relay with connections, bad joins, unknown tokens, oversized messages, and messages past the rate. It reports how it was refused or blocked. It is run alongside `rooms` to show their numbers do not change.
- `-mode match`: `-callers N` callers over `-keys K` keys, reporting the rooms made, any pair with different keys, and the time to match.

With `-stats URL`, it reads the relay's `/stats` before and after and prints the difference, and the relay process's CPU and memory if `-pid` is given. Its connections use `netlink` and set the proxy header named by `-proxy-header` to a different address for each player or abuser, so that one machine can stand for many addresses against a relay run with the same flag.

## Shutdown and message size

On shutdown the relay writes PeerLeft with a 2-second deadline, closes rooms in parallel, and forces the remaining connections closed after 2 seconds. `-max-message` is at most 1,048,576 bytes, and the relay refuses a larger value.

## Packaging

The repository holds a `Dockerfile` that builds `cmd/relay` into an image with the binary only and a non-root user, an example `systemd` service unit, and examples for a reverse proxy, each under `deploy/relay`. `docs/relay-hosting.md` explains the flags an operator sets, how to put the relay behind TLS, what to watch in `/stats`, and what the limits do and do not stop.

## Security review

The review of the relay, the WebSocket subset, and `netlink` is recorded in `docs/relay-security-review.md` as a table of findings with a severity, the fix or the reason it is accepted, and the test that covers the fix. Each finding that is fixed has a test.

## Verification

- `go test -race ./cmd/relay/...` covers each limit, strike, block, and refusal above; the address rules; the bound of the table; quick match with every case in the RFC; the counters of the admin view; and TLS with a generated certificate.
- `go test -race ./netlink` covers `Match` against a real relay.
- `node scripts/smoke-ws.mjs` gains a match between two pages in Chromium.
- `cmd/relayload` produces the numbers of the RFC, which are recorded there.
- The container image builds and serves a match.
- `make docs-check` and the checks of M1 to M50 pass.

## References

[RFC 0051](../rfcs/0051-m51-hosting-and-matchmaking.md), the [M16 relay](relay-m16.md), the [M18 relay](relay-m18.md), and the [WebSocket subset](websocket-m16.md).
