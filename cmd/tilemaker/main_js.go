// Command tilemaker hosts the editing document for the browser Tile Maker.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"syscall/js"

	"github.com/krapht-foundation/goje/internal/tilemaker"
	"github.com/krapht-foundation/goje/tile"
)

func main() {
	// Both modes keep their own document, so switching modes discards nothing.
	doc := new(tilemaker.Document)
	set := new(tilemaker.Set)
	setMode := false
	var candidate *tilemaker.Document
	var setCandidate *tilemaker.Set
	// target is the document that the editing calls act on.
	target := func() *tilemaker.Document {
		if setMode {
			return set.Active()
		}
		return doc
	}
	dirty := func() bool {
		if setMode {
			return set.Dirty()
		}
		return doc.Dirty()
	}
	uint8Array := js.Global().Get("Uint8Array")
	api := map[string]any{
		"width":         tile.Width,
		"height":        tile.Height,
		"maxBytes":      tile.MaxPNGBytes,
		"previewWidth":  tilemaker.PreviewWidth,
		"previewHeight": tilemaker.PreviewHeight,
		"previewCells":  tilemaker.PreviewCells,
		"setMode":       callback(func(args []js.Value) any { setMode = args[0].Bool(); return nil }),
		"newTile": callback(func(_ []js.Value) any {
			if setMode {
				set = new(tilemaker.Set)
			} else {
				doc = new(tilemaker.Document)
			}
			return nil
		}),
		"stageOpen": callback(func(args []js.Value) any {
			input := args[0]
			size := input.Length()
			if size > tile.MaxPNGBytes {
				return fmt.Sprintf("PNG exceeds %d bytes", tile.MaxPNGBytes)
			}
			data := make([]byte, size)
			js.CopyBytesToGo(data, input)
			var err error
			candidate, setCandidate = nil, nil
			if setMode {
				setCandidate, err = tilemaker.OpenSet(bytes.NewReader(data))
			} else {
				candidate, err = tilemaker.Open(bytes.NewReader(data))
			}
			if err != nil {
				return err.Error()
			}
			return ""
		}),
		"finishOpen": callback(func(args []js.Value) any {
			if args[0].Bool() {
				if candidate != nil {
					doc = candidate
				}
				if setCandidate != nil {
					set = setCandidate
				}
			}
			candidate, setCandidate = nil, nil
			return nil
		}),
		"selectVariant": callback(func(args []js.Value) any { return set.Select(args[0].Int()) }),
		"generateEdges": callback(func(args []js.Value) any {
			packed := args[0].Int()
			return set.GenerateEdges(
				color.NRGBA{
					R: uint8(packed >> 16 & 255),
					G: uint8(packed >> 8 & 255),
					B: uint8(packed & 255),
				},
			)
		}),
		"toggleCell": callback(
			func(args []js.Value) any { return set.Toggle(args[0].Int(), args[1].Int()) },
		),
		"ground": callback(
			func(args []js.Value) any { return set.Ground(args[0].Int(), args[1].Int()) },
		),
		// cellAt returns x + 8 y for the preview cell under a pixel, or -1.
		"cellAt": callback(func(args []js.Value) any {
			x, y, ok := tilemaker.PreviewCell(args[0].Int(), args[1].Int())
			if !ok {
				return -1
			}
			return x + tilemaker.PreviewCells*y
		}),
		"renderPreview": callback(func(args []js.Value) any {
			frame := make([]byte, 4*tilemaker.PreviewWidth*tilemaker.PreviewHeight)
			set.RenderPreview(frame)
			js.CopyBytesToJS(args[0], frame)
			return nil
		}),
		"begin": callback(func(args []js.Value) any {
			ink := color.NRGBA{}
			if packed := args[2].Int(); packed >= 0 {
				ink = color.NRGBA{
					R: uint8(packed >> 16 & 255),
					G: uint8(packed >> 8 & 255),
					B: uint8(packed & 255),
					A: 255,
				}
			}
			return target().Begin(point(args), ink)
		}),
		"extend": callback(func(args []js.Value) any { target().Extend(point(args)); return nil }),
		"end": callback(func(args []js.Value) any {
			if args[0].Bool() {
				target().Commit()
			} else {
				target().Cancel()
			}
			return nil
		}),
		"undo": callback(func(_ []js.Value) any { return target().Undo() }),
		"redo": callback(func(_ []js.Value) any { return target().Redo() }),
		"markExported": callback(func(_ []js.Value) any {
			if setMode {
				set.MarkExported()
			} else {
				doc.MarkExported()
			}
			return nil
		}),
		"snapshot": callback(func(args []js.Value) any {
			active := target()
			pixels := active.Snapshot()
			js.CopyBytesToJS(args[0], pixels[:])
			return map[string]any{
				"dirty":   dirty(),
				"canUndo": active.CanUndo(),
				"canRedo": active.CanRedo(),
			}
		}),
		"exportPNG": callback(func(_ []js.Value) any {
			var data []byte
			var err error
			if setMode {
				data, err = set.ExportPNG()
			} else {
				data, err = doc.ExportPNG()
			}
			if err != nil {
				return err.Error()
			}
			result := uint8Array.New(len(data))
			js.CopyBytesToJS(result, data)
			return result
		}),
	}
	js.Global().Set("gojeTileMaker", api)
	// The page owns these callbacks for the lifetime of the Wasm instance.
	select {}
}

func callback(fn func([]js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any { return fn(args) })
}

func point(args []js.Value) image.Point { return image.Pt(args[0].Int(), args[1].Int()) }
