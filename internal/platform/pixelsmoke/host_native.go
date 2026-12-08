//go:build !js

package main

import "context"

// run is the native host. Only a build with the goje_smoke tag has one; see probe_smoke.go.
func run(ctx context.Context) error { return runNative(ctx) }
