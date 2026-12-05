// mkicon renders the .Xboot icon and writes it as a Windows resource object
// (icon_windows_amd64.syso) that the Go linker merges into Xboot.exe, plus a
// preview PNG. Run: go run ./tools/mkicon -o icon_windows_amd64.syso -preview preview.png
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
)

type vec struct{ x, y float64 }

func sdRound(p vec, c vec, half, r float64) float64 {
	qx, qy := math.Abs(p.x-c.x)-(half-r), math.Abs(p.y-c.y)-(half-r)
	ox, oy := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

func sdSeg(p, a, b vec) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy))
}

type rgba struct{ r, g, b, a float64 }

func over(dst, src rgba) rgba { // premultiplied-free "over"
	a := src.a + dst.a*(1-src.a)
	if a == 0 {
		return rgba{}
	}
	return rgba{
		(src.r*src.a + dst.r*dst.a*(1-src.a)) / a,
		(src.g*src.a + dst.g*dst.a*(1-src.a)) / a,
		(src.b*src.a + dst.b*dst.a*(1-src.a)) / a, a}
}

func hex(c uint32) rgba {
	return rgba{float64(c>>16&255) / 255, float64(c>>8&255) / 255, float64(c&255) / 255, 1}
}

// shade returns the colour at unit-square position p (0..1).
func shade(p vec) rgba {
	out := rgba{}
	// background: dark rounded square with a faint vertical gradient
	d := sdRound(p, vec{.5, .5}, .47, .22)
	if d > 0 {
		return out
	}
	t := p.y
	bg := rgba{0.115 - 0.05*t, 0.115 - 0.05*t, 0.145 - 0.05*t, 1}
	out = bg
	px := 0.0 // anti-aliasing is done by supersampling, so hard edges here
	_ = px
	pink, gold := hex(0xFF2D95), hex(0xE3AA00)
	w := 0.078 // half stroke width
	a1, a2 := vec{.29, .29}, vec{.71, .71}
	b1, b2 := vec{.71, .29}, vec{.29, .71}
	if sdSeg(p, b1, b2) < w { // gold stroke (underneath)
		out = gold
	}
	if sdSeg(p, a1, a2) < w+0.032 { // dark gap where pink crosses gold
		out = over(out, bg)
	}
	if sdSeg(p, a1, a2) < w { // pink stroke (on top)
		out = pink
	}
	if math.Hypot(p.x-.185, p.y-.815) < 0.05 { // the dot of ".Xboot"
		out = hex(0xFFFFFF)
	}
	return out
}

// master, when set, is the artwork (from tools/mkbrand) that all sizes are scaled from.
var master, masterSmall *image.NRGBA

func fromMaster(n int) *image.NRGBA {
	master := master
	if n <= 48 && masterSmall != nil {
		master = masterSmall // chunkier artwork with a wider gap for small sizes
	}
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	mw := master.Bounds().Dx()
	const ss = 8
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					px := int((float64(x) + (float64(sx)+.5)/ss) * float64(mw) / float64(n))
					py := int((float64(y) + (float64(sy)+.5)/ss) * float64(mw) / float64(n))
					c := master.NRGBAAt(px, py)
					al := float64(c.A) / 255
					r += float64(c.R) * al
					g += float64(c.G) * al
					b += float64(c.B) * al
					a += al
				}
			}
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(r/a + .5), uint8(g/a + .5), uint8(b/a + .5), uint8(a/(ss*ss)*255 + .5)})
			}
		}
	}
	return img
}

func render(n int) *image.NRGBA {
	if master != nil {
		return fromMaster(n)
	}
	const ss = 4
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := shade(vec{(float64(x) + (float64(sx)+.5)/ss) / float64(n), (float64(y) + (float64(sy)+.5)/ss) / float64(n)})
					r += c.r * c.a
					g += c.g * c.a
					b += c.b * c.a
					a += c.a
				}
			}
			cnt := float64(ss * ss)
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(r/a*255 + .5), uint8(g/a*255 + .5), uint8(b/a*255 + .5), uint8(a/cnt*255 + .5)})
			}
		}
	}
	return img
}

