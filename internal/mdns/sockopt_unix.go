// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

//go:build unix

package mdns

import (
	"net"
	"syscall"
)

// setSockopts sends with IP TTL 255, as RFC 6762 §11 asks of every mDNS message, and loops the
// group's messages back to this device too (Go's default is not to), so a resolver on the same
// computer as a -sim run finds the name. Best effort: a receiver that doesn't check TTLs still takes
// the message, and Responder takes its own messages for what they are.
func setSockopts(c *net.UDPConn) {
	raw, err := c.SyscallConn()
	if err != nil {
		return
	}
	raw.Control(func(fd uintptr) {
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, 255)
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_TTL, 255)
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, 1)
	})
}
