package engine_test

import (
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

func TestTransitionReplacement(t *testing.T) {
	if _, ok := (engine.Transition{}).Replacement(); ok {
		t.Error("zero transition reported a replacement")
	}
	if _, ok := engine.Restart().Replacement(); ok {
		t.Error("restart reported a replacement")
	}
	entered := false
	factory := func() engine.Scene {
		entered = true
		return nil
	}
	got, ok := engine.Replace(factory).Replacement()
	if !ok || got == nil {
		t.Fatal("replace did not report its factory")
	}
	got()
	if !entered {
		t.Error("replacement is not the factory passed to Replace")
	}
}

type hashedScene struct {
	testScene
	hash uint64
}

func (s *hashedScene) StateHash() uint64 { return s.hash }

func TestRuntimeStateHashFollowsTheActiveScene(t *testing.T) {
	scene := &hashedScene{hash: 7}
	rt, err := engine.Start(func() engine.Scene { return scene })
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := rt.StateHash(); !ok || h != 7 {
		t.Fatalf("hash %d, %v; want 7, true", h, ok)
	}
	scene.hash = 9
	if h, _ := rt.StateHash(); h != 9 {
		t.Fatalf("hash %d after a change, want 9", h)
	}
	if stopErr := rt.Stop(); stopErr != nil {
		t.Fatal(stopErr)
	}
	if h, ok := rt.StateHash(); ok || h != 0 {
		t.Fatalf("hash %d, %v after Stop; want 0, false", h, ok)
	}
	plain, err := engine.Start(func() engine.Scene { return &testScene{} })
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := plain.StateHash(); ok || h != 0 {
		t.Fatalf("hash %d, %v for a scene that is no Hasher; want 0, false", h, ok)
	}
}
