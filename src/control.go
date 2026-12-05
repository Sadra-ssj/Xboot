package main

import (
	"context"
	"sync"
)

// Control implements pause / resume for the long running parts of a job.
type Control struct {
	mu     sync.Mutex
	paused bool
	resume chan struct{}
	hooks  map[int]hook
	nextID int
}

type hook struct{ onPause, onResume func() }

func NewControl() *Control { return &Control{hooks: map[int]hook{}} }

func (c *Control) IsPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paused
}

func (c *Control) snapshot() []hook {
	hs := make([]hook, 0, len(c.hooks))
	for _, h := range c.hooks {
		hs = append(hs, h)
	}
	return hs
}

func (c *Control) Pause() {
	c.mu.Lock()
	if c.paused {
		c.mu.Unlock()
		return
	}
	c.paused = true
	c.resume = make(chan struct{})
	hs := c.snapshot()
	c.mu.Unlock()
	for _, h := range hs {
		if h.onPause != nil {
			h.onPause()
		}
	}
}

func (c *Control) Resume() {
	c.mu.Lock()
	if !c.paused {
		c.mu.Unlock()
		return
	}
	c.paused = false
	close(c.resume)
	hs := c.snapshot()
	c.mu.Unlock()
	for _, h := range hs {
		if h.onResume != nil {
			h.onResume()
		}
	}
}

// Wait blocks while paused. It returns ctx.Err() when the job is aborted.
func (c *Control) Wait(ctx context.Context) error {
	for {
		c.mu.Lock()
		p := c.paused
		ch := c.resume
		c.mu.Unlock()
		if !p {
			return ctx.Err()
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// AddHook registers callbacks used to suspend / resume external processes.
func (c *Control) AddHook(onPause, onResume func()) (remove func()) {
	c.mu.Lock()
	id := c.nextID
	c.nextID++
	c.hooks[id] = hook{onPause, onResume}
	p := c.paused
	c.mu.Unlock()
	if p && onPause != nil {
		onPause()
	}
	return func() {
		c.mu.Lock()
		delete(c.hooks, id)
		c.mu.Unlock()
	}
}
