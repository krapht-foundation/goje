package sprite_test

import (
	"bytes"
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/internal/spriteformat"
	"github.com/krapht-foundation/goje/sprite"
)

func frameJSON(ticks int, extra string) string {
	return `{"x":0,"y":0,"width":24,"height":20,"pivotX":12,"pivotY":20,"ticks":` + itoa(
		ticks,
	) + extra + `}`
}

func itoa(n int) string { return strconv.Itoa(n) }

func decodeV2(tb testing.TB, version, clips string) (*sprite.Sheet, error) {
	tb.Helper()
	return sprite.Decode(
		bytes.NewReader(tomatoPNG),
		strings.NewReader(`{"version":`+version+`,"clips":`+clips+`}`),
	)
}

const swingClip = `[{"name":"swing","frames":[` +
	`{"x":0,"y":0,"width":24,"height":20,"pivotX":12,"pivotY":20,"ticks":4},` +
	`{"x":0,"y":0,"width":24,"height":20,"pivotX":12,"pivotY":20,"ticks":6,"events":["whoosh","spark"],` +
	`"hitboxes":[{"name":"hit","x":8,"y":-12,"width":24,"height":24}]},` +
	`{"x":0,"y":0,"width":24,"height":20,"pivotX":12,"pivotY":20,"ticks":8}]}]`

func TestVersionTwoFramesCarryEventsAndHitboxes(t *testing.T) {
	sheet, err := decodeV2(t, "2", swingClip)
	if err != nil {
		t.Fatal(err)
	}
	clip, _ := sheet.Clip("swing")
	f := clip.Frame(1)
	if !slices.Equal(f.Events, []string{"whoosh", "spark"}) {
		t.Errorf("events = %v", f.Events)
	}
	box, ok := f.Hitbox("hit")
	if !ok || box.Rect != image.Rect(8, -12, 32, 12) {
		t.Errorf("hit = %v, %v", box, ok)
	}
	if _, ok := f.Hitbox("hurt"); ok {
		t.Error("found a hitbox that is not there")
	}
	// Frame one holds ticks 4 to 10 of the swing, which is the window of its hitbox.
	if from, to, ok := clip.Window("hit"); !ok || from != 4 || to != 10 {
		t.Errorf("window = [%d, %d) %v, want [4, 10)", from, to, ok)
	}
	if _, _, ok := clip.Window("hurt"); ok {
		t.Error("a window for a hitbox no frame has")
	}
	if len(clip.Frame(0).Events) != 0 || len(clip.Frame(0).Hitboxes) != 0 {
		t.Error("a frame without data has some")
	}
}

func TestHitboxPlacement(t *testing.T) {
	box := sprite.Hitbox{Name: "hit", Rect: image.Rect(8, -12, 32, 12)}
	if x, y, w, h := box.Place(100, 50, 2, false); x != 116 || y != 26 || w != 48 || h != 48 {
		t.Errorf("placed at %v %v %v %v", x, y, w, h)
	}
	// Mirrored about the pivot, the box that reached right reaches left by as much.
	if x, y, w, h := box.Place(100, 50, 2, true); x != 36 || y != 26 || w != 48 || h != 48 {
		t.Errorf("mirrored at %v %v %v %v", x, y, w, h)
	}
}

