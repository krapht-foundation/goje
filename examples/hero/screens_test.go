package main

import (
	"errors"
	"fmt"
	"runtime"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/examples/hero/control"
	"github.com/krapht-foundation/goje/platform"
)

// memStore is a platform.Store in memory.
type memStore map[string][]byte

func (m memStore) Put(key string, value []byte) error {
	m[key] = append([]byte(nil), value...)
	return nil
}

func (m memStore) Get(key string) ([]byte, error) {
	if v, ok := m[key]; ok {
		return append([]byte(nil), v...), nil
	}
	return nil, fmt.Errorf("%s: %w", key, platform.ErrNotFound)
}
func (m memStore) Delete(key string) error { delete(m, key); return nil }

// padIn is a tick of the first gamepad with the given buttons, and its sticks centered.
func padIn(b engine.GamepadButtons) engine.Input {
	var in engine.Input
	in.Gamepads[0] = engine.Gamepad{Connected: true, Buttons: b}
	return in
}

// tap is a gamepad button down for one tick and up for the next, which is one press.
func (f *flowed) tap(tb testing.TB, b engine.GamepadButtons) {
	tb.Helper()
	f.step(tb, padIn(b))
	f.step(tb, padIn(0))
}

// freshWorld is a world with a store and the title screen, as main makes one.
func freshWorld(tb testing.TB, store platform.Store) *world {
	tb.Helper()
	w := newWorld(tb)
	w.title, w.store = true, store
	return w
}

// TestAGamepadAloneGoesFromTheTitleThroughOptionsToARebind plays the title, the pause menu, and the
// options with a gamepad that is the only device, rebinds the attack button, and plays on with it.
func TestAGamepadAloneGoesFromTheTitleThroughOptionsToARebind(t *testing.T) {
	store := memStore{}
	w := freshWorld(t, store)
	f := newFlowed(t, w)
	f.step(t, engine.Input{})     // The game opens the title screen.
	f.step(t, padIn(0))           // The menu reads its first tick as the state it starts from.
	f.tap(t, engine.GamepadSouth) // Play.
	f.tap(t, engine.GamepadStart) // Pause.
	if !f.pauseOpen() {
		t.Fatal("Start did not pause")
	}
	f.tap(t, engine.GamepadDown)
	f.tap(t, engine.GamepadDown)
	f.tap(t, engine.GamepadSouth) // Options.
	f.tap(t, engine.GamepadDown)  // The attack item.
	f.tap(t, engine.GamepadSouth) // Wait for a press.
	f.step(t, padIn(0))           // Settled.
	f.tap(t, engine.GamepadNorth) // Captured.
	got := w.binds.Sources("attack")
	want := []action.Source{
		action.Key(
			engine.KeySpace,
		),
		action.PadButton(engine.GamepadNorth),
		action.PadButton(engine.GamepadWest),
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("attack is %v, want %v", got, want)
	}
	if w.meta == (replay.Meta{Game: "hero", Content: replay.ContentHash(w.levelJSON)}) {
		t.Fatal("a recording's content ignores the rebind")
	}
	// The game that is paused attacks with North and no longer with South, and so does the next.
	for name, c := range map[string]*control.Controls{"this game": f.game.scene.controls, "the next": w.newGame().controls} {
		if !c.Command(padIn(engine.GamepadNorth)).Attack {
			t.Errorf("%s: North does not attack", name)
		}
		c.Command(padIn(0))
		if c.Command(padIn(engine.GamepadSouth)).Attack {
			t.Errorf("%s: South still attacks", name)
		}
	}
	f.tap(t, engine.GamepadEast) // Back out of the options.
	f.tap(t, engine.GamepadEast) // And out of the pause menu.
	if f.pauseOpen() {
		t.Fatal("the pause menu is still open")
	}
}

