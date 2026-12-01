package main

import (
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/examples/hero/control"
)

var (
	background = color.NRGBA{R: 20, G: 28, B: 41, A: 255}
	floor      = color.NRGBA{R: 52, G: 69, B: 87, A: 255}
	wallTop    = color.NRGBA{R: 126, G: 140, B: 158, A: 255}
	wallLeft   = color.NRGBA{R: 84, G: 98, B: 118, A: 255}
	wallRight  = color.NRGBA{R: 58, G: 70, B: 88, A: 255}
	shadow     = color.NRGBA{R: 7, G: 13, B: 22, A: 110}
	slashTint  = color.NRGBA{R: 255, G: 248, B: 220, A: 220}
	heart      = color.NRGBA{R: 224, G: 72, B: 72, A: 255}
	heartEmpty = color.NRGBA{R: 52, G: 62, B: 80, A: 255}
	ready      = color.NRGBA{R: 248, G: 190, B: 66, A: 255}
	charging   = color.NRGBA{R: 91, G: 141, B: 209, A: 255}
	text       = color.NRGBA{R: 244, G: 241, B: 235, A: 255}
	button     = color.NRGBA{R: 244, G: 241, B: 235, A: 56}
	band       = color.NRGBA{R: 10, G: 16, B: 26, A: 200}
	white      = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
)

func (s *scene) Draw(canvas engine.Canvas) {
	canvas.Clear(background)
	alpha := canvas.Alpha()
	if s.paused {
		alpha = 1 // Nothing moves while paused, so there is nothing to draw between.
	}
	s.view = s.prevCam.Lerp(gmath.Vec2{X: s.camX, Y: s.camY}, alpha).
		Add(s.fx.shake.Offset(shakePixels))
	s.drawGround(canvas)
	// Walls, enemies, and the hero are in one list for ordering. Only those near the screen are
	// drawn.
	s.shown = engine.Cull(s.shown[:0], s.items, projection, s.camera(), cullMargin)
	for i := range s.shown {
		item := &s.shown[i]
		at := gmath.Vec2{X: item.GroundX, Y: item.GroundY}
		if before, ok := s.prev[item.ID]; ok {
			at = before.Lerp(at, alpha)
		}
		x, y := s.screen(at.X, at.Y, 0)
		switch {
		case item.ID >= wallBase:
			s.drawWall(canvas, int(item.ID-wallBase)) // #nosec G115 -- a cell index is small.
		case item.ID == s.game.Hero().Body.ID:
			s.drawHero(canvas, x, y, at)
		default:
			s.drawEnemy(canvas, item.ID, x, y)
		}
	}
	s.fx.particles.Draw(canvas, s.camera())
	s.drawHUD(canvas)
	s.fx.flash.Draw(canvas, s.camera())
	if s.paused {
		s.drawMenu(canvas)
	}
}

// camera is the view of the frame being drawn.
func (s *scene) camera() engine.Camera {
	return engine.Camera{
		CenterX: s.view.X,
		CenterY: s.view.Y,
		Width:   width,
		Height:  height,
		Zoom:    zoom,
	}
}

// cullMargin is how far a wall, an enemy, or the hero reaches from its ground position, plus the
// distance a dash moves it between two updates.
const cullMargin = 64 * zoom

// screen maps a ground position and an elevation in unzoomed pixels to logical pixels.
func (s *scene) screen(gx, gy, elevation float64) (x, y float32) {
	p := s.camera().ToLogicalPoint(projection.ProjectPoint(gmath.At[gmath.Ground](gx, gy), elevation))
	return float32(p.X), float32(p.Y)
}

// visible reports whether something around (x, y) that reaches margin pixels in every
// direction can show on the screen.
func visible(x, y, margin float32) bool {
	return x+margin > 0 && x-margin < width && y+margin > 0 && y-margin < height
}

