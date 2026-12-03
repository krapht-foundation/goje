package rollback

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/lockstep"
)

// toy is a small deterministic game: the state is a running mix of every
// input, and it allocates nothing unless it records its steps.
type toy struct {
	acc, n uint64
	record bool
	log    []stepRecord
	// fault, when set, corrupts the state after the steps it names.
	fault func(n uint64) bool
}

type stepRecord struct {
	tick   uint64
	replay bool
	inputs string
}

var errToyState = errors.New("toy: bad state")

func (g *toy) Step(inputs [][]byte, replay bool) error {
	g.n++
	for p, in := range inputs {
		g.acc = g.acc*0x100000001b3 ^ uint64(p+1)
		for _, b := range in {
			g.acc = (g.acc ^ uint64(b)) * 0x100000001b3
		}
	}
	if g.fault != nil && g.fault(g.n) {
		g.acc ^= 1
	}
	if g.record {
		var s []byte
		for _, in := range inputs {
			s = append(s, byte(len(in)))
			s = append(s, in...)
		}
		g.log = append(g.log, stepRecord{g.n, replay, string(s)})
	}
	return nil
}

func (g *toy) Save(dst []byte) []byte {
	return binary.LittleEndian.AppendUint64(binary.LittleEndian.AppendUint64(dst, g.acc), g.n)
}

func (g *toy) Load(src []byte) error {
	if len(src) != 16 {
		return errToyState
	}
	g.acc, g.n = binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[8:])
	return nil
}

func (g *toy) Hash() uint64 { return g.acc*0x9e3779b97f4a7c15 ^ g.n }

func testConfig(players, delay, window int) Config {
	return Config{
		Game: "toy", Content: 0xfeed, Players: players, Delay: delay,
		Window: window, InputSize: 2, Interval: 5, StallLimit: 1000000,
	}
}

// payload is the input that player p submits as its k-th: it changes slowly,
// so a repeated input is often right and sometimes wrong.
func payload(p int, k uint64) []byte {
	return []byte{byte(p) + byte(k/4), byte(k*k/7) % 3}
}

// reference steps a game with every input at its tick and returns its hash
// after the given number of submitted inputs.
func reference(players, delay int, inputs uint64) *toy {
	g := &toy{}
	in := make([][]byte, players)
	for n := uint64(1); n <= uint64(delay)+inputs; n++ {
		for p := range in {
			in[p] = nil
			if n > uint64(delay) {
				in[p] = payload(p, n-uint64(delay))
			}
		}
		_ = g.Step(in, false)
	}
	return g
}

type peer struct {
	s    *Session
	g    *toy
	next uint64 // the next input to submit
}

func peers(tb testing.TB, net *lockstep.MemoryNet, cfg Config) []*peer {
	tb.Helper()
	ps := make([]*peer, cfg.Players)
	for i := range ps {
		cfg.Local = i
		g := &toy{}
		s, err := New(cfg, g, net.Link(i))
		if err != nil {
			tb.Fatalf("New(%d): %v", i, err)
		}
		ps[i] = &peer{s: s, g: g, next: 1}
	}
	return ps
}

// round submits at most one input for each peer, up to total inputs, and
// advances each peer once.
func round(tb testing.TB, ps []*peer, total uint64) {
	tb.Helper()
	for i, p := range ps {
		if p.next <= total {
			switch err := p.s.Submit(payload(i, p.next)); {
			case err == nil:
				p.next++
			case !errors.Is(err, ErrAhead):
				tb.Fatalf("Submit(%d): %v", i, err)
			}
		}
		if _, err := p.s.Advance(); err != nil {
			tb.Fatalf("Advance(%d): %v", i, err)
		}
	}
}

// play runs the peers until each has stepped and confirmed every one of total
// inputs, and returns the number of rounds.
func play(tb testing.TB, ps []*peer, cfg Config, total uint64) {
	tb.Helper()
	end := uint64(cfg.Delay) + total
	for range 100000 {
		round(tb, ps, total)
		done := true
		for _, p := range ps {
			done = done && p.s.Tick() == end && p.s.Confirmed() == end
		}
		if done {
			return
		}
	}
	tb.Fatal("the peers did not finish")
}

