package replay_test

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/replay"
)

// oneRun is a recording of one run of one tick, with the given run flags, tick
// count field, and field bytes written by hand.
func oneRun(flags uint16, ticks uint32, payload ...byte) []byte {
	data := b0()
	data = data[:len(data)-12]
	data = binary.LittleEndian.AppendUint32(data, 1)
	data = binary.LittleEndian.AppendUint32(data, 1)
	data = binary.LittleEndian.AppendUint16(data, flags)
	data = binary.LittleEndian.AppendUint32(data, ticks)
	data = append(data, payload...)
	return binary.LittleEndian.AppendUint32(data, 0)
}

func TestExtensionBlockLayoutAndRoundTrip(t *testing.T) {
	in := engine.Input{
		Held:        engine.KeyA,
		MoreHeld:    engine.KeyE | engine.KeyF10,
		MorePressed: engine.KeyBackspace,
		Wheel:       engine.Wheel{X: -1, Y: 240},
	}
	data, err := replay.Encode(&replay.Recording{
		Meta: meta, Interval: 1, Runs: []replay.Run{{Input: in, Ticks: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The tick count has bit 31 set, then the held keys, then the extension block.
	word := func(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }
	payload := binary.LittleEndian.AppendUint32(nil, uint32(engine.KeyA))
	payload = append(payload, 7) // More held, more pressed, and wheel.
	payload = append(payload, word(uint64(in.MoreHeld))...)
	payload = append(payload, word(uint64(in.MorePressed))...)
	payload = binary.LittleEndian.AppendUint32(payload, 1<<32-1) // X is -1.
	payload = binary.LittleEndian.AppendUint32(payload, 240)
	want := oneRun(1, 1|1<<31, payload...)
	if !bytes.Equal(data, want) {
		t.Fatalf("encoded\n%x\nwant\n%x", data, want)
	}
	got, err := replay.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Runs) != 1 || got.Runs[0].Ticks != 1 || got.Runs[0].Input != in {
		t.Fatalf("decoded %+v", got.Runs)
	}
}

// An input with none of the new fields keeps the bytes it had before they
// existed: the tick count has no bit 31 and there is no block. A decoder from
// before them refuses a run that uses them, because the tick count exceeds
// MaxTicks.
func TestExtensionBitOnlyWhenUsed(t *testing.T) {
	plain, err := replay.Encode(&replay.Recording{
		Meta: meta, Interval: 1, Runs: []replay.Run{{Input: engine.Input{Held: engine.KeyA}, Ticks: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := oneRun(1, 1, byte(engine.KeyA), 0, 0, 0); !bytes.Equal(plain, want) {
		t.Fatalf("encoded\n%x\nwant\n%x", plain, want)
	}
	if replay.MaxTicks >= 1<<31 {
		t.Fatal("the extension bit is a valid tick count")
	}
}

func TestDecodeRejectsNonCanonicalExtension(t *testing.T) {
	const ext = 1<<31 | 1
	word := func(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"no block flags":     {oneRun(0, ext, 0), "empty or unknown"},
		"unknown flag":       {oneRun(0, ext, 8), "empty or unknown"},
		"more held zero":     {oneRun(0, ext, append([]byte{1}, word(0)...)...), "more held keys flagged but empty"},
		"more pressed zero":  {oneRun(0, ext, append([]byte{2}, word(0)...)...), "more pressed keys flagged but empty"},
		"wheel zero":         {oneRun(0, ext, append([]byte{4}, word(0)...)...), "wheel flagged but zero"},
		"truncated block":    {oneRun(0, ext, 1, 1, 0), "truncated"},
		"missing block":      {oneRun(0, ext), "empty or unknown"},
		"bit on a long run":  {oneRun(0, 1<<31|1<<21, 1, 1, 0, 0, 0, 0, 0, 0, 0), "outside"},
		"bit without a tick": {oneRun(0, 1<<31, 1, 1, 0, 0, 0, 0, 0, 0, 0), "outside"},
	} {
		if _, err := replay.Decode(tc.data); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
	if _, err := replay.Decode(oneRun(0, ext, append([]byte{1}, word(4)...)...)); err != nil {
		t.Fatalf("valid block rejected: %v", err)
	}
}

func TestRunsMergeOnlyWhenNewFieldsMatch(t *testing.T) {
	data, err := replay.Encode(&replay.Recording{Meta: meta, Interval: 1, Runs: []replay.Run{
		{Input: engine.Input{MoreHeld: engine.KeyE}, Ticks: 1},
		{Input: engine.Input{MoreHeld: engine.KeyE, Wheel: engine.Wheel{Y: 1}}, Ticks: 1},
		{
			Input: engine.Input{
				MoreHeld:    engine.KeyE,
				MorePressed: engine.KeyE,
				Wheel:       engine.Wheel{Y: 1},
			},
			Ticks: 1,
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := replay.Decode(data); err != nil || len(got.Runs) != 3 {
		t.Fatalf("decoded %v, %v", got, err)
	}
	if _, err := replay.Encode(&replay.Recording{Meta: meta, Interval: 1, Runs: []replay.Run{
		{Input: engine.Input{Wheel: engine.Wheel{X: 3}}, Ticks: 1},
		{Input: engine.Input{Wheel: engine.Wheel{X: 3}}, Ticks: 1},
	}}); err == nil {
		t.Fatal("two adjacent runs with the same wheel were accepted")
	}
}