func (s *scene) drawGround(canvas engine.Canvas) {
	cols, rows := s.w.board.Size()
	cells := projection.VisibleCells(s.camera(), cols, rows, 24*zoom)
	for cy := cells.Min.Y; cy < cells.Max.Y; cy++ {
		for cx := cells.Min.X; cx < cells.Max.X; cx++ {
			if !s.w.board.Walkable(cx, cy) {
				continue
			}
			x, y := s.screen(float64(cx)+0.5, float64(cy)+0.5, 0)
			if visible(x, y, 24*zoom) {
				fillDiamond(canvas, x, y-8*zoom, 16*zoom, 8*zoom, floor)
				canvas.Image(s.w.ground, x-16*zoom, y-8*zoom, 32*zoom, 16*zoom)
			}
		}
	}
}

// drawWall draws the block on the cell with the given index as a raised top and the
// two faces that face the viewer.
func (s *scene) drawWall(canvas engine.Canvas, cell int) {
	wl := s.w.walls[s.w.wallAt[cell]]
	// The top vertex of the cell's diamond on the ground.
	bx, by := s.screen(float64(wl.x), float64(wl.y), 0)
	const halfW, halfH, strip = 16 * zoom, 8 * zoom, 2
	lift := wl.height * zoom
	if !visible(bx, by+halfH, halfW+lift) {
		return
	}
	if wl.left {
		for i := float32(0); i < halfW; i += strip {
			canvas.Rect(bx-halfW+i, by-lift+halfH+i*halfH/halfW, strip, lift, wallLeft)
		}
	}
	if wl.right {
		for i := float32(0); i < halfW; i += strip {
			canvas.Rect(bx+i, by-lift+2*halfH-i*halfH/halfW, strip, lift, wallRight)
		}
	}
	fillDiamond(canvas, bx, by-lift, halfW, halfH, wallTop)
}

// fillDiamond fills the diamond whose top vertex is (x, y) with one-pixel rows.
func fillDiamond(canvas engine.Canvas, x, y, halfW, halfH float32, tint color.NRGBA) {
	rows := int(2 * halfH)
	for r := range rows {
		d := float32(math.Abs(float64(float32(r)+0.5-halfH))) / halfH
		half := halfW * (1 - d)
		canvas.Rect(x-half, y+float32(r), 2*half, 1, tint)
	}
}

func (s *scene) drawHero(canvas engine.Canvas, x, y float32, at gmath.Vec2) {
	h := s.game.Hero()
	canvas.Rect(x-7*zoom, y-1.5*zoom, 14*zoom, 3*zoom, shadow)
	if h.Dashing() {
		for i, t := range s.trail {
			gx, gy := s.screen(t.X, t.Y, 0)
			s.sprite(
				canvas,
				gx,
				gy,
				color.NRGBA{R: 255, G: 255, B: 255, A: uint8(150 - 40*i)},
			) // #nosec G115 -- 150-40*2 is positive.
		}
	}
	// A hurt hero blinks while its immunity lasts. A dash is also immune, but it
	// shows its afterimage instead.
	if h.Invulnerable() && !h.Dashing() && s.game.Ticks()/3%2 == 0 {
		return
	}
	s.sprite(canvas, x, y, white)
	if e := h.SwingElapsed(); e >= s.game.Swing().From-1 && e < s.game.Swing().To+3 {
		s.drawSlash(canvas, e, at)
	}
}

// sprite draws the hero's frame with its pivot at (x, y). The art looks to the right, so a hero
// that faces the left half of the screen is mirrored about the pivot.
func (s *scene) sprite(canvas engine.Canvas, x, y float32, tint color.NRGBA) {
	frame, ok := s.anim.Frame()
	if !ok {
		return
	}
	if f := s.game.Hero().Facing; f.X > f.Y { // Ground x − y is the screen's x.
		canvas.Push(gmath.Affine{XX: 1, YY: 1})
	} else {
		canvas.Push(gmath.Affine{XX: -1, YY: 1, X0: 2 * float64(x)})
	}
	dx, dy, dw, dh := frame.Destination(x, y, zoom)
	canvas.ImageTinted(frame.Source, dx, dy, dw, dh, tint)
	canvas.Pop()
}

