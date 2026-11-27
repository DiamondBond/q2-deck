// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Diamond Bond

package screen

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// The framebuffer, as q2-pod's patch/remote.c reads it (docs/boot.md, Framebuffer): 320 × 375
// portrait, 32 bpp with B, G, R, A bytes, two pages (AWTK draws one and pans to it), the one shown
// starting at row yoffset, line_length bytes a row; the upright 375 × 320 view is stored turned 90°
// clockwise, so upright (x, y) is panel row x, column 319 − y. It is root:video 660, and a card app
// runs in the video group: opened read only, mapped whole (smem_len).

const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602
)

type framebuffer struct {
	f      *os.File
	mem    []byte
	stride int
	rgb    [3]uint // the red, green and blue fields' bit offsets in a pixel
}

// varInfo is fb_var_screeninfo's first words: xres, yres, xres_virtual, yres_virtual, xoffset,
// yoffset, bits_per_pixel, grayscale, then red, green and blue as (offset, length, msb_right).
type varInfo [40]uint32

func (fb *framebuffer) vinfo() (varInfo, error) {
	var v varInfo
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fb.f.Fd(), fbioGetVScreenInfo, uintptr(unsafe.Pointer(&v))); e != 0 {
		return v, e
	}
	return v, nil
}

// OpenFB opens the framebuffer at path, read only.
func OpenFB(path string) (Source, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fb := &framebuffer{f: f}
	v, err := fb.vinfo()
	if err != nil {
		f.Close()
		return nil, err
	}
	// fb_fix_screeninfo: id[16], smem_start (a pointer's size), smem_len, type, type_aux, visual,
	// three u16 steps and padding, then line_length.
	var fix [80]byte
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fbioGetFScreenInfo, uintptr(unsafe.Pointer(&fix[0]))); e != 0 {
		f.Close()
		return nil, e
	}
	at := 16 + int(unsafe.Sizeof(uintptr(0)))
	length := int(*(*uint32)(unsafe.Pointer(&fix[at])))
	fb.stride = int(*(*uint32)(unsafe.Pointer(&fix[at+24])))
	if v[0] != H || v[1] != W || v[6] != 32 || fb.stride < H*4 || length < int(v[3])*fb.stride {
		f.Close()
		return nil, fmt.Errorf("screen: a %d×%d %d bpp framebuffer, not the Q2's", v[0], v[1], v[6])
	}
	fb.rgb = [3]uint{uint(v[8]), uint(v[11]), uint(v[14])}
	if fb.rgb[0] > 24 || fb.rgb[1] > 24 || fb.rgb[2] > 24 || fb.rgb[0] == fb.rgb[1] {
		fb.rgb = [3]uint{16, 8, 0} // B, G, R, A in memory, as the Q2's is
	}
	if fb.mem, err = syscall.Mmap(int(f.Fd()), 0, length, syscall.PROT_READ, syscall.MAP_SHARED); err != nil {
		f.Close()
		return nil, err
	}
	return fb, nil
}

var errPage = errors.New("screen: the page shown is outside the framebuffer")

// Grab copies the page shown, upright. AWTK draws the other page and pans to it, so the page is
// the one at yoffset both before and after the copy, else copied again (twice at most: a frame
// caught in a flip is at worst a frame late).
func (fb *framebuffer) Grab(dst []uint16) error {
	v, err := fb.vinfo()
	if err != nil {
		return err
	}
	for try := 0; ; try++ {
		y := v[5]
		if err := fb.copyPage(dst, int(y)); err != nil {
			return err
		}
		if v, err = fb.vinfo(); err != nil || v[5] == y || try == 2 {
			return err
		}
	}
}

// copyPage converts the page starting at row yoffset: panel row fy is the upright view's column
// x = fy, panel column fx its row y = 319 − fx.
func (fb *framebuffer) copyPage(dst []uint16, yoffset int) error {
	base := yoffset * fb.stride
	if base+W*fb.stride > len(fb.mem) {
		return errPage
	}
	rs, gs, bs := fb.rgb[0], fb.rgb[1], fb.rgb[2]
	for fy := 0; fy < W; fy++ { // the panel's rows, read in order
		row := fb.mem[base+fy*fb.stride : base+fy*fb.stride+H*4]
		for fx := 0; fx < H; fx++ {
			p := uint32(row[fx*4]) | uint32(row[fx*4+1])<<8 | uint32(row[fx*4+2])<<16 | uint32(row[fx*4+3])<<24
			dst[(H-1-fx)*W+fy] = RGB565(uint8(p>>rs), uint8(p>>gs), uint8(p>>bs))
		}
	}
	return nil
}

func (fb *framebuffer) Close() error {
	syscall.Munmap(fb.mem)
	return fb.f.Close()
}
