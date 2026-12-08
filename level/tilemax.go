package level

import "fmt"

// CheckTileLayers reports the first tile layer that is not in maxima, and the first cell whose
// value is above its layer's maximum. A level decodes without knowing what a game's values mean,
// so a game or a checker that knows the range of each layer uses this to refuse a value that the
// game would reject later, such as a terrain 9 where the game has five terrains. A layer in maxima
// that the level lacks is not an error. An empty maxima means the game declared none, and the
// layers are not checked. Each maximum is a value from 0 to [MaxTile].
func (b Board) CheckTileLayers(maxima map[string]int) error {
	if len(maxima) == 0 {
		return nil
	}
	for _, t := range b.tiles {
		limit, ok := maxima[t.Name]
		if !ok {
			return fmt.Errorf("tile layer %q is not one of the declared tile layers", t.Name)
		}
		for y, row := range t.Rows {
			for x := range len(row) {
				if v := tileValue(row[x]); v > limit {
					return fmt.Errorf(
						"tile layer %q: cell (%d, %d) is %d, above the declared maximum %d",
						t.Name, x, y, v, limit,
					)
				}
			}
		}
	}
	return nil
}