// drawSlash draws a fan of three strokes in front of the hero. It is the swing's
// hitbox made visible, and it fades once the hit window has passed.
func (s *scene) drawSlash(canvas engine.Canvas, elapsed int, at gmath.Vec2) {
	h := s.game.Hero()
	dir := gmath.Vec2{X: h.Facing.X.Float64(), Y: h.Facing.Y.Float64()}.Normalize()
	if dir == (gmath.Vec2{}) {
		return
	}
	tint := slashTint
	if to := s.game.Swing().To; elapsed >= to {
		tint.A = uint8(max(0, 220-70*(elapsed-to+1))) // #nosec G115 -- clamped to 0..220.
	}
	for _, turn := range [...]float64{-0.6, 0, 0.6} {
		d := dir.Rotate(turn)
		x1, y1 := s.screen(at.X+d.X*0.25, at.Y+d.Y*0.25, 8)
		x2, y2 := s.screen(at.X+d.X*0.95, at.Y+d.Y*0.95, 8)
		canvas.Line(x1, y1, x2, y2, 3, tint)
	}
}

func (s *scene) drawEnemy(canvas engine.Canvas, id uint64, x, y float32) {
	e := s.game.Enemy(id)
	if e == nil {
		return
	}
	canvas.Rect(x-7*zoom, y-1.5*zoom, 14*zoom, 3*zoom, shadow)
	top := y
	for i, en := range s.game.Enemies() {
		if en.ID != id {
			continue
		}
		if frame, ok := s.foes[i].Frame(); ok {
			dx, dy, dw, dh := frame.Destination(x, y, zoom)
			canvas.ImageTinted(frame.Source, dx, dy, dw, dh, white)
			top = dy
		}
	}
	for i := range e.HP {
		canvas.Rect(x-7*zoom+float32(i)*4*zoom, top-6*zoom, 3*zoom, 2*zoom, heart)
	}
}

func (s *scene) drawHUD(canvas engine.Canvas) {
	h := s.game.Hero()
	for i := range arena.HeroHP {
		tint := heartEmpty
		if i < h.HP {
			tint = heart
		}
		canvas.Rect(float32(10+i*14), 10, 11, 11, tint)
	}
	canvas.Rect(10, 26, 66, 5, heartEmpty)
	fill, tint := float32(66*(arena.DashCooldown-h.Cooling())/arena.DashCooldown), charging
	if h.Cooling() == 0 {
		tint = ready
	}
	canvas.Rect(10, 26, fill, 5, tint)

	label := s.waveLabel()
	tw, _ := s.w.face.Measure(label, 1)
	s.w.face.Draw(canvas, label, float32(width-10-tw), 10, 1, text)

	s.drawButton(canvas, layout.Attack, s.tr("btn.hit"))
	s.drawButton(canvas, layout.Dash, s.tr("btn.dash"))
	if s.game.Phase() != arena.Fighting {
		s.drawBanner(canvas)
	}
}

func (s *scene) drawButton(canvas engine.Canvas, r control.Rect, label string) {
	canvas.Rect(float32(r.X), float32(r.Y), float32(r.W), float32(r.H), button)
	tw, th := s.w.face.Measure(label, 1)
	s.w.face.Draw(canvas, label, float32(int(r.X+r.W/2)-tw/2), float32(int(r.Y+r.H/2)-th/2), 1, text)
}

func (s *scene) drawBanner(canvas engine.Canvas) {
	title, tint := s.tr("banner.won"), ready
	if s.game.Phase() == arena.Lost {
		title, tint = s.tr("banner.lost"), heart
	}
	top := float32(height/2 - 34)
	canvas.Rect(0, top, width, 68, band)
	tw, th := s.w.face.Measure(title, 3)
	s.w.face.Draw(canvas, title, float32((width-tw)/2), top+10, 3, tint)
	hint := s.tr("banner.hint")
	hw, _ := s.w.face.Measure(hint, 1)
	s.w.face.Draw(canvas, hint, float32((width-hw)/2), top+10+float32(th)+10, 1, text)
}
