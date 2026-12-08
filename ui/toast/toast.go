// Package toast is a short queue of messages that show for a while and fade out, such as
// "Harvested a turnip" in a corner of the screen. It counts ticks, not time, and holds only
// presentation state, so keep it out of a game's hash and snapshot. A game calls Add when
// something happens, Step once per tick, and draws what At returns each frame. The guide is
// docs/lifesim.md.
package toast

// Max is how many messages show at once.
const Max = 4

// maxLife keeps the fade arithmetic inside int on a 32-bit target.
const maxLife = 1 << 20

type message struct {
	text string
	left int
}

// Queue holds the visible messages, oldest first. The zero Queue shows nothing and drops
// every message at its first Step; make a Queue with New.
type Queue struct {
	msgs [Max]message
	n    int
	life int
}

// New makes a queue whose messages show for life ticks. A life below 1 is 1, and a life above
// 2²⁰ is 2²⁰. A message fades over the last quarter of its life.
func New(life int) *Queue { return &Queue{life: min(max(life, 1), maxLife)} }

// Add shows a message. A message that equals the newest one restarts that message's timer
// instead of adding another, so a repeated action does not fill the screen. When Max messages
// show, the oldest goes. Add allocates nothing; the text is kept as given.
func (q *Queue) Add(text string) {
	if q.n > 0 && q.msgs[q.n-1].text == text {
		q.msgs[q.n-1].left = q.life
		return
	}
	if q.n == Max {
		copy(q.msgs[:], q.msgs[1:])
		q.n--
	}
	q.msgs[q.n] = message{text, q.life}
	q.n++
}

// Step spends one tick and drops the messages whose life is over.
func (q *Queue) Step() {
	kept := 0
	for i := range q.n {
		m := q.msgs[i]
		m.left--
		if m.left > 0 {
			q.msgs[kept] = m
			kept++
		}
	}
	clear(q.msgs[kept:q.n]) // Release the dropped texts.
	q.n = kept
}

// Clear drops every message, for a new game or a scene change.
func (q *Queue) Clear() {
	clear(q.msgs[:q.n])
	q.n = 0
}

// Len is the number of messages that show, from 0 to Max.
func (q *Queue) Len() int { return q.n }

// At returns the text and the opacity of message i, where 0 is the oldest and Len()-1 the
// newest. The opacity is 255 for the first three quarters of a message's life and then falls
// in whole steps to just above 0 on its last tick. An i outside 0 to Len()-1 returns "" and 0.
func (q *Queue) At(i int) (text string, alpha uint8) {
	if i < 0 || i >= q.n {
		return "", 0
	}
	m := q.msgs[i]
	if fade := q.life / 4; m.left < fade {
		return m.text, uint8(
			255 * m.left / fade,
		) // #nosec G115 -- Below 255, because left is below fade.
	}
	return m.text, 255
}
