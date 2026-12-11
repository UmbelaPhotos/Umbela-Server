//go:build !windows

package daemon

import (
	"syscall"
	"testing"
)

func TestHardenTurnsOffCoreDumps(t *testing.T) {
	harden()
	var l syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &l); err != nil {
		t.Fatal(err)
	}
	if l.Cur != 0 || l.Max != 0 {
		t.Fatalf("core limit = %+v", l)
	}
}
