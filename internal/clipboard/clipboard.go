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
	// Clear empties the clipboard, unless something was copied after mark. On
	// Windows it fails while another app is using the clipboard.
	Clear(mark int64) error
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
func (c *Clipboard) Flush() error {
	for try := 1; ; try++ {
		c.mu.Lock()
		err := c.clear()
		c.mu.Unlock()
		if err == nil || try == 4 {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (c *Clipboard) expire(mark int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.mark == mark && c.clear() != nil { // else a newer copy took over just now
		c.timer.Reset(time.Second)
	}
}

// clear forgets about the secret only once it is gone.
func (c *Clipboard) clear() error {
	if c.timer == nil {
		return nil
	}
	if err := c.board.Clear(c.mark); err != nil {
		return err
	}
	c.timer.Stop()
	c.timer = nil
	return nil
}