func checkEqual(t *testing.T, ps []*peer, cfg Config, total uint64) {
	t.Helper()
	want := reference(cfg.Players, cfg.Delay, total)
	for i, p := range ps {
		if p.g.acc != want.acc || p.g.n != want.n {
			t.Fatalf("peer %d: state %x at tick %d, reference %x at tick %d",
				i, p.g.acc, p.g.n, want.acc, want.n)
		}
	}
}

func TestPlayersDelaysAndLatencies(t *testing.T) {
	for _, tc := range []struct {
		players, delay, window, latency, burst int
		rolls                                  bool // a link slower than the delay must roll back
	}{
		{2, 0, 4, 0, 0, false},
		{2, 2, 6, 3, 0, false},
		{2, 0, 8, 6, 3, true},
		{3, 1, 5, 2, 0, false},
		{3, 3, 12, 8, 4, true},
		{4, 2, 6, 4, 0, false},
		{4, 0, 3, 10, 5, true}, // beyond the window: it stalls and recovers
		{2, 8, 8, 20, 0, true},
	} {
		t.Run(fmt.Sprintf("%+v", tc), func(t *testing.T) {
			net := lockstep.NewMemoryNet(tc.players)
			net.SetLatency(tc.latency)
			net.SetBurst(tc.burst)
			cfg := testConfig(tc.players, tc.delay, tc.window)
			ps := peers(t, net, cfg)
			play(t, ps, cfg, 200)
			checkEqual(t, ps, cfg, 200)
			if tc.rolls {
				rollbacks := 0
				for _, p := range ps {
					rollbacks += p.s.Rollbacks()
				}
				if rollbacks == 0 {
					t.Fatal("changing inputs over a slow link never rolled back")
				}
			}
		})
	}
}

func TestCorrectPredictionDoesNotRollBack(t *testing.T) {
	net := lockstep.NewMemoryNet(2)
	net.SetLatency(4)
	cfg := testConfig(2, 2, 8)
	cfg.Predict = func(dst, _ []byte) []byte { return append(dst, 7, 7) }
	ps := peers(t, net, cfg)
	for range 100 {
		for i, p := range ps {
			if err := p.s.Submit([]byte{7, 7}); err != nil && !errors.Is(err, ErrAhead) {
				t.Fatalf("Submit(%d): %v", i, err)
			}
			if _, err := p.s.Advance(); err != nil {
				t.Fatalf("Advance(%d): %v", i, err)
			}
		}
	}
	for i, p := range ps {
		if p.s.Rollbacks() != 0 || p.s.MaxDepth() != 0 || p.s.Stalls() != 0 {
			t.Errorf("peer %d: %d rollbacks, depth %d, %d stalls",
				i, p.s.Rollbacks(), p.s.MaxDepth(), p.s.Stalls())
		}
		if p.s.Tick() < 90 {
			t.Errorf("peer %d stepped %d ticks in 100 updates", i, p.s.Tick())
		}
	}
}

// scriptLink feeds a session scripted messages and keeps what it sends.
type scriptLink struct {
	in   [][]byte
	sent [][]byte
}

func (l *scriptLink) Send(m []byte) error { l.sent = append(l.sent, bytes.Clone(m)); return nil }

func (l *scriptLink) Recv() (msg []byte, ok bool, err error) {
	if len(l.in) == 0 {
		return nil, false, nil
	}
	m := l.in[0]
	l.in = l.in[1:]
	return m, true, nil
}

type helloFields struct {
	version              byte
	game                 string
	content              uint64
	players, slot, delay byte
	window, size         byte
	interval             uint16
}

