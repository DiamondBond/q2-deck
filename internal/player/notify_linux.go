// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package player

import (
	"encoding/binary"
	"os"
	"syscall"
)

// notifier tells, through inotify on a folder, when one of a few names in it is written, renamed in
// or removed, so the files are read when they change rather than on a timer.
type notifier struct {
	f *os.File
}

const watchMask = syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_TO | syscall.IN_DELETE | syscall.IN_CREATE |
	syscall.IN_MOVED_FROM

func newNotifier(dir string) (*notifier, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	if _, err := syscall.InotifyAddWatch(fd, dir, watchMask); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	// Non-blocking, so the runtime's poller waits on it and Close ends a Read under way.
	return &notifier{f: os.NewFile(uintptr(fd), "inotify")}, nil
}

// run sends on changed each time one of names changes (dropping a send when one is already waiting)
// until the notifier is closed.
func (n *notifier) run(names map[string]bool, changed chan<- struct{}) {
	buf := make([]byte, 4096)
	for {
		m, err := n.f.Read(buf)
		if err != nil {
			return
		}
		hit := false
		for at := 0; at+syscall.SizeofInotifyEvent <= m; {
			l := int(binary.NativeEndian.Uint32(buf[at+12 : at+16]))
			name := buf[at+syscall.SizeofInotifyEvent : min(at+syscall.SizeofInotifyEvent+l, m)]
			for i, c := range name {
				if c == 0 {
					name = name[:i]
					break
				}
			}
			hit = hit || names[string(name)]
			at += syscall.SizeofInotifyEvent + l
		}
		if hit {
			select {
			case changed <- struct{}{}:
			default:
			}
		}
	}
}

func (n *notifier) close() { n.f.Close() }