func TestVersionRules(t *testing.T) {
	v1Frame := `{"x":0,"y":0,"width":24,"height":20,"pivotX":12,"pivotY":20,"ticks":1`
	for name, c := range map[string]struct {
		version, clips string
		valid          bool
	}{
		"v1 with no new data":    {"1", `[{"name":"idle","frames":[` + v1Frame + `}]}]`, true},
		"v2 with no new data":    {"2", `[{"name":"idle","frames":[` + v1Frame + `}]}]`, true},
		"v1 with events":         {"1", `[{"name":"idle","frames":[` + v1Frame + `,"events":["a"]}]}]`, false},
		"v1 with hitboxes":       {"1", `[{"name":"idle","frames":[` + v1Frame + `,"hitboxes":[]}]}]`, false},
		"v3":                     {"3", `[{"name":"idle","frames":[` + v1Frame + `}]}]`, false},
		"empty lists":            {"2", `[{"name":"idle","frames":[` + v1Frame + `,"events":[],"hitboxes":[]}]}]`, true},
		"bad event name":         {"2", `[{"name":"idle","frames":[` + v1Frame + `,"events":["Bad"]}]}]`, false},
		"event not a string":     {"2", `[{"name":"idle","frames":[` + v1Frame + `,"events":[3]}]}]`, false},
		"nine events":            {"2", `[{"name":"idle","frames":[` + v1Frame + `,"events":["a","a","a","a","a","a","a","a","a"]}]}]`, false},
		"empty hitbox":           {"2", `[{"name":"idle","frames":[` + v1Frame + `,"hitboxes":[{"name":"h","x":0,"y":0,"width":0,"height":4}]}]}]`, false},
		"huge hitbox":            {"2", `[{"name":"idle","frames":[` + v1Frame + `,"hitboxes":[{"name":"h","x":0,"y":0,"width":5000,"height":4}]}]}]`, false},
		"hitbox missing field":   {"2", `[{"name":"idle","frames":[` + v1Frame + `,"hitboxes":[{"name":"h","x":0,"y":0,"width":4}]}]}]`, false},
		"hitbox unknown field":   {"2", `[{"name":"idle","frames":[` + v1Frame + `,"hitboxes":[{"name":"h","x":0,"y":0,"width":4,"height":4,"z":1}]}]}]`, false},
		"duplicate events field": {"2", `[{"name":"idle","frames":[` + v1Frame + `,"events":[],"events":[]}]}]`, false},
	} {
		t.Run(name, func(t *testing.T) {
			sheet, err := decodeV2(t, c.version, c.clips)
			if (err == nil) != c.valid || (sheet != nil) != c.valid {
				t.Fatalf("valid = %v, want %v (%v)", err == nil, c.valid, err)
			}
		})
	}
	// The version may come after the clips, and version 1 data in them is still refused.
	late := `{"clips":[{"name":"idle","frames":[` + v1Frame + `,"events":["a"]}]}],"version":1}`
	if _, err := sprite.Decode(bytes.NewReader(tomatoPNG), strings.NewReader(late)); err == nil {
		t.Error("version 1 after its clips let version 2 data through")
	}
}

func TestEncodeWritesTheLowestVersionAndRoundTrips(t *testing.T) {
	size := image.Pt(98, 24)
	plain := []spriteformat.Clip{{Name: "idle", Frames: []spriteformat.Frame{
		{Source: image.Rect(0, 0, 24, 20), Pivot: image.Pt(12, 20), Ticks: 3},
	}}}
	data, err := spriteformat.Encode(size, plain)
	if err != nil || !bytes.HasPrefix(data, []byte(`{"version":1,`)) ||
		bytes.Contains(data, []byte("events")) {
		t.Fatalf(
			"a clip with no new data encodes as %s, %v; want version 1 with no new fields",
			data,
			err,
		)
	}
	rich := []spriteformat.Clip{{Name: "swing", Frames: []spriteformat.Frame{
		{Source: image.Rect(0, 0, 24, 20), Pivot: image.Pt(12, 20), Ticks: 3},
		{
			Source: image.Rect(
				0,
				0,
				24,
				20,
			),
			Pivot:    image.Pt(12, 20),
			Ticks:    5,
			Events:   []string{"whoosh"},
			Hitboxes: []spriteformat.Hitbox{{Name: "hit", Rect: image.Rect(-4, -6, 20, 18)}},
		},
	}}}
	data, err = spriteformat.Encode(size, rich)
	if err != nil || !bytes.HasPrefix(data, []byte(`{"version":2,`)) {
		t.Fatalf("a clip with events encodes as %s, %v; want version 2", data, err)
	}
	var got []spriteformat.Clip
	if err := spriteformat.DecodeClips(
		bytes.NewReader(data),
		size,
		func(c spriteformat.Clip) { got = append(got, c) },
	); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !slices.EqualFunc(got[0].Frames, rich[0].Frames, spriteformat.Frame.Equal) {
		t.Errorf("round trip changed the clip: %+v", got)
	}
	again, _ := spriteformat.Encode(size, got)
	if !bytes.Equal(data, again) {
		t.Error("encoding is not stable")
	}
	bad := slices.Clone(rich)
	bad[0].Frames = []spriteformat.Frame{{
		Source: image.Rect(0, 0, 24, 20), Pivot: image.Pt(12, 20), Ticks: 1, Events: []string{"No"},
	}}
	if _, err := spriteformat.Encode(size, bad); err == nil {
		t.Error("encoded an invalid event name")
	}
}

func clipOf(tb testing.TB, name, frames string) sprite.Clip {
	tb.Helper()
	sheet, err := decodeV2(tb, "2", `[{"name":"`+name+`","frames":[`+frames+`]}]`)
	if err != nil {
		tb.Fatal(err)
	}
	c, _ := sheet.Clip(name)
	return c
}

