// Package action turns the host's per-tick engine.Input into named actions, so
// a game reads "attack" and "move" and never a key, and a player can rebind
// them. A button action has sources: keys, gamepad buttons, and stick
// directions. An axis action is a vector from four button actions and an analog
// stick. Everything is integer arithmetic, so a replay reaches the same actions
// from the same input on every target. See specs/game-flow-m43.md.
package action

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// Limits of a Map.
const (
	MaxActions = 64
	MaxSources = 8
)

var (
	// ErrReserved is returned for a source that no action may use.
	ErrReserved = errors.New("action: reserved source")
	// ErrUnknown is returned for an action or a slot that does not exist.
	ErrUnknown = errors.New("action: unknown action or slot")
	// ErrFull is returned when an action already has MaxSources sources.
	ErrFull = errors.New("action: too many sources")
)

// Kind is the type of an action.
type Kind uint8

const (
	// Button is held, pressed, or released.
	Button Kind = iota
	// Axis is a vector of two components.
	Axis
)

// StickUse says which analog stick an axis reads, if any.
type StickUse uint8

// The choices of an axis's analog stick.
const (
	NoStick StickUse = iota
	UseLeftStick
	UseRightStick
)

// Def defines one action and its default bindings. A Button has Sources. An
// Axis names four button actions in Left, Right, Up, and Down, which are
// defined in the same Map, and an analog Stick. Names are 1–32 bytes of
// [a-z][a-z0-9_]*.
type Def struct {
	Name string
	Kind Kind

	Sources []Source // Button.

	Left, Right, Up, Down string // Axis: the button actions of its directions.
	Stick                 StickUse

	// Repeat makes a Button report State.Repeated on a held action the way a
	// held key repeats in a text field, so that movement through a menu or a map
	// follows rebinding. The timing counts ticks from the action being held, not
	// from a key, and it is saved by AppendState. RepeatDelay is the ticks from
	// the press to the first repeat and RepeatRate the ticks between repeats
	// after it; zero selects engine.RepeatDelay and engine.RepeatRate.
	Repeat                  bool
	RepeatDelay, RepeatRate uint16
	// RepeatsOnly leaves the press tick out of State.Repeated, so that only the
	// repeats after RepeatDelay report it, as engine.Repeater.RepeatsOnly does.
	// A scroll key that must not move on a tap reads Repeated and handles the
	// press from Pressed. It is configuration, not state: the counters and the
	// saved state are unchanged. It has no effect without Repeat.
	RepeatsOnly bool
}

// State is what a button action reports for one tick.
type State struct {
	// Held is true while any source is down.
	Held bool
	// Pressed is true on the tick a source went down.
	Pressed bool
	// Released is true on the tick the last source came up.
	Released bool
	// Repeated is true on the tick a source went down, like Pressed, and on
	// every repeat of a held action that has Def.Repeat once its delay has run
	// out. For an action without Def.Repeat it equals Pressed. With
	// Def.RepeatsOnly the press tick is left out and only the repeats report it.
	// An action that
	// acts on its press and also scrolls while held reads Pressed for the press
	// and Repeated && !Pressed for the repeats.
	Repeated bool
}

type action struct {
	def     Def
	current []Source // The bindings of a button; the defaults until rebound.
	state   State
	axis    fixed.Vec2
	repeat  engine.RepeatCounter // Only for an action with Def.Repeat.
}

// Map holds the actions of a game and reads one tick of input at a time. It
// remembers which keys, pad buttons, and stick directions were down at the
// previous tick, so that it can find edges. Create it with New. A Map is for
// one goroutine.
type Map struct {
	actions []action
	byName  map[string]int
	pad     engine.Gamepad
	prev    snapshot
}

// snapshot is the device state that edges depend on.
type snapshot struct {
	keys  engine.Keys
	more  engine.MoreKeys
	pad   engine.GamepadButtons
	stick uint8 // Bit stick*4+direction.
}

