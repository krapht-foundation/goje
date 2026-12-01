//go:build !goje_hero_smoke

package main

import (
	"context"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/platform"
)

func run(config platform.Config, factory engine.SceneFactory) error {
	return platform.Run(context.Background(), config, factory)
}
