package view

import (
	"cmp"
	"slices"
)

// Item is one thing in an [Order]. Key is the sort key, which for a top-down map is the
// height of the thing's feet in world pixels. Kind and Index are the caller's: which table
// the thing is in and where, so that the draw loop can find it again.
type Item struct {
	Key, Kind, Index int
}

// Order is the list of upright things of one frame, drawn from back to front: whatever stands
// lower on the screen is in front. It is the flat-map counterpart of engine.SortWorldItems,
// which orders an isometric world by depth. Fill it each frame, sort it, and draw its items.
//
// The sort is stable, so things with one key stay in the order they were added, and the draw
// order is the same on every frame and every target. Add things in the order of the
// simulation's own tables, which a replay reproduces, and two things at one height never swap.
// After its first frames a list allocates nothing. The zero value is an empty list. An Order is
// presentation state and is not part of a scene's hash.
type Order struct{ items []Item }

// Reset empties the list and keeps its storage.
func (o *Order) Reset() { o.items = o.items[:0] }

// Add appends a thing.
func (o *Order) Add(key, kind, index int) {
	o.items = append(o.items, Item{Key: key, Kind: kind, Index: index})
}

// Sort orders the items by ascending key, so that the back is first.
func (o *Order) Sort() {
	slices.SortStableFunc(o.items, func(a, b Item) int { return cmp.Compare(a.Key, b.Key) })
}

// Items returns the list in its current order. The slice is valid until the next Add or Reset.
func (o *Order) Items() []Item { return o.items }

// Len returns the number of items.
func (o *Order) Len() int { return len(o.items) }
