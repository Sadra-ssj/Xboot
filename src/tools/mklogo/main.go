// mklogo renders the .Xboot wordmark (black dot, pink X, and a "boot" whose
// b-bowl and two o's are interlocked gold / silver / bronze rings) to PNGs.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

type v3 struct{ x, y, z float64 }

func norm(a v3) v3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	return v3{a.x / l, a.y / l, a.z / l}
}

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

var (
	light = norm(v3{-0.5, -0.7, 0.55})
	half  = norm(v3{light.x, light.y, light.z + 1})
)

// shade returns an RGB colour for a tube-like surface with 2D normal (nx,ny).
func shade(base [3]float64, nx, ny float64) [3]float64 {
	nz := math.Sqrt(math.Max(0, 1-nx*nx-ny*ny))
	diff := math.Max(0, nx*light.x+ny*light.y+nz*light.z)
	spec := math.Pow(math.Max(0, nx*half.x+ny*half.y+nz*half.z), 36)
	band := 0.10 * math.Cos(3.6*ny+0.8) // soft metallic reflection band
	k := 0.42 + 0.78*diff + band
	var o [3]float64
	for i := 0; i < 3; i++ {
		o[i] = clamp(base[i]*k+spec*0.65*255, 0, 255)
	}
	return o
}

type hit struct {
	d      float64 // signed distance in px (negative inside)
	nx, ny float64
}

func capsule(px, py, ax, ay, bx, by, hw float64) hit {
	dx, dy := bx-ax, by-ay
	t := clamp(((px-ax)*dx+(py-ay)*dy)/(dx*dx+dy*dy), 0, 1)
	cx, cy := ax+t*dx, ay+t*dy
	ox, oy := px-cx, py-cy
	l := math.Hypot(ox, oy)
	h := hit{d: l - hw}
	if l > 1e-9 {
		h.nx, h.ny = ox/hw, oy/hw
		if m := math.Hypot(h.nx, h.ny); m > 1 {
			h.nx, h.ny = h.nx/m, h.ny/m
		}
	}
	return h
}

func ring(px, py, cx, cy, ro, ri float64) hit {
	ox, oy := px-cx, py-cy
	l := math.Hypot(ox, oy)
	mid, hw := (ro+ri)/2, (ro-ri)/2
	h := hit{d: math.Abs(l-mid) - hw}
	if l > 1e-9 {
		u := clamp((l-mid)/hw, -1, 1)
		h.nx, h.ny = ox/l*u, oy/l*u
	}
	return h
}

func cov(d, aa float64) float64 { return clamp(0.5-d/aa, 0, 1) }

type layer struct {
	a   float64
	rgb [3]float64
}

func over(dst *[4]float64, l layer) { // premultiplied accumulate
	for i := 0; i < 3; i++ {
		dst[i] = l.rgb[i]*l.a + dst[i]*(1-l.a)
	}
	dst[3] = l.a + dst[3]*(1-l.a)
}

func render(path string, dotRGB [3]float64, outH int) {
	const uh = 168.0 // logical height of the artwork
	k := float64(outH) / uh
	const uw = 408.0
	W, H := int(uw*k), outH
	img := image.NewNRGBA(image.Rect(0, 0, W, H))

	gold := [3]float64{236, 166, 10}
	silver := [3]float64{196, 204, 218}
	bronze := [3]float64{190, 96, 26}
	pink := [3]float64{236, 0, 118}

	const baseY = 156.0
	const R, Wd = 48.0, 18.0
	cyR := baseY - R
	rcx := [3]float64{190, 244, 298}
	rcol := [3][3]float64{gold, silver, bronze}
	stemX := 150.0
	tX := 372.0

	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			ux, uy := (float64(x)+0.5)/k, (float64(y)+0.5)/k
			aa := 1.0 / k * 1.0
			_ = aa
			px := func(d float64) float64 { return d * k } // unit->px
			var acc [4]float64

			// dot
			{
				ox, oy := ux-20, uy-(baseY-9)
				l := math.Hypot(ox, oy)
				a := cov(px(l-10), 1.2)
				if a > 0 {
					over(&acc, layer{a, shade(dotRGB, ox/10, oy/10)})
				}
			}
			// X (two crossing strokes)
			for _, s := range [][4]float64{{44, 20, 126, baseY - 4}, {126, 20, 44, baseY - 4}} {
				h := capsule(ux, uy, s[0], s[1], s[2], s[3], 10)
				if a := cov(px(h.d), 1.2); a > 0 {
					over(&acc, layer{a, shade(pink, h.nx, h.ny)})
				}
			}
			// rings, interlocked like the Olympic rings
			var hs [3]hit
			var as [3]float64
			for i := 0; i < 3; i++ {
				hs[i] = ring(ux, uy, rcx[i], cyR, R, R-Wd)
				as[i] = cov(px(hs[i].d), 1.2)
			}
			order := []int{0, 1, 2} // lower half: right ring on top
			if uy < cyR {
				order = []int{2, 1, 0} // upper half: left ring on top
			}
			var racc [4]float64
			for oi, i := range order {
				if as[i] <= 0 {
					continue
				}
				c := shade(rcol[i], hs[i].nx, hs[i].ny)
				// contact shadow cast by the ring drawn later (above this one)
				for _, j := range order[oi+1:] {
					if hs[j].d > 0 {
						s := clamp(1-px(hs[j].d)/6.5, 0, 1)
						f := 1 - 0.55*s*s
						c[0], c[1], c[2] = c[0]*f, c[1]*f, c[2]*f
					}
				}
				over(&racc, layer{as[i], c})
			}
			if racc[3] > 0 {
				for i := 0; i < 3; i++ {
					acc[i] = racc[i] + acc[i]*(1-racc[3])
				}
				acc[3] = racc[3] + acc[3]*(1-racc[3])
			}
			// b stem, t stem and crossbar (gold)
			for _, s := range [][5]float64{
				{stemX, 22, stemX, baseY - 9, 9},
				{tX, 58, tX, baseY - 9, 9},
				{tX - 24, 84, tX + 24, 84, 8},
			} {
				h := capsule(ux, uy, s[0], s[1], s[2], s[3], s[4])
				if a := cov(px(h.d), 1.2); a > 0 {
					over(&acc, layer{a, shade(gold, h.nx, h.ny)})
				}
			}

			if acc[3] <= 0 {
				continue
			}
			a := acc[3]
			img.SetNRGBA(x, y, color.NRGBA{uint8(clamp(acc[0]/a, 0, 255) + 0.5), uint8(clamp(acc[1]/a, 0, 255) + 0.5), uint8(clamp(acc[2]/a, 0, 255) + 0.5), uint8(a*255 + 0.5)})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func main() {
	dir := flag.String("o", ".", "output dir")
	h := flag.Int("h", 252, "pixel height")
	flag.Parse()
	render(*dir+"/logo_light.png", [3]float64{26, 26, 30}, *h)
	render(*dir+"/logo_dark.png", [3]float64{238, 238, 244}, *h)
}
