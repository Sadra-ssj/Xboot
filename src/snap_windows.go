//go:build windows

package main

import (
	"math"
	"time"
	"unsafe"
)

// Dock on drop: when the window is let go near an edge or a corner of the work area it glides there
// (nothing interferes while it is being dragged, so moving stays free and smooth).

type winRect struct{ l, t, r, b int32 }

type monitorInfo struct {
	size    uint32
	monitor winRect
	work    winRect
	flags   uint32
}

type snapAnim struct {
	on     bool
	t0     time.Time
	fx, fy float64 // start
	tx, ty float64 // target
}

// work area of the monitor the window is on, and the invisible frame around the window (Windows 10/11 shadow border).
func (g *guiApp) workAndInset(hwnd uintptr) (work winRect, il, it, ir, ib int32, ok bool) {
	mon, _, _ := pMonitorFromWindow.Call(hwnd, 2)
	if mon == 0 {
		return
	}
	mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return
	}
	var wr, fr winRect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	fr = wr
	pDwmGetWindowAttribute.Call(hwnd, 9, uintptr(unsafe.Pointer(&fr)), unsafe.Sizeof(fr)) // DWMWA_EXTENDED_FRAME_BOUNDS
	return mi.work, fr.l - wr.l, fr.t - wr.t, wr.r - fr.r, wr.b - fr.b, true
}

// snapGlide runs after the drag: near an edge or a corner the window glides there.
func (g *guiApp) snapGlide(hwnd uintptr) {
	work, il, it, ir, ib, ok := g.workAndInset(hwnd)
	if !ok {
		return
	}
	var wr winRect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	reach := int32(g.S(110))
	tx, ty := wr.l, wr.t
	vl, vt, vr, vb := wr.l+il, wr.t+it, wr.r-ir, wr.b-ib // the visible frame
	dl, dr := vl-work.l, work.r-vr
	dt, db := vt-work.t, work.b-vb
	// nearest edge on each axis, if it is close enough (also when the window is slightly past it)
	if dl <= dr && dl <= reach && dl > -reach {
		tx = work.l - il
	} else if dr < dl && dr <= reach && dr > -reach {
		tx = work.r + ir - (wr.r - wr.l)
	}
	if dt <= db && dt <= reach && dt > -reach {
		ty = work.t - it
	} else if db < dt && db <= reach && db > -reach {
		ty = work.b + ib - (wr.b - wr.t)
	}
	if tx == wr.l && ty == wr.t {
		return
	}
	g.glide = snapAnim{on: true, t0: time.Now(), fx: float64(wr.l), fy: float64(wr.t), tx: float64(tx), ty: float64(ty)}
	pSetTimer.Call(hwnd, 4, 10, 0)
}

// snapStep moves the window one frame: a soft ease-out with a tiny overshoot, so it "snaps" in.
func (g *guiApp) snapStep(hwnd uintptr) {
	if !g.glide.on {
		pKillTimer.Call(hwnd, 4)
		return
	}
	u := float64(time.Since(g.glide.t0)) / float64(340*time.Millisecond)
	if u >= 1 {
		u = 1
	}
	const c1 = 1.1
	const c3 = c1 + 1
	e := 1 + c3*math.Pow(u-1, 3) + c1*math.Pow(u-1, 2)
	x := g.glide.fx + (g.glide.tx-g.glide.fx)*e
	y := g.glide.fy + (g.glide.ty-g.glide.fy)*e
	pSetWindowPos.Call(hwnd, 0, uintptr(int32(math.Round(x))), uintptr(int32(math.Round(y))), 0, 0, 0x0001|0x0004|0x0010) // NOSIZE|NOZORDER|NOACTIVATE
	if u >= 1 {
		g.glide.on = false
		pKillTimer.Call(hwnd, 4)
	}
}
