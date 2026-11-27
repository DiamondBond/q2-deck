// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

//go:build !linux

package screen

import "errors"

// OpenFB has no framebuffer to open off Linux.
func OpenFB(string) (Source, error) { return nil, errors.New("screen: no framebuffer here") }
