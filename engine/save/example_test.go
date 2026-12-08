package save_test

import (
	"errors"
	"fmt"

	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/engine/save"
)

// A save wraps a snapshot in an envelope that names the game and its content and carries a
// checksum. A load checks all three before the game reads a byte of the payload: a file of
// another game, another version of the content, or a damaged file is refused.
func Example() {
	meta := replay.Meta{Game: "farm", Content: replay.ContentHash([]byte("map 1"))}
	file, err := save.Encode(meta, []byte("gold=50"))
	if err != nil {
		fmt.Println(err)
		return
	}

	got, payload, err := save.Decode(file)
	if err == nil {
		err = got.Check(meta)
	}
	fmt.Println(string(payload), err)

	// The same file loaded by a game whose content changed.
	err = got.Check(replay.Meta{Game: "farm", Content: 1})
	fmt.Println("other content:", errors.Is(err, replay.ErrContentMismatch))

	// One flipped bit fails the checksum.
	file[len(file)-5] ^= 1
	_, _, err = save.Decode(file)
	fmt.Println("damaged file refused:", err != nil)
	// Output:
	// gold=50 <nil>
	// other content: true
	// damaged file refused: true
}

// Progress is the identity of a save that holds only a player's progress, such as a best score,
// and so does not depend on any level or art.
func ExampleProgress() {
	file, _ := save.Encode(save.Progress("farm"), []byte("best=9"))
	got, payload, _ := save.Decode(file)
	fmt.Println(string(payload), got.Check(save.Progress("farm")))
	// Output: best=9 <nil>
}
