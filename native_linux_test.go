//go:build !server

package main

import (
	"syscall"
	"testing"
)

func TestCrashesLeaveNoMemoryBehind(t *testing.T) {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &limit); err != nil || limit.Max != 0 {
		t.Errorf("the system may write %v bytes of the app's memory to the disk (%v)", limit.Max, err)
	}
}
