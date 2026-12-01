package ui

import "image"

// Part is the share of a row or column that Column and Row give one child.
type Part struct{ fixed, weight int }

// Fixed is a part of exactly n pixels, or 0 when n is negative.
func Fixed(n int) Part { return Part{fixed: max(n, 0)} }

// Flex is a part that shares the space the fixed parts leave, in proportion to weight. A weight
// below 1 gets no space.
func Flex(weight int) Part { return Part{weight: max(weight, 0)} }

// Column divides r from top to bottom into one rectangle for each part, with gap pixels between
// them. Fixed parts take their size, and flexible parts share what is left, with any odd pixels
// going to the first of them. Parts that do not fit are cut off at the bottom of r, so every
// rectangle lies inside r. The rectangles take r's full width.
func Column(r image.Rectangle, gap int, parts ...Part) []image.Rectangle {
	sizes := divide(r.Dy(), gap, parts)
	out := make([]image.Rectangle, len(parts))
	y := r.Min.Y
	for i, size := range sizes {
		out[i] = image.Rect(r.Min.X, min(y, r.Max.Y), r.Max.X, min(y+size, r.Max.Y))
		y += size + max(gap, 0)
	}
	return out
}

// Row is Column from left to right, with the rectangles taking r's full height.
func Row(r image.Rectangle, gap int, parts ...Part) []image.Rectangle {
	sizes := divide(r.Dx(), gap, parts)
	out := make([]image.Rectangle, len(parts))
	x := r.Min.X
	for i, size := range sizes {
		out[i] = image.Rect(min(x, r.Max.X), r.Min.Y, min(x+size, r.Max.X), r.Max.Y)
		x += size + max(gap, 0)
	}
	return out
}

// divide returns the size of each part along an axis of the given length.
func divide(length, gap int, parts []Part) []int {
	sizes := make([]int, len(parts))
	free, weights := length-max(gap, 0)*max(len(parts)-1, 0), 0
	for i, p := range parts {
		sizes[i] = p.fixed
		free -= p.fixed
		weights += p.weight
	}
	if free <= 0 || weights == 0 {
		return sizes
	}
	given := 0
	for i, p := range parts {
		sizes[i] += free * p.weight / weights
		given += free * p.weight / weights
	}
	for i := 0; given < free && i < len(parts); i++ {
		if parts[i].weight > 0 {
			sizes[i]++
			given++
		}
	}
	return sizes
}