func TestSettingsSurviveARestartAndDamageGivesTheDefaults(t *testing.T) {
	store := memStore{}
	first := freshWorld(t, store)
	if err := first.binds.Bind("dash", 0, action.Key(engine.KeyF)); err != nil {
		t.Fatal(err)
	}
	first.lang = "id"
	first.changed()
	t.Cleanup(func() { first.lang = first.text.Default() })

	second := freshWorld(t, store)
	second.loadSettings()
	if second.lang != "id" || second.binds.Sources("dash")[0] != action.Key(engine.KeyF) {
		t.Fatalf("restored language %q, dash %v", second.lang, second.binds.Sources("dash"))
	}
	if second.meta != first.meta {
		t.Fatal("the restored world records for other content")
	}

	for name, damage := range map[string]func([]byte){
		"flipped": func(b []byte) { b[len(b)/2] ^= 0xff },
		"cut":     func(b []byte) {},
	} {
		bad := memStore{settingsKey: append([]byte(nil), store[settingsKey]...)}
		if name == "cut" {
			bad[settingsKey] = bad[settingsKey][:len(bad[settingsKey])-5]
		} else {
			damage(bad[settingsKey])
		}
		w := freshWorld(t, bad)
		w.loadSettings()
		if w.lang != w.text.Default() || !w.binds.IsDefault() {
			t.Errorf("%s: a damaged value changed the settings", name)
		}
	}
}

// TestSettingsSurviveARestartThroughTheRealStore keeps a rebind in the host's own store, which is
// what
// a restarted process reads.
func TestSettingsSurviveARestartThroughTheRealStore(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the browser's store needs a page; the Chromium smoke covers it")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	first := newWorld(t)
	first.openStore()
	if first.store == nil {
		t.Fatal("the store did not open")
	}
	if err := first.binds.Bind("attack", 0, action.Key(engine.KeyF)); err != nil {
		t.Fatal(err)
	}
	first.changed()
	second := newWorld(t) // A new process: a new world that reads the store.
	second.openStore()
	if got := second.binds.Sources("attack")[0]; got != action.Key(engine.KeyF) {
		t.Fatalf("the first attack source after a restart is %v", got.Label())
	}
}

func TestAMissingStoreKeepsTheDefaultsAndPlaysOn(t *testing.T) {
	w := freshWorld(t, nil)
	w.changed() // Saving without a store does nothing.
	if !w.binds.IsDefault() {
		t.Fatal("changed bindings")
	}
}

// TestARecordedPadSessionReplays records a session played with a gamepad alone, through the title
// and the pause menu, and replays it. The session is synthetic: it is built from the standard
// layout, not
// captured from a device (U5 in gaps.md).
func TestARecordedPadSessionReplays(t *testing.T) {
	w := freshWorld(t, nil)
	var session []engine.Input
	add := func(n int, in engine.Input) {
		for range n {
			session = append(session, in)
		}
	}
	tapIn := func(b engine.GamepadButtons) { add(1, padIn(b)); add(1, padIn(0)) }
	add(1, padIn(0))
	tapIn(engine.GamepadSouth) // Play.
	add(20, padIn(0))
	stick := padIn(0)
	stick.Gamepads[0].LeftX, stick.Gamepads[0].LeftY = 100, -60
	add(120, stick)
	tapIn(engine.GamepadStart) // Pause, and a stretch of nothing moving.
	add(30, stick)
	tapIn(engine.GamepadSouth) // Resume.
	for range 20 {
		tapIn(engine.GamepadSouth) // Swing.
		add(10, stick)
	}
	var game *gameScreen
	factory := w.newFlow(func(g *gameScreen) { game = g })
	rec, err := replay.NewRecorder(w.meta, nil, len(session))
	if err != nil {
		t.Fatal(err)
	}
	play(t, replay.Record(factory, rec), session)
	recording := rec.Finish()
	if game.scene.game.Ticks() == 0 ||
		len(game.scene.game.Events()) == 0 && game.scene.game.Ticks() < 100 {
		t.Fatal("the session did not play the game")
	}
	if err := replay.Verify(w.newFlow(nil), recording, w.meta); err != nil {
		t.Fatal(err)
	}
	// Under other bindings the recording is for other content.
	if err := w.binds.Bind("attack", 0, action.Key(engine.KeyF)); err != nil {
		t.Fatal(err)
	}
	w.updateMeta()
	if err := replay.Verify(
		w.newFlow(nil),
		recording,
		w.meta,
	); !errors.Is(
		err,
		replay.ErrContentMismatch,
	) {
		t.Fatalf("a recording under other bindings: %v", err)
	}
}
