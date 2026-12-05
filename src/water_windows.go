//go:build windows

package main

import (
	"math"
	"unsafe"
)

var pGdipAddPathLineI2 = gdiplus.NewProc("GdipAddPathLineI")

// gdiPainter lets the platform independent water drawing use the canvas.
type gdiPainter struct{ c *canvas }

func ri(f float64) uintptr { return uintptr(int32(math.Round(f))) }

func (g gdiPainter) poly(p []fpt, col uint32, a uint8) {
	if len(p) < 3 || g.c.gfx == 0 {
		return
	}
	var path uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	for i := 0; i+1 < len(p); i++ {
		pGdipAddPathLineI2.Call(path, ri(p[i].x), ri(p[i].y), ri(p[i+1].x), ri(p[i+1].y))
	}
	pGdipClosePathFigure.Call(path)
	g.c.fillPath(path, col, a)
	pGdipDeletePath.Call(path)
}

func (g gdiPainter) disc(x, y, r float64, col uint32, a uint8) {
	w := int(math.Round(2 * r))
	if w < 1 {
		w = 1
	}
	g.c.ellipse(int(math.Round(x-r)), int(math.Round(y-r)), w, w, col, a)
}

// drawWater draws the wavy track and fill of the progress bar.
func (g *guiApp) drawWater(c *canvas, l *layout, fw int, paused bool) {
	if c.gfx == 0 {
		return
	}
	p := g.pal
	col := p.accent
	if paused {
		col = p.amber
	}
	fzwater(gdiPainter{c}, waterIn{
		sc: float64(g.S(1000)) / 1000, barX: float64(l.bar.x), barR: float64(l.bar.x + l.bar.w),
		barY: float64(l.bar.y), barH: float64(l.bar.h), fill: float64(fw),
		clock: g.waterT, track: p.track, water: col,
	})
}
