//go:build !wasm

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/krapht-foundation/goje/netlink"
)

// connectPar bounds the connections being opened at once, so that a burst does
// not overflow the relay's accept queue and the measurement of connect time
// stays the relay's, not the kernel's.
const connectPar = 64

// drain is how long a room keeps receiving after its players stop sending.
const drain = time.Second

// params are the settings the modes share.
type params struct {
	base      string        // The relay's ws:// or wss:// URL without a path.
	header    string        // The header that carries each client's address.
	rooms     int           // Pairs of players in rooms mode.
	rate      int           // Messages per second from each player.
	size      int           // Bytes in each message.
	duration  time.Duration // How long players send; in match mode how long a caller waits.
	poll      time.Duration // How often a player looks for messages.
	callers   int
	keys      int
	t0        time.Time     // The tool's start, the zero of every send time.
	abuseConn int           // Connections the abuser tries to hold open.
	pause     time.Duration // Wait between the abuser's attempts of one kind.
	first     int           // Index of the first fake address, so that several processes use different ones.
}

// addr returns the fake client address of player i: one machine stands for
// many addresses behind a relay that trusts the header.
func addr(i int) string {
	n := uint32(i) // #nosec G115 -- A player count is never negative.
	// #nosec G115 -- Each byte is meant to keep only its low eight bits.
	return netip.AddrFrom4([4]byte{10, byte(n >> 16), byte(n >> 8), byte(n)}).String()
}

func (p *params) hdr(ip string) http.Header { return http.Header{p.header: {ip}} }

// player is one end of a room.
type player struct {
	conn *netlink.Conn
	// seen marks the sequence numbers received, so a repeat is told from a
	// message that arrived late.
	seen                           []uint64
	next                           uint64
	sent, got, dups, reordered, qf uint64
	lat                            hist
	err                            error
}

// mark records seq as received and reports whether it already was.
func (p *player) mark(seq uint64) bool {
	w := int(seq / 64) // #nosec G115 -- A sequence is a count of messages sent.
	for len(p.seen) <= w {
		p.seen = append(p.seen, 0)
	}
	bit := uint64(1) << (seq % 64)
	was := p.seen[w]&bit != 0
	p.seen[w] |= bit
	return was
}

func (p *player) receive(prm *params) {
	for {
		msg, ok, err := p.conn.Recv()
		if !ok {
			if err != nil {
				p.err = err
			}
			return
		}
		seq, sent, good := decode(msg)
		switch {
		case !good:
			p.err = errors.New("message too short")
		case p.mark(seq):
			p.dups++
		default:
			p.got++
			if seq < p.next {
				p.reordered++
			}
			p.next = max(p.next, seq+1)
			p.lat.add(time.Since(prm.t0) - sent)
		}
	}
}

// run sends one message every 1/rate for the duration, and receives, until
// the duration and the drain have passed or the connection failed.
func (p *player) run(prm *params) {
	msg := make([]byte, prm.size)
	interval := time.Second / time.Duration(prm.rate)
	begin := time.Now()
	slots := int(prm.duration / interval)
	tick := time.NewTicker(prm.poll)
	defer tick.Stop()
	for slot := 0; p.err == nil && time.Since(begin) < prm.duration+drain; {
		<-tick.C
		for ; slot < slots && time.Since(begin) >= time.Duration(slot)*interval; slot++ {
			encode(msg, p.sent, time.Since(prm.t0))
			if err := p.conn.Send(msg); err != nil {
				p.qf++
				continue
			}
			p.sent++
		}
		p.receive(prm)
	}
}

// roomsResult is the outcome of a rooms run over all rooms.
type roomsResult struct {
	connected, failed                 int
	sent, got, dups, reordered, qfull uint64
	lost                              uint64
	deadPlayers                       int
	firstErr                          error
	connect, latency                  hist
}

