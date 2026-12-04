//go:build !(cgo && (darwin || linux || windows))

package main

import "os"

// The report needs the desktop window, graphics, and audio libraries.
func main() {
	os.Stderr.WriteString(
		"syscheck: this build has no desktop support; build with cgo for darwin, linux, or windows\n",
	)
	os.Exit(1)
}
