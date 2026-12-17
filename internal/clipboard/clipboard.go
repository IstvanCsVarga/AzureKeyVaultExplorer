// Package clipboard copies secrets and removes them again after a while.
package clipboard

import (
	"errors"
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
	// Has tells whether nothing was copied or cleared after mark.
	Has(mark int64) bool
}

type Clipboard struct {
	board  Board
	mu     sync.Mutex
	timer  *time.Timer // set while a secret waits to be cleared
	end    time.Time   // when to clear it
	mark   int64       // of the last copy, or 0
	closed bool
}

// wall is the time that the user sees. Tests replace it.
var wall = clock

func clock() time.Time { return time.Now().Round(0) }

func New(b Board) *Clipboard { return &Clipboard{board: b} }

// Copy puts a secret on the clipboard and clears it after the given time,
// unless something else has been copied since. Zero means never clear.
func (c *Clipboard) Copy(secret string, clearAfter time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("the app is about to quit")
	}
	mark, err := c.board.Put(secret)
	if err != nil {
		return err // an earlier secret is still there and keeps its timer
	}
	if c.timer != nil {
		c.timer.Stop()
	}
	c.timer, c.mark = nil, mark
	if clearAfter > 0 {
		c.end = time.Now().Add(clearAfter)
		c.timer = time.AfterFunc(min(clearAfter, time.Second), c.expire)
	}
	return nil
}

// Holds tells whether the secret that was copied last is still there.
func (c *Clipboard) Holds() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mark != 0 && c.board.Has(c.mark)
}

// Flush clears a waiting secret right away, but not one that is copied while it
// is still trying.
func (c *Clipboard) Flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	mark := c.mark
	for try := 1; c.mark == mark; try++ {
		err := c.clear()
		if err == nil || try == 4 {
			return err
		}
		c.mu.Unlock()
		time.Sleep(500 * time.Millisecond)
		c.mu.Lock()
	}
	return nil
}

// Close clears a waiting secret for good. Call it on quit.
func (c *Clipboard) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return c.Flush()
}

// expire looks every second whether the time is up. A single timer would stand
// still while the computer sleeps, and the user can set the clock back.
func (c *Clipboard) expire() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer == nil {
		return // cleared just now
	}
	if left := min(time.Until(c.end), c.end.Round(0).Sub(wall())); left > 0 {
		c.timer.Reset(min(left, time.Second))
	} else if c.clear() != nil {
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
