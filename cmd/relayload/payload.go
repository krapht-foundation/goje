//go:build !wasm

package main

import (
	"encoding/binary"
	"math/bits"
	"time"
)

// headLen is the part of a load message the tool reads: an 8-byte sequence
// number and the send time as 8 bytes of monotonic nanoseconds since the
// tool's start. The rest of a message is padding.
const headLen = 16

// encode fills msg, at least headLen bytes, with seq and the send time sent.
func encode(msg []byte, seq uint64, sent time.Duration) {
	binary.BigEndian.PutUint64(msg, seq)
	binary.BigEndian.PutUint64(msg[8:], uint64(sent)) // #nosec G115 -- The clock is never negative.
}

// decode returns the sequence number and send time of msg, or ok false when
// msg is too short to be a load message.
func decode(msg []byte) (seq uint64, sent time.Duration, ok bool) {
	if len(msg) < headLen {
		return 0, 0, false
	}
	return binary.BigEndian.Uint64(msg),
		time.Duration(binary.BigEndian.Uint64(msg[8:])), // #nosec G115 -- Written by encode.
		true
}

// histSize covers every 64-bit value: 16 sub-buckets in each power of two.
const histSize = 1024

// hist counts durations in log-linear buckets, so a percentile is exact to
// within 1/16 of its value, and memory does not grow with the samples. The
// maximum is kept exactly.
type hist struct {
	n, max uint64
	counts [histSize]uint64
}

func bucket(v uint64) int {
	if v < 16 {
		return int(v)
	}
	e := bits.Len64(v) - 5
	return e*16 + int(v>>e) // #nosec G115 -- At most 31.
}

// upper returns the largest value that falls in bucket i.
func upper(i int) uint64 {
	if i < 16 {
		return uint64(i) // #nosec G115 -- At most 15.
	}
	e := uint(i/16 - 1)
	top := uint64(i - int(e)*16) // #nosec G115 -- 16 to 31.
	return (top+1)<<e - 1
}

func (h *hist) add(d time.Duration) {
	v := uint64(max(d, 0)) // #nosec G115 -- Not negative.
	h.counts[bucket(v)]++
	h.n++
	h.max = max(h.max, v)
}

func (h *hist) merge(o *hist) {
	for i, c := range &o.counts {
		h.counts[i] += c
	}
	h.n += o.n
	h.max = max(h.max, o.max)
}

// quantile returns the upper edge of the bucket holding the q-th fraction of
// the samples, never above the maximum.
func (h *hist) quantile(q float64) time.Duration {
	if h.n == 0 {
		return 0
	}
	want := max(uint64(q*float64(h.n)+0.999999), 1) // Rank, rounded up.
	var seen uint64
	for i, c := range &h.counts {
		if seen += c; seen >= want {
			return time.Duration(min(upper(i), h.max)) // #nosec G115 -- Came from a Duration.
		}
	}
	return h.peak()
}

// peak returns the largest sample.
func (h *hist) peak() time.Duration {
	return time.Duration(h.max) // #nosec G115 -- Came from a Duration.
}
