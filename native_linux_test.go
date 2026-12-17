//go:build !server

package main

import (
	"fmt"
	"os"
	"regexp"
	"syscall"
	"testing"
)

func TestCrashesLeaveNoMemoryBehind(t *testing.T) {
	before, err := os.ReadFile(fmt.Sprintf("/proc/%d/limits", os.Getppid()))
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`Max core file size +0 +0 `).Match(before) {
		t.Skip("the limit was 0 before, and only an administrator can raise it")
	}
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &limit); err != nil || limit != (syscall.Rlimit{Cur: 1, Max: 1}) {
		t.Errorf("the system may keep the app's memory, because the limit is %+v (%v)", limit, err)
	}
}
