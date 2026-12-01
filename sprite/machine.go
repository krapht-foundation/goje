package sprite

// State identifies a clip in a Machine.
type State int

// Any is a rule's From that matches every state.
const Any State = -1

// Rule is a transition. Rules are tried in the order they were added, on each Step, and the first
// whose condition holds decides the state, so a game orders them by priority.
type Rule struct {
	// From is the state the rule leaves, or Any.
	From State
	// To is the state the rule enters. A rule that holds and points at the current state keeps it,
	// and the rules after it are not tried.
	To State
	// When is the rule's condition. A nil When is always true.
	When func() bool
	// AfterClip makes the rule wait until the current clip has played through once, so that
	// an attack plays out before the hero goes back to standing.
	AfterClip bool
	// Blend is how many ticks the previous clip's last frame stays on screen fading out under the
	// new clip. 0 cuts at once. See Machine.Fade.
	Blend int
}

// Machine plays the clip of its current state and changes state by rules, so a game states what
// leads from standing to walking to attacking once, and not in a switch each tick. It also carries
// a
// one-shot overlay clip drawn over the base. Like Player, a Machine belongs to one actor, is
// stepped once per simulation update and never from Draw, and is not safe for concurrent use.
type Machine struct {
	clips  []Clip
	rules  []Rule
	state  State
	player Player

	fade      Frame // The frame the last transition left, shown while it fades.
	fadeLeft  int
	fadeTotal int

	overlay     Player
	overlayClip Clip
	overlaying  bool
}

// NewMachine returns a machine with no states. The first state added is the start state.
func NewMachine() *Machine { return &Machine{} }

// Add registers a clip as a state and returns its identity. The clip is the one a Sheet returns,
// or the same clip moved with InAtlas.
func (m *Machine) Add(clip Clip) State {
	m.clips = append(m.clips, clip)
	return State(len(m.clips) - 1)
}

// Rule adds a transition after the rules already added.
func (m *Machine) Rule(r Rule) { m.rules = append(m.rules, r) }

// State is the current state.
func (m *Machine) State() State { return m.state }

// Step advances one simulation tick. It takes the first rule that applies, enters its state on
// that clip's first frame, and plays the clip of the state it ends in. A machine with no states
// does nothing.
func (m *Machine) Step() {
	if len(m.clips) == 0 {
		return
	}
	m.fadeLeft = max(m.fadeLeft-1, 0)
	for _, r := range m.rules {
		if r.To < 0 || int(r.To) >= len(m.clips) || r.From != Any && r.From != m.state ||
			r.AfterClip && m.player.Loops() == 0 || r.When != nil && !r.When() {
			continue
		}
		if r.To == m.state {
			break // The first rule that holds decides, even when it keeps the state.
		}
		if f, ok := m.player.Frame(); ok && r.Blend > 0 {
			m.fade, m.fadeLeft, m.fadeTotal = f, r.Blend, r.Blend
		} else {
			m.fadeLeft = 0
		}
		m.state = r.To
		break
	}
	m.player.Step(m.clips[m.state])
	if m.overlaying {
		m.overlay.Step(m.overlayClip)
		m.overlaying = m.overlay.Loops() == 0
	}
}

// Frame is the current frame of the current state.
func (m *Machine) Frame() (Frame, bool) { return m.player.Frame() }

// Events is the current clip's events for the tick, as Player.Events.
func (m *Machine) Events() []string { return m.player.Events() }

// Fade returns the frame a blended transition left and how much of it still shows, from 1 as the
// transition starts to 0 as it ends. A game draws it under the current frame with its alpha
// scaled by the weight. ok is false when no blend is running.
func (m *Machine) Fade() (frame Frame, weight float64, ok bool) {
	if m.fadeLeft == 0 {
		return Frame{}, 0, false
	}
	return m.fade, float64(m.fadeLeft) / float64(m.fadeTotal), true
}

// Overlay starts a clip that plays once over the base clip, such as a hit flash, replacing one
// that is still playing. It shows its first frame at once and ends after it has played through.
func (m *Machine) Overlay(clip Clip) {
	m.overlay, m.overlayClip = Player{}, clip
	m.overlay.Step(clip)
	m.overlaying = clip.Len() > 0
}

// OverlayFrame is the overlay's current frame, drawn after the base frame. ok is false when no
// overlay is playing.
func (m *Machine) OverlayFrame() (Frame, bool) {
	if !m.overlaying {
		return Frame{}, false
	}
	return m.overlay.Frame()
}
