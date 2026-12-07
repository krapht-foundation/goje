# Host a relay

This guide is for a studio operator who runs a relay for a shipped game. It explains what the relay is, how to run it, what to set, what its limits stop, and what to watch. The [online play guide](online.md) covers the game side. The exact behavior is defined by the [M51 specification](../specs/relay-m51.md), which extends the [M16](../specs/relay-m16.md) and [M18](../specs/relay-m18.md) relay specifications and the [WebSocket subset](../specs/websocket-m16.md). [RFC 0051](../rfcs/0051-m51-hosting-and-matchmaking.md) records why.

## What the relay is and is not

The relay pairs two players by a room code, or by a quick-match key, and forwards each player's messages to the other without reading them. It knows nothing about your game. It holds rooms in memory only.

It is not an authority. It has no accounts, no authentication, no ranking, no regions, no lobby list, and no moderation. It cannot tell whether two players run the same build of your game, so your game puts that in the match key. Anyone who can reach it can open rooms, and the limits below bound what one address can cost, not what many addresses can. Several relays do not share rooms, and nothing survives a restart.

## Choose a setup

| Setup | Use it when | How |
| --- | --- | --- |
| Container behind a proxy | You already run containers and a proxy. | Build the image with `make relay-image`, publish its port 8080 only to the proxy, and use [`Caddyfile`](../deploy/relay/Caddyfile) or [`nginx.conf`](../deploy/relay/nginx.conf) from [`deploy/relay`](../deploy/relay/README.md). |
| Service behind a proxy | You run a single Linux host. | Build `cmd/relay`, copy it to `/usr/local/bin/relay`, and install [`relay.service`](../deploy/relay/relay.service). |
| Relay with its own TLS | You have no proxy and one host. | Run the relay with `-tls-cert` and `-tls-key`. A proxy is the better choice when you already run one, because it renews certificates without a restart and absorbs volume. |

A page loaded over HTTPS can connect only to `wss://`, so every public relay needs TLS from a proxy or from the relay itself. The relay speaks plain `ws://` without it.

The image holds only the relay, runs as a non-root user, listens on port 8080, and starts with `-addr :8080`. Its entry point has no `-proxy-header`. Behind a proxy, a relay without that flag sees only the proxy's address, so every player shares one budget and the per-address limits act on everyone together. Pass the flags after the image name, and publish the port to the loopback address so that only a proxy on the same host can reach it:

```sh
docker run -d -p 127.0.0.1:8080:8080 goje-relay -proxy-header X-Real-IP -max-rooms 1000
```

Give `-p 8080:8080` instead only when players reach the relay directly, and then do not pass `-proxy-header`.

## Flags

A duration is written like `30s` or `2m`. Flags of the M16 and M18 specifications keep their meaning.

### Listening and TLS

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `:8080` | TCP address to listen on. Use `127.0.0.1:8080` behind a proxy on the same host. |
| `-tls-cert`, `-tls-key` | none | Serve `wss://` and `https://` on `-addr`, with TLS 1.2 or later and HTTP/1.1 only. Give both or neither. The files are read once at start. |
| `-origin` | any | Allowed browser origin such as `https://play.example.com`; repeat for more. Programs send no `Origin` and are always allowed. A browser that is not listed gets 403. Set it when you serve a web build. A request with a refused `Origin` gets 403 and never earns a strike, and no request that carries an `Origin` earns strikes, because a browser cannot be blamed for a hostile page. |

### Rooms and messages

| Flag | Default | Meaning |
| --- | --- | --- |
| `-max-rooms` | 256 | Rooms open at once, including rooms waiting for a guest and matches. A room beyond it gets 503. |
| `-join-window` | 2m | A room with no guest this long after its Welcome is closed. |
| `-idle` | 30s | A paired room with no forwarded message this long is closed. |
| `-rate` | 240 | Messages per second per connection. A connection over it is closed. |
| `-max-message` | 2048 | Largest client message in bytes. Clients built with `netlink` accept forwarded messages of up to 2049 bytes, so a larger value needs matching clients. |
| `-rejoin` | 30s | How long a v2 room holds a lost player's slot. |
| `-max-pending` | 64 | Resumes waiting to present their token. |
| `-view-queue` | 64 | Messages a spectator may fall behind before it is dropped. |
| `-match-wait` | 60s | How long a quick-match host waits for a partner. |

### Per-address limits

