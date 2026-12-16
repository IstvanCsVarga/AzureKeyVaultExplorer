// Package clipboard copies secrets and removes them again after a while.
package clipboard

import (
	"errors"
	"sync"
	"time"
)

// Board is the system clipboard.
type Board interface {
	SetText(string) bool
	Text() (string, bool)
}

type Clipboard struct {
	board Board
	mu    sync.Mutex
	// pending is the copied value still waiting to be cleared.
	pending string
	timer   *time.Timer
	copies  int // tells an old timer that a newer copy took over
}

func New(b Board) *Clipboard { return &Clipboard{board: b} }

// Copy puts text on the clipboard and clears it after the given time, unless
// something else has been copied since. Zero means never clear.
func (c *Clipboard) Copy(text string, clearAfter time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer, c.pending = nil, ""
	c.copies++
	if !c.board.SetText(text) {
		return errors.New("could not write to the clipboard")
	}
	if clearAfter > 0 {
		c.pending = text
		n := c.copies
		c.timer = time.AfterFunc(clearAfter, func() { c.expire(n) })
	}
	return nil
}

// Flush clears a pending secret right away. Call it on quit.
func (c *Clipboard) Flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clear()
}

func (c *Clipboard) expire(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.copies == n {
		c.clear()
	}
}

func (c *Clipboard) clear() {
	if c.timer != nil {
		c.timer.Stop()
	}
	if c.pending != "" {
		if now, ok := c.board.Text(); ok && now == c.pending {
			c.board.SetText("")
		}
	}
	c.timer, c.pending = nil, ""
}
