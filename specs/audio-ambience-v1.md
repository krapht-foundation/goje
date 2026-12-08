# Audio ambience, version 1

This document is the contract of the ambience voice: a second looping voice that plays beside the music and crossfades to its next track. It extends the [audio mixer contract](audio-mixer-m15.md), the [music contract](music-m17.md), and the [ducking contract](audio-ducking-m46.md). With no ambience request, every rule of those documents behaves exactly as before, and the mixer's output is the same sample for sample. The Go mixer and the browser host implement it identically.

## Scope and ownership

Goje owns the ambience voice, its crossfade, and its three requests on both hosts. The game owns which tracks are ambience, when they change, and how loud they are. A day and night game requests the day track in the morning and the night track at dusk, and the voice does the crossfade. Music has no crossfade, because it fades the current track out before the next one fades in, so it dips to silence between two tracks; a game that wants no dip plays one track on each voice, or uses the ambience voice for the two tracks.

## Contract

### Requests

- `Tick.PlayAmbience(track, gain, fadeMS)`, `Tick.StopAmbience(fadeMS)`, and `Tick.SetAmbienceGain(gain, fadeMS)` forward to the output when it implements the optional interface `engine.AmbienceOutput`, which the host's output implements, and do nothing otherwise. `engine.SoundOutput` and `engine.MusicOutput` do not change.
- `track` is an index into `platform.Config.Music`: the ambience voice shares the music bank, so one track can be music in one scene and ambience in another. Gain is linear, 0 to 1, clamped with NaN as 0. Fades are milliseconds, clamped to 0 through 10,000 (`audio.MaxFadeMS`).
- The queue has three more request kinds that follow the earlier ones. They are accepted while the device is not ready, kept across a clear and in order, and dropped when the track is outside the music bank or there is no music bank, as music requests are. They share the 64-request capacity.
- Ambience, like music, is output: a replay and the simulation never depend on it, and it keeps playing across scene changes, `Clear`, focus loss, and suspension. Only `StopAmbience` and the end of `platform.Run` stop it.

### Mixer

- `Mixer.PlayAmbience(clip, gain, fadeMS)`, `StopAmbience(fadeMS)`, and `SetAmbienceGain(gain, fadeMS)` take a clip, as `PlayMusic` does. The voice plays one current track, centered, `sample × gain` on both channels, looping, and while a crossfade runs, one fading-out track beside it.
- With no track playing, `PlayAmbience` starts the clip at its first sample with gain 0 and ramps to `gain` over `fadeMS`.
- When the clip is the current track and that track is not stopping, only the gain ramps to `gain`, and the position is kept.
- Otherwise it is a crossfade. The current track keeps its position and ramps from its present gain to 0 over `fadeMS`, and the clip starts at once at its first sample with gain 0 and ramps to `gain` over the same time. The fading track ends on the frame its ramp ends. A track that is still fading out from an earlier crossfade ends at once, before the new crossfade starts. A fade of 0 ends the old track at once and starts the new one at `gain`.
- `StopAmbience` ramps the current track to 0 and then ends it; a track that is fading out after a crossfade keeps fading. `SetAmbienceGain` ramps the current track to `gain`, and does nothing while no track plays or the track is stopping. A request to play a track that is stopping is a crossfade from it.
- A ramp is linear from the gain at the frame of the request. A frame adds the sample before it advances the ramps, as the music voice does. A zero clip is ignored.
- The ambience is added after the sound voices and the music voice, before the sum is clamped. A ducking rule does not touch it. `Reset` does not stop it.
- The mixer allocates nothing for ambience, and an ambience voice that has never played adds no sample.

### Hosts

- The desktop host applies the three requests in order with the mixer methods of the same name.
- The browser host keeps two tracks, each a looping `AudioBufferSourceNode` through its own `GainNode` to the destination: none passes the duck node. A ramp is the one of the music voice: `cancelScheduledValues`, `setValueAtTime` with the ramp's present value, and `linearRampToValueAtTime`. A crossfade ramps the current track to 0, starts the next track's source at the context's current time with a ramp up from 0, and releases the old track at the first frame after its ramp ends. A stop releases the current track in the same way. Shutdown ends both.

## Limits

One ambience voice with at most one fading-out track. At most 16 music tracks. A game that needs more simultaneous loops mixes them into one track in a score or a FLAC file, or crossfades the ambience voice between them. There is no per-sound loop and no third loop.

## Verification

- Go tests check the gain frame by frame for a fade in, a stop, and a crossfade between two tracks hand-computed from the ramp rule, that a request for the playing track keeps its position, that the ambience is not ducked and adds to the music, that `Reset` keeps it, that an ambience that was started and stopped leaves the music's output sample for sample unchanged, and that the mixer allocates nothing. The queue tests cover the kinds, clamping, NaN, requests kept across a clear, and the missing bank. The engine test covers forwarding. The same tests pass as WebAssembly.
- `cmd/mixerref` has an ambience script of a fade in, a crossfade, a gain change, a crossfade back, a replacement during a crossfade, a request for the playing track, and a stop, with a music track playing beside it, and `scripts/smoke-mixer.mjs` renders it in the browser's graph. The two must agree within 2% RMS, and the smoke fails on a script cut to its first request, so a missing crossfade cannot pass.
- A WebAssembly test of the browser host runs `webAmbience` against a fake Web Audio context and pins the calls of a crossfade, a gain change, a stop, and a request during a stop.

## References

[The mixer contract](audio-mixer-m15.md), [the music contract](music-m17.md), [the ducking contract](audio-ducking-m46.md), [`audio/mixer.go`](../audio/mixer.go), and [`internal/platform/browser/ambience_js.go`](../internal/platform/browser/ambience_js.go).
