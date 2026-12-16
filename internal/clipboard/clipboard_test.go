package clipboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// fakeBoard counts changes the way macOS and Windows do.
type fakeBoard struct {
	mu   sync.Mutex
	text string
	mark int64
	fail bool
}

func (f *fakeBoard) Put(secret string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return 0, errors.New("the clipboard is busy")
	}
	f.text = secret
	f.mark++
	return f.mark, nil
}

func (f *fakeBoard) Clear(mark int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("the clipboard is busy")
	}
	if f.mark == mark {
		f.text = ""
		f.mark++
	}
	return nil
}

func (f *fakeBoard) busy(busy bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = busy
}

func (f *fakeBoard) userCopies(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = text
	f.mark++
}

func (f *fakeBoard) holds(t *testing.T, want, msg string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.text != want {
		t.Errorf("%s: clipboard holds %q, want %q", msg, f.text, want)
	}
}

func TestClearsAfterTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		if err := New(b).Copy("s3cret", 30*time.Second); err != nil {
			t.Fatal(err)
		}
		time.Sleep(29 * time.Second)
		synctest.Wait()
		b.holds(t, "s3cret", "cleared too early")
		time.Sleep(2 * time.Second)
		synctest.Wait()
		b.holds(t, "", "after the timeout")
	})
}

func TestLeavesOtherContentAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		_ = New(b).Copy("s3cret", time.Second)
		b.userCopies("something the user copied later")
		time.Sleep(2 * time.Second)
		synctest.Wait()
		b.holds(t, "something the user copied later", "wiped the user's own clipboard")
	})
}

func TestSecondCopyRestartsTheTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("same", 10*time.Second)
		time.Sleep(8 * time.Second)
		_ = c.Copy("same", 10*time.Second)
		time.Sleep(5 * time.Second)
		synctest.Wait()
		b.holds(t, "same", "first timer cleared the second copy")
		time.Sleep(6 * time.Second)
		synctest.Wait()
		b.holds(t, "", "second copy never cleared")
	})
}

// The first secret is still on the clipboard then, so it still has to go.
func TestFailedCopyKeepsTheEarlierTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("first", 10*time.Second)
		b.busy(true)
		if err := c.Copy("second", 10*time.Second); err == nil {
			t.Error("a failed copy was reported as a success")
		}
		b.busy(false)
		time.Sleep(11 * time.Second)
		synctest.Wait()
		b.holds(t, "", "the first secret was never cleared")
	})
}

// On Windows only one app at a time can use the clipboard.
func TestBusyClipboardIsClearedLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("s3cret", 10*time.Second)
		time.Sleep(9 * time.Second)
		b.busy(true)
		time.Sleep(time.Minute)
		if err := c.Flush(); err == nil {
			t.Error("said it was cleared")
		}
		b.holds(t, "s3cret", "while another app has the clipboard")
		b.busy(false)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		b.holds(t, "", "after the other app is done")
	})
}

func TestQuittingWaitsForABusyClipboard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("s3cret", time.Minute)
		b.busy(true)
		time.AfterFunc(time.Second, func() { b.busy(false) })
		if err := c.Flush(); err != nil {
			t.Error(err)
		}
		b.holds(t, "", "secret left behind on quit")
	})
}

func TestZeroMeansNeverClear(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("cleared soon", time.Minute)
		_ = c.Copy("keep", 0)
		time.Sleep(time.Hour)
		synctest.Wait()
		_ = c.Flush()
		b.holds(t, "keep", "cleared although clearing is off")
	})
}

func TestFlushClearsPendingSecretOnQuit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("s3cret", time.Minute)
		_ = c.Flush()
		b.holds(t, "", "secret left behind on quit")
		b.userCopies("user text")
		_ = c.Flush()
		b.holds(t, "user text", "flush wiped unrelated text")
	})
}