func pngBytes(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

// dib returns an icon-style DIB (BITMAPINFOHEADER + BGRA bottom-up + AND mask).
func dib(img *image.NRGBA) []byte {
	n := img.Bounds().Dx()
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	maskRow := ((n + 31) / 32) * 4
	w(uint32(40))
	w(int32(n))
	w(int32(n * 2))
	w(uint16(1))
	w(uint16(32))
	w(uint32(0))
	w(uint32(n*n*4 + maskRow*n))
	w(int32(0))
	w(int32(0))
	w(uint32(0))
	w(uint32(0))
	for y := n - 1; y >= 0; y-- {
		for x := 0; x < n; x++ {
			c := img.NRGBAAt(x, y)
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	b.Write(make([]byte, maskRow*n))
	return b.Bytes()
}

// ------------------------------------------------------------ resource builder

type dataEntry struct {
	data []byte
	// filled while laying out
	entryOff int // offset of the IMAGE_RESOURCE_DATA_ENTRY
	dataOff  int
}

func buildRsrc(images [][]byte, sizes []int) (section []byte, relocs []uint32) {
	type leaf struct{ d *dataEntry }
	icons := make([]*dataEntry, len(images))
	for i := range images {
		icons[i] = &dataEntry{data: images[i]}
	}
	// group icon directory
	var g bytes.Buffer
	wg := func(v any) { binary.Write(&g, binary.LittleEndian, v) }
	wg(uint16(0))
	wg(uint16(1))
	wg(uint16(len(images)))
	for i, s := range sizes {
		bw := byte(s)
		if s >= 256 {
			bw = 0
		}
		g.Write([]byte{bw, bw, 0, 0})
		wg(uint16(1))
		wg(uint16(32))
		wg(uint32(len(images[i])))
		wg(uint16(i + 1))
	}
	group := &dataEntry{data: g.Bytes()}

	// layout: root dir | type dirs | name dirs (one per resource) | lang dirs | data entries | data
	const dirSz, entSz, deSz = 16, 8, 16
	nIcons := len(icons)
	off := 0
	rootOff := off
	off += dirSz + 2*entSz
	iconTypeOff := off
	off += dirSz + nIcons*entSz
	groupTypeOff := off
	off += dirSz + 1*entSz
	iconNameOff := make([]int, nIcons)
	for i := range icons {
		iconNameOff[i] = off
		off += dirSz + entSz
	}
	groupNameOff := off
	off += dirSz + entSz
	for _, d := range icons {
		d.entryOff = off
		off += deSz
	}
	group.entryOff = off
	off += deSz
	for _, d := range append(append([]*dataEntry{}, icons...), group) {
		d.dataOff = off
		off += (len(d.data) + 3) &^ 3
	}
	sec := make([]byte, off)
	put32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(sec[at:], v) }
	put16 := func(at int, v uint16) { binary.LittleEndian.PutUint16(sec[at:], v) }
	dir := func(at, nID int) { put16(at+14, uint16(nID)) }
	entry := func(at int, id uint32, target int, isDir bool) {
		put32(at, id)
		v := uint32(target)
		if isDir {
			v |= 0x80000000
		}
		put32(at+4, v)
	}
	_ = rootOff
	dir(0, 2)
	entry(16, 3, iconTypeOff, true)   // RT_ICON
	entry(24, 14, groupTypeOff, true) // RT_GROUP_ICON
	dir(iconTypeOff, nIcons)
	for i := range icons {
		entry(iconTypeOff+dirSz+i*entSz, uint32(i+1), iconNameOff[i], true)
	}
	dir(groupTypeOff, 1)
	entry(groupTypeOff+dirSz, 1, groupNameOff, true)
	for i, d := range icons {
		dir(iconNameOff[i], 1)
		entry(iconNameOff[i]+dirSz, 0x0409, d.entryOff, false)
	}
	dir(groupNameOff, 1)
	entry(groupNameOff+dirSz, 0x0409, group.entryOff, false)
	for _, d := range append(append([]*dataEntry{}, icons...), group) {
		put32(d.entryOff, uint32(d.dataOff)) // RVA, completed by the relocation
		put32(d.entryOff+4, uint32(len(d.data)))
		copy(sec[d.dataOff:], d.data)
		relocs = append(relocs, uint32(d.entryOff))
	}
	return sec, relocs
}

func writeSyso(path string, sec []byte, relocs []uint32) {
	var b bytes.Buffer
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	const hdr, shdr = 20, 40
	rawOff := hdr + shdr
	relOff := rawOff + len(sec)
	symOff := relOff + len(relocs)*10
	// COFF header
	w(uint16(0x8664))
	w(uint16(1))
	w(uint32(0))
	w(uint32(symOff))
	w(uint32(1))
	w(uint16(0))
	w(uint16(0))
	// section header
	name := [8]byte{'.', 'r', 's', 'r', 'c'}
	b.Write(name[:])
	w(uint32(0))
	w(uint32(0))
	w(uint32(len(sec)))
	w(uint32(rawOff))
	w(uint32(relOff))
	w(uint32(0))
	w(uint16(len(relocs)))
	w(uint16(0))
	w(uint32(0x40000040))
	b.Write(sec)
	for _, r := range relocs {
		w(r)         // VirtualAddress (offset in section)
		w(uint32(0)) // symbol index 0 = .rsrc
		w(uint16(3)) // IMAGE_REL_AMD64_ADDR32NB
	}
	// symbol table: one section symbol
	b.Write(name[:])
	w(uint32(0))
	w(uint16(1))
	w(uint16(0))
	w(uint8(3))
	w(uint8(0))
	// string table (empty)
	w(uint32(4))
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}

func main() {
	out := flag.String("o", "icon_windows_amd64.syso", "output .syso")
	prev := flag.String("preview", "", "optional preview PNG (256 px)")
	mp := flag.String("master", "", "artwork PNG to scale (tools/mkbrand output)")
	sp := flag.String("small", "", "artwork PNG used for sizes up to 48 px")
	flag.Parse()
	if *sp != "" {
		f, err := os.Open(*sp)
		if err != nil {
			log.Fatal(err)
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil {
			log.Fatal(err)
		}
		masterSmall = image.NewNRGBA(im.Bounds())
		draw.Draw(masterSmall, im.Bounds(), im, im.Bounds().Min, draw.Src)
	}
	if *mp != "" {
		f, err := os.Open(*mp)
		if err != nil {
			log.Fatal(err)
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil {
			log.Fatal(err)
		}
		master = image.NewNRGBA(im.Bounds())
		draw.Draw(master, im.Bounds(), im, im.Bounds().Min, draw.Src)
	}
	sizes := []int{16, 24, 32, 48, 64, 256}
	var images [][]byte
	for _, s := range sizes {
		img := render(s)
		if s >= 256 {
			images = append(images, pngBytes(img))
		} else {
			images = append(images, dib(img))
		}
		if s == 256 && *prev != "" {
			os.WriteFile(*prev, pngBytes(img), 0o644)
		}
	}
	sec, relocs := buildRsrc(images, sizes)
	writeSyso(*out, sec, relocs)
	log.Printf("wrote %s (%d bytes of resources, %d relocations)", *out, len(sec), len(relocs))
}
