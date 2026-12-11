//go:build !linux && !windows

package daemon

import "syscall"

// harden only turns off core dumps here.
func harden() {
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
}
