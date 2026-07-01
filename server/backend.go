package server

import (
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

type CircuitState string

const (
	StateClosed   CircuitState = "CLOSED"
	StateOpen     CircuitState = "OPEN"
	StateHalfOpen CircuitState = "HALF-OPEN"
)

type Backend struct {
	URL         *url.URL
	Weight      int
	Connections int64

	// health and circuit breaker
	Alive           bool
	mu              sync.Mutex
	failures        int
	state           CircuitState
	lastFailureTime time.Time
}

func (b *Backend) IncrementConnections() {
	atomic.AddInt64(&b.Connections, 1)
}

func (b *Backend) DecrementConnections() {
	atomic.AddInt64(&b.Connections, -1)
}

func (b *Backend) GetConnections() int64 {
	return atomic.LoadInt64(&b.Connections)
}

func (b *Backend) IsAvailable() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.Alive {
		return false
	}

	switch b.state {
	case StateOpen:
		// stay open for 10 seconds
		if time.Since(b.lastFailureTime) > 10*time.Second {
			b.state = StateHalfOpen
			return true
		}
		return false
	case StateHalfOpen:
		// allow a single trial
		return true
	case StateClosed:
		return true
	default:
		return true
	}
}

func (b *Backend) MarkFailure() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.failures++
	b.lastFailureTime = time.Now()
	if b.failures >= 3 {
		b.state = StateOpen
	}
}

func (b *Backend) MarkSuccess() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.failures = 0
	b.state = StateClosed
}

func (b *Backend) SetAlive(alive bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Alive = alive
}
