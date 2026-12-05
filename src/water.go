package main

import "math"

// Water: the progress bar is drawn as a small, moving wave. It only talks to a
// painter, so it is platform independent and can be previewed with a software
// rasteriser.

type fpt struct{ x, y float64 }

type painter interface {
	poly(p []fpt, col uint32, a uint8)
	disc(x, y, r float64, col uint32, a uint8)
}

type waterIn struct {
	sc               float64 // pixels per logical unit
	barX, barR, barY float64 // bar left, right, top (px)
	barH             float64
	fill             float64 // filled width in px
	clock            float64 // seconds; stands still while paused
	track, water     uint32
}

func fzline(p painter, a, b fpt, w float64, col uint32, al uint8) {
	dx, dy := b.x-a.x, b.y-a.y
	d := math.Hypot(dx, dy)
	if d < 1e-6 {
		p.disc(a.x, a.y, w/2, col, al)
		return
	}
	nx, ny := -dy/d*w/2, dx/d*w/2
	p.poly([]fpt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}}, col, al)
	if w > 2.2 {
		p.disc(a.x, a.y, w/2, col, al)
		p.disc(b.x, b.y, w/2, col, al)
	}
}

func fzellipse(cx, cy, rx, ry, ang float64, n int, from, to float64) []fpt {
	out := make([]fpt, 0, n+1)
	ca, sa := math.Cos(ang), math.Sin(ang)
	for i := 0; i <= n; i++ {
		t := fzl(from, to, float64(i)/float64(n))
		x, y := math.Cos(t)*rx, math.Sin(t)*ry
		out = append(out, fpt{cx + x*ca - y*sa, cy + x*sa + y*ca})
	}
	return out
}

func fzwavePts(x0, x1, y, amp, lam, ph float64) []fpt {
	var out []fpt
	for x := x0; x < x1+1.5; x += 1.5 {
		xx := math.Min(x, x1)
		out = append(out, fpt{xx, y - amp*math.Sin(xx/lam*2*math.Pi+ph)})
	}
	return out
}

// fzwaterPoly is a bar whose top edge is a small moving wave.
func fzwaterPoly(x0, x1, y, h, amp, lam, ph float64) []fpt {
	r := h / 2
	if x1-x0 < h {
		x1 = x0 + h
	}
	pts := fzwavePts(x0+r, x1-r, y+amp, amp, lam, ph)
	cy := y + h/2
	for _, q := range fzellipse(x1-r, cy, r, r, 0, 8, -math.Pi/2, math.Pi/2) {
		pts = append(pts, q)
	}
	for _, q := range fzellipse(x0+r, cy, r, r, 0, 8, math.Pi/2, 3*math.Pi/2) {
		pts = append(pts, q)
	}
	return pts
}

// fzwater draws the track and the fill of the progress bar as small waves.
func fzwater(p painter, in waterIn) {
	sc := in.sc
	t := in.clock
	h := in.barH
	fill := math.Max(in.fill, h)
	p.poly(fzwaterPoly(in.barX, in.barR, in.barY, h, 1.0*sc, 22*sc, -t*1.2), in.track, 255)
	p.poly(fzwaterPoly(in.barX, in.barX+fill, in.barY, h, 1.5*sc, 21*sc, -t*2.6), in.water, 255)
	x0, x1 := in.barX+h/2, in.barX+fill-h/2
	if x1 > x0 {
		for _, w := range []struct {
			off, amp, lam, ph, wd float64
			al                    uint8
		}{
			{2.6, 1.5, 21, -t*2.6 + 1.0, 1.1, 85}, {6.4, 1.3, 16, -t*1.9 + 0.4, 1.0, 45},
		} {
			pts := fzwavePts(x0, x1, in.barY+w.off*sc+1.9*sc, w.amp*sc, w.lam*sc, w.ph)
			for i := 1; i < len(pts); i++ {
				fzline(p, pts[i-1], pts[i], w.wd*sc, 0xFFFFFF, w.al)
			}
		}
	}
}

func fzl(a, b, t float64) float64 { return a + (b-a)*t }
