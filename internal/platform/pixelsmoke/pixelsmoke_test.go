package main

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// The scenes must exercise what the smokes claim: the blend shows a fading frame under the new
// one, and the overlay starts, changes frame, and ends.
// frameOf is the id of a scenario's step.
func frameOf(name string, step int) int {
	id := 0
	for _, s := range scenarios {
		if s.name == name {
			return id + step
		}
		id += s.steps
	}
	panic(name)
}

func TestClipScenesExerciseBlendAndOverlay(t *testing.T) {
	var fades []float64
	overlays := make([]bool, 0, len(clipStates))
	for step := range clipStates {
		f := clipAt(step)
		if f.hasFade {
			fades = append(fades, f.weight)
		}
		overlays = append(overlays, f.hasO)
	}
	if len(fades) < 3 || fades[0] != 1 || fades[1] != 0.5 {
		t.Errorf("fade weights %v, want 1 then 0.5 among at least three", fades)
	}
	first, second := clipAt(5), clipAt(6) // Steps 5 and 6 of the clip scenario.
	if !first.hasO || !second.hasO || first.over.Source == second.over.Source {
		t.Errorf(
			"overlay frames %v and %v, want two different frames",
			first.over.Source,
			second.over.Source,
		)
	}
	if overlays[len(overlays)-1] {
		t.Error("the overlay never ended")
	}
}

// A flash over a known background must give the blend of its tint, scaled by what is left of it.
func TestFlashBlendsItsTintOverTheKnownBackground(t *testing.T) {
	// Effects step 4 is the flash at full strength over the left half's color (60, 90, 60).
	got := reference(frameOf("effects", 4), 1).NRGBAAt(100, 150)
	a := float64(flashTint.A) / 255
	want := color.NRGBA{
		R: uint8(
			float64(flashTint.R)*a + 60*(1-a) + 0.5,
		),
		G: uint8(float64(flashTint.G)*a + 90*(1-a) + 0.5),
		B: uint8(float64(flashTint.B)*a + 60*(1-a) + 0.5),
		A: 255,
	}
	if got != want {
		t.Errorf("flashed pixel = %v, want %v", got, want)
	}
}

// Sparks are drawn where the effects package puts them: the burst's first frame must light the
// pixel at its origin, and later frames must light pixels away from it.
func TestSparksLeaveTheOrigin(t *testing.T) {
	bg := color.NRGBA{R: 60, G: 90, B: 60, A: 255}
	if reference(frameOf("effects", 0), 1).NRGBAAt(159, 100) == bg {
		t.Error("the burst's origin shows no spark")
	}
	moved := 0
	img := reference(frameOf("effects", 1), 1)
	for y := range 90 {
		for x := range 150 {
			if img.NRGBAAt(x, y) != bg && (x >= 30 || y >= 6) {
				moved++
			}
		}
	}
	if moved == 0 {
		t.Error("no spark moved up and to the left of the origin")
	}
}

// The tolerance must let an edge disagreement pass and fail a shifted picture, a flipped one, and
// a wrong color.
func TestCompareFailsWhatItShould(t *testing.T) {
	for id := range compared {
		want := reference(id, 2)
		if r := Compare(want, want); !r.Pass() || r.Edge != 0 {
			t.Errorf("frame %d differs from itself: %v", id, r)
		}
	}
	want := reference(0, 1)
	shifted := image.NewNRGBA(want.Rect)
	for y := range height {
		for x := 1; x < width; x++ {
			shifted.SetNRGBA(x, y, want.NRGBAAt(x-1, y))
		}
	}
	if Compare(shifted, want).Pass() {
		t.Error("a frame shifted by a pixel passed")
	}
	mirrored := image.NewNRGBA(want.Rect)
	for y := range height {
		for x := range width {
			mirrored.SetNRGBA(x, y, want.NRGBAAt(width-1-x, y))
		}
	}
	if Compare(mirrored, want).Pass() {
		t.Error("a mirrored frame passed")
	}
	if id, ok := FrameID(want, 1); !ok || id != 0 {
		t.Errorf("FrameID = %d %v, want 0 true", id, ok)
	}
}

// A picture whose samples sit within a hair of an edge or a texel boundary depends on how a host
// breaks the tie, so the pictures of backdrops, clips, and plain scaling must keep a margin at
// every
// scale a host uses: 1 and 2 in a browser, and 2 and 4 on a desktop display.
func TestPicturesWithoutTurnsAvoidTies(t *testing.T) {
	ids := make([]int, 0, 4+len(clipStates)+1)
	for _, step := range [...]int{0, 1, 2, 3} {
		ids = append(ids, frameOf("backdrop", step))
	}
	for step := range clipStates {
		ids = append(ids, frameOf("clip", step))
	}
	ids = append(ids, frameOf("transform", 1))
	for _, id := range ids {
		for _, s := range [...]int{1, 2, 4} {
			c := newSoft(atlasOnce(), s)
			draw(c, id, &bench{})
			if c.margin < 0.05 {
				name, step := locate(id)
				t.Errorf(
					"%s step %d at scale %d has a margin of %.4f physical pixels",
					name,
					step,
					s,
					c.margin,
				)
			}
		}
	}
}

// The backdrop reference must be what the layers' definition says, worked out here without
// Camera.Parallax or engine.RepeatImage: a layer with a factor moves by that fraction of the
// camera's position, and its tile repeats every width and height over the whole viewport.
func TestBackdropIsTheTilesOfEachLayerAtTheirParallaxOrigin(t *testing.T) {
	centers := [...][2]float64{{160, 100}, {196.95, 133.05}, {-46.95, 16.95}, {1003.05, -333.05}}
	for step, center := range centers {
		want := newSoft(atlasOnce(), 2)
		want.Clear(color.NRGBA{R: 10, G: 10, B: 14, A: 255})
		layer := func(src image.Rectangle, factor, size float64) {
			ox := 160 - center[0]*factor - size*math.Ceil((160-center[0]*factor)/size)
			oy := 100 - center[1]*factor - size*math.Ceil((100-center[1]*factor)/size)
			for y := oy; y < height; y += size {
				for x := ox; x < width; x += size {
					want.Image(src, float32(x), float32(y), float32(size), float32(size))
				}
			}
		}
		layer(regionFar, 0.3, 32)
		layer(regionNear, 0.6, 48)
		want.Rect(
			float32(360-center[0]),
			float32(220-center[1]),
			10,
			10,
			color.NRGBA{R: 255, G: 80, B: 80, A: 255},
		)
		strip(want, frameOf("backdrop", step))
		if r := Compare(want.img, reference(frameOf("backdrop", step), 2)); r.Bad != 0 || r.Edge != 0 {
			t.Errorf("backdrop step %d differs from its definition: %v", step, r)
		}
	}
}
