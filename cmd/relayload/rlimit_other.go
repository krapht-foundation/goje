//go:build !darwin && !linux && !wasm

package main

import "errors"

func raiseFiles() (uint64, error) { return 0, errors.New("not supported on this system") }