Each limit is checked before the WebSocket upgrade, and a refusal is an HTTP status with a short body and a `Retry-After` header. Zero turns off `-max-conns`, `-max-conns-per-ip`, `-open-rate`, and `-strikes`.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-max-conns` | 8192 | Open connections of all kinds. Beyond it, 503. |
| `-max-conns-per-ip` | 8 | Open connections from one address, spectators and pending resumes included. Beyond it, 429. A pair of players behind one address needs two, a spectator a third. |
| `-open-rate` | 20 | Rooms opened or matches begun per minute from one address. Beyond it, 429. Joins, watches, and resumes do not count. |
| `-strikes` | 20 | Strikes from one address within `-strike-window` before it is blocked. |
| `-strike-window` | 10m | The time over which strikes count. |
| `-ban` | 15m | How long a blocked address is refused with 403. |
| `-block` | none | A CIDR network that is always refused with 403; repeat for more. |
| `-track-max` | 65536 | Addresses the relay keeps counters for. When the table is full, the least recently seen address is forgotten, but only its strike count and open-rate bucket are lost: a block and an address with an open connection are never evicted. If every address is protected like that, the new address is refused with 503. |

### Proxy, admin, and logging

| Flag | Default | Meaning |
| --- | --- | --- |
| `-proxy-header` | none | Name of the header in which a trusted proxy puts the client address. |
| `-admin` | none | Address of the admin server, which serves `/healthz` and `/stats` without authentication. The relay refuses an address that is not private unless `-admin-public` is also given. |
| `-log-addr` | off | Add the client address to the lines for a block and an unblock. |

Run `relay -h` to see the flags of your build.

## The client address and the proxy header

The relay limits and blocks by client address. By default, that is the peer address of the TCP connection. Behind a proxy, that is the proxy's address, so every player would share one budget. Set `-proxy-header NAME` so the relay reads the address from the header that your proxy sets. The relay uses the last comma-separated value, which is the one a trusting proxy appended, and falls back to the peer address if the header is absent or is not an address. An IPv4 address is its own key, an IPv6 address is keyed by its /64 prefix, and an IPv4-mapped IPv6 address is the IPv4 address.

The example proxies set `X-Real-IP` to the address they saw and replace any value a client sent, so run the relay with `-proxy-header X-Real-IP`.

Setting `-proxy-header` is a claim that the relay accepts connections only from that proxy. If a client can reach the relay directly, it can send the header itself, choose a new address for every connection, and escape every per-address limit and block. The relay does not limit raw TCP connections before it has read the request, beyond a small headroom, so when it is exposed directly, add firewall limits on connections per address. Bind `-addr` to `127.0.0.1` or a private address, or filter the port with a firewall or a container network, so that only the proxy can connect. Do not set the flag when the relay is reachable directly.

## What the per-address limits stop

The limits stop one address from holding thousands of connections, from opening rooms or matches in a flood, and from guessing room codes. A strike is counted for a join, watch, or match that names a room or code that does not exist or a seat that is taken, for a resume with an unknown token or none in time, for a break of the wire contract such as an oversized or empty message, and for a connection that the rate limit closed. After `-strikes` strikes within `-strike-window`, the address is refused for `-ban`. A well-behaved client is never struck, and a closed, lost, or expired connection is not a strike.

They do not stop:

- **Many addresses.** An attacker with many addresses, or an IPv6 network larger than a /64, pays each address separately. Use the proxy's own limits and `-block` for what you can name, and `-max-rooms` and `-max-conns` bound the total.
- **A shared address.** Many players behind one carrier-grade NAT or one office share a budget, and the defaults suit a home or an office. If your players share addresses, raise `-max-conns-per-ip` and `-open-rate`, and watch `refused` in `/stats`.
- **Forgotten bans.** When the table is full, the relay forgets the least recently seen idle address, and a ban restarts from nothing after a restart.
- **Bad players in a room.** The relay does not read messages, so it cannot judge what a player sends within the limits.

## Quick match

A game pairs strangers with `netlink.Match(ctx, base, key)`, where `base` is a `ws://` or `wss://` URL without a path. The key is 1 to 64 characters of `A-Z a-z 0-9 . _ - /`. The first caller with a key waits as the host, and the next caller with the same key joins as the guest. Waiting callers of one key are served in order of arrival. The relay cannot tell what a key means, so a game builds it from everything that must be equal for a match to work: the game's name, the version of its protocol, and its mode, such as `outpost/3/duel`. Two builds that cannot play together must give different keys. One address holds at most 2 waiting match rooms, and a caller is never matched with a room from its own address, so one person cannot pair with themselves; `-match-same-address` lifts the second rule for tests and for a LAN where players share an address. A waiting host gives up after `-match-wait`, and a matched room is an ordinary v2 room that can be resumed and watched and that counts against `-max-rooms`.

