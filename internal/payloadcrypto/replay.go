package payloadcrypto

import (
	"sync"
	"time"
)
// DONT ACCEPT THE SAME REQUEST TWICE 

// ReplayGuard struct is a small security guard whose only job is remembering requests it had already seen
// It lives in memory, so each service instance has its own list.
// With several instances of one service, this list would move to Redis.
type ReplayGuard struct {
	mu     sync.Mutex           // requests run at the same time, so the map needs a lock
	seen   map[string]time.Time // jti -> forget time
	window time.Duration        // how old (or how far ahead) iat may be
}

func NewReplayGuard(window time.Duration) *ReplayGuard {
	return &ReplayGuard{seen: map[string]time.Time{}, window: window}
}

// Check returns ErrBadEnvelope if iat is outside the window or the jti was used before.
func (g *ReplayGuard) Check(iat int64, jti string, now time.Time) error {
	// 1. check jti exist
	if jti == "" {
		return ErrBadEnvelope
	}

	// convert iat to time.Time
	issued := time.Unix(iat, 0)
	// current time - issued time -> both in the past and the future
	if now.Sub(issued) > g.window || issued.Sub(now) > g.window {
		return ErrBadEnvelope
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	// Forget jtis whose iat is now too old anyway: the window check above already refuses them.
	for id, forgetAt := range g.seen {
		if now.After(forgetAt) {
			delete(g.seen, id)
		}
	}

	// check replay by checking the jti
	// map lookup returns value and bool exist or not
	if _, used := g.seen[jti]; used {
		return ErrBadEnvelope
	}
	g.seen[jti] = issued.Add(g.window)

	return nil
}
