package boom

import "sync"

// TripBreaker is the portal-crane boom-side alignment breaker. It trips
// open after limit consecutive alignment/dispatch failures.
//
// Boom-side note on cross-shift carry-over: a successful alignment ACK
// must clear the residual failure streak. Otherwise the incoming shift
// inherits the previous shift's failure count, and a momentary PLC blip
// during handover pushes it back to limit and re-opens the breaker even
// though the last trip's alignment ACK had already succeeded.
type TripBreaker struct {
	mu       sync.Mutex
	failures int
	open     bool
	limit    int
}

func NewTripBreaker(limit int) *TripBreaker {
	if limit <= 0 {
		limit = 2
	}
	return &TripBreaker{limit: limit}
}

func (b *TripBreaker) Fail() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	if b.failures >= b.limit {
		b.open = true
	}
}

// Success records a successful outbound outcome. It clears the
// cross-shift failure streak and closes the breaker, so a later PLC blip
// starts counting from zero instead of from the previous shift's
// residual failures. Previously this was a no-op, which left the streak
// hanging in memory after a successful ACK and caused spurious trips.
func (b *TripBreaker) Success() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
	b.open = false
}

// ResetStreak clears only the cross-shift failure streak on a successful
// alignment ACK. Unlike Success it does not close an already-tripped
// breaker — that recovery belongs to the outbound success path — so a
// real trip is not silently cleared merely because alignment confirmed.
func (b *TripBreaker) ResetStreak() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
}

func (b *TripBreaker) Open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open
}

// RecordOutcome dispatches an outbound result to the breaker.
func RecordOutcome(b *TripBreaker, err error) {
	if err != nil {
		b.Fail()
		return
	}
	b.Success()
}

// OnAlignAck is the boom-side alignment-ACK callback. A successful ACK
// must reset the cross-shift streak so the incoming shift does not
// inherit the previous shift's failures; a failed ACK counts as a trip.
// This is the entry OnAlignAck previously skipped ResetStreak on.
func OnAlignAck(b *TripBreaker, ackErr error) {
	if ackErr != nil {
		b.Fail()
		return
	}
	b.ResetStreak()
}
