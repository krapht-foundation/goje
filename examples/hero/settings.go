package main

import (
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/engine/save"
	"github.com/krapht-foundation/goje/examples/hero/control"
	"github.com/krapht-foundation/goje/platform"
)

// settingsKey is where the settings live in the store.
const settingsKey = "settings"

// openStore opens the game's store and loads the settings from it. A host without a store, such as
// a browser that blocks site data, plays with the defaults and without saving.
func (w *world) openStore() {
	store, err := platform.NewStore(w.meta.Game)
	if err != nil {
		slog.Warn("hero: saving settings is unavailable", "error", err)
		return
	}
	w.store = store
	w.loadSettings()
}

// settingsMeta names what the settings value is for: the game, and the actions whose bindings it
// holds. A build with other actions finds the old value foreign and starts from the defaults.
func (w *world) settingsMeta() replay.Meta {
	return replay.Meta{
		Game:    w.meta.Game,
		Content: replay.ContentHash([]byte(strings.Join(w.binds.Buttons(), ","))),
	}
}

// loadSettings reads the language and the bindings. A missing value means the defaults, and so
// does a damaged one, which is logged.
func (w *world) loadSettings() {
	data, err := w.store.Get(settingsKey)
	if errors.Is(err, platform.ErrNotFound) {
		return
	}
	if err != nil {
		slog.Warn("hero: the settings could not be read, using the defaults", "error", err)
		return
	}
	if err := w.applySettings(data); err != nil {
		slog.Warn("hero: the settings are not usable, using the defaults", "error", err)
	}
}

// applySettings checks and applies a settings value, and changes nothing when it is refused.
func (w *world) applySettings(data []byte) error {
	meta, payload, err := save.Decode(data)
	if err != nil {
		return err
	}
	if checkErr := meta.Check(w.settingsMeta()); checkErr != nil {
		return checkErr
	}
	if len(payload) < 1 || len(payload) < 1+int(payload[0]) {
		return errors.New("the settings are truncated")
	}
	lang := string(payload[1 : 1+payload[0]])
	if !slices.Contains(w.text.Locales(), lang) {
		return errors.New("the settings name an unknown language")
	}
	bound, err := control.NewBindings(payload[1+payload[0]:])
	if err != nil {
		return err
	}
	w.lang, w.binds = lang, bound
	w.updateMeta()
	return nil
}

// saveSettings writes the language and the bindings. A failed write is logged and the game goes on
// with the settings it has.
func (w *world) saveSettings() {
	if w.store == nil {
		return
	}
	payload := append(
		[]byte{byte(len(w.lang))},
		w.lang...) // #nosec G115 -- a language tag is a few bytes.
	payload = w.binds.AppendBytes(payload)
	data, err := save.Encode(w.settingsMeta(), payload)
	if err == nil {
		err = w.store.Put(settingsKey, data)
	}
	if err != nil {
		slog.Warn("hero: the settings could not be saved", "error", err)
	}
}

// updateMeta sets the content of a recording: the arena, and the bindings unless they are the
// defaults. A recording is the raw input, so it replays only under the bindings it was made with,
// and the default bindings keep the content that recordings had before they could change.
func (w *world) updateMeta() {
	content := replay.ContentHash(w.levelJSON)
	if !w.binds.IsDefault() {
		content = replay.ContentHash(w.levelJSON, w.binds.AppendBytes(nil))
	}
	w.meta = replay.Meta{Game: "hero", Content: content}
}

// nextLanguage switches to the next language in the strings file and saves the choice.
func (w *world) nextLanguage() {
	tags := w.text.Locales()
	next := w.text.Default()
	for i, tag := range tags {
		if tag == w.lang {
			next = tags[(i+1)%len(tags)]
			break
		}
	}
	w.lang = next
	w.saveSettings()
}

// changed records that the bindings changed: the recordings' content follows them, and they are
// saved.
func (w *world) changed() {
	w.updateMeta()
	w.saveSettings()
}