func (h helloFields) bytes() []byte {
	m := append([]byte{msgHello, h.version, byte(len(h.game))}, h.game...)
	m = binary.LittleEndian.AppendUint64(m, h.content)
	m = append(m, h.players, h.slot, h.delay, h.window, h.size)
	return binary.LittleEndian.AppendUint16(m, h.interval)
}

// goodHello is the Hello that player 1 of testConfig(2, 1, 3) sends.
func goodHello() helloFields {
	return helloFields{Version, "toy", 0xfeed, 2, 1, 1, 3, 2, 5}
}

func inputMsg(p byte, tick uint64, payload ...byte) []byte {
	return append(binary.LittleEndian.AppendUint64([]byte{msgInput, p}, tick), payload...)
}

func hashMsgBytes(p byte, tick, hash uint64) []byte {
	return binary.LittleEndian.AppendUint64(
		binary.LittleEndian.AppendUint64([]byte{msgHash, p}, tick),
		hash,
	)
}

func scripted(tb testing.TB, cfg Config, msgs ...[]byte) (*Session, *toy, *scriptLink) {
	tb.Helper()
	link := &scriptLink{in: msgs}
	g := &toy{record: true}
	s, err := New(cfg, g, link)
	if err != nil {
		tb.Fatal(err)
	}
	return s, g, link
}

func TestMessageLayouts(t *testing.T) {
	cfg := testConfig(2, 1, 3)
	s, _, link := scripted(t, cfg, goodHello().bytes(), inputMsg(1, 2, 3, 4), inputMsg(1, 3, 3, 4))
	if want := append(append([]byte{1, 1, 3}, "toy"...),
		0xed, 0xfe, 0, 0, 0, 0, 0, 0, 2, 0, 1, 3, 2, 5, 0); !bytes.Equal(link.sent[0], want) {
		t.Fatalf("Hello %x, want %x", link.sent[0], want)
	}
	if err := s.Submit([]byte{9, 8}); err != nil {
		t.Fatal(err)
	}
	if want := []byte{2, 0, 2, 0, 0, 0, 0, 0, 0, 0, 9, 8}; !bytes.Equal(link.sent[1], want) {
		t.Fatalf("Input %x, want %x", link.sent[1], want)
	}
	for range 6 {
		if err := s.Submit([]byte{9, 8}); err != nil && !errors.Is(err, ErrAhead) {
			t.Fatal(err)
		}
		if _, err := s.Advance(); err != nil {
			t.Fatal(err)
		}
	}
	// Ticks 1 to 5 are confirmed only when the peer's input 5 has arrived, so
	// the hash goes out after the script supplies it.
	link.in = [][]byte{inputMsg(1, 4, 3, 4), inputMsg(1, 5, 3, 4)}
	for range 3 {
		_, _ = s.Advance()
	}
	var hash []byte
	for _, m := range link.sent {
		if m[0] == msgHash {
			hash = m
		}
	}
	if len(hash) != 18 || hash[1] != 0 || binary.LittleEndian.Uint64(hash[2:]) != 5 {
		t.Fatalf("Hash %x", hash)
	}
	if err := s.Leave(); err != nil {
		t.Fatal(err)
	}
	if got := link.sent[len(link.sent)-1]; !bytes.Equal(got, []byte{4, 0}) {
		t.Fatalf("Bye %x", got)
	}
}

