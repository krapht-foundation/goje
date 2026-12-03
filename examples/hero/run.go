//go:build !goje_hero_smoke && !goje_hero_reload_smoke

package main

import (
	"context"

	"github.com/krapht-foundation/goje/platform"
)

func run(config platform.Config, w *world) error {
	return platform.Run(context.Background(), config, w.newFlow(nil))
}
