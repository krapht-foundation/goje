//go:build !js && !(goje_smoke && cgo && (darwin || linux))

package main

import (
	"context"
	"errors"
)

var errNoProbe = errors.New("build with -tags goje_smoke to run the native pixel smoke")

func runNative(context.Context) error { return errNoProbe }
