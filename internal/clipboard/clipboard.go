// Package clipboard copies secrets and removes them again after a while.
package clipboard

import (
	"sync"
	"time"
)

// Board is the system clipboard. Nothing here ever reads it: the content may
// not be ours, and macOS asks the user before it lets an app look.
type Board interface {
	// Put replaces the clipboard's content with a secret, marked so that
	// clipboard managers skip it. The mark identifies this copy.
	Put(secret string) (mark int64, err error)
	// Clear empties the clipboard, unless something was copied after mark.
	Clear(mark int64)
}

type Clipboard struct {
	board Board
	mu    sync.Mutex
	timer *time.Timer // set while a secret waits to be cleared
	mark  int64       // of the last copy
}

func New(b Board) *Clipboard { return &Clipboard{board: b} }

// Copy puts a secret on the clipboard and clears it after the given time,
// unless something else has been copied since. Zero means never clear.
func (c *Clipboard) Copy(secret string, clearAfter time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	mark, err := c.board.Put(secret)
	if err != nil {
		return err // an earlier secret is still there and keeps its timer
	}
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer, c.mark = nil, mark
	if clearAfter > 0 {
		c.timer = time.AfterFunc(clearAfter, func() { c.expire(mark) })
	}
	return nil
}

// Flush clears a waiting secret right away. Call it on quit.
func (c *Clipboard) Flush() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clear()
}

func (c *Clipboard) expire(mark int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mark == mark { // else a newer copy took over just now
		c.clear()
	}
}

func (c *Clipboard) clear() {
	if c.timer != nil {
		c.timer.Stop()
		c.board.Clear(c.mark)
	}
	c.timer = nil
}
