// Command soundmaker hosts the effect and music documents for the browser
// Sound Maker.
package main

import (
	"math"
	"syscall/js"

	"github.com/krapht-foundation/goje/internal/soundmaker"
)

func main() {
	doc := soundmaker.New()
	music := soundmaker.NewMusic()
	uint8Array := js.Global().Get("Uint8Array")
	api := map[string]any{
		"limits": map[string]any{
			"minHz": soundmaker.MinHz, "maxHz": soundmaker.MaxHz,
			"minDurationMS": soundmaker.MinDurationMS, "maxDurationMS": soundmaker.MaxDurationMS,
			"minCutoffHz": soundmaker.MinCutoffHz, "maxCutoffHz": soundmaker.MaxCutoffHz,
			"minResonance": soundmaker.MinResonance, "maxResonance": soundmaker.MaxResonance,
		},
		"settings": callback(func(_ []js.Value) any {
			s := doc.Settings()
			return map[string]any{
				"waveform": string(s.Waveform), "startHz": s.StartHz, "endHz": s.EndHz,
				"durationMS": s.DurationMS, "attackMS": s.AttackMS, "releaseMS": s.ReleaseMS,
				"filter": string(s.Filter), "cutoffStartHz": s.CutoffStartHz,
				"cutoffEndHz": s.CutoffEndHz, "resonance": s.Resonance,
			}
		}),
		// apply(waveform, startHz, endHz, durationMS, attackMS, releaseMS, filter,
		// cutoffStartHz, cutoffEndHz, resonance) returns "" on success or a
		// diagnostic; a rejected call keeps the current sound.
		"apply": callback(func(args []js.Value) any {
			if len(args) != 10 || args[0].Type() != js.TypeString || args[6].Type() != js.TypeString {
				return "Expected a waveform, a filter, and eight whole numbers."
			}
			var n [8]int
			for i := range n {
				v := args[i+1]
				if i >= 5 {
					v = args[i+2] // Skip the filter name at index 6.
				}
				if v.Type() != js.TypeNumber || v.Float() != math.Trunc(v.Float()) ||
					math.Abs(v.Float()) > 1<<31 {
					return "Pitch, duration, attack, release, cutoff, and resonance must be whole numbers."
				}
				n[i] = v.Int()
			}
			return diagnostic(doc.Apply(soundmaker.Settings{
				Waveform: soundmaker.Waveform(args[0].String()),
				StartHz:  n[0], EndHz: n[1], DurationMS: n[2], AttackMS: n[3], ReleaseMS: n[4],
				Filter:        soundmaker.Filter(args[6].String()),
				CutoffStartHz: n[5], CutoffEndHz: n[6], Resonance: n[7],
			}))
		}),
		// pcm returns a copy of the samples that the export encodes.
		"pcm": callback(func(_ []js.Value) any { return bytesToJS(uint8Array, doc.PCM()) }),
		"exportWAV": callback(func(_ []js.Value) any {
			data, err := doc.ExportWAV()
			if err != nil {
				return err.Error()
			}
			return bytesToJS(uint8Array, data)
		}),
		// score returns the canonical JSON of the current score, which the
		// Music panel edits and exports.
		"score": callback(func(_ []js.Value) any { return string(music.JSON()) }),
		// applyScore(text) returns "" on success or a diagnostic; a rejected
		// score keeps the current one.
		"applyScore": callback(func(args []js.Value) any {
			if len(args) != 1 || args[0].Type() != js.TypeString {
				return "Expected the score as text."
			}
			return diagnostic(music.ApplyJSON([]byte(args[0].String())))
		}),
		// scorePCM returns a copy of one rendered loop of the score.
		"scorePCM": callback(func(_ []js.Value) any { return bytesToJS(uint8Array, music.PCM()) }),
	}
	js.Global().Set("gojeSoundMaker", api)
	// The page owns these callbacks for the lifetime of the Wasm instance.
	select {}
}

func callback(fn func([]js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any { return fn(args) })
}

func bytesToJS(uint8Array js.Value, data []byte) js.Value {
	out := uint8Array.New(len(data))
	js.CopyBytesToJS(out, data)
	return out
}

func diagnostic(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}