## Watch the relay

With `-admin ADDR`, a second server answers `GET /healthz`, which is 200 with `ok` while the relay accepts connections and 503 after shutdown begins, and `GET /stats`, which is one JSON object. It has no authentication, so bind it to `127.0.0.1` or a private address, and never publish it through the proxy. It shows no message, token, room code, or client address.

The fields of `/stats` are:

- Current values: `uptime_seconds`, `rooms`, `waiting`, `connections`, `spectators`, `pending_resumes`, `tracked_addresses`, `blocked_addresses`, and `goroutines`.
- Counters since the start: `rooms_opened`, `matches_made`, `messages_forwarded`, `bytes_forwarded`.
- `rooms_closed` by reason: `left`, `lost`, `idle`, `join_window`, `rejoin`, `shutdown`, `violation`.
- `refused` by reason: `max_rooms`, `max_conns`, `conns_per_ip`, `open_rate`, `blocked`, `bad_request`, `not_found`, `taken`.

Poll `/healthz` for liveness. Watch and alert on:

- `rooms` near `-max-rooms` and `connections` near `-max-conns`, which means you need more capacity or a second relay.
- A rise of `refused.max_rooms` or `refused.max_conns`, which means real players are being turned away.
- A rise of `refused.conns_per_ip` or `refused.open_rate` that matches support complaints, which means shared addresses need higher limits.
- A rise of `blocked_addresses`, `refused.blocked`, `refused.not_found`, or `rooms_closed.violation`, which points to guessing or a broken client build.
- `tracked_addresses` near `-track-max`, which means bans can be forgotten.
- `goroutines` and the process memory growing while `rooms` does not, which is a leak and a reason to report a bug.
- A fall of `matches_made` while callers wait, and a rise of `rooms_closed.join_window`, which says that players do not find each other.

