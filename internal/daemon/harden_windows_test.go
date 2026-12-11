package daemon

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestHardenDeniesMemoryAccess(t *testing.T) {
	harden()

	h, err := windows.OpenProcess(windows.PROCESS_VM_READ, false, uint32(os.Getpid()))
	if err == nil {
		windows.CloseHandle(h)
		t.Fatal("another handle could read the memory of the process")
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("got %v, want access denied", err)
	}

	h, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(os.Getpid()))
	if err != nil {
		t.Fatalf("the user should still see the process: %v", err)
	}
	windows.CloseHandle(h)
}
