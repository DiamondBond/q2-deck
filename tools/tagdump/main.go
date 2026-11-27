// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

// tagdump prints what internal/tags reads from each file named, for checking it against real songs.
package main

import (
	"fmt"
	"os"

	"github.com/DiamondBond/q2-deck/internal/tags"
)

func main() {
	for _, p := range os.Args[1:] {
		i, err := tags.Read(p)
		if err != nil {
			fmt.Printf("%s: %v\n", p, err)
			continue
		}
		fmt.Printf("%s: %+v\n", p, i)
	}
}