func TestProtocolViolations(t *testing.T) {
	good := goodHello()
	with := func(f func(*helloFields)) []byte {
		h := good
		f(&h)
		return h.bytes()
	}
	far := [][]byte{good.bytes()}
	for tick := uint64(2); tick <= 12; tick++ { // the limit is 10 past the confirmed tick 1
		far = append(far, inputMsg(1, tick, 0, 0))
	}
	cases := []struct {
		name string
		msgs [][]byte
		ok   bool
	}{
		{"a valid exchange", [][]byte{good.bytes(), inputMsg(1, 2, 1, 2), hashMsgBytes(1, 5, 0)}, true},
		{"an empty message", [][]byte{{}}, false},
		{"one byte", [][]byte{{msgBye}}, false},
		{"unknown type", [][]byte{good.bytes(), {9, 1}}, false},
		{"type zero", [][]byte{good.bytes(), {0, 1}}, false},
		{"input before Hello", [][]byte{inputMsg(1, 2, 1, 2)}, false},
		{"input from the local slot", [][]byte{good.bytes(), inputMsg(0, 2, 1, 2)}, false},
		{"input from a slot out of range", [][]byte{good.bytes(), inputMsg(9, 2, 1, 2)}, false},
		{"input from a slot without a Hello", [][]byte{good.bytes(), inputMsg(2, 2, 1, 2)}, false},
		{"first input too early", [][]byte{good.bytes(), inputMsg(1, 1, 1, 2)}, false},
		{"first input too late", [][]byte{good.bytes(), inputMsg(1, 3, 1, 2)}, false},
		{
			"input out of order",
			[][]byte{good.bytes(), inputMsg(1, 2, 1, 2), inputMsg(1, 4, 1, 2)},
			false,
		},
		{"input repeated", [][]byte{good.bytes(), inputMsg(1, 2, 1, 2), inputMsg(1, 2, 1, 2)}, false},
		{"input far ahead", far, false},
		{"input at the limit", far[:len(far)-1], true},
		{"input too short", [][]byte{good.bytes(), inputMsg(1, 2, 1)}, false},
		{"input too long", [][]byte{good.bytes(), inputMsg(1, 2, 1, 2, 3)}, false},
		{"input without a header", [][]byte{good.bytes(), {msgInput, 1, 2}}, false},
		{"hash too short", [][]byte{good.bytes(), hashMsgBytes(1, 1, 0)[:17]}, false},
		{"hash too long", [][]byte{good.bytes(), append(hashMsgBytes(1, 1, 0), 0)}, false},
		{"hash for another checkpoint", [][]byte{good.bytes(), hashMsgBytes(1, 2, 0)}, false},
		{"hash beyond the local inputs", [][]byte{good.bytes(), hashMsgBytes(1, 5, 0)}, false},
		{"hash from the local slot", [][]byte{good.bytes(), hashMsgBytes(0, 1, 0)}, false},
		{"bye too long", [][]byte{good.bytes(), {msgBye, 1, 0}}, false},
		{"hello truncated", [][]byte{good.bytes()[:len(good.bytes())-1]}, false},
		{"hello with a long name", [][]byte{append(good.bytes(), 0)}, false},
		{"hello with a bad version", [][]byte{with(func(h *helloFields) { h.version = 2 })}, false},
		{"hello for another game", [][]byte{with(func(h *helloFields) { h.game = "tox" })}, false},
		{"hello with other content", [][]byte{with(func(h *helloFields) { h.content++ })}, false},
		{"hello with other players", [][]byte{with(func(h *helloFields) { h.players = 3 })}, false},
		{"hello with another delay", [][]byte{with(func(h *helloFields) { h.delay = 2 })}, false},
		{"hello with another window", [][]byte{with(func(h *helloFields) { h.window = 4 })}, false},
		{"hello with another input size", [][]byte{with(func(h *helloFields) { h.size = 3 })}, false},
		{"hello with another interval", [][]byte{with(func(h *helloFields) { h.interval = 6 })}, false},
		{"hello for the local slot", [][]byte{with(func(h *helloFields) { h.slot = 0 })}, false},
		{"hello out of range", [][]byte{with(func(h *helloFields) { h.slot = 2 })}, false},
		{"hello twice", [][]byte{good.bytes(), good.bytes()}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, _, _ := scripted(t, testConfig(2, 1, 3), tc.msgs...)
			if tc.ok {
				for range 4 { // the checkpoint at tick 5 needs local inputs up to 5
					if err := s.Submit([]byte{1, 1}); err != nil {
						t.Fatal(err)
					}
				}
			}
			_, err := s.Advance()
			if tc.ok {
				if err != nil {
					t.Fatalf("Advance: %v", err)
				}
				return
			}
			if _, ok := errors.AsType[*lockstep.ProtocolError](err); !ok {
				t.Fatalf("Advance: %v, want a protocol error", err)
			}
			if _, again := s.Advance(); !errors.Is(again, err) {
				t.Fatalf("second Advance: %v, want %v", again, err)
			}
			if again := s.Submit([]byte{1, 2}); !errors.Is(again, err) {
				t.Fatalf("Submit after the error: %v", again)
			}
		})
	}
}

