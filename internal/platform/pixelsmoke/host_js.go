//go:build js

package main

import (
	"context"
	"strconv"
	"strings"
	"syscall/js"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/platform"
)

// run shows the frame that the fragment of the page's URL names, such as #7, and follows the
// fragment as the page changes it.
func run(ctx context.Context) error {
	location := js.Global().Get("location")
	frame := func() int {
		id, err := strconv.Atoi(strings.TrimPrefix(location.Get("hash").String(), "#"))
		if err != nil {
			return 0
		}
		return id
	}
	return platform.Run(ctx, config(), func() engine.Scene { return &scene{frame: frame} })
}