// New builds a Map from definitions. It refuses a duplicate or malformed name,
// an axis that names an action that is not a button, a default source that is
// invalid or reserved, and more than MaxActions or MaxSources.
func New(defs []Def) (*Map, error) {
	if len(defs) > MaxActions {
		return nil, fmt.Errorf("action: %d actions; at most %d", len(defs), MaxActions)
	}
	m := &Map{actions: make([]action, len(defs)), byName: make(map[string]int, len(defs))}
	for i, d := range defs {
		if !validName(d.Name) {
			return nil, fmt.Errorf("action: name %q must be 1-32 bytes of [a-z][a-z0-9_]*", d.Name)
		}
		if _, dup := m.byName[d.Name]; dup {
			return nil, fmt.Errorf("action: %q is defined twice", d.Name)
		}
		m.byName[d.Name] = i
		if d.Kind == Button {
			if len(d.Sources) > MaxSources {
				return nil, fmt.Errorf(
					"action: %q has %d sources; at most %d",
					d.Name,
					len(d.Sources),
					MaxSources,
				)
			}
			for _, s := range d.Sources {
				if !s.Valid() || s.Reserved() {
					return nil, fmt.Errorf(
						"action: %q has default source %q: %w",
						d.Name,
						s.Label(),
						ErrReserved,
					)
				}
			}
			d.Sources = slices.Clone(d.Sources)
		}
		m.actions[i] = action{def: d, current: slices.Clone(d.Sources)}
	}
	for _, a := range m.actions {
		if a.def.Kind != Axis {
			continue
		}
		for _, name := range [...]string{a.def.Left, a.def.Right, a.def.Up, a.def.Down} {
			if j, ok := m.byName[name]; !ok || m.actions[j].def.Kind != Button {
				return nil, fmt.Errorf("action: axis %q needs the button action %q", a.def.Name, name)
			}
		}
	}
	return m, nil
}

