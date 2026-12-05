//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"image/png"
	"unsafe"
)

// The .Xboot wordmark, rendered by tools/mklogo (see that file for the design).
//
//go:embed logo_light.png
var logoLightPNG []byte

//go:embed logo_dark.png
var logoDarkPNG []byte

//go:embed icon_master.png
var iconPNG []byte

var pGdipCreateHICONFromBitmap = gdiplus.NewProc("GdipCreateHICONFromBitmap")

// makeAppIcon builds the window icon from the embedded artwork (used when the
// icon resource of the exe cannot be loaded).
func makeAppIcon() uintptr {
	l := loadLogo(iconPNG)
	if l == nil {
		return 0
	}
	var h uintptr
	pGdipCreateHICONFromBitmap.Call(l.bmp, uintptr(unsafe.Pointer(&h)))
	return h
}

var (
	pGdipCreateBitmapFromScan0 = gdiplus.NewProc("GdipCreateBitmapFromScan0")
	pGdipDrawImageRectI        = gdiplus.NewProc("GdipDrawImageRectI")
	pGdipDisposeImage          = gdiplus.NewProc("GdipDisposeImage")
	pGdipSetInterpolationMode  = gdiplus.NewProc("GdipSetInterpolationMode")
)

type logoImg struct {
	pix  []byte // premultiplied BGRA, kept alive for GDI+
	w, h int
	bmp  uintptr
}

func loadLogo(data []byte) *logoImg {
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := im.At(b.Min.X+x, b.Min.Y+y).RGBA() // already premultiplied, 16 bit
			o := (y*w + x) * 4
			pix[o], pix[o+1], pix[o+2], pix[o+3] = byte(bl>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	l := &logoImg{pix: pix, w: w, h: h}
	const pixelFormat32bppPARGB = 0x000E200B
	pGdipCreateBitmapFromScan0.Call(uintptr(w), uintptr(h), uintptr(w*4), pixelFormat32bppPARGB, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&l.bmp)))
	if l.bmp == 0 {
		return nil
	}
	return l
}

var logoCache [2]*logoImg
var logoTried [2]bool

// drawLogo draws the wordmark with its top-left at (x,y), height h. It
// returns false when it could not (the caller then draws plain text).
func (c *canvas) drawLogo(dark bool, x, y, h int) bool {
	if c.gfx == 0 {
		return false
	}
	i := 0
	data := logoLightPNG
	if dark {
		i, data = 1, logoDarkPNG
	}
	if !logoTried[i] {
		logoTried[i] = true
		logoCache[i] = loadLogo(data)
	}
	l := logoCache[i]
	if l == nil {
		return false
	}
	w := l.w * h / l.h
	pGdipSetInterpolationMode.Call(c.gfx, 7) // high quality bicubic
	pGdipDrawImageRectI.Call(c.gfx, l.bmp, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	return true
}
