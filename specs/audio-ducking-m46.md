# Audio ducking, M46

**Status:** Proposed for M46. See [RFC 0046](../rfcs/0046-m46-sound-effects-and-ducking.md).

This extends the [audio mixer contract of M15](audio-mixer-m15.md) and the [music contract of M17](music-m17.md). With no ducking rule set and no marked sound request, every rule of those documents behaves exactly as before.

## Scope and ownership

Goje owns the ducking gain, its stepping, and its application to the music voice on both hosts. The game owns whether to duck, how far, how fast, and which cues duck.

## Contract

### Requests

- `Tick.SetDucking(amount, attackMS, releaseMS)` sets the rule. `amount` is the gain, from 0 to 1, that the music voice is multiplied by while a marked sound plays: 1 is no ducking, which is the default, and NaN is treated as 1. `attackMS` is the time to go from no ducking to `amount`, and `releaseMS` the time to go back, each clamped to 0 through 10,000 (`audio.MaxFadeMS`). A request while a duck is in progress changes the target and the slopes from the next frame.
- `Tick.PlaySoundDucking(cue, gain, pan)` is `PlaySoundAt` for a sound that ducks. It is a sound request with the same limits, clamping, and drop rules, marked as ducking.
- Both do nothing when the output does not implement the new optional interface `engine.DuckOutput`, which the host's output implements. `engine.SoundOutput` does not change.
- The queue has one more request kind, a ducking rule, and its sound request has a `Duck` flag. It carries a release time in the same request as the attack. The capacity, order, and generation rules are those of the other requests. A ducking rule is kept across a clear and while the device is not ready, as music requests are, and, like them, it is dropped when the queue has no music bank. A marked sound is dropped under the rules of any sound.

### Mixer

- `Mixer.SetDucking(amount, attackMS, releaseMS)` sets the rule and `Mixer.StartDucking(clip, gain, pan)` is `Start` for a marked voice. The ducking gain starts at 1 and the rule starts at an amount of 1.
- The ducking gain `d` is stepped once for every rendered frame, whether or not music plays. A frame is ducked if a marked sound voice has a sample for it. The target is `amount` for a ducked frame and 1 otherwise. If `d` is above the target, it moves down by `(1 − amount) / attackFrames` and stops at the target. If it is below, it moves up by `(1 − amount) / releaseFrames` and stops at the target. Frames are 48 per millisecond. A time of 0 moves `d` to the target in one frame. An amount of 1 never moves `d`, so a rule of amount 1 that arrives during a dip leaves `d` where it is, and a game that wants to switch ducking off sets an amount below 1 and stops marking cues.
- The music voice's sample for a frame is `sample × gain × d`, with `d` from the same frame, after `d` was stepped. Sound voices are not affected.
- A marked voice that ends, is replaced by the 17th voice, or is stopped by `Reset` ends its ducking at that point. The ducking gain then releases.
- `PlayMusic`, `StopMusic`, `SetMusicGain`, and the pending replacement of music behave as before. Ducking multiplies the result and does not change the music's gain or ramps.
- The mixer allocates nothing for ducking.

### Hosts

- The desktop host applies the new requests in order with the mixer methods of the same name.
- The browser host connects the music's gain node through a second gain node, the duck node, to the destination, and a marked sound's source starts at once as any sound does. Starting a marked sound at time `t` with clip duration `L`: it keeps `duckEnd = max(duckEnd, t + L)`. If the duck node is not already at the target it ramps from its current value to `amount` over the attack scaled by the distance left, starting at `t`, and the fall is cut at `duckEnd` when the clip ends first; and it schedules the release, a linear ramp to 1 that starts at `duckEnd` from the value the fall reached, over the release time scaled by the distance to 1, so its slope equals the Go mixer's. A new marked sound that extends `duckEnd` cancels the scheduled release and schedules a later one. A clear, a suspension, and a focus loss stop the sources and release the duck from the current time. The browser does not see a voice that the 16-voice ring stops early, so it keeps the dip until the scheduled end, which is a documented difference from the Go mixer.
- The duck node is created with the music graph and is a gain of 1 until a rule asks for more. A host without music has no duck node and ignores the rule.

## Limits

One ducking rule and one music voice. At most 16 voices, and the 64-request queue, as before. The rule is not saved or replayed: sound is output.

## Verification

- Go tests check the gain frame by frame for a hand-computed attack and release, an amount of 0 and of 1, a time of 0, a dip that lasts as long as the longest marked voice, a second marked voice during a release, a voice replaced by the 17th and one stopped by `Reset`, ducking while no music plays, music request kinds and fades unchanged under ducking, and a mixer whose rule was never set being identical, sample for sample, to its M17 output. The mixer allocates nothing. The queue tests cover the new kind, the flag, clamping, NaN, and a rule kept across a clear. Engine tests cover forwarding. The same tests pass as WebAssembly.
- `cmd/mixerref` gains a ducking script, which plays a music track, a rule, and marked and unmarked cues, and `scripts/smoke-mixer.mjs` renders it in the browser's graph. The two must agree within 2% RMS.
- The native Beacon audio smoke checks that the device callback equals a reference mixer for a ducking request.

## References

[RFC 0046](../rfcs/0046-m46-sound-effects-and-ducking.md), [the mixer contract](audio-mixer-m15.md), [the music contract](music-m17.md), [`audio/mixer.go`](../audio/mixer.go), and [`internal/sound/queue.go`](../internal/sound/queue.go).
