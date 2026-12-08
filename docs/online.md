# Online play

Goje can run one match on several machines with lockstep: every machine runs the whole simulation, the players exchange only the small payloads that change it, and every copy applies the same payloads at the same tick. The [`engine/lockstep`](../engine/lockstep/lockstep.go) package keeps the copies in step and detects when they drift apart. The [lockstep protocol](../specs/lockstep-m16.md) defines the exact rules.

## What your game needs

Lockstep works only for a simulation that is deterministic: given the same start and the same payloads in the same order, it must reach the same state on every machine and target. The rules for a [replayable scene](replays.md#make-a-scene-replayable) apply, and more strictly, because two different machines must agree, not one machine with itself:

- Use integer or fixed-point arithmetic for anything that affects the state, as [`engine/fixed`](../engine/fixed) does.
- Change the simulation only by applying payloads. A selection, a camera, a menu, and anything else a player sees only on their own screen stay out of the simulation and its hash.
- Provide a state hash of the simulation alone. A hash that includes the local camera or selection will differ between players that are in step.
- Validate every payload you apply. It comes from another machine, and a payload can be malformed or name things its sender does not own.

## Put a scene on lockstep

Create a session with the same configuration on every machine, apart from `Local`, and a link that reaches the other players:

```go
s, err := lockstep.New(lockstep.Config{
	Game:         "mygame",
	Content:      contentHash, // identifies the level and rules, such as replay.ContentHash
	Players:      2,
	Local:        myIndex,
	Delay:        6,  // ticks between submitting and applying, see below
	HashInterval: 60, // compare state hashes once a second at 60 ticks a second
	StallLimit:   600, // end the match after ten seconds without a peer's payload
}, link)
```

Then drive it once per update, from your scene's `Update`:

```go
// step is called by the scene's Update with the tick's input.
func (g *Game) step(input engine.Input) error {
	if err := g.session.Poll(); err != nil {
		return g.end(err) // see "When a match ends"
	}
	// Turn local input into payload bytes; local-only state changes now.
	if cmd, ok := g.commandFrom(input); ok {
		if err := g.session.Submit(cmd); err != nil {
			g.notice("Too many commands this tick.")
		}
	}
	payloads, ok := g.session.Ready()
	if !ok {
		g.waiting = true // show that the match waits for another player
		return nil
	}
	g.waiting = false
	for player, payload := range payloads {
		g.apply(player, payload) // decode, validate, and apply in player order
	}
	if err := g.sim.Step(); err != nil {
		return err
	}
	return g.session.Done(g.sim.Hash())
}
```

- `Poll` reads every message that has arrived. It never blocks.
- `Submit` adds bytes to your payload for the next frame. A payload holds at most `lockstep.MaxPayload`, 1,024, bytes per tick. Several commands in one tick share it, so encode them back to back.
- `Ready` returns every player's payload for the current tick, or false while one is missing. While it returns false, do not step the simulation or the match clock.
- `Done` takes the state hash after the step, advances the tick, sends your payload, and at checkpoints compares hashes.

The match starts when every player's `Hello` has arrived and agreed; `Running` reports it. The first `Delay` ticks are empty for everyone, so the match starts without waiting for the network.

Submitting nothing is legal. A tick without a `Submit` sends an empty payload, `Ready` returns an empty slice for that player (nil during the first `Delay` ticks), and your code must treat it as no change; lockstep gives an empty payload no meaning of its own. A game that submits only when its inputs change, for example when the held buttons differ from the ones it last sent, keeps its payloads empty on most ticks. That saves payload bytes, not messages: every session still sends one frame each tick, a 12-byte header plus the payload, and the relay and the WebSocket add their own framing. A [match log](#record-a-match) stores a run of ticks with no payloads as one four-byte count, so the same habit keeps logs small.

## Choose the delay

A payload submitted during tick `t` is applied at tick `t + Delay + 1` on every machine. A larger delay hides more network latency, because the payload has more time to arrive before it is needed, but every command feels later. At 60 ticks a second, a delay of 6 is 100 ms plus one tick. If the round trip between two players is longer than the delay, the match pauses on most ticks.

## When a match ends

The first error ends the session; `Poll` and `Done` keep returning it. Show the reason and leave the match:

- `*lockstep.DesyncError` means two copies of the simulation reached different states. It names the tick and both hashes. It is a bug in the game's determinism, and every affected player reports the same tick.
- `*lockstep.ProtocolError` means another player sent something malformed or out of order.
- `lockstep.ErrStalled` means that `StallLimit` consecutive calls of `Ready` returned false, because another player's payloads stopped arriving. See [windows that are not in front](#windows-that-are-not-in-front).
- `lockstep.ErrPeerLeft` means another player called `Leave`.
- Any other error comes from the link, for example a lost connection.

Use `errors.Is` and `errors.AsType` to tell them apart. Call `Leave` when the local player quits, so the others learn it at once rather than through a stall.

For a natural result, call `Done` for the last completed tick, stop stepping, and continue polling until `Confirmed() == Tick()` or a timeout or error ends the wait. Otherwise the faster peer can send a goodbye before the slower one makes it to the result.

### The last tick is not compared

`Done` compares hashes only when the new tick is a multiple of `HashInterval`. A divergence that appears after the last checkpoint, in up to `HashInterval - 1` ticks, is therefore not reported by lockstep if the match ends there, and waiting for `Confirmed() == Tick()` does not change that: confirmation says that the other player has every tick, not that it computed the same state. In a two-peer test with a `HashInterval` of 60, one peer changed its own state at tick 70 and both peers ended at tick 100. Neither returned an error, and their final hashes differed. With the same divergence and an end at tick 120, a peer returned a `DesyncError` for tick 120.

Lockstep keeps this behavior. Hash messages are fixed to the checkpoint ticks, so comparing the final hash at an arbitrary tick would need a change of the wire format. A game that wants its final state compared ends the match on a checkpoint, with this sequence:

- After the result is decided, both players keep calling `Poll`, `Ready`, and `Done`, stepping with empty payloads and a simulation that no longer changes, until `Tick()` is a multiple of `HashInterval`. This costs at most `HashInterval - 1` ticks, one second at 60 ticks a second with an interval of 60.
- Then call `Poll` until `Confirmed() == Tick()`. `Poll` reports a `DesyncError` if the final hashes differ.

A game can also compare the final hashes outside lockstep: a [match log](#record-a-match) ends with the hash of the last tick, so the two players' logs, or the hashes that a result screen shows, can be compared after the match.

Replaying a player's own log does not close the gap in general. It catches a divergence that came from outside the recorded payloads, as [the desync guide](desync.md#replay-the-log-of-the-desynced-player) explains, and it cannot catch a player that applied the payloads differently.

## Record a match

Pass `Ready`'s payloads and the resulting simulation hash to a [`matchlog.Recorder`](../engine/matchlog/matchlog.go) before `Done` releases those buffers. Save its completed prefix when the match ends, even after a connection error. To watch it later, validate the header against local content, read one tick at a time, and send the payloads through the same command checks and simulation as network play. Compare each recorded checkpoint and report the first difference. See the [match log specification](../specs/match-log-v1.md) for bounds and the wire format.

### Fill in the match log header

`matchlog.Header` has the game and content hash in `Meta`, a `ContentName`, a `Mode`, `Tactics`, and `Players`, which is 2 to 4. It has no field for a seed or for match options, so a game that needs either derives them from something that both peers hold before the match starts. The room code is such a value, and it is the same on both machines when the host and the guest both read it from `conn.Code()`, which is the relay's own spelling, and never from text that a player typed. The relay upper-cases a code in `/join`, so a guest who types `abc234` joins the room whose `Code()` is `ABC234`.

`ContentName` is 1 to 32 bytes. The first byte is a lowercase letter, `a` to `z`, and each later byte is a lowercase letter, a digit, or `-`. `matchlog.New` returns an error that quotes the name and states the rule, such as `invalid content name "8MBTCZ": want 1 to 32 bytes: a lowercase letter, then lowercase letters, digits or hyphens`, and a game that builds the log with `NewMatch` sees it wrapped, for example as `new match log: invalid content name ...`. A room code is uppercase and may start with a digit, such as `8MBTCZ`, so a game that stores it lowercases it and puts a letter in front. The same value can seed the random generator:

```go
// seedFromRoom derives the seed that both peers use for rng.New.
func seedFromRoom(code string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(code)))
	return h.Sum64()
}

// logHeader puts the room in ContentName, which must start with a lowercase letter.
func logHeader(code string) matchlog.Header {
	return matchlog.Header{
		Meta:        replay.Meta{Game: "mygame", Content: contentHash},
		ContentName: "r" + strings.ToLower(code), // 7 bytes: a letter, then a-z and 0-9
		Mode:        matchlog.Versus,
		Players:     2,
	}
}

// Both peers start their simulation with: rng.New(seedFromRoom(conn.Code()))
```

An offline replay reads the name back from the header, takes off the letter, and seeds the simulation the same way, so a log is replayable without anything else. Options that are not part of the room, such as a goal or a map, can follow the code in the name after a `-`, within the 32 bytes, or can be part of the `Content` hash that both peers must already agree on.

`matchlog.Interval` is 60 and is not a setting. A log holds the hash of every 60th tick and of the last tick, whatever `lockstep.Config.HashInterval` is, and the two do not have to be equal: a match with a `HashInterval` of 30 recorded logs that replayed without error. The `HashInterval` has to be equal on the two peers, however, and `Hello` does not check it, because it compares only the game, the content, and the number of players. In a test, peers with intervals of 30 and 60 started without complaint, and then one ended with a `*lockstep.ProtocolError` for a hash at an unexpected tick and the other with `ErrStalled`. The same holds for `Delay`. Put both in the `Content` value, so that a mismatch ends at `Hello` with a protocol error that says `different content`.

## Report a desync

A `DesyncError` says that the games parted but not where. The [desync tools](desync.md) can find the tick and the field, from a report that each player saves after the match. The outpost builds one when its match ends in a desync, from the snapshot of the last checkpoint before the desync tick and the recorded payloads of the ticks after it, so a match without a desync pays nothing. The end screen then offers **Save report**, also on the S key. In a browser it downloads `outpost-desync-SLOT.json`, where `SLOT` is the player's number. On desktop it writes that file to the game's settings directory, or to the directory in `GOJE_REPORT_DIR` when that is set, and shows the path. The report holds game state and inputs for at most 60 ticks, and no player name or address. When the report cannot be built, the end screen says so. Compare the two players' files with `go run ./cmd/desync A.json B.json`.

To try the report without waiting for a real bug, give the game a debug switch that changes the state of one peer only, such as a perturbation of one field at a chosen tick, and keep it out of release builds. Bind it to F1 to F4 or F6. In a browser F5 reaches the game and also reloads the page, so a switch on F5 reloads the page; the [runtime guide](runtime.md#show-a-frame-rate-while-developing) says which function keys the browser host leaves alone. The window of the report must end at the desync tick, which the [desync guide](desync.md#the-report) explains.

## Test without a network

`lockstep.NewMemoryNet(players)` connects sessions in memory, so a test can run every player's scene in one process. It can delay messages, deliver them in bursts, and cut a player off:

```go
net := lockstep.NewMemoryNet(2)
net.SetLatency(3)
host, _ := lockstep.New(cfg0, net.Link(0))
guest, _ := lockstep.New(cfg1, net.Link(1))
// Update both scenes in turn and compare their simulation hashes.
```

## Connect through a relay

Players do not connect to each other directly, because a browser cannot listen for connections. Both connect out to a relay, which pairs them by a room code and forwards each player's messages to the other without reading them. The relay knows nothing about your game.

Run a relay from the module of your own game with `go run github.com/krapht-foundation/goje/cmd/relay -addr 127.0.0.1:8080`, or build it once with `go build -o relay github.com/krapht-foundation/goje/cmd/relay` and start `./relay`. The command names a package of the Goje module that your `go.mod` requires, so it needs no checkout; `go run ./cmd/relay` works only inside the Goje checkout. The relay imports nothing outside the standard library and Goje, so it adds no entry to your `go.sum`. It has limits that you can change with flags: `-max-rooms`, `-idle`, `-join-window`, `-rate`, `-max-message`, and `-origin` to accept browsers only from the pages you serve. It speaks plain `ws://`, so put a TLS-terminating proxy in front of it to serve `wss://`, which a page loaded over HTTPS requires. The [relay hosting guide](relay-hosting.md) explains how to run, limit, and watch a public relay. The [relay specification](../specs/relay-m16.md) lists the routes, limits, and the wire format.

On each machine, [`netlink.Dial`](../netlink/netlink.go) connects to the relay and returns a connection that is a `lockstep.Link`. It works the same way natively and in the browser, where it uses the page's own `WebSocket`:

```go
// The host opens a room and shares conn.Code() with the guest out of band.
conn, err := netlink.Dial(ctx, "ws://relay.example:8080/new")
// The guest joins it.
conn, err = netlink.Dial(ctx, "ws://relay.example:8080/join?room="+code)

// The host must wait for the guest before it creates the session.
for !conn.PeerJoined() {
	// Run a lobby scene, and give up when conn.Err() is not nil.
}
session, err := lockstep.New(cfg, conn)
```

`Dial` returns after the relay's welcome, so `conn.Slot()` is the `Local` of your configuration: 0 for the host and 1 for the guest. Host messages sent before the guest joins are dropped. Close the connection after leaving the match. Use TLS on public relays, and do not treat lockstep hashes as peer authentication or as a way to conceal fog from a modified client.

The [Outpost example](playground.md#play-the-outpost-online) uses the [versioned room transport](../specs/relay-m18.md) for a read-only spectator and timed player-seat recovery. The relay still does not run or restore the game. Outpost pins each lockstep session to a relay epoch and reconstructs its own state at an [agreed checkpoint](../specs/outpost-m18.md#recovery) before starting a fresh session. The `/new` and `/join` routes above retain their original behavior; they do not hold reservations.

### Room codes

`netlink.Conn.Code` returns a code of exactly 6 characters from `ABCDEFGHJKMNPQRSTUVWXYZ23456789`: the uppercase letters except I, L, and O, and the digits 2 to 9, which is 31 characters and 887,503,681 codes. The relay upper-cases the `room` of a join request, so a guest's lowercase code works. A code that is unknown, too short, or has a character outside the alphabet gets the same answer: a refusal with status 404.

### Get a room code into a game

A guest needs the host's code. A host reports no typed text, so a window can read a code only from the keys: `engine.Typing` types letters and digits by the US layout, as [the text and UI guide](text-and-ui.md#read-a-name-or-a-code-from-the-keys) shows, and has no clipboard, so a player cannot paste. The other way is to hand the code to the game from outside it, which also works for a player who runs the game from a script. On the web, put it in the page's address as `?room=CODE`, and on desktop put it in an environment variable. Each target reads its own, so the game has one small file for each, selected by a build constraint, and a shared function that cleans what it got:

```go
// room.go
package main

import "strings"

// roomAlphabet is the relay's room code alphabet; a code is six of these characters.
const roomAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// cleanRoom upper-cases and trims a code typed or pasted by a player, and reports
// whether it can be a room code, so a typo is caught before the relay is asked.
func cleanRoom(s string) (string, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 6 {
		return "", false
	}
	for i := range len(s) {
		if !strings.Contains(roomAlphabet, s[i:i+1]) {
			return "", false
		}
	}
	return s, true
}
```

```go
// room_native.go
//go:build !js

package main

import "os"

// launchRoom returns the room code that the player passed in the environment, or "".
func launchRoom() string { return os.Getenv("MYGAME_ROOM") }
```

```go
// room_js.go
//go:build js

package main

import (
	"net/url"
	"strings"
	"syscall/js"
)

// launchRoom returns the room code from the page's address, as in index.html?room=CODE.
func launchRoom() string {
	query := js.Global().Get("location").Get("search").String() // "?room=CODE", or ""
	q, err := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if err != nil {
		return ""
	}
	return q.Get("room")
}
```

The lobby calls `cleanRoom(launchRoom())`, dials `/join?room=` with the result when it is valid, and otherwise shows the host's code from `conn.Code()` or an error. The relay's own address can arrive the same way, for example as a `relay` query parameter and a `MYGAME_RELAY` variable. A player on desktop starts the game with `MYGAME_ROOM=ABC234 ./mygame`. A game that also reads the code from the keys with `engine.Typing` lets the player type it in the window.

The browser also offers the page's own dialog, which needs no markup in the page and lets a player type or paste:

```go
// promptRoom, in room_js.go, asks with the browser's own dialog. It returns "" when the player cancels.
func promptRoom() string {
	v := js.Global().Call("prompt", "Room code from the host:", "")
	if v.IsNull() {
		return ""
	}
	return v.String()
}
```

The dialog has costs. It is synchronous, so while it is open the page runs no script, and neither the game loop nor the connection makes progress: ask for the code in the lobby before dialing and never during a match. It looks like the browser, not like the game, the game cannot style or translate it, and there is no equivalent on desktop. A page that is embedded in another site's frame may be forbidden to open dialogs, in which case the call returns without asking, so keep the address form as well and treat an empty answer as a cancel. The build constraints above compiled for both targets, and the address form ran in a scratch test under Node with a fake `location`; the dialog was compiled but not opened in a browser.

### Show why a join failed

On a native build, a refusal by the relay reaches `netlink.Dial` as an error that names the cause in the relay's terms and can be tested with `errors.Is`:

| Error | Text | Meaning |
| --- | --- | --- |
| `netlink.ErrRoomNotFound` | `netlink: no room with that code (the relay answered 404 Not Found)` | No open room has the code: a typo, a room that already ended, or a host that has not connected yet. |
| `netlink.ErrRelayFull` | `netlink: the relay is full or busy (503 Service Unavailable[, retry after N seconds])` | The relay holds `-max-rooms` rooms or `-max-conns` connections, or is shutting down. The relay sends no `Retry-After` at `-max-rooms`. |
| `*ws.ResponseError` only | `netlink: ws: protocol error: status 409 Conflict` | Any other refusal: 409 for a room that already has its guest, 429 for too many rooms or connections from the address, 403 for a blocked address or an origin that is not allowed, 400 for a request that is not a WebSocket upgrade. |

`*ws.ResponseError`, from the package `github.com/krapht-foundation/goje/netlink/ws`, has `Status`, `StatusText`, `Body`, and `RetryAfter`, and `errors.As` finds it inside every error in the table, so a game that wants the status uses it:

```go
// dialMessage turns a netlink.Dial error into a line for the player.
func dialMessage(err error) string {
	if errors.Is(err, netlink.ErrRoomNotFound) {
		return "There is no room with that code. Check it and try again."
	}
	if errors.Is(err, netlink.ErrRelayFull) {
		return "The relay is full. Try again in a minute."
	}
	var re *ws.ResponseError
	if errors.As(err, &re) {
		switch re.Status {
		case http.StatusConflict:
			return "That room already has two players."
		case http.StatusTooManyRequests:
			return "Too many attempts. Wait a moment and try again."
		case http.StatusForbidden:
			return "The relay refused this connection."
		}
	}
	return "Could not reach the relay."
}
```

The browser is not told why its WebSocket was refused: it reports status 1006, and `Dial` fails with an error that wraps `netlink.ErrLost` and says that a browser does not say why, for example a wrong room code or a full relay. The sentinels and `*ws.ResponseError` therefore work on native builds only. A web game gets the last line of `dialMessage`, so make it fit every refusal ("Could not join. Check the code and try again.") and have the host show its code where the guest can read it.

Run against a local relay on native, this gave the 404 and 503 lines through the sentinels and 409 and 429 through `*ws.ResponseError`, and the last line for a relay that was not listening (`connect: connection refused`) and for a URL that began with `http://` (`URL scheme "http" is not ws or wss`). The browser behavior is from the source and was not run.

### Build what can fail in the lobby

An error that a scene's `Enter` returns stops the game; it does not return to the previous scene, as the [runtime guide](runtime.md) explains. `lockstep.New` and `matchlog.New` can fail, for example on a `ContentName` that the log refuses. Build the session and the log in the lobby, where an error can be shown and the player can try again, and hand the finished match to the factory of the next scene.

## Windows that are not in front

A graphical host suspends the loop when the game is not in front. The [runtime guide](runtime.md#how-a-host-drives-the-runtime) says that the host combines its focus and visibility state before it suspends or resumes the loop, and that suspension clears pending input and accumulated time. By the host sources, the desktop host runs updates only while its window has focus and a visible area, and the browser host only while the page is visible, the document has focus, and the canvas is the active element. While the loop is suspended, `Update` is not called: the peer does not poll, does not submit, and confirms no tick.

For a lockstep match this means that one player who switches to another window stops the match for both:

- The other peer keeps stepping while it has the payloads that the background peer sent, up to `Delay` ticks, and then `Ready` returns false on every update.
- `StallLimit` counts the consecutive calls of `Ready` that returned false while the session is running, which are the waiting peer's own updates. A call that returns payloads sets the count to zero, and calls before every `Hello` has arrived are not counted. With 60 updates a second, a `StallLimit` of 600 is ten seconds of the waiting player's time. A peer that is itself suspended makes no calls, so it counts nothing. When the limit is reached the session ends with `ErrStalled`, whose text is `lockstep: a player's frames stopped arriving`.
- The waiting peer sends nothing either, because it sends a frame only from `Done`. The relay's `-idle`, 30 seconds by default, closes a paired room that has forwarded no message for that long, and then both peers see `lockstep: receive: netlink: the relay closed the connection (status 1000): the room expired, the relay shut down, or a limit was broken`. That error still matches `netlink.ErrLost` with `errors.Is`.

In a test that suspended one native peer with a signal while the other waited, with a `StallLimit` of 600 and a relay with `-idle 60s`, a pause of five seconds changed nothing and both peers finished with the same hash. A pause of 13 seconds ended the match with `ErrStalled` for the waiting peer. With `-idle 4s`, a pause of six seconds ended it with the transport error above.

Size both for a player who switches windows. Decide the longest absence that the game accepts, for example 30 seconds. Set `StallLimit` to that many seconds times the updates per second, 1,800 at 60 a second, and the relay's `-idle` above it, for example `-idle 60s`. With the stall limit first, the game ends the match with its own message, and the transport error is left for real network loss. A longer limit also freezes the waiting player's game for longer before the match ends, so this is a choice between patience and a frozen screen. The numbers are examples and were not tuned.

The session does not expose its own count, so count the consecutive false results of `Ready` in the game as well. Say nothing for the first second. After that, show a line such as "Waiting for the other player." with the seconds that remain before the match ends, and name the likely cause when the wait is long: "The other player's game may be paused." The game cannot tell a paused window from a slow network, so it should word the message as a guess.

### Test two peers on one machine

Two windowed peers on one machine cannot both stay in front, because only one window has focus, so the other stops, and the match stalls as above. The browser host has the same rule, so a browser tab as the second peer does not help by itself. Use one of these:

- Run one peer headless. A bot peer needs no window, no host, and no focus: it plays one seat with an autopilot and a ticker that paces the updates at 60 a second. The ticker only paces the loop, and the simulation never reads it.
- Use two machines.
- Drive two browser pages with an automation tool that reports focus for each page. A trial game reported full matches this way with headless Chromium; this guide did not repeat it.

A bot is a few lines around the `Match` type that the windowed game's scene also uses, which is the code of `step` above moved into a type that has no window:

```go
//go:build !js

package main

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/krapht-foundation/goje/netlink"
)

// runBot plays one seat with no window. With an empty room it hosts and prints the code;
// otherwise it joins that room. The ticker paces the updates; the simulation never reads it.
func runBot(ctx context.Context, relay, room string) error {
	dial := relay + "/new"
	if room != "" {
		dial = relay + "/join?room=" + url.QueryEscape(room)
	}
	conn, err := netlink.Dial(ctx, dial)
	if err != nil {
		return err
	}
	defer conn.Close()
	fmt.Println("room", conn.Code(), "slot", conn.Slot())
	for !conn.PeerJoined() {
		if err := conn.Err(); err != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	m, err := NewMatch(conn.Code(), conn.Slot(), conn)
	if err != nil {
		return err
	}
	for tick := time.NewTicker(time.Second / 60); m.Err() == nil && !m.Finished(); <-tick.C {
		m.Update(autopilot(m)) // the game's own scripted input
	}
	fmt.Printf("slot %d: err=%v hash=%016x\n", m.Local, m.Err(), m.Sim.StateHash())
	return m.Err()
}
```

Call it from `main` before the window is created, so that one binary is both the game and the bot:

```go
if relay := os.Getenv("MYGAME_BOT"); relay != "" {
	if err := runBot(context.Background(), relay, os.Getenv("MYGAME_ROOM")); err != nil {
		log.Fatal(err)
	}
	return
}
```

Then `MYGAME_BOT=ws://127.0.0.1:8080 ./mygame` hosts a bot that prints a room code, and a windowed `MYGAME_ROOM=CODE ./mygame` joins it. In a run of two such bots through a local relay, both ended after 200 ticks with the same hash.