Every refusal is also logged, at most once for each reason in each 10 seconds, so the log shows that players are being turned away but the `refused` counters give their number. [The refusal table](#refusals-counted-and-logged) lists the lines.

## Logs and privacy

The relay logs to standard error with `log/slog`: its start line with the effective limits, rooms opening, pairing, and closing with their code, a close reason, and a cause, refusals with their reason, an address blocked with its number of strikes, and a block that ended. It never logs raw error text, a message, or a token. It logs no client address unless you set `-log-addr`, which adds the address to the block and unblock lines only. A room code in a log is enough to join that room while it waits for a guest, so treat logs as sensitive, and if you set `-log-addr`, treat an address as personal data under the laws that apply to your players. Your proxy has its own access log, which holds addresses; set its retention on purpose.

### Close reasons in the log and in `/stats`

A closed room is logged as `room closed room=CODE reason=WORD cause=WORD`. The `reason` is the key of `rooms_closed` that counts the room, so a log line and a counter name the same event with the same word. The `reason` of a room that never opened, because its upgrade failed, is `none`, and `rooms_closed` does not count it. The `cause` says in more detail what ended the room and is left out when there is nothing to add, for an expired or a shut down room. The lines `player lost`, `resume rejected`, and `spectator left` of a v2 room carry a `cause` as well. The words `left`/`closed`, `lost`/`eof`, `join_window`, `idle`, `shutdown`, and `none`/`upgrade failed` below were observed by running the relay with short `-idle` and `-join-window` values and by killing and closing clients; the other rows were read from the code and not triggered.

| Log `reason` | `rooms_closed` | `cause` | What happened |
| --- | --- | --- | --- |
| `left` | `left` | `closed`, or `ended` for a v2 room that a player ended | A player sent a WebSocket close frame, as `netlink`'s `Close` does. The other player is told first. |
| `lost` | `lost` | `eof`, `reset`, `timeout`, or `other` | A player's connection ended without a close frame, or a message could not be forwarded to a player. A killed process gave `eof`. The other player is told that the player left. |
| `lost` | `lost` | `welcome failed`, `host unreachable` | The relay could not write to a connection while pairing. |
| `violation` | `violation` | `violation`, `empty message`, `rate limit`, or `protocol violation` (v2) | A message was larger than `-max-message` or broke the WebSocket subset, was empty, or the connection went over `-rate`. The address earns a strike. |
| `join_window` | `join_window` | none | The room had no guest within `-join-window`. |
| `idle` | `idle` | none | A paired room forwarded no message for `-idle`. |
| `rejoin` | `rejoin` | none | A v2 room's lost player did not resume within `-rejoin`. |
| `shutdown` | `shutdown` | none | The relay stopped and closed the room. |
| `none` | none | `upgrade failed`, `welcome failed` | The connection never became a room, and the reserved room code is released. `rooms_opened` did not count it. |

### Refusals: counted and logged

A refused request moves one field of `refused` in `/stats` and is logged as `request refused reason=KEY`, where `KEY` is that field's name. A request that is refused for a reason that was logged less than 10 seconds before moves the counter only, and the next line that is logged for the reason carries `suppressed=N`, the number of refusals that were not logged. One client can therefore make at most one line for each reason in each 10 seconds. In a run with a relay at `-max-rooms 1`, three requests for a second room moved `refused.max_rooms` from 0 to 3 and wrote one line, `request refused reason=max_rooms`; an unknown room wrote `request refused reason=not_found`; a second guest for a full room wrote `reason=taken`; and with `-open-rate 3`, the refusals after the first wrote `reason=open_rate suppressed=2` once the 10 seconds had passed. This table lists them all:

| Refusal | Status | `refused` field and log `reason` | Extra log fields |
| --- | --- | --- | --- |
| The relay holds `-max-rooms` rooms | 503, no `Retry-After` | `max_rooms` | none |
| A room code that no open room has | 404 | `not_found` | none. It earns a strike. |
| A room that already has its guest | 409 | `taken` | none. It earns a strike. |
| The relay holds `-max-conns` connections, or the address table is full of protected addresses | 503, with `Retry-After` | `max_conns` | none |
| An address over `-max-conns-per-ip` | 429 | `conns_per_ip` | none |
| An address over `-open-rate` | 429 | `open_rate` | none |
| A blocked address | 403 | `blocked` | none. The block itself is logged once as `address blocked strikes=N`. |
| A browser origin that is not in `-origin` | 403 | `bad_request` | `cause=origin` |
| A request that is not a valid WebSocket upgrade | 400 | `bad_request` | `route=new` or `route=join`, and `cause=violation` for a plain HTTP request. For `/new`, also `room closed reason=none cause="upgrade failed"`. |

Of these, the `max_rooms`, `not_found`, `open_rate`, `bad_request` with `cause=origin`, and `bad_request` with `cause=violation` lines, and the `taken` line, were observed. A request to `/new` is checked against `-max-rooms` before its upgrade is, so a plain HTTP request to a relay that is full is counted as `max_rooms`, and the same request to a relay that is not full is counted as `bad_request`. The `Retry-After` column is from the code.

## Measured capacity

These numbers come from `cmd/relayload` on an Apple M4 Pro with 12 cores and 24 GiB of memory, macOS, Go 1.27.4, with the relay and the tool on the same machine over loopback. The relay ran with `-proxy-header X-Forwarded-For -max-rooms 2000` and its other limits at their defaults. Each player sent 64-byte messages for 60 seconds, so a room carries twice its rate in messages each second. Latency is from send to receipt and includes up to 5 ms of the tool's own polling. The tool and the relay share the machine's cores, so a relay alone on a host would do better, which this guide has not measured.

| Run | Lost, repeated, reordered | Latency p50, p99, p99.9 | Relay CPU | Relay memory and goroutines |
| --- | --- | --- | --- | --- |
| 500 rooms at 60 messages per second | 0 of 3,600,000 | 8.1, 10.0, 12.6 ms | 195% of one core | 40 MiB, 1,008 |
| The same with one address flooding | 0 of 3,600,000 | 8.1, 10.0, 13.6 ms | 187% | 55 MiB, 1,007 |
| 1,000 rooms at 45 messages per second | 0 of 5,400,000 | 14.7, 21.0, 24.1 ms | 285% | 64 MiB, 2,007 |
| The same with one address flooding | 0 of 5,400,000 | 15.2, 21.0, 24.1 ms | 283% | 77 MiB, 2,010 |
| 850 rooms at 60 messages per second | 0 of 6,120,000 | 39.8, 117, 159 ms | 263% | 57 MiB, 1,707 |
| 1,000 rooms at 60 messages per second | 103,295 lost of about 7,200,000 in 20 s | 168 ms, 6.7 s, 11.3 s | 157% | 65 MiB |

- **Memory.** A room costs about 53 KiB, 26 KiB for each connection, over an idle relay of about 12 MiB. A room costs two goroutines.
- **The limit is the message rate.** The relay forwarded about 102,000 messages a second without loss, with 850 rooms at 60 messages per second. At 1,000 rooms at 60 messages per second, the 120,000 messages a second were more than this machine carried, and players were dropped by the rate limit after stalls and by resets. Most of the relay's time is in one write call for each forwarded message. This is the single measured cause, and whether a separate machine for the load tool would raise the limit has not been tested.
- **Plan with margin.** For a lockstep game at about 60 frames a second, treat about 500 rooms, 1,000 players, as the capacity of a core-limited host like this one if you want latency near 10 ms, and measure on your own host before you announce a larger number.
- **Matching.** 1,000 callers over 5 keys made 500 rooms with no pair across keys, and a match took 4 ms at the median and 10.5 ms at most.
- **Abuse.** The flooding address got 8 connections and then 429 for the rest, then a block after 20 strikes with 403 for everything more, 5,044 refusals in the larger run. No player was dropped or slowed beyond noise.

## Size a relay

Measure your own host, because the numbers above describe another machine and a loopback network.

1. Start the relay as you will run it, with `-admin 127.0.0.1:9090`. For this test only, add `-proxy-header X-Real-IP` so that one machine can stand for many addresses. A production relay sets that flag only behind a proxy that is its sole way in. Without it, all test connections share one address, so the test client must set the header per client, which `cmd/relayload` does, or you must raise the per-address limits on the test relay.
2. Run `cmd/relayload -mode rooms` with `-rooms N` pairs of players, each sending `-rate` messages per second of `-size` bytes for `-duration`, and with `-proxy-header X-Real-IP` as well. Give `-stats http://127.0.0.1:9090/stats` and `-pid` of the relay to see the counters, CPU, and memory.
3. Raise `-rooms` until the loss, reordering, or the 99th percentile of latency leaves your target. Divide the relay's memory by the rooms to find the cost of a room.
4. Run `-mode abuse` next to `-mode rooms` and check that the rooms' numbers do not change. Run `-mode match` with `-callers` and `-keys` to check matching.
5. Set `-max-rooms` and `-max-conns` below the size that you measured, so the relay refuses new players before it hurts the players it has.

Every connection is a file descriptor. Raise the limit before a test, with `ulimit -n 65536` in the shell, and for a service with `LimitNOFILE=` in the unit, to more than `-max-conns` plus a few. A relay that runs out of descriptors fails in ways that look like a network fault. When you test from one machine without the proxy header, every connection comes from one address, and `-max-conns-per-ip`, `-open-rate`, and the strikes will refuse most of them; test with the header, or raise those limits on the test relay only.

## Restarts

A restart loses every room, because rooms live in memory. Players in a match see their connection end, and a resume fails because the relay no longer knows their token. Waiting hosts and quick-match callers must begin again. On SIGINT or SIGTERM the relay closes every room with a close frame before it exits, so stop it at a quiet time and make your game offer to start a new match. The relay reads a certificate once at start, so with `-tls-cert` a renewal takes effect only after a restart. Behind a proxy that renews its own certificates, the relay is not restarted for them. A changed flag also needs a restart.

## Before you go public

- [ ] The relay is behind TLS, and your game connects with `wss://`.
- [ ] `-addr` is loopback or private when a proxy is in front, and a firewall allows only the proxy to reach it.
- [ ] `-proxy-header` is set if and only if the proxy is the only way in, and the proxy overwrites that header.
- [ ] `-origin` lists the pages of your web build.
- [ ] The proxy's read timeout is longer than `-join-window`, and it does not buffer.
- [ ] `-admin` is private or off, and you have an alert on the signals above.
- [ ] `-max-rooms` and `-max-conns` come from your own run of `cmd/relayload`, and the file descriptor limit is above `-max-conns`.
- [ ] The default per-address limits suit your players, or you have raised them after thinking about shared addresses.
- [ ] Your match keys hold the game, protocol version, and mode.
- [ ] You decided on `-log-addr` and on the retention of logs and of the proxy's access log.
- [ ] The service restarts after a failure, and your game handles a lost relay.
- [ ] You have read the findings in `docs/relay-security-review.md`.
