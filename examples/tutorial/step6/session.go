package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/engine/save"
	"github.com/krapht-foundation/goje/platform"
)

// metaOf names the game and its content, so that a saved score made for another level
// is not mistaken for this one.
func metaOf(root fs.FS) (replay.Meta, error) {
	arena, err := fs.ReadFile(root, "arena.json")
	if err != nil {
		return replay.Meta{}, fmt.Errorf("read arena.json: %w", err)
	}
	return replay.Meta{Game: gameName, Content: replay.ContentHash(arena)}, nil
}

// session is what outlasts a level: the best score and the store that keeps it.
type session struct {
	store platform.Store // Nil when the game cannot save.
	meta  replay.Meta
	best  int
}

// newSession reads the best score from the store. A missing, damaged, or foreign value
// means no best score yet.
func newSession(store platform.Store, meta replay.Meta) *session {
	s := &session{store: store, meta: meta}
	if store == nil {
		return s
	}
	data, err := store.Get(bestKey)
	if errors.Is(err, platform.ErrNotFound) {
		return s
	}
	var payload []byte
	if err == nil {
		var saved replay.Meta
		if saved, payload, err = save.Decode(data); err == nil {
			err = saved.Check(meta)
		}
	}
	if err == nil && len(payload) != 4 {
		err = errors.New("the saved score is truncated")
	}
	if err != nil {
		slog.Warn("tutorial: the best score could not be read", "error", err)
		return s
	}
	s.best = int(binary.BigEndian.Uint32(payload))
	return s
}

// finish ends a try: a score above the best becomes the best, and is saved. Calling it
// again with the same score does nothing.
func (s *session) finish(score int) {
	if score <= s.best {
		return
	}
	s.best = score
	if s.store == nil {
		return
	}
	// A score counts tokens, so it is small and not negative.
	data, err := save.Encode(s.meta, binary.BigEndian.AppendUint32(nil, uint32(score))) // #nosec G115
	if err == nil {
		err = s.store.Put(bestKey, data)
	}
	if err != nil {
		slog.Warn("tutorial: the best score could not be saved", "error", err)
	}
}
