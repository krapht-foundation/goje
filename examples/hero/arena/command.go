package arena

import "fmt"

// CommandSize is the length of an encoded command.
const CommandSize = 9

const (
	flagAttack = 1 << iota
	flagDash
)

// EncodeCommand appends the 9-byte form of c to dst and returns it: the X and Y of the move as
// little-endian signed 32-bit values, then a flags byte with bit 0 for Attack and bit 1 for Dash.
func EncodeCommand(dst []byte, c Command) []byte {
	dst = putNums(dst, c.Move.X, c.Move.Y)
	var flags byte
	if c.Attack {
		flags |= flagAttack
	}
	if c.Dash {
		flags |= flagDash
	}
	return append(dst, flags)
}

// DecodeCommand reads the form EncodeCommand writes. It rejects any other length and any flag
// bit that is not defined.
func DecodeCommand(src []byte) (Command, error) {
	if len(src) != CommandSize {
		return Command{}, fmt.Errorf("arena: command is %d bytes, want %d", len(src), CommandSize)
	}
	if flags := src[8]; flags&^(flagAttack|flagDash) != 0 {
		return Command{}, fmt.Errorf("arena: command flags %#x have an undefined bit", flags)
	}
	r := reader{src}
	return Command{Move: r.vec(), Attack: src[8]&flagAttack != 0, Dash: src[8]&flagDash != 0}, nil
}

// PredictCommand appends the command to assume after the last known one, which is its move with
// no attack and no dash, and returns dst. With no last command it appends a command of zeros.
// It has the signature of rollback's Config.Predict.
func PredictCommand(dst, last []byte) []byte {
	if len(last) != CommandSize {
		return append(dst, make([]byte, CommandSize)...)
	}
	dst = append(dst, last[:8]...)
	return append(dst, 0)
}
