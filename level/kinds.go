package level

import (
	"fmt"
	"slices"
)

// ValidKind reports whether kind has the shape of a placement, zone, or layer name: 1 to 32
// bytes of ASCII, a lowercase letter first, then lowercase letters, digits, or underscores.
func ValidKind(kind string) bool { return validKind(kind) }

// CheckKinds reports the first placement whose kind is not in placements and the first zone
// whose kind is not in zones. A level decodes without knowing a game's kinds, so a game or a
// checker that has a list of them uses this to refuse a misspelled kind. An empty list means
// the game declared none, and its objects are not checked.
func (b Board) CheckKinds(placements, zones []string) error {
	if len(placements) != 0 {
		for _, p := range b.placements {
			if !slices.Contains(placements, p.Kind) {
				return fmt.Errorf(
					"placement ID %d: kind %q is not one of the declared placement kinds",
					p.ID,
					p.Kind,
				)
			}
		}
	}
	if len(zones) != 0 {
		for _, z := range b.zones {
			if !slices.Contains(zones, z.Kind) {
				return fmt.Errorf("zone ID %d: kind %q is not one of the declared zone kinds", z.ID, z.Kind)
			}
		}
	}
	return nil
}
