// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package sim

import (
	"strconv"
	"strings"
	"time"
)

// The simulator's screen and its input (docs/firmware.md, The Q2's screen and keys): Home's rows,
// a list of the library's albums, and Now Playing, driven by the key, wheel, touch and wake
// commands. Like the Q2's, the screen goes dark when left alone, and the first input only lights it.

const (
	pageHome = iota
	pageList
	pageNow
)

const screenTimeout = 2 * time.Minute

type ui struct {
	page             int
	back             []int // the pages under this one
	homeSel          int
	listSel, listTop int
	dark             bool
	used             time.Time // the last input
	downX, downY     int       // where the finger went down
	downTop          int       // the list's top then
	touching         bool
	eat              bool // the input lit the screen: its touch or key does nothing more
}

// screenOn is whether the screen is lit at now, darkening it after screenTimeout without input.
func (s *Sim) screenOn(now time.Time) bool {
	if s.ui.used.IsZero() {
		s.ui.used = now
	}
	if !s.ui.dark && now.Sub(s.ui.used) > screenTimeout {
		s.ui.dark = true
	}
	return !s.ui.dark
}

// input runs a key, wheel, touch or wake command. The caller holds the lock.
func (s *Sim) input(op, arg string) error {
	now := time.Now()
	f := strings.Fields(arg)
	lit := s.screenOn(now)
	s.ui.used = now
	if op == "wake" {
		s.ui.dark = false
		return nil
	}
	if !lit { // the first input only wakes the screen
		s.ui.dark = false
		s.ui.eat = op == "touch" || op == "key" && len(f) > 1 && f[1] == "down"
		return s.checkInput(op, f)
	}
	switch op {
	case "key":
		if len(f) < 1 || len(f) > 2 || len(f) == 2 && f[1] != "down" && f[1] != "up" {
			return errBadValue
		}
		if !validKey(f[0]) {
			return errBadValue
		}
		if len(f) == 2 && f[1] == "down" {
			return nil // a key acts at its release, as the Q2's lists do
		}
		if s.ui.eat {
			s.ui.eat = false
			return nil
		}
		s.press(f[0])
	case "wheel":
		if len(f) != 1 {
			return errBadValue
		}
		n, err := strconv.Atoi(f[0])
		if err != nil || n == 0 || n < -50 || n > 50 {
			return errBadValue
		}
		s.turn(n)
	case "touch":
		x, y, err := touchArgs(f)
		if err != nil {
			return err
		}
		s.touch(f[0], x, y)
	default:
		return errUnknown
	}
	return nil
}

// checkInput refuses a malformed command that only woke the screen, as the firmware would refuse it.
func (s *Sim) checkInput(op string, f []string) error {
	switch op {
	case "key":
		if len(f) < 1 || !validKey(f[0]) {
			return errBadValue
		}
	case "touch":
		_, _, err := touchArgs(f)
		return err
	}
	return nil
}

func validKey(name string) bool {
	switch name {
	case "centre", "return", "play", "next", "prev":
		return true
	}
	return false
}

func touchArgs(f []string) (int, int, error) {
	if len(f) != 3 || f[0] != "d" && f[0] != "m" && f[0] != "u" {
		return 0, 0, errBadValue
	}
	x, err1 := strconv.Atoi(f[1])
	y, err2 := strconv.Atoi(f[2])
	if err1 != nil || err2 != nil || x < 0 || x >= 375 || y < 0 || y >= 320 {
		return 0, 0, errBadValue
	}
	return x, y, nil
}

func (s *Sim) open(page int) {
	s.ui.back = append(s.ui.back, s.ui.page)
	s.ui.page = page
}

func (s *Sim) goBack() {
	if n := len(s.ui.back); n > 0 {
		s.ui.page, s.ui.back = s.ui.back[n-1], s.ui.back[:n-1]
	}
}

func (s *Sim) press(key string) {
	switch key {
	case "play":
		s.run("toggle")
	case "next", "prev":
		s.run(key)
	case "return":
		s.goBack()
	case "centre":
		s.choose()
	}
}

// choose opens the selected row: Now Playing, or a list of the albums; an album plays.
func (s *Sim) choose() {
	switch s.ui.page {
	case pageHome:
		if s.ui.homeSel == 0 {
			s.open(pageNow)
		} else {
			s.ui.listSel, s.ui.listTop = 0, 0
			s.open(pageList)
		}
	case pageList:
		albums := s.lib.Albums()
		if s.ui.listSel < len(albums) {
			s.setQueue(albums[s.ui.listSel], 0)
			s.startAt(s.at, 0, true)
			s.open(pageNow)
		}
	}
}

// turn moves the selection n rows, or on Now Playing the volume.
func (s *Sim) turn(n int) {
	switch s.ui.page {
	case pageHome:
		s.ui.homeSel = min(max(s.ui.homeSel+n, 0), homeRow-1)
	case pageList:
		s.ui.listSel = min(max(s.ui.listSel+n, 0), max(len(s.lib.Albums())-1, 0))
		s.scrollTo(s.ui.listSel)
	case pageNow:
		s.volume = min(max(s.volume+n, 0), 100)
	}
}

func (s *Sim) scrollTo(i int) {
	if i < s.ui.listTop {
		s.ui.listTop = i
	}
	if i >= s.ui.listTop+visibleRows {
		s.ui.listTop = i - visibleRows + 1
	}
}

// touch follows a finger: a tap (lifted near where it went down) presses what is under it, and a
// drag on the list scrolls it.
func (s *Sim) touch(phase string, x, y int) {
	switch phase {
	case "d":
		s.ui.downX, s.ui.downY, s.ui.downTop, s.ui.touching = x, y, s.ui.listTop, true
		return
	case "m":
		if s.ui.touching && s.ui.page == pageList {
			top := s.ui.downTop - (y-s.ui.downY)/rowH
			s.ui.listTop = min(max(top, 0), max(len(s.lib.Albums())-visibleRows, 0))
		}
		return
	}
	if !s.ui.touching {
		return
	}
	s.ui.touching = false
	if s.ui.eat {
		s.ui.eat = false
		return
	}
	if abs(x-s.ui.downX) > 12 || abs(y-s.ui.downY) > 12 {
		return
	}
	s.tap(x, y)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *Sim) tap(x, y int) {
	if y < barTop {
		s.goBack()
		return
	}
	row := (y - barTop) / rowH
	switch s.ui.page {
	case pageHome:
		if x < paneW && row < homeRow {
			s.ui.homeSel = row
			s.choose()
		}
	case pageList:
		if n := s.ui.listTop + row; n < len(s.lib.Albums()) {
			s.ui.listSel = n
			s.choose()
		}
	case pageNow:
		if cur, ok := s.song(); ok && y >= timeY0 && y < timeY1 && x >= barX0 && x < barX1 {
			s.run("seek " + strconv.Itoa(lengthOf(cur)*(x-barX0)/(barX1-barX0)))
		} else if y < timeY0 {
			s.run("toggle")
		}
	}
}
