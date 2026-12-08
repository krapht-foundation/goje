# Measure large-map drawing

A board of a million cells draws as cheaply as one of a few thousand, because the renderer visits only the cells the camera can show. `Isometric.VisibleCells` returns the range of cells whose centers are inside the viewport, grown by a margin, and a scene loops over that range instead of the whole board. For a square-cell map, `view.Grid.Visible` does the same for a camera that follows the hero, as the [tile map guide](tilemaps.md#draw-only-the-cells-in-view) shows.

```go
cells := projection.VisibleCells(camera, cols, rows, 24*zoom)
for cy := cells.Min.Y; cy < cells.Max.Y; cy++ {
	for cx := cells.Min.X; cx < cells.Max.X; cx++ {
		// Draw the cell.
	}
}
```

`engine.Cull` does the same for a list of world items, `Camera.Sees` tests one point, `Camera.Parallax` returns the camera of a layer that follows the world by a factor, and `engine.RepeatImage` tiles a region of the launch image over the viewport for a scrolling backdrop.

## Budget

Recording the ground of a 480 × 270 viewport at zoom 2 must take under 10 µs on a desktop and under 50 µs as WebAssembly, whatever the size of the board. That is a small share of the 16.7 ms of a frame, so the cost of a large map is its sprites and its game, not its ground.

## Reproduce the runs

The benchmark records the quads that `Frame` builds for the ground of a square board, with the camera at its middle. `scan` tests every cell of the board, which is what a renderer without `VisibleCells` does. `range` visits only the cells in the range. They draw the same 196 tiles. It measures CPU work to record the frame, not graphics submission.

```sh
go test ./internal/platform/driver -run '^$' -bench '^BenchmarkTilemap$' -benchmem -benchtime=200x
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" \
  ./internal/platform/driver -run '^$' -bench '^BenchmarkTilemap$' -benchmem -benchtime=200x
```

## Results

Measured once on an Apple M4 Pro with Go 1.27.4 and Node 24, with 200 iterations per case. Wasm ran under Node, and its timings are not browser timings.

| Board | Mode | Native (µs) | Wasm (µs) |
| --- | --- | ---: | ---: |
| 64 × 64 | scan | 9.7 | 25.1 |
| 64 × 64 | range | 4.3 | 15.4 |
| 256 × 256 | scan | 76.1 | 142.4 |
| 256 × 256 | range | 3.7 | 15.4 |
| 1,024 × 1,024 | scan | 901.3 | 2,076.3 |
| 1,024 × 1,024 | range | 3.4 | 16.7 |

Every case records 196 tiles and allocates nothing in steady state. Scanning grows with the board, and the range does not. Both targets meet the budget. These runs are one sample each and show the trend, not a precise cost.
