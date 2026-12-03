# Relay security review

This is the review of the relay for [RFC 0051](../rfcs/0051-m51-hosting-and-matchmaking.md). It covers the server in `cmd/relay`, the WebSocket subset in `netlink/ws`, the client in `netlink`, and the deployment files and guide. The model is that of the security notes in the [M16](../specs/relay-m16.md) and [M18](../specs/relay-m18.md) relay specifications, plus the address limits and quick match of [M51](../specs/relay-m51.md): any client can reach the relay, no client is trusted, and the relay never reads game messages.

The review was done by reading the code, by a reviewer who did not write it, and nothing was run by the reviewer. The fixes were then tested, and the load runs in the [hosting guide](relay-hosting.md#measured-capacity) exercise the limits under flood. No finding was rated high.

## Findings

| Id | Severity | Finding | Disposition |
| --- | --- | --- | --- |
| R51-01 | Medium | A web page could make visitors' browsers open WebSockets with unknown room codes and so strike, and block, the visitors' address, and `-origin` did not stop it because the check ran after the lookup. | Fixed. A refused `Origin` is answered 403 before any lookup, strike, or token. A request that carries an `Origin` never earns a strike when `-origin` is empty. A program can add the header to avoid strikes when `-origin` is empty, which a non-empty `-origin` prevents. |
| R51-02 | Medium | Unauthenticated resume connections could be held open and closed by the client just before the deadline, with no strike, so a few addresses could keep every resume slot busy and stop real resumes. | Fixed. One address holds at most two waiting resumes. The credential must arrive within 5 seconds. A connection that ends before authenticating is a strike. |
| R51-03 | Medium when exposed directly, low behind a proxy | The connection limits applied only after the request was read, so a host could hold thousands of sockets in the header phase or on keep-alive after a refusal. | Fixed. A listener wrapper bounds raw connections to twice the configured limits, and refusals close the connection. A relay on the open internet still needs a firewall limit for volume, which the guide says. |
| R51-04 | Medium | Reasons in log lines were network error text, which includes the client's address and port, against the promise that logs hold no addresses. The HTTP server's own log did the same for TLS errors. | Fixed. Logs carry a classified reason, and the HTTP server's error log is discarded. A test provokes a reset and checks the log. |
| R51-05 | Low | Ping frames were not limited, so a reading client could cost one write per ping without limit. | Fixed. At most 16 control frames may arrive in a row, only the latest pending ping is answered, and v2 keepalives count in the rate limit. |
| R51-06 | Low | Requests that failed the WebSocket handshake cost the relay a log line and work and earned no strike. | Fixed. A failed handshake from a program is a strike. |
| R51-07 | Low | A holder of an IPv6 /48 can rotate /64 keys, which defeats every per-address limit, and can guess room codes at about twenty tries for each /64 in each strike window. | Accepted. The limits are per address by design. A coarser second key would hurt real networks, and a room code is not a secret against an attacker with many addresses. The guide says to add a proxy or firewall limit on a public relay. |
| R51-08 | Low | Shutdown closed rooms in turn, each write allowed 30 seconds, so a few peers that never read could outlast the stop timeout. | Fixed. Farewell writes have a 2-second deadline, and rooms close in parallel. |
| R51-09 | Low | One address could hold the whole quick-match queue of a key and starve others, or match with itself. | Fixed. An address holds at most two waiting rooms and is never matched with its own. `-match-same-address` turns this off for tests. Squatting by many addresses remains, as the queue has no identity. |
| R51-10 | Low | The guide published the container on all interfaces next to advice to publish to the proxy only, treated the size test as production, and gave no proxy connection limits. The admin address could be set to all interfaces. | Fixed. The guide publishes to loopback and has proxy limits, and `-admin` refuses a non-private address without `-admin-public`. |
| R51-11 | Info | A resume token could be printed by formatting a connection, `-max-message` had no upper bound, the certificate is read once, and the admin server has no authentication. | The first two are fixed. The others are documented. |

## Checked and found sound

- **Accounting.** Each handler releases its address lease exactly once, on every path, and the table never evicts an address with an open connection or a block. Strike lists and timers are bounded.
- **Address handling.** The last value of the proxy header is used, zones are stripped, IPv4-mapped addresses are unmapped, and a bad header falls back to the peer address. Without `-proxy-header`, a client cannot choose its address over TCP.
- **Secrets.** Room, spectator, and resume values come from `crypto/rand` with rejection sampling and do not share a namespace. A missing room and an unopened one give the same answer. Tokens are looked up, not compared in a loop, and are removed when a room closes. Tokens, messages, and match keys are never logged.
- **Concurrency.** Locks are taken in one order, and no network write happens under the server lock except the first message on a fresh socket. Each write has a deadline. Spectator queues are bounded and close once.
- **Messages.** Zero-length and short messages are handled before any index. An earlier panic for an empty v2 message was found during the work and is fixed. Epoch and spectator checks run inside the locks.
- **WebSocket subset.** Reserved bits, text, continuation, fragmented, unmasked, and non-minimal frames are rejected before the payload is read, the length is bounded before any allocation, and no extension or subprotocol is negotiated, so there is no decompression path. The new request-header option cannot set a handshake header and cannot inject a line.
- **Hostile relay.** The client bounds the handshake response, the frame size, and its queues, checks the accept key, and requires epochs to increase.
- **TLS and admin.** TLS 1.2 or later, HTTP/1.1 only, and Go's default suites. `/stats` holds no address, token, code, or key.

## Not covered

The reviewer ran nothing, and the review did not cover the load tool or the browser build beyond the client code. Slow-reader behavior across a real network, a certificate lifecycle, and a deployment's own proxy are for the operator's staging and for [M52](../ROADMAP.md).