func TestPlayerReportsEachEventOnce(t *testing.T) {
	clip := clipOf(t, "step", frameJSON(2, `,"events":["a"]`)+","+frameJSON(1, `,"events":["b"]`))
	var p sprite.Player
	got := make([]string, 0, 8)
	for range 8 {
		p.Step(clip)
		got = append(got, strings.Join(p.Events(), "+")+".")
	}
	// Start (a), a held tick, b, then the loop starts a again, and so on.
	if want := []string{"a.", ".", "b.", "a.", ".", "b.", "a.", "."}; !slices.Equal(got, want) {
		t.Errorf("events by tick = %q, want %q", got, want)
	}
	if p.Loops() != 2 {
		t.Errorf("loops = %d, want 2", p.Loops())
	}
}

func TestMachineTransitions(t *testing.T) {
	idle := clipOf(t, "idle", frameJSON(5, ""))
	move := clipOf(t, "move", frameJSON(2, "")+","+frameJSON(2, ""))
	swing := clipOf(t, "swing", frameJSON(2, "")+","+frameJSON(2, ""))
	m := sprite.NewMachine()
	sIdle, sMove, sSwing := m.Add(idle), m.Add(move), m.Add(swing)
	var walking, attacking bool
	m.Rule(
		sprite.Rule{From: sprite.Any, To: sSwing, When: func() bool { return attacking }, Blend: 4},
	)
	m.Rule(sprite.Rule{From: sSwing, To: sIdle, AfterClip: true})
	m.Rule(sprite.Rule{From: sIdle, To: sMove, When: func() bool { return walking }})
	m.Rule(sprite.Rule{From: sMove, To: sIdle, When: func() bool { return !walking }})
	m.Rule(sprite.Rule{From: sIdle, To: 99}) // To a state that does not exist does nothing.

	m.Step()
	if m.State() != sIdle {
		t.Fatalf("starts in %d, want idle", m.State())
	}
	walking = true
	m.Step()
	if m.State() != sMove {
		t.Fatalf("walking leaves the machine in %d, want move", m.State())
	}
	walking, attacking = false, true
	m.Step()
	if m.State() != sSwing {
		t.Fatalf("attacking from move leaves %d, want swing", m.State())
	}
	// The frame of move that was left fades over 4 ticks, at full weight as the blend starts.
	f, w, ok := m.Fade()
	if !ok || w != 1 || f.Source != move.Frame(0).Source {
		t.Errorf("fade = %v %v %v, want the move frame at 1", f.Source, w, ok)
	}
	attacking = false
	for i, want := range []float64{0.75, 0.5, 0.25} {
		m.Step()
		if _, w, ok := m.Fade(); !ok || w != want {
			t.Fatalf("fade on tick %d is %v %v, want %v", i+1, w, ok, want)
		}
	}
	m.Step()
	if _, _, ok := m.Fade(); ok {
		t.Error("the fade outlasted its 4 ticks")
	}
	// The 4 tick swing has played through once by now, and the next step lets it go to idle.
	if m.State() != sSwing {
		t.Fatalf("the swing was cut off at %d", m.State())
	}
	m.Step()
	if m.State() != sIdle {
		t.Errorf("after the swing the state is %d, want idle", m.State())
	}
	if _, ok := m.Frame(); !ok {
		t.Error("no frame")
	}
}

func TestOverlayPlaysOnceOverTheBase(t *testing.T) {
	base := clipOf(t, "idle", frameJSON(9, ""))
	flash := clipOf(t, "flash", frameJSON(1, "")+","+frameJSON(2, ""))
	m := sprite.NewMachine()
	m.Add(base)
	m.Step()
	if _, ok := m.OverlayFrame(); ok {
		t.Fatal("an overlay with none started")
	}
	m.Overlay(flash)
	shown := make([]bool, 0, 5)
	for range 5 {
		_, ok := m.OverlayFrame()
		shown = append(shown, ok)
		m.Step()
	}
	// Three ticks of frames, then it is over.
	if want := []bool{true, true, true, false, false}; !slices.Equal(shown, want) {
		t.Errorf("overlay shown by tick = %v, want %v", shown, want)
	}
	if _, ok := m.Frame(); !ok {
		t.Error("the base stopped")
	}
	var empty sprite.Machine
	empty.Step() // A machine with no states does nothing.
}

// A rule that holds and points at the current state stops the search, so an earlier, higher
// priority rule keeps its state while a later one that would also hold is not taken.
func TestAHoldingRuleToTheCurrentStateStopsTheSearch(t *testing.T) {
	a := clipOf(t, "a", frameJSON(3, ""))
	b := clipOf(t, "b", frameJSON(3, ""))
	m := sprite.NewMachine()
	sa, sb := m.Add(a), m.Add(b)
	m.Rule(sprite.Rule{From: sprite.Any, To: sb, When: func() bool { return true }})
	m.Rule(sprite.Rule{From: sprite.Any, To: sa})
	m.Step()
	m.Step()
	if m.State() != sb {
		t.Errorf("state = %d, want b held by the first rule", m.State())
	}
}
