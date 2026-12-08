# Play sounds

Goje plays short prepared clips, one looping music track, and one looping ambience track on desktop and in the browser. A game gives the host its clips and tracks at startup and requests them from `Update` by number, sounds with a gain and a stereo pan. Sound requests overlap: each one becomes a voice, and up to 16 voices play at once. The exact rules are in the [audio mixer specification](../specs/audio-mixer-m15.md) and the [music specification](../specs/music-m17.md).

## Prepare clips

Use mono, 48 kHz, signed 16-bit PCM WAV files of at most three seconds; the [Sound Maker](playground.md#make-a-sound-effect-in-the-browser) produces them. Decode each file once at startup with `audio.DecodeWAV` and pass the clips, at most 16, in `platform.Config.Sounds`. The index of a clip in that slice is its cue number. Leaving `Sounds` empty disables audio, and the game runs the same way.

```go
config.Sounds = []audio.Clip{bolt, hit, click} // cues 0, 1, and 2
```

## Play overlapping and positional sounds

`tick.PlaySound(cue)` plays a cue at full gain in the center. `tick.PlaySoundAt(cue, gain, pan)` sets the gain, from 0 to 1, and the pan, from -1 (left) to 1 (right). Values outside those ranges are clamped and NaN is treated as 0. Both return at once and never fail; call them only from `Update`.

For a sound that comes from a place, `audio.Spatialize` turns the listener's and the source's positions into a gain and a pan. The gain falls linearly from 1 at the listener to 0 at `hearing` units away, and the pan is the horizontal offset divided by half of `hearing`. Goje does not know about cameras or worlds, so use whatever coordinates make sense to the player, usually the screen position of the source and the center of the view:

```go
gain, pan := audio.Spatialize(viewCenterX, viewCenterY, boltScreenX, boltScreenY, 400)
tick.PlaySoundAt(cueBolt, gain*s.volume, pan)
```

The pan follows an equal-power law, the one the browser's stereo panner uses, so a sound keeps the same loudness as it moves across. A centered sound plays at about 0.707 of its amplitude in each speaker, so `PlaySound` cues are about 3 dB quieter than they were in the first audio version, which sent each cue at full amplitude to a mono output.

## Voice limits and what to rate-limit

The host plays at most 16 voices. A 17th request stops the oldest voice. At most 64 requests wait between two host passes, and further requests are dropped. Nothing reports a dropped request or a replaced voice to the game.

Those limits protect the device, not the mix. A fight that requests the same bolt on every tick of every guard fills the voices with copies of one sound and cuts off the alarm that matters. Decide in the game what is too frequent. The outpost, for example, plays at most one voice per cue every three ticks. Count ticks in your scene's own state rather than reading `Tick.Number`, so that replays behave the same.

Overlapping voices add up. Keep the sum of the gains of sounds that often play together near 1 or below. Desktop output clamps a louder sum to full scale, and browsers clip it in their own way.

## Volume and mute

Mute and volume belong to the game. Multiply the gain you pass by your volume setting, and pass 0, or skip the request, when muted. Goje has no master volume. Keep these settings out of replayed state: they do not change the match, so they belong next to the other presentation settings, not in the scene's hash or snapshot.

## Play music

A music track is a prepared mono 48 kHz clip that the host loops. You can render a score at startup as shown below, or load a mono 48 kHz, 16-bit FLAC with `audio.DecodeFLAC`. FLAC saves space in the bundle; after decode it uses the same memory and playback path as a score. The [FLAC specification](../specs/music-flac-m18.md) gives the limits and the Beacon conversion recipe. Pass at most 16 tracks in `platform.Config.Music`; the index is the track number.

Write a score in the Sound Maker's Music panel, by hand following the [score specification](../specs/music-m17.md), or [in code](#generate-sounds-and-music-in-code):

```go
//go:embed theme.json
var themeScore []byte

score, err := audio.DecodeScore(themeScore)
if err != nil {
	return err
}
theme, err := audio.RenderScore(score)
if err != nil {
	return err
}
config.Music = []audio.Clip{theme} // track 0
```

From `Update`, `tick.PlayMusic(track, gain, fadeMS)` starts a track, fading it in. Asking for another track fades the current one out and the new one in; asking for the track that is already playing only changes its gain, so a title screen and a match can both ask for the same theme without restarting it. `tick.SetMusicGain(gain, fadeMS)` ducks or restores it, for example under a pause menu, and `tick.StopMusic(fadeMS)` fades it out. Fades are in milliseconds, up to 10 seconds.

```go
tick.PlayMusic(0, 0.6*s.volume, 500)
tick.SetMusicGain(0.2*s.volume, 200) // pause menu opened
tick.StopMusic(1000)                  // match over
```

Music is not cleared with sounds. It keeps playing across scene changes, restarts, and focus loss, and stops only when asked or when the game ends. Requests made before the browser's first click are kept and take effect then. Music requests share the 64-request queue with sounds, so request music when it should change, not on every update. The music track plays centered at its gain, on top of the sounds, so leave room for both: keep the music gain well below 1.

## Generate sounds and music in code

The Sound Maker is the usual way to make an effect or a score. A game, or a tool that builds its assets, can also make them in Go, which suits effects that are a simple formula and themes that are a few notes.

`audio.EncodeWAV(pcm)` wraps packed little-endian signed 16-bit mono samples at `audio.SampleRate` in a WAV file that `audio.DecodeWAV` accepts. It refuses empty input, a partial sample, and a clip longer than three seconds. `audio.EncodeScore(score)` writes a `Score` in the canonical JSON that the Sound Maker opens. A `Score` has a tempo, a loop length in sixteenth-note steps, and up to four channels, each with one waveform and its notes. `audio.RenderScore` turns it into a track directly, so a game does not need the file.

The shapes are the constants of `audio.Waveform`: `audio.Sine`, `audio.Triangle`, and `audio.Square`, which `Oscillate` renders, and `audio.Noise`, which has no phase, so `Oscillate` plays it as a sine. A score channel may use any of the four: a noise channel gives a hi-hat, a snare, or a wash of wind under the tones. Each noise note draws the same sequence of random samples from `audio.NoiseSeed`, so a note sounds the same wherever it sits in the loop, its pitch is ignored, and its level and envelope work as for a tone. A score that uses noise is rejected by a release of Goje from before noise in scores, so a tool that must share scores with older games keeps to the three tones. There is no sawtooth. `Waveform.Valid` is true for all four.

```go
// A 0.15 second blip that falls in pitch and fades out.
n := audio.SampleRate * 15 / 100
pcm := make([]byte, 2*n)
for i := range n {
	t := float64(i) / audio.SampleRate
	cycles := 880*t - 2000*t*t // The integral of a frequency that falls from 880 Hz.
	s := int16(12000 * (1 - float64(i)/float64(n)) * audio.Square.Oscillate(cycles-math.Floor(cycles)))
	pcm[2*i], pcm[2*i+1] = byte(s), byte(s>>8)
}
wav, err := audio.EncodeWAV(pcm) // Write wav to assets/blip.wav to keep it.
if err != nil {
	return err
}
blip, err := audio.DecodeWAV(bytes.NewReader(wav))
if err != nil {
	return err
}

// A looping two-channel theme: a square melody over a triangle bass.
score := audio.Score{Version: audio.ScoreVersion, Tempo: 120, Steps: 8, Channels: []audio.Channel{
	{Waveform: audio.Square, Notes: []audio.Note{
		{Step: 0, Pitch: 69, Length: 2, Level: 60},
		{Step: 4, Pitch: 72, Length: 2, Level: 60},
	}},
	{Waveform: audio.Triangle, Notes: []audio.Note{{Step: 0, Pitch: 45, Length: 8, Level: 80}}},
}}
theme, err := audio.RenderScore(score)
if err != nil {
	return err
}
config.Sounds = []audio.Clip{blip} // cue 0
config.Music = []audio.Clip{theme} // track 0
```

Request them as usual, `tick.PlaySound(0)` for the blip and `tick.PlayMusic(0, 0.6, 500)` once for the theme. Generation uses the `math` package, which is fine here because it runs once at startup and its samples are output, not simulation state. `RenderScore` and `EncodeWAV` give the same bytes for the same input. A score is checked by `Score.Validate`, which `EncodeScore` and `RenderScore` call, so a pitch or length out of range is an error and not a bad sound.

## Duck the music under a cue

To keep a spoken line or an important cue audible over the music, set a ducking rule and play that cue with `tick.PlaySoundDucking(cue, gain, pan)`. `tick.SetDucking(amount, attackMS, releaseMS)` sets the gain, from 0 to 1, that the music is multiplied by while such a cue plays; 1, the default, does nothing, and NaN is treated as 1. The music falls to that gain over `attackMS` when the cue starts and returns to full over `releaseMS` after the last such cue ends, each up to 10 seconds. `PlaySoundDucking` is otherwise `PlaySoundAt`: the same limits, clamping, and drop rules apply, and cues played with `PlaySound` or `PlaySoundAt` never duck.

```go
tick.SetDucking(0.3, 50, 400) // once, when the match starts
tick.PlaySoundDucking(cueAnnouncer, 1, 0)
```

Ducking multiplies the music's gain and leaves its fades and `SetMusicGain` untouched. The rule is kept across scene changes and clears, as music requests are, and it does nothing on a host whose output lacks music. When a game plays more than 16 sounds at once, the Go mixer on desktop ends the dip of a ducking cue that the ring stops early, while the browser keeps the dip until that cue would have ended. The [ducking specification](../specs/audio-ducking-m46.md) gives the exact rules.

## Crossfade an ambience loop

Music fades the playing track out before it fades the next one in, so two music tracks never play together and a change dips to silence in between. For a day and a night loop that should flow into each other, use the ambience voice, a second looping voice that plays beside the music and crossfades. It plays a track of the same `Config.Music` bank, so a game with a music theme, a day loop, and a night loop lists three tracks.

```go
config.Music = []audio.Clip{theme, birdsong, crickets} // tracks 0, 1, and 2

tick.PlayMusic(0, 0.5*s.volume, 500)
tick.PlayAmbience(1, 0.4*s.volume, 1000) // Dawn: the birdsong fades in.
tick.PlayAmbience(2, 0.4*s.volume, 4000) // Dusk: the birdsong fades out as the crickets fade in, over 4 s.
tick.SetAmbienceGain(0.1*s.volume, 200)  // Under a pause menu.
tick.StopAmbience(1000)
```

Asking for a different track than the playing one starts it at once and fades it in while the playing track fades out over the same time, and asking for the playing track only changes its gain. A request during a crossfade cuts the track that was still fading out and crossfades from the new one. The ambience is not ducked, and like the music it keeps playing across scene changes and focus loss. Its requests share the 64-request queue, and a game that has no music bank has no ambience. A game that does not call it hears no change. The [ambience specification](../specs/audio-ambience-v1.md) gives the exact rules.

## Change the pitch of a cue

A cue has no playback rate, because the browser's resamplers and the Go mixer's would not agree sample for sample, and a rate that follows a speed would need a handle on the playing voice. A speed-following whoosh is done in steps instead: make a few copies of the cue at startup, each resampled by a ratio, and play the one nearest to the speed. The copies are ordinary clips, so both hosts play them alike. This is the compiled example of the `audio` package, `Example_pitchVariants`; the clip is at most three seconds, so a ratio below 1 must leave room.

```go
// resample plays clip at ratio times its speed: 2 is an octave up and half as long.
func resample(clip audio.Clip, ratio float64) (audio.Clip, error) {
	pcm := clip.PCM()
	in := len(pcm) / 2
	at := func(i int) float64 { return float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) }
	out := make([]byte, 0, 2*int(float64(in)/ratio)+2)
	for k := 0; float64(k)*ratio < float64(in-1); k++ {
		pos := float64(k) * ratio
		i := int(pos)
		v := at(i) + (at(i+1)-at(i))*(pos-float64(i))
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(v)))
	}
	wav, err := audio.EncodeWAV(out)
	if err != nil {
		return audio.Clip{}, err
	}
	return audio.DecodeWAV(bytes.NewReader(wav))
}

for _, ratio := range []float64{0.8, 1, 1.25, 1.6} { // Cue i + whooshBase is the i-th copy.
	variant, err := resample(whoosh, ratio)
	// Append variant to the cues.
}
tick.PlaySoundAt(whooshBase+int(speed*3), gain, pan) // Pick the copy by speed, and rate-limit as above.
```

Each copy uses one of the 16 cue numbers and its own memory, and the steps are audible, so a pitch that glides while a sound plays is not possible. The copies are made once, outside the simulation, so the platform's rounding of the interpolation does not matter.

## Lifecycle

- Browsers start audio only after a trusted click, tap, or key press. Sound requests made before that are dropped and are not played later; music requests wait.
- Focus loss, page suspension, and scene exit, including a restart, clear pending sound requests and stop every sound voice. Nothing resumes when the game comes back. Music is not cleared; a suspended browser page pauses it.
- Without an audio device, or when the browser lacks Web Audio, the host logs once and the game runs silently.

## Nested runtimes and replays

A sound request is output. A replay records input, so playing a recording through the same scene requests the same sounds as the original session. A scene that runs another `engine.Runtime` inside it, such as a replay viewer, passes its own output on before each step, so the nested scenes are heard:

```go
v.playback.SetSoundOutput(tick.Sound())
err := v.playback.Step(engine.Input{})
```

The nested runtime shares the queue. When its scene exits, for example when the viewer stops it, every voice stops, including voices the outer scene started. Without `SetSoundOutput`, a nested runtime plays nothing. The [replay guide](replays.md#play-a-recording) shows a complete viewer.

## Check your change

- `go test ./audio ./internal/sound ./engine` runs the mixer, music, score, queue, and runtime tests. Add `GOOS=js GOARCH=wasm` and `-exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec"` to run them as WebAssembly under Node. `go test -fuzz FuzzDecodeScore ./audio` fuzzes the score decoder.
- `node scripts/smoke-mixer.mjs` compares the Go mixer with the browser's Web Audio graphs for a fixed script of overlapping voices, one of music requests, one of a music track ducked by marked cues, and one of an ambience crossfade beside music in Chromium. Run it with `PLAYWRIGHT_BROWSERS_PATH` set to the repository's Playwright cache.
- `make smoke-beacon-audio` checks the mixed output of the desktop device callback and the browser's playback in Beacon.
- `make smoke-hero-audio` plays every one of Hero's cues, a chord of three, and a half-gain cue panned left through Hero's own cue bank, and compares what reaches the device with the mixer: natively every buffer of the null device must equal a reference mixer exactly, and in Chromium the samples of the page's audio graph must be within 2^-16 of full scale of the mixer's output, at the best alignment within four frames because Chromium starts a source on a neighboring sample at times, on a context forced to the cues' 48 kHz. It does not cover browser resampling, which the Beacon smoke does, nor Firefox and WebKit, which skip it with a printed note.
- `go test -run '^$' -bench MixerRender ./audio` reports the time to mix 16 voices into one 512-frame buffer, which lasts 10.7 ms.
