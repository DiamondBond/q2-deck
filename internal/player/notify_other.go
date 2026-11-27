// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

//go:build !linux

package player

import "errors"

// notifier is inotify's, which only Linux has: elsewhere the files are polled.
type notifier struct{}

func newNotifier(string) (*notifier, error) { return nil, errors.New("no inotify") }

func (*notifier) run(map[string]bool, chan<- struct{}) {}
func (*notifier) close()                               {}
