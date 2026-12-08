package replay_test

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/replay"
)

func TestIdentityDependsOnEveryPartAndTheirBoundaries(t *testing.T) {
	content := replay.ContentHash([]byte("level"))
	seed := binary.LittleEndian.AppendUint64(nil, 7)
	base := replay.Identity(content, seed, []byte("wasd"))
	if want := replay.ContentHash(
		binary.LittleEndian.AppendUint64(nil, content),
		seed,
		[]byte("wasd"),
	); base != want {
		t.Fatalf("Identity is %016x, its definition gives %016x", base, want)
	}
	for name, other := range map[string]uint64{
		"content":  replay.Identity(content+1, seed, []byte("wasd")),
		"seed":     replay.Identity(content, binary.LittleEndian.AppendUint64(nil, 8), []byte("wasd")),
		"bindings": replay.Identity(content, seed, []byte("wasx")),
		"boundary": replay.Identity(content, append(slices.Clone(seed), 'w'), []byte("asd")),
		"missing":  replay.Identity(content, seed),
	} {
		if other == base {
			t.Errorf("a change of the %s did not change the identity", name)
		}
	}
	if replay.Identity(content) == content {
		t.Error("an identity with no parts equals its content")
	}
	if replay.Identity(content, seed, []byte("wasd")) != base {
		t.Error("Identity is not repeatable")
	}
}
