//go:build (darwin || linux) && !wasm

package main

import "syscall"

// raiseFiles lifts the soft limit on open files to the hard limit and returns
// the limit in force. macOS refuses a limit above 10240 even when the hard
// limit reads as unlimited, so a second try uses that.
func raiseFiles() (uint64, error) {
	var l syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &l); err != nil {
		return 0, err //nolint:wrapcheck // The caller adds the context.
	}
	for _, want := range []uint64{l.Max, 10240} {
		if want <= l.Cur {
			break
		}
		n := syscall.Rlimit{Cur: want, Max: l.Max}
		if syscall.Setrlimit(syscall.RLIMIT_NOFILE, &n) == nil {
			return want, nil
		}
	}
	return l.Cur, nil
}
