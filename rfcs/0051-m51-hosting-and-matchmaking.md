# RFC 0051: M51 — Hosting and matchmaking

**Status:** Implemented. See [Results](#results). The routes, flags, limits, and tools are in [the relay hosting specification](../specs/relay-m51.md).

## Problem and goal

The relay of [M16](0017-m16-online-lockstep-play.md) and [M18](0019-m18-live-matches-and-distribution.md) pairs two players by a room code and forwards their messages. It has limits for one connection and for the whole server, and it states that anyone who can reach it can open rooms and that a public relay must sit behind a proxy that limits connections per address. A studio that wants to run its own relay for a shipped game has three things to do that the project has not done for it:

- **Run it.** There is no container image, no service definition, no way to serve TLS without a proxy, and no way for an operator to see what the relay is doing.
- **Protect it.** The limits stop one connection from costing much. Nothing stops one address from opening thousands of connections or rooms, guessing room codes, or repeating a failure that costs the relay work.
- **Match strangers.** A player who has no friend with a code has no way to find a game. Rooms exist, but nothing pairs two players who do not know each other.

The goal is a relay that a studio can run, limit, watch, and use to pair strangers, with evidence from a load test and a security review that it does what it claims.

## What the milestone adds

- **Per-address limits and blocking.** The relay counts connections, new rooms, and failures for each client address. It refuses an address that goes over, blocks an address for a while after repeated failures, and takes a fixed list of blocked networks. A flag says which header a trusted proxy puts the client address in.
- **Quick match.** A route `/v2/match?key=KEY` pairs two callers with the same key into one room. The first waits as the host, and the second becomes the guest. The key is chosen by the game, so players of incompatible builds or modes never meet. `netlink.Match` is the client, natively and in the browser.
- **TLS and an operator's view.** The relay can serve `wss://` itself from a certificate and key. An optional admin address serves a health check and the counters as JSON. Neither contains a message, a token, or, by default, a client address.
- **Packaging.** A container image, a service unit, and proxy examples, with a guide that tells an operator what to set and what to watch.
- **A load tool and a review.** `cmd/relayload` drives many rooms and records loss and latency, and a security review of the relay, with each finding fixed or accepted for a reason, is part of the milestone.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Limits in the relay, not only in a proxy | The relay keeps its own per-address table. A proxy in front still helps with volume. | A studio with a single small host is protected without more software. Behind a proxy, the relay needs the proxy's header to see real addresses, and trusting it is the operator's flag. |
| A table that cannot grow without bound | The table holds at most `-track-max` addresses, and evicts the least recently seen when full. | A flood of addresses cannot exhaust memory. It can make the relay forget a ban, which the guide states. |
| Strikes decide a block | A failed join, an unknown resume token, a protocol break, a rate-limit close, and an oversized message each count a strike. Over `-strikes` in a window blocks the address for `-ban`. | Guessing a room code costs the guesser an address, and a good client never strikes. |
| The key is the game's | The relay sees a key of up to 64 characters and pairs equal keys, in order of arrival. It cannot check that the keys mean the same version. | A game puts its name, protocol version, and mode in the key. A client that lies about its key only pairs itself with strangers who then fail the lockstep hello. |
| Quick match is a v2 room | A matched room is an ordinary v2 room with its two slots, epochs, tokens, and spectator seat, found by the key instead of the code. | There is no second kind of room to secure, and a match that loses a transport can resume. |
| No accounts and no ranking | A match is the first two callers with a key. There are no skill, region, party, or friend lists. | It is the simple option the roadmap names. Skill-based matching needs identity, which the project does not have. |
| TLS in the relay as an option | `-tls-cert` and `-tls-key` serve `wss://` with HTTP/1.1 only. A proxy remains the better choice when a studio already runs one. | A single binary can serve players. Certificate renewal is the operator's, and a changed certificate needs a restart. |
| Addresses stay out of logs | Logs name rooms and reasons, as before. `-log-addr` adds an address to the log of a block, for an operator who needs it. | The privacy promise of M16 holds by default. |
| The admin address is separate and off by default | `-admin ADDR` serves `/healthz` and `/stats` and has no authentication. | It must bind to a private address, and the guide says so. |
| The load tool is a program, not only a test | `cmd/relayload` is built by operators too. | A studio can check its own host, and the numbers in this RFC can be repeated. |

## Plan

1. [`specs/relay-m51.md`](../specs/relay-m51.md): the limits, the block rules, the route, the flags, the admin view, and the tool.
2. `cmd/relay/relay`: address tracking, limits, blocks, quick match, counters, and their tests. `cmd/relay/main.go`: the flags, TLS, and the admin server.
3. `netlink`: `Match`, natively and in the browser, with the smoke of `scripts/smoke-ws.mjs` extended.
4. `cmd/relayload`, and the three load scenarios below.
5. The container image, the service unit, the proxy examples, and `docs/relay-hosting.md`.
6. The security review, with `docs/relay-security-review.md`, and the fixes it leads to.

## Evidence required

- **Limits.** Tests show that connections, new rooms, and failures over the limit are refused before the upgrade; that a strike limit blocks an address and the block expires; that a static network block refuses; that the proxy header decides the address only when its flag is set; that the table stays at its bound under a flood of addresses; and that every counter on the admin view moves as described. A well-behaved client is never struck.
- **Quick match.** Tests show that two callers with one key are paired and with different keys are not; that order of arrival decides pairs; that a waiting caller that leaves is not matched; that the wait expires; that a match room counts against `-max-rooms`; and that the match room's players can resume and be watched like any v2 room. In Chromium, two pages match through `netlink`'s browser implementation.
- **Load, capacity.** `cmd/relayload` runs 1,000 rooms for 60 seconds, 2,000 players, each sending 60 messages per second of 64 bytes. No message is lost or reordered, the 99th percentile of the relay's added latency stays under 50 ms on the development machine, and the numbers for CPU, memory per room, and goroutines are recorded.
- **Load, abuse.** The same run, with one address flooding connections, bad joins, and messages well past the limits, shows the abuser refused or blocked and the 1,000 rooms' loss and 99th percentile unchanged within noise.
- **Load, matching.** 1,000 callers across a few keys are paired into the right number of rooms with none across keys, and the time to match is recorded.
- **Review.** The review covers the relay, the WebSocket subset, and `netlink`, against the M16 and M18 notes and the new surface, with a table of findings and their disposition. No high finding stays open.
- The container image builds and serves a match, and the checks of M1 to M50 pass.

## Results

- **Limits and match.** Per-address connection, open-rate, and strike limits, static blocks, the bounded address table, quick match with `netlink.Match`, TLS, the admin view, and the packaging are implemented and tested under `-race`. Chromium matches two pages through `netlink`'s browser build in `scripts/smoke-ws.mjs`. The container image builds at 16 MB and answers a WebSocket upgrade.
- **Review.** The [security review](../docs/relay-security-review.md) found eleven items, none high, and four medium. Each was fixed with a test, accepted with a reason, or documented.
- **Load.** The numbers are in the [hosting guide](../docs/relay-hosting.md#measured-capacity). On one Apple M4 Pro, with the tool and the relay sharing it, 500 rooms at 60 messages per second lose nothing and have a 99th percentile of 10 ms, 1,000 rooms at 45 lose nothing and have 21 ms, and 850 at 60 lose nothing with 117 ms. A flooding address was refused and then blocked in the 500-room and the 1,000-room runs, and the rooms' numbers did not change beyond noise. 1,000 callers on five keys made 500 rooms with no pair across keys.
- **The capacity target was not met as written.** The evidence asked for 1,000 rooms at 60 messages per second with a 99th percentile under 50 ms. On this machine that load fails: 520 players were dropped in 20 seconds. The limit is the message rate of about 100,000 a second. The guide states the measured capacity, and the target is left to a run with the tool on a separate machine.

## Deviations from the specification

- A request that carries an `Origin` header never earns a strike when `-origin` is empty, and a refused `Origin` is answered before any limit, so that a web page cannot get its visitor blocked. The specification records both rules.
- Quick match gives an address at most two waiting rooms and never pairs a caller with its own address, with `-match-same-address` to turn that off. One address may have two pending resumes, and the credential of a resume has 5 seconds.
- Raw connections are bounded before the request is read, control frames are limited, shutdown has a 2-second deadline for farewells, logs carry classified reasons, `-admin` refuses a public address without `-admin-public`, and `-max-message` has an upper limit. All are in the specification.

## Not checked

- A load run with the tool on a separate machine, a real network, and a relay on a cloud host.
- The systemd unit, the Caddy file, and the nginx file, which were written and read but not run.
- WSS in the load tool, and the spectator and resume paths under load.

## Risks and open questions

- **Addresses are not people.** A carrier-grade NAT puts many players behind one address, and the default limits are tuned for a home or an office. The guide lists the flags to raise, and a studio with a large audience should measure.
- **IPv6.** An attacker holds many addresses in one network. The table keys IPv6 by its /64, which is the usual unit, and that is a guess about what an attacker holds.
- **The proxy header is trusted.** A relay that is reachable directly, with the flag set, lets any client choose its own address. The guide says to set it only when the proxy is the sole way in.
- **Capacity.** The measured capacity is about 500 rooms at 60 messages per second for 10 ms latency on a shared machine. A studio with a larger audience runs several relays, which this milestone does not coordinate.
- **Load on loopback is not the internet.** The tool measures the relay's cost, not a network's. Real latency, loss, and a real fleet are for [M52](../ROADMAP.md) and for a studio's own staging.
- **Quick match is open to the key's players.** Anyone who knows a game's key can wait in its queue. There is no way to keep a bad player out without an identity.
- **Certificates.** Renewal needs a restart, and a missing or expired certificate stops the relay. An operator who needs more uses a proxy.

## Out of scope

- Accounts, ranking, regions, parties, lobbies that list rooms, and reconnection of a matched player to a new match.
- Moderation tools, reporting, and persistent bans across restarts.
- A fleet of relays, a shared room table, and any state that survives a restart.
- Authentication of the admin view, and metrics in a format other than JSON.
- Rate limits that depend on the content of a game's messages.
