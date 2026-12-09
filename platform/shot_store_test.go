//go:build goje_shot

package platform

import (
	"os"
	"testing"
)

// TestShotRunKeepsTheStoreInMemory checks that a screenshot run writes no file where the game's
// real saves live.
func TestShotRunKeepsTheStoreInMemory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("AppData", home)
	t.Setenv("GOJE_SHOT_OUT", "x.png")
	store, err := NewStore("shotgame")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put("best", []byte{1}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get("best"); err != nil || len(got) != 1 {
		t.Fatalf("Get = %v, %v", got, err)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Fatalf("the run wrote %d entries under the config directory", len(entries))
	}
}
