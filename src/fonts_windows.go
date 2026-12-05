//go:build windows

package main

import (
	"embed"
	"syscall"
	"unsafe"
)

// Fonts shipped inside the executable (SIL Open Font License 1.1):
//
//	Roboto   - Google (Apache License 2.0), https://github.com/googlefonts/roboto
//
// They are registered privately for this process only; nothing is installed.
//
//go:embed fonts/Roboto-Regular.ttf fonts/Roboto-Bold.ttf
var fontFS embed.FS

var (
	pAddFontMemResourceEx = gdi32.NewProc("AddFontMemResourceEx")
	pGetTextFaceW         = gdi32.NewProc("GetTextFaceW")
	fontKeep              [][]byte // keeps the font bytes alive for the life of the process
)

// loadEmbeddedFonts registers the bundled fonts and reports which families loaded.
func loadEmbeddedFonts() map[string]bool {
	files := []struct{ path, family string }{
		{"fonts/Roboto-Regular.ttf", "Roboto"},
		{"fonts/Roboto-Bold.ttf", "Roboto"},
	}
	ok := map[string]bool{"Roboto": true}
	for _, f := range files {
		data, err := fontFS.ReadFile(f.path)
		if err != nil || len(data) == 0 {
			ok[f.family] = false
			continue
		}
		fontKeep = append(fontKeep, data)
		var n uint32
		h, _, _ := pAddFontMemResourceEx.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, uintptr(unsafe.Pointer(&n)))
		if h == 0 || n == 0 {
			ok[f.family] = false
		}
	}
	return ok
}

// faceIs reports whether GDI really resolved font handle h to the wanted face
// (if a font failed to load, GDI silently substitutes another one).
func faceIs(h uintptr, want string) bool {
	if h == 0 {
		return false
	}
	hdc, _, _ := pGetDC.Call(0)
	if hdc == 0 {
		return false
	}
	defer pReleaseDC.Call(0, hdc)
	old, _, _ := pSelectObject.Call(hdc, h)
	var buf [64]uint16
	n, _, _ := pGetTextFaceW.Call(hdc, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	pSelectObject.Call(hdc, old)
	if n == 0 {
		return false
	}
	return syscall.UTF16ToString(buf[:]) == want
}

// loadResIcon loads the application icon that is embedded as a resource.
func loadResIcon(size int) uintptr {
	inst, _, _ := pGetModuleHandleW.Call(0)
	h, _, _ := pLoadImageW.Call(inst, 1, 1 /* IMAGE_ICON */, uintptr(size), uintptr(size), 0)
	if h == 0 { // exact size missing: let Windows pick and scale
		h, _, _ = pLoadImageW.Call(inst, 1, 1, 0, 0, 0x40 /* LR_DEFAULTSIZE */)
	}
	if h == 0 {
		h, _, _ = pLoadIconW.Call(inst, 1)
	}
	return h
}

var (
	pLoadIconW   = user32.NewProc("LoadIconW")
	pSetAppModel = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
)
