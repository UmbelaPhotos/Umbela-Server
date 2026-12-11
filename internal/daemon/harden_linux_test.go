package daemon

import (
	"syscall"
	"testing"
)

func TestHardenIsNotDumpable(t *testing.T) {
	harden()
	const prGetDumpable = 3
	got, _, _ := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0)
	if got != 0 {
		t.Fatalf("dumpable = %d", got)
	}
}
