// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package library

import (
	"runtime"
	"syscall"
)

// lowerPriority gives the calling goroutine a thread of its own at the lowest priority, so a scan
// never takes the CPU from the Q2's player or the page. The thread ends with the goroutine.
func lowerPriority() {
	runtime.LockOSThread()
	syscall.Setpriority(syscall.PRIO_PROCESS, syscall.Gettid(), 19)
}
