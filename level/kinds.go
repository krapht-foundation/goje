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

// CheckPlacementProps reports the first placement whose props break the declaration: a key that
// the placement's kind does not declare, or a value of another type than the declared "int",
// "string", or "bool". A level decodes without knowing a game's keys, so a game or a checker that
// has the list uses this to refuse a mistyped key such as "ww". A kind that declares is not
// required to carry every key, and a kind that is not in declared is not checked. An empty
// declared means the game declared none.
func (b Board) CheckPlacementProps(declared map[string]map[string]string) error {
	for _, p := range b.placements {
		keys, ok := declared[p.Kind]
		if !ok {
			continue
		}
		if err := checkProps(p.Props, keys); err != nil {
			return fmt.Errorf("placement ID %d: kind %q: %w", p.ID, p.Kind, err)
		}
	}
	return nil
}

// CheckLevelProps is [Board.CheckPlacementProps] for the level's own props. An empty declared
// means the game declared none, and the props are not checked.
func (b Board) CheckLevelProps(declared map[string]string) error {
	if len(declared) == 0 {
		return nil
	}
	if err := checkProps(b.props, declared); err != nil {
		return fmt.Errorf("level props: %w", err)
	}
	return nil
}

func checkProps(props Props, declared map[string]string) error {
	for key, value := range props.All() {
		want, ok := declared[key]
		if !ok {
			return fmt.Errorf("prop %q is not one of the declared props", key)
		}
		if got := fmt.Sprintf("%T", value); got != want {
			return fmt.Errorf("prop %q is %s, and the declaration says %s", key, got, want)
		}
	}
	return nil
}
