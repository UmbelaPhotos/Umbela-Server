package daemon

import "syscall"

const prSetDumpable = 4

// harden keeps the memory of the server out of core dumps and away from
// ptrace by other processes. It is best effort.
func harden() {
	_ = syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
	_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0)
}
