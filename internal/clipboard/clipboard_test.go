package clipboard

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type fakeBoard struct {
	mu   sync.Mutex
	text string
	fail bool
}

func (f *fakeBoard) SetText(s string) bool {
	if f.fail {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = s
	return true
}

func (f *fakeBoard) Text() (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.text, true
}

func (f *fakeBoard) holds(t *testing.T, want, msg string) {
	t.Helper()
	if got, _ := f.Text(); got != want {
		t.Errorf("%s: clipboard holds %q, want %q", msg, got, want)
	}
}

func TestClearsAfterTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		if err := c.Copy("s3cret", 30*time.Second); err != nil {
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
		b.SetText("something the user copied later")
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

func TestZeroMeansNeverClear(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		_ = New(b).Copy("keep", 0)
		time.Sleep(time.Hour)
		synctest.Wait()
		b.holds(t, "keep", "cleared although clearing is off")
	})
}

func TestFlushClearsPendingSecretOnQuit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &fakeBoard{}
		c := New(b)
		_ = c.Copy("s3cret", time.Minute)
		c.Flush()
		b.holds(t, "", "secret left behind on quit")
		b.SetText("user text")
		c.Flush()
		b.holds(t, "user text", "flush wiped unrelated text")
	})
}

func TestCopyReportsFailure(t *testing.T) {
	if err := New(&fakeBoard{fail: true}).Copy("x", 0); err == nil {
		t.Error("expected an error")
	}
}