func validName(name string) bool {
	if name == "" || len(name) > 32 || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

// Update reads one tick of input. Call it once per scene update, because the
// edges it reports are against the previous call: a catch-up tick sees the same
// pad state as the first one, and reports no new press.
func (m *Map) Update(in engine.Input) {
	m.pad = engine.Gamepad{}
	for _, p := range in.Gamepads {
		if p.Connected {
			m.pad = p
			break
		}
	}
	now := snapshot{keys: in.Held, more: in.MoreHeld, pad: m.pad.Buttons, stick: stickBits(m.pad)}
	for i := range m.actions {
		a := &m.actions[i]
		if a.def.Kind != Button {
			continue
		}
		a.state = State{}
		wasHeld := false
		for _, s := range a.current {
			down, edge := m.sourceState(s, &in, now)
			a.state.Held = a.state.Held || down
			a.state.Pressed = a.state.Pressed || edge
			wasHeld = wasHeld || m.down(s, m.prev)
		}
		a.state.Released = wasHeld && !a.state.Held
		a.state.Repeated = a.state.Pressed
		if a.def.Repeat {
			rep := a.repeat.Step(a.state.Held, a.state.Pressed, a.def.RepeatDelay, a.def.RepeatRate)
			a.state.Repeated = rep || a.state.Pressed && !a.def.RepeatsOnly
		}
	}
	for i := range m.actions {
		if a := &m.actions[i]; a.def.Kind == Axis {
			a.axis = m.axisOf(a, now)
		}
	}
	m.prev = now
}

// down reports whether the source is down in the snapshot.
func (m *Map) down(s Source, at snapshot) bool {
	switch s.kind {
	case None:
		return false
	case KeySource:
		return at.keys&(1<<s.value) != 0
	case MoreKeySource:
		return at.more&(1<<s.value) != 0
	case PadButtonSource:
		return at.pad&(1<<s.value) != 0
	case StickSource:
		return at.stick&(1<<s.value) != 0
	}
	return false
}

// sourceState returns whether a source is down now and whether it went down this tick.
func (m *Map) sourceState(s Source, in *engine.Input, now snapshot) (down, pressed bool) {
	down = m.down(s, now)
	if s.kind == KeySource {
		return down, in.Pressed&(1<<s.value) != 0
	}
	if s.kind == MoreKeySource {
		return down, in.MorePressed&(1<<s.value) != 0
	}
	return down, down && !m.down(s, m.prev)
}

func stickBits(p engine.Gamepad) uint8 {
	var b uint8
	for i, v := range [...]int8{p.LeftX, p.LeftY, p.RightX, p.RightY} {
		stick, axis := uint8(i/2), uint8(i%2) // #nosec G115 -- at most 3.
		if v <= -stickThreshold {
			b |= 1 << (stick*4 + axis*2) // Left or Up.
		}
		if v >= stickThreshold {
			b |= 1 << (stick*4 + axis*2 + 1) // Right or Down.
		}
	}
	return b
}

// axisOf finds the vector of an axis: the keys, then the analog stick, then the
// gamepad's buttons and stick directions, the first of them that is not zero.
func (m *Map) axisOf(a *action, now snapshot) fixed.Vec2 {
	dirs := [4]*action{
		&m.actions[m.byName[a.def.Left]], &m.actions[m.byName[a.def.Right]],
		&m.actions[m.byName[a.def.Up]], &m.actions[m.byName[a.def.Down]],
	}
	digital := func(keys bool) fixed.Vec2 {
		var down [4]bool
		for i, d := range dirs {
			for _, s := range d.current {
				if s.isKey() == keys && m.down(s, now) {
					down[i] = true
				}
			}
		}
		return fixed.Vec2{X: sign(down[1], down[0]), Y: sign(down[3], down[2])}
	}
	if v := digital(true); v != (fixed.Vec2{}) {
		return v
	}
	switch a.def.Stick {
	case UseLeftStick:
		if v := stickVec(m.pad.LeftX, m.pad.LeftY); v != (fixed.Vec2{}) {
			return v
		}
	case UseRightStick:
		if v := stickVec(m.pad.RightX, m.pad.RightY); v != (fixed.Vec2{}) {
			return v
		}
	case NoStick:
	}
	return digital(false)
}

func sign(positive, negative bool) fixed.Num {
	var v fixed.Num
	if negative {
		v -= fixed.One
	}
	if positive {
		v += fixed.One
	}
	return v
}

// stickVec scales a stick from -127 to 127 to the range of one unit.
func stickVec(x, y int8) fixed.Vec2 {
	return fixed.Vec2{
		X: fixed.Num(int32(x) * int32(fixed.One) / 127),
		Y: fixed.Num(int32(y) * int32(fixed.One) / 127),
	}
}

// Button returns the state of a button action at the last Update. An unknown name gives the zero
// State.
func (m *Map) Button(name string) State {
	if i, ok := m.byName[name]; ok && m.actions[i].def.Kind == Button {
		return m.actions[i].state
	}
	return State{}
}

// Axis returns the vector of an axis action at the last Update, each component
// from -1 to 1 with left and up negative. An unknown name gives the zero vector.
func (m *Map) Axis(name string) fixed.Vec2 {
	if i, ok := m.byName[name]; ok && m.actions[i].def.Kind == Axis {
		return m.actions[i].axis
	}
	return fixed.Vec2{}
}

// Pad returns the gamepad the last Update read, which is the first connected
// one, or the zero Gamepad.
func (m *Map) Pad() engine.Gamepad { return m.pad }

// Buttons returns the names of the button actions in definition order, for an options screen.
func (m *Map) Buttons() []string {
	var names []string
	for _, a := range m.actions {
		if a.def.Kind == Button {
			names = append(names, a.def.Name)
		}
	}
	return names
}

// Sources returns a copy of a button action's current bindings.
func (m *Map) Sources(name string) []Source {
	if i, ok := m.byName[name]; ok && m.actions[i].def.Kind == Button {
		return slices.Clone(m.actions[i].current)
	}
	return nil
}

// Keys returns the keys that a button action's current bindings read, from
// both engine.Keys and engine.MoreKeys, as one engine.Key set. A game that
// scrolls a camera with an action asks it here, so that rebinding the action
// moves the camera keys with it. Pad and stick sources are not keys.
func (m *Map) Keys(name string) engine.Key {
	var set engine.Key
	for _, s := range m.Sources(name) {
		k := s.Key()
		set.Keys |= k.Keys
		set.More |= k.More
	}
	return set
}

func (m *Map) button(name string) (*action, error) {
	i, ok := m.byName[name]
	if !ok || m.actions[i].def.Kind != Button {
		return nil, fmt.Errorf("%w: %q", ErrUnknown, name)
	}
	return &m.actions[i], nil
}

// Bind sets the source in slot index of a button action. An index one past the
// last slot adds the source.
func (m *Map) Bind(name string, index int, s Source) error {
	a, err := m.button(name)
	if err != nil {
		return err
	}
	if !s.Valid() || s.Reserved() {
		return fmt.Errorf("%w: %s", ErrReserved, s.Label())
	}
	switch {
	case index < 0 || index > len(a.current):
		return fmt.Errorf("%w: %q slot %d", ErrUnknown, name, index)
	case index == len(a.current):
		if index == MaxSources {
			return fmt.Errorf("%w: %q", ErrFull, name)
		}
		a.current = append(a.current, s)
	default:
		a.current[index] = s
	}
	return nil
}

// Unbind removes the source in slot index of a button action.
func (m *Map) Unbind(name string, index int) error {
	a, err := m.button(name)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(a.current) {
		return fmt.Errorf("%w: %q slot %d", ErrUnknown, name, index)
	}
	a.current = slices.Delete(a.current, index, index+1)
	return nil
}

// Reset restores the default bindings of one button action.
func (m *Map) Reset(name string) error {
	a, err := m.button(name)
	if err != nil {
		return err
	}
	a.current = append(a.current[:0], a.def.Sources...)
	return nil
}

// ResetAll restores every default binding.
func (m *Map) ResetAll() {
	for i := range m.actions {
		if m.actions[i].def.Kind == Button {
			m.actions[i].current = append(m.actions[i].current[:0], m.actions[i].def.Sources...)
		}
	}
}

// IsDefault reports whether every button action has its default bindings.
func (m *Map) IsDefault() bool {
	for _, a := range m.actions {
		if a.def.Kind == Button && !slices.Equal(a.current, a.def.Sources) {
			return false
		}
	}
	return true
}

// Conflicts lists, in definition order, the button actions that have the source.
func (m *Map) Conflicts(s Source) []string {
	var names []string
	for _, a := range m.actions {
		if a.def.Kind == Button && slices.Contains(a.current, s) {
			names = append(names, a.def.Name)
		}
	}
	return names
}

// AppendState appends the device state that the next Update's edges depend on.
// The 7 bytes of the keys, pad buttons, and sticks are followed by 8 bytes for
// engine.MoreKeys only while one is down. Then, only while the repeat counter
// of an action with Def.Repeat is running, comes the byte 1 and a 16-bit
// counter for each such action in definition order. A state without them has
// the bytes it had before they existed.
func (m *Map) AppendState(dst []byte) []byte {
	dst = binary.LittleEndian.AppendUint32(dst, uint32(m.prev.keys))
	dst = binary.LittleEndian.AppendUint16(dst, uint16(m.prev.pad))
	dst = append(dst, m.prev.stick)
	if m.prev.more != 0 {
		dst = binary.LittleEndian.AppendUint64(dst, uint64(m.prev.more))
	}
	running := false
	for _, a := range m.actions {
		running = running || a.def.Repeat && a.repeat != 0
	}
	if running {
		dst = append(dst, 1)
		for _, a := range m.actions {
			if a.def.Repeat {
				dst = binary.LittleEndian.AppendUint16(dst, uint16(a.repeat))
			}
		}
	}
	return dst
}

// LoadState reads what AppendState wrote. It refuses data of another length,
// a state that has the 8 bytes of more keys but no key in them, and a state
// whose repeat counters are all zero or whose Map has no repeating action.
func (m *Map) LoadState(data []byte) error {
	repeating := 0
	for _, a := range m.actions {
		if a.def.Repeat {
			repeating++
		}
	}
	base, counters := len(data), []byte(nil)
	switch {
	case len(data) == 7 || len(data) == 15:
	case repeating > 0 && len(data) == 8+2*repeating:
		base, counters = 7, data[7:]
	case repeating > 0 && len(data) == 16+2*repeating:
		base, counters = 15, data[15:]
	default:
		return fmt.Errorf(
			"action: state of %d bytes; want 7 or 15, plus 1 and 2 for each of %d repeating actions",
			len(data),
			repeating,
		)
	}
	prev := snapshot{
		keys:  engine.Keys(binary.LittleEndian.Uint32(data)),
		pad:   engine.GamepadButtons(binary.LittleEndian.Uint16(data[4:])),
		stick: data[6],
	}
	if base == 15 {
		if prev.more = engine.MoreKeys(binary.LittleEndian.Uint64(data[7:])); prev.more == 0 {
			return errors.New("action: state has an empty more keys field")
		}
	}
	var loaded []engine.RepeatCounter
	if counters != nil {
		if counters[0] != 1 {
			return fmt.Errorf("action: state has repeat marker %d; want 1", counters[0])
		}
		running := false
		for i := 1; i < len(counters); i += 2 {
			c := engine.RepeatCounter(binary.LittleEndian.Uint16(counters[i:]))
			loaded = append(loaded, c)
			running = running || c != 0
		}
		if !running {
			return errors.New("action: state has only empty repeat counters")
		}
	}
	m.prev = prev
	for i := range m.actions {
		if m.actions[i].def.Repeat {
			m.actions[i].repeat = 0
			if len(loaded) > 0 {
				m.actions[i].repeat, loaded = loaded[0], loaded[1:]
			}
		}
	}
	return nil
}

// Clone returns a Map with the same definitions and bindings, and no remembered input.
func (m *Map) Clone() *Map {
	c := &Map{actions: slices.Clone(m.actions), byName: maps.Clone(m.byName)}
	for i := range c.actions {
		c.actions[i].current = slices.Clone(c.actions[i].current)
		c.actions[i].repeat = 0
	}
	return c
}