// runRooms opens prm.rooms rooms of two players each, starts every room at
// once, and measures the messages.
func runRooms(ctx context.Context, prm *params) *roomsResult {
	res := &roomsResult{}
	var (
		mu      sync.Mutex
		players []*player
		wg      sync.WaitGroup
		sem     = make(chan struct{}, connectPar)
	)
	for r := range prm.rooms {
		sem <- struct{}{}
		wg.Go(func() {
			t := time.Now()
			host, guest, err := openRoom(ctx, prm, 2*r)
			<-sem
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				res.failed++
				res.firstErr = firstOf(res.firstErr, err)
				return
			}
			res.connected++
			res.connect.add(time.Since(t))
			players = append(players, host, guest)
		})
	}
	wg.Wait()
	for _, p := range players {
		wg.Go(func() {
			p.run(prm)
		})
	}
	wg.Wait()
	for _, p := range players {
		res.sent += p.sent
		res.got += p.got
		res.dups += p.dups
		res.reordered += p.reordered
		res.qfull += p.qf
		res.latency.merge(&p.lat)
		if p.err != nil {
			res.deadPlayers++
			res.firstErr = firstOf(res.firstErr, p.err)
		}
		if err := p.conn.Close(); err != nil {
			res.firstErr = firstOf(res.firstErr, err)
		}
	}
	res.lost = res.sent - min(res.sent, res.got)
	return res
}

// firstOf keeps the first error.
func firstOf(first, err error) error {
	if first != nil {
		return first
	}
	return err
}

// openRoom connects a host with address index i and a guest with i+1 and
// waits for the relay to tell the host that the guest joined.
func openRoom(ctx context.Context, prm *params, i int) (host, guest *player, err error) {
	h, err := netlink.DialWithHeader(ctx, prm.base+"/new", prm.hdr(addr(prm.first+i)))
	if err != nil {
		return nil, nil, fmt.Errorf("open: %w", err)
	}
	g, err := netlink.DialWithHeader(
		ctx,
		prm.base+"/join?room="+h.Code(),
		prm.hdr(addr(prm.first+i+1)),
	)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("join: %w", err), h.Close())
	}
	for !h.PeerJoined() {
		select {
		case <-ctx.Done():
			return nil, nil, errors.Join(ctx.Err(), h.Close(), g.Close())
		case <-time.After(time.Millisecond):
		}
	}
	return &player{conn: h}, &player{conn: g}, nil
}

// matchResult is the outcome of a match run.
type matchResult struct {
	callers, matched, rooms, mismatched int
	firstErr                            error
	wait                                hist
}

// runMatch has prm.callers callers over prm.keys keys call Match, and each
// matched pair exchange their keys.
func runMatch(ctx context.Context, prm *params) *matchResult {
	res := &matchResult{callers: prm.callers}
	var (
		mu    sync.Mutex
		conns []*netlink.Conn
		wg    sync.WaitGroup
		sem   = make(chan struct{}, connectPar)
	)
	for i := range prm.callers {
		sem <- struct{}{}
		wg.Go(func() {
			key := fmt.Sprintf("key%d", i%prm.keys)
			t := time.Now()
			c, err := netlink.MatchWithHeader(ctx, prm.base, key, prm.hdr(addr(prm.first+i)))
			<-sem
			if err == nil {
				mu.Lock()
				conns = append(conns, c)
				mu.Unlock()
				err = pair(ctx, prm, c, key, t, res, &mu)
			}
			if err != nil {
				mu.Lock()
				res.firstErr = firstOf(res.firstErr, err)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	for _, c := range conns {
		if err := c.Close(); err != nil {
			res.firstErr = firstOf(res.firstErr, err)
		}
	}
	return res
}

// pair waits for c's room to start, then swaps keys with the other caller.
func pair(
	ctx context.Context,
	prm *params,
	c *netlink.Conn,
	key string,
	start time.Time,
	res *matchResult,
	mu *sync.Mutex,
) error {
	wctx, cancel := context.WithTimeout(ctx, prm.duration)
	defer cancel()
	for c.Epoch() == 0 {
		select {
		case <-wctx.Done():
			return fmt.Errorf("match %s: no partner within %v", key, prm.duration)
		case <-time.After(time.Millisecond):
		}
	}
	mu.Lock()
	res.matched++
	res.wait.add(time.Since(start))
	if c.Slot() == 1 {
		res.rooms++
	}
	mu.Unlock()
	if err := c.SendEpoch(c.Epoch(), []byte(key)); err != nil {
		return fmt.Errorf("send key: %w", err)
	}
	for {
		msg, ok, err := c.Recv()
		switch {
		case err != nil:
			return fmt.Errorf("receive key: %w", err)
		case ok:
			if string(msg) != key {
				mu.Lock()
				res.mismatched++
				mu.Unlock()
			}
			return nil
		}
		select {
		case <-wctx.Done():
			return errors.New("partner sent no key")
		case <-time.After(time.Millisecond):
		}
	}
}
