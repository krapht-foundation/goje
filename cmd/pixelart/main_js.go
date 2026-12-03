// Command pixelart hosts the editing project for the browser Pixel Art Maker. Every method that
// can fail returns an empty string on success and the error text otherwise, and the methods that
// return bytes return the error text instead of bytes when they fail.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"syscall/js"

	"github.com/krapht-foundation/goje/internal/pixelproject"
	"github.com/krapht-foundation/goje/internal/spriteformat"
)

func main() {
	var doc, candidate *pixelproject.Project
	uint8Array := js.Global().Get("Uint8Array")
	clampedArray := js.Global().Get("Uint8ClampedArray")

	bytesIn := func(v js.Value, limit int) ([]byte, string) {
		if !v.InstanceOf(uint8Array) {
			return nil, "Expected file bytes."
		}
		if v.Length() > limit {
			return nil, fmt.Sprintf("The file exceeds %d bytes.", limit)
		}
		data := make([]byte, v.Length())
		js.CopyBytesToGo(data, v)
		return data, ""
	}
	bytesOut := func(data []byte) js.Value {
		out := uint8Array.New(len(data))
		js.CopyBytesToJS(out, data)
		return out
	}
	stage := func(args []js.Value, limit int, open func(*bytes.Reader) (*pixelproject.Project, error)) any {
		candidate = nil
		data, bad := bytesIn(args[0], limit)
		if bad != "" {
			return bad
		}
		var err error
		candidate, err = open(bytes.NewReader(data))
		return diagnostic(err)
	}
	// edit runs one edit on the live project.
	edit := func(f func(*pixelproject.Project, []js.Value) error) js.Func {
		return callback(func(args []js.Value) any {
			if doc == nil {
				return "Open or create a project first."
			}
			return diagnostic(f(doc, args))
		})
	}
	hex := func(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
	rgb := func(packed int) color.NRGBA {
		return color.NRGBA{
			R: uint8(packed >> 16 & 255),
			G: uint8(packed >> 8 & 255),
			B: uint8(packed & 255),
			A: 255,
		}
	}

	api := map[string]any{
		"maxAxis":         spriteformat.MaxPNGAxis,
		"maxPNGBytes":     spriteformat.MaxPNGBytes,
		"maxProjectBytes": pixelproject.MaxFileBytes,
		"maxLayers":       pixelproject.MaxLayers,
		"maxSwatches":     pixelproject.MaxSwatches,
		"maxTicks":        pixelproject.MaxTicks,
		"stageNew": callback(func(args []js.Value) any {
			var err error
			candidate, err = pixelproject.New(point(args))
			return diagnostic(err)
		}),
		"stageOpenPNG": callback(func(args []js.Value) any {
			return stage(
				args,
				spriteformat.MaxPNGBytes,
				func(r *bytes.Reader) (*pixelproject.Project, error) {
					return pixelproject.NewFromPNG(r)
				},
			)
		}),
		"stageOpenProject": callback(func(args []js.Value) any {
			return stage(
				args,
				pixelproject.MaxFileBytes,
				func(r *bytes.Reader) (*pixelproject.Project, error) {
					return pixelproject.Open(r)
				},
			)
		}),
		"finishOpen": callback(func(args []js.Value) any {
			if args[0].Bool() && candidate != nil {
				doc = candidate
			}
			candidate = nil
			return nil
		}),
		"state": callback(func(_ []js.Value) any {
			if doc == nil {
				return map[string]any{
					"width":   0,
					"height":  0,
					"dirty":   false,
					"canUndo": false,
					"canRedo": false,
				}
			}
			size, pivot := doc.Size(), doc.Pivot()
			clip, frame, layer := doc.Active()
			layers := make([]any, 0, pixelproject.MaxLayers)
			for _, l := range doc.Layers() {
				layers = append(layers, map[string]any{"name": l.Name, "visible": l.Visible})
			}
			clips := make([]any, 0, len(doc.Clips()))
			for _, c := range doc.Clips() {
				ticks := make([]any, len(c.Ticks))
				for i, t := range c.Ticks {
					ticks[i] = t
				}
				clips = append(clips, map[string]any{"name": c.Name, "ticks": ticks})
			}
			palette := make([]any, 0, len(doc.Palette()))
			for _, c := range doc.Palette() {
				palette = append(palette, hex(c))
			}
			return map[string]any{
				"width": size.X, "height": size.Y, "pivotX": pivot.X, "pivotY": pivot.Y,
				"dirty": doc.Dirty(), "canUndo": doc.CanUndo(), "canRedo": doc.CanRedo(),
				"activeClip": clip, "activeFrame": frame, "activeLayer": layer,
				"frameCount": doc.FrameCount(), "layers": layers, "clips": clips, "palette": palette,
			}
		}),
		// composite copies the flattened visible layers of a frame into a Uint8ClampedArray.
		"composite": callback(func(args []js.Value) any {
			out := args[2]
			if doc == nil || !out.InstanceOf(clampedArray) {
				return "Pixel buffer does not match the current project."
			}
			flat, err := doc.Composite(args[0].Int(), args[1].Int())
			if err != nil {
				return err.Error()
			}
			if out.Length() != len(flat) {
				return "Pixel buffer does not match the current project."
			}
			js.CopyBytesToJS(out, flat)
			return ""
		}),
		// onion lists the neighbors of the active frame: [{clip, frame, offset}].
		"onion": callback(func(args []js.Value) any {
			list := make([]any, 0, 6)
			if doc != nil {
				for _, o := range doc.Onion(args[0].Int()) {
					list = append(list, map[string]any{"clip": o.Clip, "frame": o.Frame, "offset": o.Offset})
				}
			}
			return list
		}),
		"setActive": edit(func(p *pixelproject.Project, a []js.Value) error {
			return p.SetActive(a[0].Int(), a[1].Int(), a[2].Int())
		}),
		"begin": callback(func(args []js.Value) any {
			ink := color.NRGBA{}
			if packed := args[2].Int(); packed >= 0 {
				ink = rgb(packed)
			}
			return doc != nil && doc.Begin(point(args), ink)
		}),
		"extend": callback(func(args []js.Value) any {
			if doc != nil {
				doc.Extend(point(args))
			}
			return nil
		}),
		"end": callback(func(args []js.Value) any {
			if doc != nil {
				if args[0].Bool() {
					doc.Commit()
				} else {
					doc.Cancel()
				}
			}
			return nil
		}),
		"undo": callback(func(_ []js.Value) any { return doc != nil && doc.Undo() }),
		"redo": callback(func(_ []js.Value) any { return doc != nil && doc.Redo() }),

		"addLayer": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.AddLayer(a[0].String()) },
		),
		"removeLayer": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.RemoveLayer(a[0].Int()) },
		),
		"moveLayer": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.MoveLayer(a[0].Int(), a[1].Int()) },
		),
		"renameLayer": edit(func(p *pixelproject.Project, a []js.Value) error {
			return p.RenameLayer(a[0].Int(), a[1].String())
		}),
		"setLayerVisible": edit(func(p *pixelproject.Project, a []js.Value) error {
			return p.SetLayerVisible(a[0].Int(), a[1].Bool())
		}),
		"addFrame": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.AddFrame(a[0].Int()) },
		),
		"copyFrame": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.CopyFrame(a[0].Int(), a[1].Int()) },
		),
		"removeFrame": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.RemoveFrame(a[0].Int(), a[1].Int()) },
		),
		"moveFrame": edit(func(p *pixelproject.Project, a []js.Value) error {
			return p.MoveFrame(a[0].Int(), a[1].Int(), a[2].Int())
		}),
		"setTicks": edit(func(p *pixelproject.Project, a []js.Value) error {
			return p.SetTicks(a[0].Int(), a[1].Int(), a[2].Int())
		}),
		"addClip": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.AddClip(a[0].String()) },
		),
		"renameClip": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.RenameClip(a[0].Int(), a[1].String()) },
		),
		"removeClip": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.RemoveClip(a[0].Int()) },
		),
		"moveClip": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.MoveClip(a[0].Int(), a[1].Int()) },
		),
		"setPivot": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.SetPivot(point(a)) },
		),

		"addSwatch": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.AddSwatch(rgb(a[0].Int())) },
		),
		"removeSwatch": edit(
			func(p *pixelproject.Project, a []js.Value) error { return p.RemoveSwatch(a[0].Int()) },
		),
		"setSwatch": edit(func(p *pixelproject.Project, a []js.Value) error {
			return p.SetSwatch(a[0].Int(), rgb(a[1].Int()))
		}),
		"fillPaletteFromArtwork": edit(func(p *pixelproject.Project, _ []js.Value) error {
			return p.FillPaletteFromArtwork()
		}),
		"fillPaletteFromPNG": edit(func(p *pixelproject.Project, a []js.Value) error {
			data, bad := bytesIn(a[0], spriteformat.MaxPNGBytes)
			if bad != "" {
				return fmt.Errorf("%s", bad)
			}
			colors, err := pixelproject.ReadPalettePNG(bytes.NewReader(data))
			if err != nil {
				return err
			}
			return p.SetPalette(colors)
		}),
		"exportPalettePNG": callback(func(_ []js.Value) any {
			if doc == nil {
				return "Open or create a project first."
			}
			data, err := doc.ExportPalettePNG()
			if err != nil {
				return err.Error()
			}
			return bytesOut(data)
		}),
		// exportSheet returns {png, json} or the error text.
		"exportSheet": callback(func(_ []js.Value) any {
			if doc == nil {
				return "Open or create a project first."
			}
			sheet, err := doc.ExportSheet()
			if err != nil {
				return err.Error()
			}
			return map[string]any{"png": bytesOut(sheet.PNG), "json": bytesOut(sheet.JSON)}
		}),
		"marshalProject": callback(func(_ []js.Value) any {
			if doc == nil {
				return "Open or create a project first."
			}
			data, err := doc.Marshal()
			if err != nil {
				return err.Error()
			}
			return bytesOut(data)
		}),
		"markSaved": callback(func(_ []js.Value) any {
			if doc != nil {
				doc.MarkSaved()
			}
			return nil
		}),
	}
	js.Global().Set("gojePixelArt", api)
	// The page owns these callbacks for the lifetime of the Wasm instance.
	select {}
}

func callback(fn func([]js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any { return fn(args) })
}

func point(args []js.Value) image.Point { return image.Pt(args[0].Int(), args[1].Int()) }

func diagnostic(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}
