// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

//go:build !unix

package mdns

import "net"

func setSockopts(*net.UDPConn) {}
