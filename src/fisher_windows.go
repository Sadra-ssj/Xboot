//go:build windows

package main

import (
	_ "embed"
	"math"
)

// The progress wanderer: a sprite sheet rendered by tools/mkfisher. A short
// bearded fellow walks onto the edge of a huge ice wall, relieves himself on
// the world below and walks away at 100%. The sheet holds the walk-in, one
// standing loop and the outro; the stream is drawn live from his belt to the
// front of the bar's fill.
//
//go:embed fisher_sheet.png
var fisherPNG []byte

const (
	fsIntroDur = fsIntro / 12.0 // seconds
	fsReelDur  = 1.5
	fsLoopsPer = 4 // standing loops (6 s) between two head scratches
	fsScratchD = fsScratch / 12.0
)

var (
	fisherImg               *logoImg
	fisherTried             bool
	pGdipDrawImageRectRectI = gdiplus.NewProc("GdipDrawImageRectRectI")
)

func (g *guiApp) fsOutroLen() float64 { return float64(fsOutroT[len(fsOutroT)-1]) + 0.45 }

// outroActive: the job is done but the fisherman is still taking his catch home.
func (g *guiApp) outroActive() bool {
	return g.outroOn && g.phase() == "done" && g.fishT-g.outroT0 < g.fsOutroLen()
}

func drawSheet(c *canvas, im *logoImg, x, y, w, h, sx, sy, sw, sh int) {
	pGdipSetInterpolationMode.Call(c.gfx, 7)
	const unitPixel = 2
	pGdipDrawImageRectRectI.Call(c.gfx, im.bmp,
		uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(w)), uintptr(int32(h)),
		uintptr(int32(sx)), uintptr(int32(sy)), uintptr(int32(sw)), uintptr(int32(sh)),
		unitPixel, 0, 0, 0)
}

// stroke draws a thin line as a quad.
func (g gdiPainter) stroke(x1, y1, x2, y2, w float64, col uint32, a uint8) {
	dx, dy := x2-x1, y2-y1
	n := math.Hypot(dx, dy)
	if n < 0.5 {
		return
	}
	nx, ny := -dy/n*w/2, dx/n*w/2
	g.poly([]fpt{{x1 + nx, y1 + ny}, {x2 + nx, y2 + ny}, {x2 - nx, y2 - ny}, {x1 - nx, y1 - ny}}, col, a)
}

// sagLine draws the line from a to b with a gentle slack curve.
func (g gdiPainter) sagLine(ax, ay, bx, by, sag, w float64, col uint32, a uint8) {
	const n = 10
	px, py := ax, ay
	for i := 1; i <= n; i++ {
		t := float64(i) / n
		x := ax + (bx-ax)*t
		y := ay + (by-ay)*t + sag*4*t*(1-t)
		g.stroke(px, py, x, y, w, col, a)
		px, py = x, y
	}
}

// drawFisher draws the scene. fw is the filled width of the bar, pct 0..100.
func (g *guiApp) drawFisher(c *canvas, l *layout, fw int, pct float64) {
	if c.gfx == 0 {
		return
	}
	if !fisherTried {
		fisherTried = true
		fisherImg = loadLogo(fisherPNG)
	}
	if fisherImg == nil {
		return
	}
	k := float64(g.S(1000)) / 1000 * 0.62
	barR := float64(l.bar.x + l.bar.w)
	fx := barR - fsDockX*k
	water := float64(l.bar.y + g.S(2))
	fy := water - fsDockY*k
	ft := g.fishT

	idx, outro := 0, false
	switch {
	case g.outroOn && ft >= g.outroT0:
		to := ft - g.outroT0
		o := 0
		for o+1 < len(fsOutroT) && float64(fsOutroT[o+1]) <= to {
			o++
		}
		idx, outro = fsIntro+fsReel+o, true
	case ft < fsIntroDur:
		idx = int(ft * 12)
		if idx >= fsIntro {
			idx = fsIntro - 1
		}
	default:
		per := fsLoopsPer*fsReelDur + fsScratchD // standing loops, then one scratch (head, belly, head, ...)
		pos := math.Mod(ft-fsIntroDur, per*fsScratchSeq)
		seq := int(pos / per)
		pos -= float64(seq) * per
		if fsScratch > 0 && pos >= fsLoopsPer*fsReelDur {
			sk := int((pos - fsLoopsPer*fsReelDur) * 12)
			if sk >= fsScratch {
				sk = fsScratch - 1
			}
			idx = fsIntro + fsReel + fsOutro + seq*fsScratch + sk
		} else {
			idx = fsIntro + int(math.Mod(pos, fsReelDur)/fsReelDur*fsReel)%fsReel
		}
	}
	sx, sy := (idx%fsCols)*(fsFW+fsPad), (idx/fsCols)*(fsFH+fsPad)
	drawSheet(c, fisherImg, int(math.Round(fx)), int(math.Round(fy)), int(math.Round(fsFW*k)), int(math.Round(fsFH*k)), sx, sy, fsFW, fsFH)

	if fsLM[idx] != 1 || fsLU[idx] <= 0 {
		return
	}
	u := float64(fsLU[idx])
	srcX, srcY := fx+float64(fsTip[idx][0])*k, fy+float64(fsTip[idx][1])*k
	endX, endY := float64(l.bar.x+fw), float64(l.bar.y)+float64(g.S(1))
	if endX > barR {
		endX = barR
	}
	// quadratic arc: leaves the belt sideways and upwards, falls onto the bar
	dx := endX - srcX
	rise := 16*k + 0.07*math.Abs(dx)
	cx, cy := srcX+dx*0.42, srcY-2*rise
	pt := func(t float64) (float64, float64) {
		m := 1 - t
		return m*m*srcX + 2*m*t*cx + t*t*endX, m*m*srcY + 2*m*t*cy + t*t*endY
	}
	t0, t1 := 0.0, 1.0
	if outro {
		t0 = 1 - u
	} else {
		t1 = u
	}
	p := gdiPainter{c}
	const n = 36
	w := math.Max(1.7, 2.7*k*(0.55+0.45*u))
	px, py := pt(t0)
	for i := 1; i <= n; i++ {
		t := t0 + (t1-t0)*float64(i)/n
		x, y := pt(t)
		p.stroke(px, py, x, y, w, 0xF2D13C, 235)
		if (i+int(ft*16))%4 < 2 {
			p.stroke(px, py, x, y, w*0.45, 0xFFF4A8, 220)
		}
		px, py = x, y
	}
	if t1 < 0.999 || t0 > 0.001 && outro && u < 0.15 {
		return
	}
	// splash where the stream hits the bar: a ripple and a few droplets
	rp := math.Mod(ft*2.2, 1)
	rw := int(math.Round((10 + 26*rp) * k))
	c.ellipse(int(math.Round(endX))-rw/2, int(math.Round(endY))-g.S(1), rw, int(math.Max(2, float64(rw)/5)), 0xFFFFFF, uint8(150*(1-rp)))
	for i := 0; i < 4; i++ {
		ph := math.Mod(ft*3.1+float64(i)*0.27, 1)
		dxp := (float64(i) - 1.5) * 5 * k * (0.4 + ph)
		dyp := -math.Sin(ph*math.Pi) * 11 * k
		r := math.Max(1, 1.5*k)
		c.ellipse(int(math.Round(endX+dxp-r)), int(math.Round(endY+dyp-r)), int(2*r), int(2*r), 0xF2D13C, uint8(220*(1-ph)))
	}
}