func TestInputsBeforeEveryHelloAreKept(t *testing.T) {
	cfg := testConfig(3, 0, 3)
	s, g, link := scripted(t, cfg, helloOf(1).bytes(), inputMsg(1, 1, 1, 1))
	if err := s.Submit([]byte{2, 2}); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Advance(); err != nil || r.Stepped || r.Stalled || s.Running() {
		t.Fatalf("Advance before every Hello: %+v, %v, running %v", r, err, s.Running())
	}
	link.in = [][]byte{helloOf(2).bytes(), inputMsg(2, 1, 3, 3)}
	r, err := s.Advance()
	if err != nil || !r.Stepped || !s.Running() || r.Confirmed != 1 {
		t.Fatalf("Advance: %+v, %v", r, err)
	}
	if got := g.log[0].inputs; got != "\x02\x02\x02\x02\x01\x01\x02\x03\x03" {
		t.Fatalf("inputs %q", got)
	}
}

func helloOf(slot byte) helloFields {
	h := goodHello()
	h.players, h.slot, h.delay = 3, slot, 0
	return h
}

func TestRollbackDepthAndReplayFlag(t *testing.T) {
	cfg := testConfig(2, 0, 4)
	s, g, link := scripted(t, cfg, helloOf2(1).bytes())
	step := func() Result {
		t.Helper()
		if err := s.Submit([]byte{1, 1}); err != nil && !errors.Is(err, ErrAhead) {
			t.Fatal(err)
		}
		r, err := s.Advance()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for range 3 {
		if r := step(); !r.Stepped || r.Depth != 0 {
			t.Fatalf("%+v", r)
		}
	}
	// Ticks 1 to 3 were stepped with an empty prediction for player 1.
	link.in = [][]byte{inputMsg(1, 1, 5, 5)}
	r := step()
	if r.Depth != 3 || !r.Stepped || r.Tick != 4 || r.Confirmed != 1 {
		t.Fatalf("%+v, want depth 3 and tick 4", r)
	}
	// Tick 2's prediction is now 5,5 and right; tick 3's is not.
	link.in = [][]byte{inputMsg(1, 2, 5, 5)}
	if r := step(); r.Depth != 0 {
		t.Fatalf("%+v, want no rollback", r)
	}
	link.in = [][]byte{inputMsg(1, 3, 6, 6)}
	if r := step(); r.Depth != 3 { // ticks 3 to 5 were stepped; 6 runs after the replay
		t.Fatalf("%+v, want depth 3", r)
	}
	if s.Rollbacks() != 2 || s.MaxDepth() != 3 {
		t.Fatalf("%d rollbacks, depth %d", s.Rollbacks(), s.MaxDepth())
	}
	var replays []uint64
	var first []uint64
	for _, rec := range g.log {
		if rec.replay {
			replays = append(replays, rec.tick)
		} else {
			first = append(first, rec.tick)
		}
	}
	if !slices.Equal(replays, []uint64{1, 2, 3, 3, 4, 5}) ||
		!slices.Equal(first, []uint64{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("replayed %v, first %v", replays, first)
	}
	// The state equals a run that had every input.
	want := &toy{}
	for _, in := range [][][]byte{
		{{1, 1}, {5, 5}}, {{1, 1}, {5, 5}}, {{1, 1}, {6, 6}}, {{1, 1}, {6, 6}}, {{1, 1}, {6, 6}}, {{1, 1}, {6, 6}},
	} {
		_ = want.Step(in, false)
	}
	if g.acc != want.acc {
		t.Fatalf("state %x, want %x", g.acc, want.acc)
	}
}

func helloOf2(slot byte) helloFields {
	h := goodHello()
	h.slot, h.delay, h.window = slot, 0, 4
	return h
}

func TestWindowStallsAndRecovers(t *testing.T) {
	cfg := testConfig(2, 0, 4)
	s, _, link := scripted(t, cfg, helloOf2(1).bytes())
	for i := range 4 {
		if err := s.Submit([]byte{1, 1}); err != nil {
			t.Fatal(err)
		}
		if r, err := s.Advance(); err != nil || !r.Stepped || r.Stalled {
			t.Fatalf("call %d: %+v, %v", i, r, err)
		}
	}
	for range 2 {
		if r, err := s.Advance(); err != nil || r.Stepped || !r.Stalled || r.Tick != 4 {
			t.Fatalf("%+v, %v", r, err)
		}
	}
	if s.Stalls() != 2 {
		t.Fatalf("%d stalls", s.Stalls())
	}
	link.in = [][]byte{inputMsg(1, 1, 0, 0), inputMsg(1, 2, 0, 0)}
	if err := s.Submit([]byte{1, 1}); err != nil {
		t.Fatal(err)
	}
	if r, err := s.Advance(); err != nil || !r.Stepped || r.Tick != 5 {
		t.Fatalf("after the input: %+v, %v", r, err)
	}
}

func TestSubmitIsRefusedFarAheadOfConfirmed(t *testing.T) {
	cfg := testConfig(2, 1, 3) // inputs may run Window+Delay+1 = 5 past confirmed
	s, _, _ := scripted(t, cfg, goodHello().bytes())
	accepted := 0
	for range 20 {
		switch err := s.Submit([]byte{1, 1}); {
		case err == nil:
			accepted++
		case !errors.Is(err, ErrAhead):
			t.Fatal(err)
		}
	}
	if accepted != 5 {
		t.Fatalf("%d inputs accepted", accepted)
	}
	if err := s.Submit([]byte{1}); !errors.Is(err, ErrInputSize) {
		t.Fatalf("short payload: %v", err)
	}
}

func TestStallLimitEndsTheSession(t *testing.T) {
	cfg := testConfig(2, 0, 3)
	cfg.StallLimit = 40
	var err error
	net := lockstep.NewMemoryNet(2)
	ps := peers(t, net, cfg)
	for range 5 {
		round(t, ps, 1000)
	}
	net.Cut(1)
	for i := range 200 {
		_ = ps[0].s.Submit([]byte{1, 1})
		if _, err = ps[0].s.Advance(); err != nil {
			if i < 40 {
				t.Fatalf("ended after %d calls", i)
			}
			break
		}
	}
	if !errors.Is(err, ErrStalled) {
		t.Fatalf("got %v, want ErrStalled", err)
	}
}

func TestDesyncIsReportedOnBothSides(t *testing.T) {
	net := lockstep.NewMemoryNet(2)
	net.SetLatency(2)
	cfg := testConfig(2, 1, 5)
	ps := peers(t, net, cfg)
	ps[1].g.fault = func(n uint64) bool { return n == 12 }
	var errs [2]error
	for range 500 {
		for i, p := range ps {
			if errs[i] != nil {
				continue
			}
			_ = p.s.Submit(payload(i, p.next))
			p.next++
			_, errs[i] = p.s.Advance()
		}
		if errs[0] != nil && errs[1] != nil {
			break
		}
	}
	for i, err := range errs {
		var de *lockstep.DesyncError
		if !errors.As(err, &de) || de.Tick != 15 || de.Player != 1-i {
			t.Fatalf("peer %d: %v, want a desync at checkpoint 15 against player %d", i, err, 1-i)
		}
	}
}

func TestDelayStepsEmptyInputsFirst(t *testing.T) {
	cfg := testConfig(2, 3, 4)
	h := goodHello()
	h.delay, h.window = 3, 4
	s, g, _ := scripted(t, cfg, h.bytes())
	for k := byte(1); k <= 5; k++ {
		if err := s.Submit([]byte{k, k}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Advance(); err != nil {
			t.Fatal(err)
		}
	}
	for i, rec := range g.log {
		want := "\x00\x00" // both empty during the delay
		if i >= 3 {
			want = string(
				[]byte{2, byte(i - 2), byte(i - 2), 0},
			) // the local input of call i-2, no peer input
		}
		if rec.inputs != want {
			t.Fatalf("tick %d inputs %q, want %q", rec.tick, rec.inputs, want)
		}
	}
	if len(g.log) != 5 {
		t.Fatalf("%d ticks", len(g.log))
	}
}

func TestByeEndsTheMatch(t *testing.T) {
	net := lockstep.NewMemoryNet(3)
	cfg := testConfig(3, 1, 4)
	ps := peers(t, net, cfg)
	round(t, ps, 10)
	if err := ps[2].s.Leave(); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if _, err := ps[i].s.Advance(); !errors.Is(err, ErrPeerLeft) {
			t.Fatalf("peer %d: %v, want ErrPeerLeft", i, err)
		}
	}
}

func TestNewValidatesTheConfig(t *testing.T) {
	good := testConfig(2, 2, 6)
	for name, mod := range map[string]func(*Config){
		"one player":        func(c *Config) { c.Players = 1 },
		"five players":      func(c *Config) { c.Players = 5 },
		"local too high":    func(c *Config) { c.Local = 2 },
		"negative local":    func(c *Config) { c.Local = -1 },
		"delay too long":    func(c *Config) { c.Delay = 9 },
		"negative delay":    func(c *Config) { c.Delay = -1 },
		"no window":         func(c *Config) { c.Window = 0 },
		"window too long":   func(c *Config) { c.Window = 13 },
		"reach too long":    func(c *Config) { c.Window, c.Delay = 12, 5 },
		"no input":          func(c *Config) { c.InputSize = 0 },
		"input too large":   func(c *Config) { c.InputSize = 33 },
		"no interval":       func(c *Config) { c.Interval = 0 },
		"interval too long": func(c *Config) { c.Interval = MaxInterval + 1 },
		"no stall limit":    func(c *Config) { c.StallLimit = 0 },
		"no game":           func(c *Config) { c.Game = "" },
		"game name too big": func(c *Config) { c.Game = string(make([]byte, 33)) },
	} {
		cfg := good
		mod(&cfg)
		if _, err := New(cfg, &toy{}, &scriptLink{}); err == nil {
			t.Errorf("%s: New accepted %+v", name, cfg)
		}
	}
	cfg := good
	cfg.Window, cfg.Delay = 12, 4
	if _, err := New(cfg, &toy{}, &scriptLink{}); err != nil {
		t.Errorf("window and delay summing to 16: %v", err)
	}
}

type bigGame struct{ toy }

func (g *bigGame) Save(dst []byte) []byte { return append(dst, make([]byte, MaxState+1)...) }

func TestOversizedSnapshotIsRejected(t *testing.T) {
	if _, err := New(
		testConfig(2, 0, 2),
		&bigGame{},
		&scriptLink{},
	); !errors.Is(
		err,
		ErrStateTooLarge,
	) {
		t.Fatalf("got %v", err)
	}
}

type failingGame struct {
	toy
	failStep, failLoad bool
}

func (g *failingGame) Step(in [][]byte, replay bool) error {
	if g.failStep {
		return errToyState
	}
	return g.toy.Step(in, replay)
}

func (g *failingGame) Load(src []byte) error {
	if g.failLoad {
		return errToyState
	}
	return g.toy.Load(src)
}

func TestGameErrorsEndTheSession(t *testing.T) {
	for _, load := range []bool{false, true} {
		g := &failingGame{}
		link := &scriptLink{in: [][]byte{goodHello().bytes()}}
		s, err := New(testConfig(2, 1, 3), g, link)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			_ = s.Submit([]byte{1, 1})
			if _, err := s.Advance(); err != nil {
				t.Fatal(err)
			}
		}
		g.failStep, g.failLoad = !load, load
		link.in = [][]byte{inputMsg(1, 2, 9, 9)}
		_ = s.Submit([]byte{1, 1})
		if _, err := s.Advance(); !errors.Is(err, errToyState) {
			t.Fatalf("load %v: %v", load, err)
		}
	}
}

func TestSteadyAdvanceDoesNotAllocate(t *testing.T) {
	net := lockstep.NewMemoryNet(2)
	cfg := testConfig(2, 1, 8)
	ps := peers(t, net, cfg)
	round(t, ps, 0) // exchange the Hellos before the link slows down
	net.SetLatency(6)
	var k uint64
	one := func() {
		k++
		for i, p := range ps {
			if err := p.s.Submit(payload(i, k)); err != nil && !errors.Is(err, ErrAhead) {
				t.Fatal(err)
			}
			if _, err := p.s.Advance(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 300 {
		one()
	}
	if ps[0].s.Rollbacks() == 0 {
		t.Fatal("the steady session never rolled back, so the test misses the replay path")
	}
	if allocs := testing.AllocsPerRun(500, one); allocs != 0 {
		t.Fatalf("a round allocates %v times", allocs)
	}
}

func FuzzSessionMessages(f *testing.F) {
	seed := func(msgs ...[]byte) []byte {
		var b []byte
		for _, m := range msgs {
			b = binary.LittleEndian.AppendUint16(b, uint16(len(m)))
			b = append(b, m...)
		}
		return b
	}
	good := goodHello().bytes()
	f.Add(seed(good, inputMsg(1, 2, 1, 2), inputMsg(1, 3, 1, 2), hashMsgBytes(1, 1, 7)))
	f.Add(
		seed(good, inputMsg(1, 2, 9, 9), inputMsg(1, 3, 9, 9), inputMsg(1, 4, 9, 9), []byte{msgBye, 1}),
	)
	f.Add(seed(good, []byte{9}, hashMsgBytes(1, 6, 0)))
	f.Fuzz(func(t *testing.T, data []byte) {
		// The input is a list of messages, each with a 2-byte length.
		link := &scriptLink{}
		for len(data) >= 2 {
			n := min(int(binary.LittleEndian.Uint16(data)), len(data)-2)
			link.in = append(link.in, data[2:2+n])
			data = data[2+n:]
		}
		cfg := testConfig(2, 1, 3)
		cfg.Interval = 1
		s, err := New(cfg, &toy{}, link)
		if err != nil {
			t.Fatal(err)
		}
		for range 2*len(link.in) + 1 {
			link.sent = link.sent[:0]
			if err := s.Submit([]byte{1, 2}); err != nil && !errors.Is(err, ErrAhead) {
				return
			}
			if _, err := s.Advance(); err != nil {
				return
			}
			if s.Tick() > s.Confirmed()+uint64(cfg.Window) {
				t.Fatalf("tick %d, confirmed %d", s.Tick(), s.Confirmed())
			}
		}
	})
}

func TestLinkSlowerThanTheWindowStallsAndRecovers(t *testing.T) {
	net := lockstep.NewMemoryNet(2)
	cfg := testConfig(2, 1, 3)
	ps := peers(t, net, cfg)
	round(t, ps, 0)
	net.SetLatency(30)
	play(t, ps, cfg, 100)
	checkEqual(t, ps, cfg, 100)
	for i, p := range ps {
		if p.s.Stalls() == 0 {
			t.Errorf("peer %d never stalled on a link slower than its window", i)
		}
		if p.s.MaxDepth() > cfg.Window {
			t.Errorf("peer %d replayed %d ticks with a window of %d", i, p.s.MaxDepth(), cfg.Window)
		}
	}
}
