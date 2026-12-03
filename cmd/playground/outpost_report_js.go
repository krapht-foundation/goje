//go:build js && wasm

package main

import (
	"strconv"
	"syscall/js"
)

// storeReport downloads the report as outpost-desync-SLOT.json and returns the
// file's name. The browser chooses where the file goes.
func storeReport(slot int, data []byte) (string, error) {
	name := "outpost-desync-" + strconv.Itoa(slot) + ".json"
	global := js.Global()
	bytes := global.Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	blob := global.Get("Blob").New([]any{bytes}, map[string]any{"type": "application/json"})
	link := global.Get("document").Call("createElement", "a")
	// The object URL is kept for the life of the page: the download reads it
	// after the click, and one report is at most 4 MiB.
	link.Set("href", global.Get("URL").Call("createObjectURL", blob))
	link.Set("download", name)
	link.Call("click")
	return name, nil
}
