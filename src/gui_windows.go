//go:build windows

package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Native Win32 user interface of .Xboot.
// Everything is drawn by hand (GDI+ for smooth shapes, GDI for text) into an
// off-screen bitmap, so there are no stock controls and the look stays minimal.

func sysDLL(n string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(sysRoot(), "System32", n))
}

var (
	gdi32    = sysDLL("gdi32.dll")
	gdiplus  = sysDLL("gdiplus.dll")
	comdlg32 = sysDLL("comdlg32.dll")
	dwmapi   = sysDLL("dwmapi.dll")
	advapi32 = sysDLL("advapi32.dll")

	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pMessageBoxW            = user32.NewProc("MessageBoxW")
	pLoadImageW             = user32.NewProc("LoadImageW")
	pGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pSendMessageW           = user32.NewProc("SendMessageW")
	pShowWindow             = user32.NewProc("ShowWindow")
	pUpdateWindow           = user32.NewProc("UpdateWindow")
	pDestroyWindow          = user32.NewProc("DestroyWindow")
	pInvalidateRect         = user32.NewProc("InvalidateRect")
	pBeginPaint             = user32.NewProc("BeginPaint")
	pEndPaint               = user32.NewProc("EndPaint")
	pGetClientRect          = user32.NewProc("GetClientRect")
	pSetTimer               = user32.NewProc("SetTimer")
	pKillTimer              = user32.NewProc("KillTimer")
	pLoadCursorW            = user32.NewProc("LoadCursorW")
	pSetCursor              = user32.NewProc("SetCursor")
	pSetCapture             = user32.NewProc("SetCapture")
	pReleaseCapture         = user32.NewProc("ReleaseCapture")
	pTrackMouseEvent        = user32.NewProc("TrackMouseEvent")
	pCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	pAppendMenuW            = user32.NewProc("AppendMenuW")
	pTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	pDestroyMenu            = user32.NewProc("DestroyMenu")
	pClientToScreen         = user32.NewProc("ClientToScreen")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pSetProcessDPIAware     = user32.NewProc("SetProcessDPIAware")
	pGetDC                  = user32.NewProc("GetDC")
	pReleaseDC              = user32.NewProc("ReleaseDC")
	pSystemParametersInfoW  = user32.NewProc("SystemParametersInfoW")
	pAdjustWindowRectEx     = user32.NewProc("AdjustWindowRectEx")
	pSetWindowPos           = user32.NewProc("SetWindowPos")
	pDrawTextW              = user32.NewProc("DrawTextW")
	pFillRect               = user32.NewProc("FillRect")
	pCreateIconIndirect     = user32.NewProc("CreateIconIndirect")
	pMessageBeep            = user32.NewProc("MessageBeep")
	pChangeWindowMessageFlt = user32.NewProc("ChangeWindowMessageFilterEx")
	pGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	pDragAcceptFiles        = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW         = shell32.NewProc("DragQueryFileW")
	pDragFinish             = shell32.NewProc("DragFinish")
	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pCreateBitmap           = gdi32.NewProc("CreateBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pCreateFontW            = gdi32.NewProc("CreateFontW")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pGetDeviceCaps          = gdi32.NewProc("GetDeviceCaps")
	pGetOpenFileNameW       = comdlg32.NewProc("GetOpenFileNameW")
	pDwmSetWindowAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
	pDwmGetWindowAttribute  = dwmapi.NewProc("DwmGetWindowAttribute")
	pGetWindowRect          = user32.NewProc("GetWindowRect")
	pMonitorFromWindow      = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW        = user32.NewProc("GetMonitorInfoW")
	pRegGetValueW           = advapi32.NewProc("RegGetValueW")
	pGdiplusStartup         = gdiplus.NewProc("GdiplusStartup")
	pGdipCreateFromHDC      = gdiplus.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics     = gdiplus.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothingMode   = gdiplus.NewProc("GdipSetSmoothingMode")
	pGdipCreateSolidFill    = gdiplus.NewProc("GdipCreateSolidFill")
	pGdipDeleteBrush        = gdiplus.NewProc("GdipDeleteBrush")
	pGdipCreatePath         = gdiplus.NewProc("GdipCreatePath")
	pGdipDeletePath         = gdiplus.NewProc("GdipDeletePath")
	pGdipAddPathLineI       = gdiplus.NewProc("GdipAddPathLineI")
	pGdipAddPathBezierI     = gdiplus.NewProc("GdipAddPathBezierI")
	pGdipClosePathFigure    = gdiplus.NewProc("GdipClosePathFigure")
	pGdipFillPath           = gdiplus.NewProc("GdipFillPath")
	pGdipFillEllipseI       = gdiplus.NewProc("GdipFillEllipseI")
	pGdipFlush              = gdiplus.NewProc("GdipFlush")
)

const (
	wmCreate        = 0x0001
	wmDestroy       = 0x0002
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmSetCursor     = 0x0020
	wmKeyDown       = 0x0100
	wmTimer         = 0x0113
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmMouseLeave    = 0x02A3
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
	wmDropFiles     = 0x0233
	wmDeviceChange  = 0x0219
	wmSetIcon       = 0x0080
	wmApp           = 0x8000
	wmDisksLoaded   = wmApp + 1
	wmJobEvent      = wmApp + 2
	wmQuitNow       = wmApp + 3

	logicalW = 520
	logicalH = 756
)

type point struct{ x, y int32 }
type rectW struct{ left, top, right, bottom int32 }

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rectW
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type trackMouse struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

type sizeW struct{ cx, cy int32 }

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

type gdipStartupInput struct {
	version        uint32
	debugCallback  uintptr
	suppressThread int32
	suppressCodecs int32
}

// ------------------------------------------------------------------ palette

type palette struct {
	bg, card, border, text, muted, accent, accentHi, onAccent, green, red, amber, track, knob uint32
	dark                                                                                      bool
}

var lightPal = palette{
	bg: 0xF6F6FA, card: 0xFFFFFF, border: 0xE7E7EF, text: 0x101018, muted: 0x686874,
	accent: 0x7C3AED, accentHi: 0x6D28D9, onAccent: 0xFFFFFF, green: 0x16A34A, red: 0xDC2626,
	amber: 0xD97706, track: 0xE8E8F0, knob: 0xFFFFFF,
}

var darkPal = palette{
	bg: 0x0F0F13, card: 0x18181E, border: 0x2A2A33, text: 0xF7F7FB, muted: 0xA2A2B0,
	accent: 0x8B5CF6, accentHi: 0xA78BFA, onAccent: 0xFFFFFF, green: 0x4ADE80, red: 0xF87171,
	amber: 0xFBBF24, track: 0x2B2B34, knob: 0xFFFFFF, dark: true,
}

// ---------------------------------------------------------------- the app

const (
	idNone = iota
	idClearISO
	idISO
	idRefresh
	idUSB
	idModeA
	idModeB
	idModeC
	idModeD
	idModeE
	idSetup
	idModalBlock
	idMYes
	idMNo
	idOpt0
	idOpt1
	idOpt2
	idOpt3
	idOpt4
	idOpt5
	idOpt6
	idEject
	idStart
	idPause
	idRestart
	idCancel
	idOK
	idRetry
	idLog
)

type rc struct{ x, y, w, h int }

func (r rc) has(px, py int) bool { return px >= r.x && py >= r.y && px < r.x+r.w && py < r.y+r.h }

type fonts struct{ title, head, body, small, tiny, big, ok, sym, symBig uintptr }

type guiApp struct {
	hwnd    uintptr
	scale   float64
	pal     palette
	f       fonts
	gdip    bool
	job     *Job
	logPath string

	iso     string
	isoSize int64
	disks   []Disk
	sel     int
	loading bool
	diskErr string

	diskMu     sync.Mutex // guards pending/pendingErr (written by the refresh goroutine)
	pending    []Disk
	pendingErr string
	mode       string
	opt        [7]bool // Windows setup options (see setupOpts)
	locale     string
	modal      modal
	eject      bool // eject the drive when finished

	snap     map[string]any
	hover    int
	pressed  int
	tracking bool
	frame    int

	lastTick time.Time
	waterT   float64 // clock of the wavy progress bar (stops while paused)
	fishT    float64 // clock of the fisherman: intro, reeling, outro
	outroT0  float64 // fishT at which the outro starts
	glide    snapAnim
	dragging bool // the title bar is being dragged: no animation repaints meanwhile
	outroOn  bool
	closing  bool

	toast      string
	toastUntil time.Time
	toastBad   bool
}

var app *guiApp

func (g *guiApp) S(n int) int { return int(float64(n)*g.scale + 0.5) }

func u16(s string) *uint16 { return utf16p(s) }

func rgbOf(c uint32) uintptr { // 0xRRGGBB -> COLORREF (0x00BBGGRR)
	return uintptr((c&0xFF)<<16 | (c & 0xFF00) | (c >> 16 & 0xFF))
}

func argb(c uint32, alpha uint8) uintptr { return uintptr(uint32(alpha)<<24 | c&0xFFFFFF) }

func (g *guiApp) phase() string {
	if p, ok := g.snap["phase"].(string); ok && p != "" {
		return p
	}
	return "idle"
}

// viewPhase is the phase shown on screen: the running view stays up while the
// fisherman finishes his outro.
func (g *guiApp) viewPhase() string {
	if g.outroActive() {
		return "outro"
	}
	return g.phase()
}

func (g *guiApp) running() bool  { p := g.phase(); return p == "running" || p == "paused" }
func (g *guiApp) editable() bool { p := g.phase(); return p == "idle" || p == "error" }

func (g *guiApp) say(msg string, bad bool) {
	g.toast, g.toastBad, g.toastUntil = msg, bad, time.Now().Add(6*time.Second)
}

func ctxTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

func invalidate(hwnd uintptr) { pInvalidateRect.Call(hwnd, 0, 0) }

func postMsg(hwnd uintptr, msg uint32) { pPostMessageW.Call(hwnd, uintptr(msg), 0, 0) }

// ------------------------------------------------------------------ canvas

type canvas struct {
	hdc, gfx uintptr
}

func newCanvas(hdc uintptr, useGdip bool) *canvas {
	c := &canvas{hdc: hdc}
	if useGdip {
		pGdipCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&c.gfx)))
		if c.gfx != 0 {
			pGdipSetSmoothingMode.Call(c.gfx, 4) // anti-aliased
		}
	}
	pSetBkMode.Call(hdc, 1) // TRANSPARENT
	return c
}

func (c *canvas) close() {
	if c.gfx != 0 {
		pGdipDeleteGraphics.Call(c.gfx)
		c.gfx = 0
	}
}

func (c *canvas) flush() {
	if c.gfx != 0 {
		pGdipFlush.Call(c.gfx, 1)
	}
}

func (c *canvas) rect(x, y, w, h int, col uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	c.flush()
	br, _, _ := pCreateSolidBrush.Call(rgbOf(col))
	r := rectW{int32(x), int32(y), int32(x + w), int32(y + h)}
	pFillRect.Call(c.hdc, uintptr(unsafe.Pointer(&r)), br)
	pDeleteObject.Call(br)
}

func (c *canvas) fillPath(path uintptr, col uint32, alpha uint8) {
	var br uintptr
	pGdipCreateSolidFill.Call(argb(col, alpha), uintptr(unsafe.Pointer(&br)))
	pGdipFillPath.Call(c.gfx, br, path)
	pGdipDeleteBrush.Call(br)
}

func addRoundFigure(path uintptr, x, y, w, h, r int) {
	if r*2 > h {
		r = h / 2
	}
	if r*2 > w {
		r = w / 2
	}
	k := int(float64(r)*0.5523 + 0.5)
	line := func(x1, y1, x2, y2 int) {
		pGdipAddPathLineI.Call(path, uintptr(x1), uintptr(y1), uintptr(x2), uintptr(y2))
	}
	bez := func(x1, y1, x2, y2, x3, y3, x4, y4 int) {
		pGdipAddPathBezierI.Call(path, uintptr(x1), uintptr(y1), uintptr(x2), uintptr(y2), uintptr(x3), uintptr(y3), uintptr(x4), uintptr(y4))
	}
	line(x+r, y, x+w-r, y)
	bez(x+w-r, y, x+w-r+k, y, x+w, y+r-k, x+w, y+r)
	line(x+w, y+r, x+w, y+h-r)
	bez(x+w, y+h-r, x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h)
	line(x+w-r, y+h, x+r, y+h)
	bez(x+r, y+h, x+r-k, y+h, x, y+h-r+k, x, y+h-r)
	line(x, y+h-r, x, y+r)
	bez(x, y+r, x, y+r-k, x+r-k, y, x+r, y)
	pGdipClosePathFigure.Call(path)
}

// round fills a rounded rectangle.
func (c *canvas) round(r rc, rad int, col uint32, alpha uint8) {
	if r.w <= 0 || r.h <= 0 {
		return
	}
	if c.gfx == 0 || rad <= 0 {
		c.rect(r.x, r.y, r.w, r.h, col)
		return
	}
	var path uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
	addRoundFigure(path, r.x, r.y, r.w, r.h, rad)
	c.fillPath(path, col, alpha)
	pGdipDeletePath.Call(path)
}

// ring draws a rounded outline of the given width.
func (c *canvas) ring(r rc, rad, bw int, col uint32, alpha uint8) {
	if c.gfx == 0 {
		c.rect(r.x, r.y, r.w, bw, col)
		c.rect(r.x, r.y+r.h-bw, r.w, bw, col)
		c.rect(r.x, r.y, bw, r.h, col)
		c.rect(r.x+r.w-bw, r.y, bw, r.h, col)
		return
	}
	var path uintptr
	pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path))) // alternate fill: the inner figure becomes a hole
	addRoundFigure(path, r.x, r.y, r.w, r.h, rad)
	addRoundFigure(path, r.x+bw, r.y+bw, r.w-2*bw, r.h-2*bw, rad-bw)
	c.fillPath(path, col, alpha)
	pGdipDeletePath.Call(path)
}

func (c *canvas) ellipse(x, y, w, h int, col uint32, alpha uint8) {
	if c.gfx == 0 {
		c.rect(x, y, w, h, col)
		return
	}
	var br uintptr
	pGdipCreateSolidFill.Call(argb(col, alpha), uintptr(unsafe.Pointer(&br)))
	pGdipFillEllipseI.Call(c.gfx, br, uintptr(x), uintptr(y), uintptr(w), uintptr(h))
	pGdipDeleteBrush.Call(br)
}

const (
	dtLeft       = 0x0000
	dtCenter     = 0x0001
	dtRight      = 0x0002
	dtVCenter    = 0x0004
	dtWordBreak  = 0x0010
	dtSingleLine = 0x0020
	dtNoPrefix   = 0x0800
	dtEllipsis   = 0x8000
)

func (c *canvas) text(s string, r rc, font uintptr, col uint32, flags uint32) {
	if s == "" || r.w <= 0 || r.h <= 0 {
		return
	}
	c.flush()
	pSelectObject.Call(c.hdc, font)
	pSetTextColor.Call(c.hdc, rgbOf(col))
	rr := rectW{int32(r.x), int32(r.y), int32(r.x + r.w), int32(r.y + r.h)}
	pDrawTextW.Call(c.hdc, uintptr(unsafe.Pointer(u16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&rr)), uintptr(flags|dtNoPrefix))
}

func (c *canvas) textW(s string, font uintptr) int {
	c.flush()
	pSelectObject.Call(c.hdc, font)
	var sz sizeW
	u := syscall.StringToUTF16(s)
	pGetTextExtentPoint32W.Call(c.hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	return int(sz.cx)
}

// ------------------------------------------------------------------- layout

type layout struct {
	W, H                            int
	title, ver, sub                 rc
	lblISO, isoCard, isoClear       rc
	lblUSB, usbCard, usbRefresh     rc
	lblOpt, optCard, swEject        rc
	segs                            [5]rc
	rowMode, rowSetup, rowEject     rc
	start, hint                     rc
	pct, speed, bar, status, stages rc
	bPause, bRestart, bCancel       rc
	ready, ok, info, info2          rc
	errBox, retry, logBtn           rc
}

func (g *guiApp) layout() *layout {
	S := g.S
	W, H := S(logicalW), S(logicalH)
	M := S(28)
	cw := W - 2*M
	l := &layout{W: W, H: H}
	l.title = rc{M, S(16), S(300), S(48)}
	l.ver = rc{W - M - S(90), S(36), S(90), S(18)}
	l.sub = rc{M, S(64), cw, S(20)}

	l.lblISO = rc{M, S(106), cw, S(16)}
	l.isoCard = rc{M, S(126), cw, S(88)}
	l.isoClear = rc{M + cw - S(44), l.isoCard.y + (S(88)-S(28))/2, S(28), S(28)}

	l.lblUSB = rc{M, S(230), cw, S(16)}
	l.usbCard = rc{M, S(250), cw, S(60)}
	l.usbRefresh = rc{M + cw - S(46), l.usbCard.y + (S(60)-S(32))/2, S(32), S(32)}

	l.lblOpt = rc{M, S(326), cw, S(16)}
	l.optCard = rc{M, S(346), cw, S(150)}
	l.rowMode = rc{M, l.optCard.y, cw, S(74)}
	l.rowSetup = rc{M, l.optCard.y + S(74), cw, S(38)}
	l.rowEject = rc{M, l.optCard.y + S(112), cw, S(38)}
	segH := S(30)
	segWs := [5]int{S(96), S(52), S(66), S(52), S(80)}
	sx := M + cw - S(14) - (segWs[0] + segWs[1] + segWs[2] + segWs[3] + segWs[4])
	for i := range l.segs {
		l.segs[i] = rc{sx, l.rowMode.y + S(10), segWs[i], segH}
		sx += segWs[i]
	}
	swW, swH := S(40), S(22)
	swx := M + cw - S(16) - swW
	l.swEject = rc{swx, l.rowEject.y + (S(38)-swH)/2, swW, swH}

	y0 := S(518)
	l.start = rc{M, y0, cw, S(52)}
	l.hint = rc{M, y0 + S(62), cw, S(44)}

	l.pct = rc{M, y0 - S(8), S(160), S(50)}
	sn := S(56) // room for the wall and its wanderer above the bar
	l.bar = rc{M, y0 + S(50) + sn, cw - S(52), S(12)}
	l.status = rc{M, y0 + S(70) + sn, cw - S(230), S(20)}
	l.speed = rc{M + cw - S(230), y0 + S(70) + sn, S(230), S(20)}
	l.stages = rc{M, y0 + S(96) + sn, cw, S(18)}
	bw := S(112)
	l.bPause = rc{M, y0 + S(126) + sn, bw, S(34)}
	l.bRestart = rc{M + bw + S(10), y0 + S(126) + sn, bw, S(34)}
	l.bCancel = rc{M + 2*(bw+S(10)), y0 + S(126) + sn, bw, S(34)}

	l.ready = rc{M, y0 - S(2), cw - S(150), S(52)}
	l.ok = rc{M + cw - S(132), y0 - S(4), S(132), S(58)}
	l.info = rc{M, y0 + S(64), cw, S(20)}
	l.info2 = rc{M, y0 + S(88), cw, S(40)}

	l.errBox = rc{M, y0 - S(8), cw, S(112)}
	l.retry = rc{M, y0 + S(116), S(170), S(40)}
	l.logBtn = rc{M + S(184), y0 + S(116), S(120), S(40)}
	return l
}

type btn struct {
	id int
	r  rc
	on bool
}

func (g *guiApp) buttons(l *layout) []btn {
	if g.modal.active {
		return g.modalButtons(l)
	}
	ph := g.viewPhase()
	edit := g.editable()
	data := g.mode == "data"
	var b []btn
	if g.iso != "" {
		b = append(b, btn{idClearISO, l.isoClear, edit && !data})
	}
	b = append(b, btn{idISO, l.isoCard, edit && !data})
	b = append(b, btn{idRefresh, l.usbRefresh, edit})
	b = append(b, btn{idUSB, l.usbCard, edit && len(g.disks) > 0})
	for i := range l.segs {
		b = append(b, btn{modeSegs[i].id, l.segs[i], edit})
	}
	b = append(b, btn{idSetup, l.rowSetup, edit && !data}, btn{idEject, l.rowEject, edit})
	switch ph {
	case "idle":
		b = append(b, btn{idStart, l.start, g.canStart()})
	case "outro":
	case "running", "paused":
		b = append(b, btn{idPause, l.bPause, true}, btn{idRestart, l.bRestart, true}, btn{idCancel, l.bCancel, true})
	case "done":
		b = append(b, btn{idOK, l.ok, true})
	case "error":
		b = append(b, btn{idRetry, l.retry, g.canStart()}, btn{idLog, l.logBtn, true})
	}
	return b
}

func (g *guiApp) hit(x, y int) (int, bool) {
	l := g.layout()
	for _, b := range g.buttons(l) {
		if b.r.has(x, y) {
			return b.id, b.on
		}
	}
	return idNone, false
}

// ------------------------------------------------------------------ drawing

func (g *guiApp) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var cr rectW
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	w, h := int(cr.right), int(cr.bottom)
	if w > 0 && h > 0 {
		mem, _, _ := pCreateCompatibleDC.Call(hdc)
		bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
		old, _, _ := pSelectObject.Call(mem, bmp)
		cv := newCanvas(mem, g.gdip)
		g.draw(cv, w, h)
		cv.close()
		pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0x00CC0020)
		pSelectObject.Call(mem, old)
		pDeleteObject.Call(bmp)
		pDeleteDC.Call(mem)
	}
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (g *guiApp) card(c *canvas, r rc, hot bool) {
	p := g.pal
	rad := g.S(16)
	if !p.dark {
		for i := 3; i >= 1; i-- { // soft shadow
			sp := g.S(i)
			c.round(rc{r.x - sp + g.S(1), r.y - sp + g.S(3), r.w + 2*sp - g.S(2), r.h + 2*sp}, rad+sp, 0x5A5A78, 7)
		}
	}
	bc := p.border
	if hot {
		bc = p.accent
	}
	c.round(r, rad, bc, 255)
	bw := g.S(1)
	c.round(rc{r.x + bw, r.y + bw, r.w - 2*bw, r.h - 2*bw}, rad-bw, p.card, 255)
}

func (g *guiApp) label(c *canvas, r rc, s string) {
	c.text(s, r, g.f.tiny, g.pal.muted, dtLeft|dtVCenter|dtSingleLine)
}

func (g *guiApp) draw(c *canvas, W, H int) {
	p := g.pal
	S := g.S
	l := g.layout()
	ph := g.viewPhase()
	edit := g.editable()
	c.rect(0, 0, W, H, p.bg)

	// ---- header: the .Xboot wordmark (dot black, X deep pink, b-o-o gold / silver / bronze rings, t gold)
	if !c.drawLogo(p.dark, l.title.x, S(10), S(52)) {
		dotCol, xCol, bootCol := uint32(0x000000), uint32(0xE6007A), uint32(0xC8960C)
		if p.dark {
			dotCol, xCol, bootCol = 0xF1F1F6, 0xFF2D95, 0xE3AA00
		}
		dotW := c.textW(".", g.f.title)
		xW := c.textW("X", g.f.title)
		tx := l.title.x
		c.text(".", rc{tx, l.title.y, l.title.w, l.title.h}, g.f.title, dotCol, dtLeft|dtVCenter|dtSingleLine)
		c.text("X", rc{tx + dotW - S(1), l.title.y, l.title.w, l.title.h}, g.f.title, xCol, dtLeft|dtVCenter|dtSingleLine)
		c.text("boot", rc{tx + dotW + xW - S(1), l.title.y, l.title.w, l.title.h}, g.f.title, bootCol, dtLeft|dtVCenter|dtSingleLine)
	}
	pill := rc{l.W - S(28) - S(46), S(24), S(46), S(22)}
	c.round(pill, S(11), p.track, 255)
	c.text("v"+appVersion, pill, g.f.tiny, p.muted, dtCenter|dtVCenter|dtSingleLine)
	c.text("Windows USB installer maker", l.sub, g.f.body, p.muted, dtLeft|dtVCenter|dtSingleLine)

	g.drawISO(c, l, edit)
	if g.mode == "data" {
		c.round(l.isoCard, S(14), p.bg, 215)
		c.text("Not needed for a data drive", l.isoCard, g.f.body, p.muted, dtCenter|dtVCenter|dtSingleLine)
	}
	g.drawUSB(c, l, edit)
	g.drawOptions(c, l, edit)

	switch ph {
	case "running", "paused", "outro":
		g.drawRunning(c, l, ph == "paused")
	case "done":
		g.drawDone(c, l)
	case "error":
		g.drawError(c, l)
	default:
		g.drawIdle(c, l)
	}
	g.drawModal(c, l)
}

func (g *guiApp) drawISO(c *canvas, l *layout, edit bool) {
	p := g.pal
	S := g.S
	g.label(c, l.lblISO, "WINDOWS ISO")
	r := l.isoCard
	g.card(c, r, g.hover == idISO && edit)
	d := S(46)
	ix, iy := r.x+S(20), r.y+(r.h-d)/2
	if g.iso == "" {
		c.ellipse(ix, iy, d, d, p.accent, 48)
		c.ellipse(ix+d/2-S(8), iy+d/2-S(8), S(16), S(16), p.card, 255)
		title := "Drop a Windows ISO here"
		sub := "or click to browse"
		if g.mode == "multi" {
			title, sub = "Drop an ISO to add (optional)", "any bootable ISO \u00b7 or click to browse"
		}
		c.text(title, rc{ix + d + S(18), r.y + S(18), r.w - d - S(60), S(26)}, g.f.head, p.text, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
		c.text(sub, rc{ix + d + S(18), r.y + S(44), r.w - d - S(60), S(22)}, g.f.small, p.muted, dtLeft|dtVCenter|dtSingleLine)
		return
	}
	c.ellipse(ix, iy, d, d, p.accent, 255)
	c.ellipse(ix+d/2-S(8), iy+d/2-S(8), S(16), S(16), p.card, 255)
	c.ellipse(ix+d/2-S(3), iy+d/2-S(3), S(6), S(6), p.accent, 255)
	tx := ix + d + S(18)
	tw := r.x + r.w - tx - S(56)
	c.text(filepath.Base(g.iso), rc{tx, r.y + S(18), tw, S(26)}, g.f.head, p.text, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	sub := humanSize(g.isoSize)
	if dir := filepath.Dir(g.iso); dir != "." {
		sub += "   " + dir
	}
	c.text(sub, rc{tx, r.y + S(44), tw, S(22)}, g.f.small, p.muted, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	if edit {
		cx := l.isoClear
		col := p.track
		if g.hover == idClearISO {
			col = p.border
		}
		c.ellipse(cx.x, cx.y, cx.w, cx.h, col, 255)
		c.text("×", cx, g.f.symBig, p.muted, dtCenter|dtVCenter|dtSingleLine)
	}
}

func (g *guiApp) drawUSB(c *canvas, l *layout, edit bool) {
	p := g.pal
	S := g.S
	g.label(c, l.lblUSB, "USB DRIVE")
	r := l.usbCard
	canPick := edit && len(g.disks) > 0
	g.card(c, r, g.hover == idUSB && canPick)
	// stick icon
	bx, by := r.x+S(20), r.y+(r.h-S(20))/2
	c.round(rc{bx, by, S(30), S(20)}, S(5), p.accent, 255)
	c.round(rc{bx + S(30), by + S(5), S(10), S(10)}, S(2), p.muted, 255)
	c.round(rc{bx + S(6), by + S(6), S(8), S(8)}, S(2), p.card, 255)
	tx := r.x + S(76)
	tw := r.w - S(76) - S(66)
	switch {
	case g.loading && len(g.disks) == 0:
		c.text("Looking for USB drives"+strings.Repeat(".", g.frame/6%4), rc{tx, r.y, tw, r.h}, g.f.head, p.muted, dtLeft|dtVCenter|dtSingleLine)
	case len(g.disks) == 0:
		msg := "No USB drive found"
		sub := "Plug one in, it will appear here"
		if g.diskErr != "" {
			sub = g.diskErr
		}
		c.text(msg, rc{tx, r.y + S(9), tw, S(24)}, g.f.head, p.text, dtLeft|dtVCenter|dtSingleLine)
		c.text(sub, rc{tx, r.y + S(33), tw, S(18)}, g.f.small, p.muted, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	default:
		d := g.disks[g.clampSel()]
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = "USB drive"
		}
		c.text(name, rc{tx, r.y + S(9), tw, S(24)}, g.f.head, p.text, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
		sub := fmt.Sprintf("%s   Disk %d", humanSize(d.Size), d.Number)
		if d.Letters != "" {
			sub += "   " + strings.ReplaceAll(d.Letters, ",", ": ") + ":"
		}
		if len(g.disks) > 1 {
			sub += fmt.Sprintf("   (%d drives, click to change)", len(g.disks))
		}
		c.text(sub, rc{tx, r.y + S(33), tw, S(18)}, g.f.small, p.muted, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	}
	if edit {
		rf := l.usbRefresh
		col := p.track
		if g.hover == idRefresh {
			col = p.border
		}
		c.ellipse(rf.x, rf.y, rf.w, rf.h, col, 255)
		c.text("↻", rf, g.f.sym, p.muted, dtCenter|dtVCenter|dtSingleLine)
	}
}

func (g *guiApp) clampSel() int {
	if g.sel < 0 {
		return 0
	}
	if g.sel >= len(g.disks) {
		return len(g.disks) - 1
	}
	return g.sel
}

func (g *guiApp) drawSwitch(c *canvas, r rc, on, enabled bool) {
	p := g.pal
	col := p.track
	if on {
		col = p.accent
	}
	if !enabled {
		c.round(r, r.h/2, col, 120)
	} else {
		c.round(r, r.h/2, col, 255)
	}
	d := r.h - g.S(6)
	kx := r.x + g.S(3)
	if on {
		kx = r.x + r.w - d - g.S(3)
	}
	c.ellipse(kx, r.y+g.S(3), d, d, p.knob, 255)
}

func (g *guiApp) drawOptions(c *canvas, l *layout, edit bool) {
	p := g.pal
	S := g.S
	g.label(c, l.lblOpt, "OPTIONS")
	g.card(c, l.optCard, false)
	hair := func(y int) { c.rect(l.optCard.x+S(16), y, l.optCard.w-S(32), S(1), p.border) }
	hair(l.rowSetup.y)
	hair(l.rowEject.y)

	tc := p.text
	if !edit {
		tc = p.muted
	}
	// drive type
	desc := "FAT32 \u00b7 starts on UEFI and Legacy BIOS PCs"
	switch g.mode {
	case "gpt":
		desc = "FAT32 \u00b7 GPT, modern UEFI PCs only (no Legacy BIOS)"
	case "bios":
		desc = "NTFS \u00b7 Legacy BIOS only, files over 4 GB allowed"
	case "multi":
		desc = "Many ISOs on one drive \u00b7 pick at boot, add more any time"
	case "data":
		desc = "exFAT \u00b7 plain storage, not bootable"
	}
	c.text("Drive type", rc{l.rowMode.x + S(18), l.rowMode.y + S(10), S(120), S(30)}, g.f.body, tc, dtLeft|dtVCenter|dtSingleLine)
	c.text(desc, rc{l.rowMode.x + S(18), l.rowMode.y + S(46), l.rowMode.w - S(36), S(18)}, g.f.tiny, p.muted, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	track := rc{l.segs[0].x, l.segs[0].y, l.segs[4].x + l.segs[4].w - l.segs[0].x, l.segs[0].h}
	c.round(track, S(10), p.track, 255)
	segs := modeSegs
	inset := S(3)
	for i, sg := range segs {
		sg.r = l.segs[i]
		if g.mode == sg.m {
			c.round(rc{sg.r.x + inset, sg.r.y + inset, sg.r.w - 2*inset, sg.r.h - 2*inset}, S(8), p.accent, map[bool]uint8{true: 255, false: 130}[edit])
			c.text(sg.txt, sg.r, g.f.small, p.onAccent, dtCenter|dtVCenter|dtSingleLine)
		} else {
			oc := p.muted
			if g.hover == sg.id {
				oc = p.text
			}
			c.text(sg.txt, sg.r, g.f.small, oc, dtCenter|dtVCenter|dtSingleLine)
		}
	}

	// Windows setup (opens the in-app sheet)
	sc := tc
	if g.mode == "data" {
		sc = p.muted
	}
	if g.hover == idSetup {
		sc = p.accent
	}
	c.text("Windows setup", rc{l.rowSetup.x + S(18), l.rowSetup.y, S(200), l.rowSetup.h}, g.f.body, sc, dtLeft|dtVCenter|dtSingleLine)
	right := g.setupSummary()
	if g.mode == "data" {
		right = "not used"
	}
	c.text(right+"  \u203a", rc{l.rowSetup.x + l.rowSetup.w - S(160), l.rowSetup.y, S(142), l.rowSetup.h}, g.f.small, p.muted, dtRight|dtVCenter|dtSingleLine)

	c.text("Eject when finished", rc{l.rowEject.x + S(18), l.rowEject.y, S(200), l.rowEject.h}, g.f.body, tc, dtLeft|dtVCenter|dtSingleLine)
	c.text("safe to unplug right away", rc{l.swEject.x - S(214), l.rowEject.y, S(204), l.rowEject.h}, g.f.tiny, p.muted, dtRight|dtVCenter|dtSingleLine)
	g.drawSwitch(c, l.swEject, g.eject, edit)
}

func (g *guiApp) primary(c *canvas, r rc, label string, id int, on bool) {
	p := g.pal
	col := p.accent
	tc := p.onAccent
	if !on {
		col, tc = p.track, p.muted
	} else if g.hover == id {
		col = p.accentHi
	}
	if on {
		for i := 3; i >= 1; i-- { // soft glow under the button
			sp := g.S(i * 2)
			c.round(rc{r.x - sp + g.S(2), r.y - sp + g.S(6), r.w + 2*sp - g.S(4), r.h + 2*sp - g.S(2)}, g.S(16)+sp, p.accent, 14)
		}
	}
	c.round(r, g.S(16), col, 255)
	c.text(label, r, g.f.head, tc, dtCenter|dtVCenter|dtSingleLine)
}

func (g *guiApp) secondary(c *canvas, r rc, label string, id int, col uint32) {
	p := g.pal
	g.card(c, r, g.hover == id)
	if col == 0 {
		col = p.text
	}
	c.text(label, r, g.f.body, col, dtCenter|dtVCenter|dtSingleLine)
}

func (g *guiApp) drawIdle(c *canvas, l *layout) {
	p := g.pal
	ready := g.canStart()
	g.primary(c, l.start, "Start", idStart, ready)
	hint := "Everything on the USB drive will be erased."
	col := p.muted
	if g.mode == "data" {
		hint = "Everything on the USB drive will be erased. It will not be bootable."
	}
	if g.mode == "multi" {
		hint = "First time: the drive is erased. Later: ISOs are just added. Turn Secure Boot off on the PC you boot."
	}
	if g.iso == "" && g.mode != "data" && g.mode != "multi" {
		hint = "Tip: drag an ISO file anywhere onto this window."
	} else if len(g.disks) == 0 {
		hint = "Plug in a USB drive to continue."
	}
	if g.toast != "" && time.Now().Before(g.toastUntil) {
		hint = g.toast
		if g.toastBad {
			col = p.red
		} else {
			col = p.amber
		}
	}
	c.text(hint, l.hint, g.f.small, col, dtCenter|dtWordBreak)
}

func (g *guiApp) snapF(key string) float64 {
	switch v := g.snap[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return 0
}

func (g *guiApp) snapS(key string) string {
	s, _ := g.snap[key].(string)
	return s
}

func (g *guiApp) drawRunning(c *canvas, l *layout, paused bool) {
	p := g.pal
	pct := g.snapF("percent")
	if g.phase() == "done" {
		pct = 100
	}
	c.text(fmt.Sprintf("%d%%", int(pct)), l.pct, g.f.big, p.text, dtLeft|dtVCenter|dtSingleLine)

	right := ""
	if paused {
		right = "Paused"
	} else {
		if sp := g.snapF("speed"); sp >= 0.1 {
			right = fmt.Sprintf("%.1f MB/s", sp)
		}
		if eta := int(g.snapF("eta")); eta >= 0 {
			if right != "" {
				right += "   "
			}
			right += fmtDur(eta) + " left"
		}
	}
	rc2 := p.muted
	if paused {
		rc2 = p.amber
	}
	c.text(right, l.speed, g.f.body, rc2, dtRight|dtVCenter|dtSingleLine)

	// bar
	fw := int(float64(l.bar.w) * pct / 100)
	if fw < l.bar.h {
		fw = l.bar.h
	}
	if fw > l.bar.w {
		fw = l.bar.w
	}
	g.drawWater(c, l, fw, paused)
	g.drawFisher(c, l, fw, pct)

	st := g.snapS("status")
	if paused {
		st = "Paused, press Resume to continue"
	}
	c.text(st, l.status, g.f.body, p.text, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	g.drawStages(c, l.stages)

	pl := "Pause"
	if paused {
		pl = "Resume"
	}
	g.secondary(c, l.bPause, pl, idPause, 0)
	g.secondary(c, l.bRestart, "Restart", idRestart, 0)
	g.secondary(c, l.bCancel, "Cancel", idCancel, p.red)
}

// rect2 draws a translucent rectangle (no rounding).
func (c *canvas) rect2(r rc, col uint32, alpha uint8) {
	if c.gfx == 0 {
		return
	}
	c.round(r, 1, col, alpha)
}

func (g *guiApp) drawStages(c *canvas, r rc) {
	p := g.pal
	S := g.S
	stages, _ := g.snap["stages"].([]stage)
	if len(stages) == 0 {
		return
	}
	x := r.x
	for _, st := range stages {
		d := S(9)
		dy := r.y + (r.h-d)/2
		col, tc := p.border, p.muted
		switch st.State {
		case "done":
			col, tc = p.accent, p.muted
			c.ellipse(x, dy, d, d, col, 255)
		case "active":
			col, tc = p.accent, p.text
			c.ellipse(x-S(2), dy-S(2), d+S(4), d+S(4), p.accent, 60)
			c.ellipse(x, dy, d, d, col, 255)
		default:
			c.ellipse(x, dy, d, d, col, 255)
		}
		tw := c.textW(st.Name, g.f.small)
		c.text(st.Name, rc{x + d + S(7), r.y, tw + S(4), r.h}, g.f.small, tc, dtLeft|dtVCenter|dtSingleLine)
		x += d + S(7) + tw + S(22)
	}
}

func (g *guiApp) drawDone(c *canvas, l *layout) {
	p := g.pal
	S := g.S
	// green badge with a check mark
	d := S(46)
	bx, by := l.ready.x, l.ready.y+(l.ready.h-d)/2
	c.ellipse(bx-S(5), by-S(5), d+S(10), d+S(10), p.green, 38)
	c.ellipse(bx, by, d, d, p.green, 255)
	if c.gfx != 0 {
		var path uintptr
		pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path)))
		k := func(v int) int { return v * d / 46 }
		pts := [][2]int{{12, 24}, {16, 20}, {21, 25}, {31, 14}, {35, 18}, {21, 33}}
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			pGdipAddPathLineI.Call(path, uintptr(bx+k(a[0])), uintptr(by+k(a[1])), uintptr(bx+k(b[0])), uintptr(by+k(b[1])))
		}
		pGdipClosePathFigure.Call(path)
		c.fillPath(path, 0xFFFFFF, 255)
		pGdipDeletePath.Call(path)
	}
	c.text("Ready to use..", rc{l.ready.x + d + S(16), l.ready.y, l.ready.w - d - S(16), l.ready.h}, g.f.big2(), p.green, dtLeft|dtVCenter|dtSingleLine)

	// OK: filled purple pill, 18 pt
	hot := g.hover == idOK
	col := p.accent
	if hot {
		col = p.accentHi
	}
	c.round(rc{l.ok.x - S(3), l.ok.y - S(3) + S(3), l.ok.w + S(6), l.ok.h + S(6)}, S(20), p.accent, 28)
	c.round(l.ok, S(16), col, 255)
	c.text("OK", l.ok, g.f.ok, p.onAccent, dtCenter|dtVCenter|dtSingleLine)

	info := fmt.Sprintf("Finished in %s", fmtDur(int(g.snapF("elapsed"))))
	if avg := g.snapF("avg"); avg > 0.5 {
		info += fmt.Sprintf("  \u00b7  average %.0f MB/s", avg)
	}
	c.text(info, l.info, g.f.body, p.text, dtLeft|dtVCenter|dtSingleLine)
	line2 := "Safely eject the drive, then boot from it."
	if g.mode == "multi" {
		line2 = "Copy more ISO files onto the drive any time, then pick one in the boot menu."
	}
	if g.mode == "data" {
		line2 = "The drive is formatted and ready to store files."
	}
	if g.eject {
		line2 = "The drive was ejected. You can unplug it now."
	}
	col2 := p.muted
	if w, _ := g.snap["warns"].([]string); len(w) > 0 {
		line2 = "Note: " + w[0]
		col2 = p.amber
	}
	c.text(line2, l.info2, g.f.small, col2, dtLeft|dtWordBreak)
}

func (g *guiApp) drawError(c *canvas, l *layout) {
	p := g.pal
	S := g.S
	r := l.errBox
	c.round(r, S(14), p.red, 36)
	c.ring(r, S(14), S(1), p.red, 150)
	in := rc{r.x + S(18), r.y + S(12), r.w - S(36), r.h - S(24)}
	msg := g.snapS("error")
	if msg == "" {
		msg = "Something went wrong"
	}
	c.text(msg, rc{in.x, in.y, in.w, S(40)}, g.f.head, p.red, dtLeft|dtWordBreak)
	if hint := g.snapS("hint"); hint != "" {
		c.text(hint, rc{in.x, in.y + S(42), in.w, S(34)}, g.f.small, p.text, dtLeft|dtWordBreak)
	}
	if det := g.snapS("detail"); det != "" {
		c.text(det, rc{in.x, in.y + S(72), in.w, r.h - S(24) - S(72)}, g.f.tiny, p.muted, dtLeft|dtWordBreak)
	}
	ready := g.canStart()
	g.primary(c, l.retry, "Try again", idRetry, ready)
	g.secondary(c, l.logBtn, "Open log", idLog, 0)
}

func (f fonts) big2() uintptr { return f.ok } // "Ready to use" uses the same bold face as OK

// ------------------------------------------------------------------ actions

func openISODialog(owner uintptr) string {
	buf := make([]uint16, 2048)
	filter := utf16Multi("ISO images (*.iso)", "*.iso", "All files", "*.*")
	var ofn openFileName
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.hwndOwner = owner
	ofn.lpstrFilter = &filter[0]
	ofn.nFilterIndex = 1
	ofn.lpstrFile = &buf[0]
	ofn.nMaxFile = uint32(len(buf))
	ofn.lpstrTitle = u16("Select the Windows ISO")
	ofn.flags = 0x00001000 | 0x00000800 | 0x00080000 | 0x00000008 // FILEMUSTEXIST | PATHMUSTEXIST | EXPLORER | NOCHANGEDIR
	r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func utf16Multi(parts ...string) []uint16 {
	var out []uint16
	for _, p := range parts {
		out = append(out, syscall.StringToUTF16(p)...) // each already NUL terminated
	}
	return append(out, 0)
}

func (g *guiApp) setISO(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		g.say("That file cannot be read.", true)
		return false
	}
	if !strings.EqualFold(filepath.Ext(path), ".iso") {
		g.say("Please choose a .iso file.", true)
		return false
	}
	g.iso, g.isoSize = path, st.Size()
	g.toast = ""
	return true
}

func (g *guiApp) onDrop(h uintptr) {
	defer pDragFinish.Call(h)
	if !g.editable() {
		g.say("Wait until the current job is finished.", false)
		return
	}
	n, _, _ := pDragQueryFileW.Call(h, 0xFFFFFFFF, 0, 0)
	for i := 0; i < int(n); i++ {
		buf := make([]uint16, 2048)
		ln, _, _ := pDragQueryFileW.Call(h, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		path := syscall.UTF16ToString(buf[:ln])
		if strings.EqualFold(filepath.Ext(path), ".iso") {
			g.setISO(path)
			return
		}
	}
	g.say("Drop a .iso file here.", true)
}

func (g *guiApp) refreshDisks() {
	if g.loading {
		return
	}
	g.loading = true
	g.diskErr = ""
	hw := g.hwnd
	go func() {
		defer func() { recover() }()
		ctx, cancel := ctxTimeout(45 * time.Second)
		defer cancel()
		ds, err := platListDisks(ctx)
		var out []Disk
		for _, d := range ds {
			if !d.System && !d.Boot {
				out = append(out, d)
			}
		}
		g.diskMu.Lock()
		g.pending = out
		if err != nil {
			g.pendingErr = "Could not read the list of drives"
		} else {
			g.pendingErr = ""
		}
		g.diskMu.Unlock()
		postMsg(hw, wmDisksLoaded)
	}()
}

func (g *guiApp) applyDisks() {
	g.diskMu.Lock()
	ds, e := g.pending, g.pendingErr
	g.diskMu.Unlock()
	var prevNum int = -1
	var prevSize int64
	if g.sel >= 0 && g.sel < len(g.disks) {
		prevNum, prevSize = g.disks[g.sel].Number, g.disks[g.sel].Size
	}
	g.disks, g.diskErr, g.loading = ds, e, false
	g.sel = -1
	for i, d := range ds {
		if d.Number == prevNum && d.Size == prevSize {
			g.sel = i
		}
	}
	if g.sel < 0 && len(ds) > 0 {
		g.sel = 0
	}
}

func (g *guiApp) showDiskMenu() {
	if len(g.disks) == 0 {
		return
	}
	hm, _, _ := pCreatePopupMenu.Call()
	for i, d := range g.disks {
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = "USB drive"
		}
		flags := uintptr(0)
		if i == g.sel {
			flags |= 0x8 // MF_CHECKED
		}
		pAppendMenuW.Call(hm, flags, uintptr(1000+i), uintptr(unsafe.Pointer(u16(fmt.Sprintf("Disk %d   %s   %s", d.Number, name, humanSize(d.Size))))))
	}
	l := g.layout()
	pt := point{int32(l.usbCard.x), int32(l.usbCard.y + l.usbCard.h)}
	pClientToScreen.Call(g.hwnd, uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(g.hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(hm, 0x0100|0x0080, uintptr(pt.x), uintptr(pt.y), 0, g.hwnd, 0) // RETURNCMD | NONOTIFY
	pDestroyMenu.Call(hm)
	if cmd >= 1000 && int(cmd-1000) < len(g.disks) {
		g.sel = int(cmd - 1000)
	}
}

func (g *guiApp) canStart() bool {
	return (g.iso != "" || g.mode == "data" || g.mode == "multi") && g.sel >= 0 && g.sel < len(g.disks)
}

func (g *guiApp) params() (Params, bool) {
	if !g.canStart() {
		return Params{}, false
	}
	d := g.disks[g.sel]
	p := Params{Disk: d.Number, DiskSize: d.Size, DiskName: strings.TrimSpace(d.Name), Mode: g.mode, Eject: g.eject}
	if g.mode != "data" {
		p.ISO = g.iso
		p.Win11Bypass = g.opt[0]
		p.SkipMSA = g.opt[1]
		if g.opt[2] || g.opt[1] { // skipping the online account needs a local one
			p.LocalUser = g.userName()
		}
		if g.opt[3] {
			p.Locale = g.locale
		}
		p.NoPrivacy = g.opt[4]
		p.NoBitLocker = g.opt[5]
		p.ProOnly = g.opt[6]
	}
	return p, true
}

func (g *guiApp) start() {
	p, ok := g.params()
	if !ok {
		return
	}
	d := g.disks[g.sel]
	run := func() {
		if err := g.job.Start(p); err != nil {
			g.say(err.Error(), true)
		}
		g.snap = g.job.Snapshot()
	}
	if g.mode == "multi" {
		ctx, cancel := ctxTimeout(20 * time.Second)
		st, err := probeMulti(ctx, d.Number)
		cancel()
		if err == nil && st.Installed {
			if g.iso == "" {
				g.say("This drive is already prepared. Drop an ISO to add it.", false)
				return
			}
			what := "Nothing on the drive is erased."
			if g.iso != "" {
				what = filepath.Base(g.iso) + " will be copied to the drive. " + what
			}
			g.ask("Add to this drive?", fmt.Sprintf("%s\n%s \u00b7 Disk %d\n\n%s", strings.TrimSpace(d.Name), humanSize(d.Size), d.Number, what), "Add", "Cancel", false, run)
			return
		}
	}
	title, yes := "Erase this drive?", "Erase and start"
	g.ask(title, g.startQuestion(d), yes, "Cancel", true, run)
}

func (g *guiApp) async(fn func()) {
	hw := g.hwnd
	go func() {
		defer func() { recover() }()
		fn()
		postMsg(hw, wmJobEvent)
	}()
}

func (g *guiApp) click(id int) {
	switch id {
	case idClearISO:
		g.iso, g.isoSize = "", 0
	case idISO:
		if p := openISODialog(g.hwnd); p != "" {
			g.setISO(p)
		}
	case idRefresh:
		g.refreshDisks()
	case idUSB:
		g.showDiskMenu()
	case idModeA:
		g.mode = "uefi"
	case idModeB:
		g.mode = "bios"
	case idModeC:
		g.mode = "data"
	case idModeD:
		g.mode = "gpt"
	case idModeE:
		g.mode = "multi"
	case idSetup:
		g.openSetup()
	case idMYes:
		g.modalAnswer(true)
	case idMNo:
		g.modalAnswer(false)
	case idOpt0, idOpt1, idOpt2, idOpt3, idOpt4, idOpt5, idOpt6:
		g.opt[id-idOpt0] = !g.opt[id-idOpt0]
	case idEject:
		g.eject = !g.eject
	case idStart, idRetry:
		g.start()
	case idPause:
		if g.phase() == "paused" {
			g.job.Resume()
		} else {
			g.job.Pause()
		}
	case idRestart:
		g.ask("Start again?", "The job restarts from the beginning and the USB drive is erased again.", "Restart", "Keep going", true, func() {
			g.async(func() { _ = g.job.Restart() })
		})
	case idCancel:
		g.ask("Cancel the job?", "The USB drive will be left unfinished and cannot be used until you run it again.", "Cancel job", "Keep going", true, func() {
			g.async(func() { g.job.Stop() })
		})
	case idOK:
		g.job.Reset()
	case idLog:
		_ = exec.Command(filepath.Join(sysRoot(), "System32", "notepad.exe"), g.logPath).Start()
	}
	g.snap = g.job.Snapshot()
}

func (g *guiApp) primaryAction() {
	if g.modal.active {
		g.modalAnswer(true)
		return
	}
	switch g.phase() {
	case "idle":
		if p, ok := g.params(); ok {
			_ = p
			g.start()
		}
	case "error":
		g.start()
	case "done":
		g.job.Reset()
	}
	g.snap = g.job.Snapshot()
}

func (g *guiApp) onClose() {
	if g.closing {
		return
	}
	if g.running() {
		g.ask("Stop and exit?", "A USB drive is being prepared. Leaving now stops the job and leaves the drive unfinished.", "Stop and exit", "Stay", true, func() {
			g.closing = true
			g.say("Stopping...", false)
			hw := g.hwnd
			go func() {
				g.job.Stop()
				postMsg(hw, wmQuitNow)
			}()
		})
		return
	}
	pDestroyWindow.Call(g.hwnd)
}

func (g *guiApp) tick() {
	if g.dragging {
		return
	}
	g.frame++
	now := time.Now()
	dt := 0.033
	if !g.lastTick.IsZero() {
		dt = math.Min(0.2, now.Sub(g.lastTick).Seconds())
	}
	g.lastTick = now
	before := g.phase()
	wasOutro := g.outroActive()
	g.snap = g.job.Snapshot()
	if g.phase() == "running" {
		g.waterT += dt
	}
	if g.running() && before != "running" && before != "paused" {
		g.fishT, g.outroOn = 0, false
	}
	if g.phase() == "running" || g.outroActive() {
		g.fishT += dt
	}
	if g.phase() == "done" && before == "running" {
		g.outroT0, g.outroOn = math.Max(g.fishT, fsIntroDur), true
	}
	if g.phase() != "done" && g.phase() != "running" && g.phase() != "paused" {
		g.outroOn = false
	}
	// the moment the outro ends the done screen must be painted, or the last outro frame stays until the mouse moves
	if wasOutro && !g.outroActive() {
		invalidate(g.hwnd)
	}
	if g.outroActive() || g.running() || before != g.phase() || g.loading || (g.toast != "" && time.Now().Before(g.toastUntil)) {
		invalidate(g.hwnd)
	}
	if g.phase() == "done" && before == "running" {
		pMessageBeep.Call(0x40)
	}
}

func (g *guiApp) mouse(x, y int) {
	id, on := g.hit(x, y)
	if !on {
		id = idNone
	}
	if id != g.hover {
		g.hover = id
		invalidate(g.hwnd)
	}
	if !g.tracking {
		tme := trackMouse{cbSize: uint32(unsafe.Sizeof(trackMouse{})), dwFlags: 2, hwndTrack: g.hwnd}
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		g.tracking = true
	}
}

// ------------------------------------------------------------------- window

func wndProc(hwnd, msg, wp, lp uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			crashReport(r)
			ret = 0
		}
	}()
	g := app
	switch uint32(msg) {
	case wmCreate:
		g.hwnd = hwnd
		pDragAcceptFiles.Call(hwnd, 1)
		// An elevated window only receives drops from Explorer when these messages are allowed through.
		for _, m := range []uintptr{wmDropFiles, 0x004A /* WM_COPYDATA */, 0x0049 /* WM_COPYGLOBALDATA */} {
			pChangeWindowMessageFlt.Call(hwnd, m, 1, 0)
		}
		pSetTimer.Call(hwnd, 1, 33, 0)
		if g.pal.dark {
			one := int32(1)
			pDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&one)), 4)
		}
		big, small := uintptr(0), uintptr(0)
		cxBig, _, _ := pGetSystemMetrics.Call(11) // SM_CXICON
		cxSm, _, _ := pGetSystemMetrics.Call(49)  // SM_CXSMICON
		if cxBig != 0 {
			big = loadResIcon(int(cxBig))
		}
		if cxSm != 0 {
			small = loadResIcon(int(cxSm))
		}
		if big == 0 || small == 0 { // resource missing: fall back to the drawn icon
			if ic := makeAppIcon(); ic != 0 {
				if big == 0 {
					big = ic
				}
				if small == 0 {
					small = ic
				}
			}
		}
		if big != 0 {
			pSendMessageW.Call(hwnd, wmSetIcon, 1, big)
		}
		if small != 0 {
			pSendMessageW.Call(hwnd, wmSetIcon, 0, small)
		}
		return 0
	case wmPaint:
		g.paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmTimer:
		switch wp {
		case 1:
			g.tick()
		case 3:
			g.modalTick()
		case 4:
			g.snapStep(hwnd)
		case 2:
			pKillTimer.Call(hwnd, 2)
			if !g.running() {
				g.refreshDisks()
			}
		}
		return 0
	case wmEnterSizeMove:
		g.dragging = true
		return 0
	case wmExitSizeMove:
		g.dragging = false
		invalidate(hwnd)
		g.snapGlide(hwnd)
		return 0
	case wmMouseMove:
		g.mouse(int(int16(lp&0xFFFF)), int(int16((lp>>16)&0xFFFF)))
		return 0
	case wmMouseLeave:
		g.tracking = false
		if g.hover != idNone {
			g.hover = idNone
			invalidate(hwnd)
		}
		return 0
	case wmLButtonDown:
		id, on := g.hit(int(int16(lp&0xFFFF)), int(int16((lp>>16)&0xFFFF)))
		if on {
			g.pressed = id
			pSetCapture.Call(hwnd)
		}
		return 0
	case wmLButtonUp:
		pReleaseCapture.Call()
		id, on := g.hit(int(int16(lp&0xFFFF)), int(int16((lp>>16)&0xFFFF)))
		pressed := g.pressed
		g.pressed = idNone
		if on && id == pressed && id != idNone {
			g.click(id)
			invalidate(hwnd)
		}
		return 0
	case wmSetCursor:
		if lp&0xFFFF == 1 /* HTCLIENT */ && g.hover != idNone {
			cur, _, _ := pLoadCursorW.Call(0, 32649) // IDC_HAND
			pSetCursor.Call(cur)
			return 1
		}
	case wmKeyDown:
		if wp == 0x0D { // Enter
			g.primaryAction()
			invalidate(hwnd)
		} else if wp == 0x1B && g.modal.active { // Esc
			g.modalAnswer(false)
			invalidate(hwnd)
		}
		return 0
	case wmDropFiles:
		g.onDrop(wp)
		invalidate(hwnd)
		return 0
	case wmDeviceChange:
		if wp == 0x0007 || wp == 0x8000 || wp == 0x8004 { // DEVNODES_CHANGED | ARRIVAL | REMOVECOMPLETE
			pSetTimer.Call(hwnd, 2, 1200, 0)
		}
		return 1
	case wmDisksLoaded:
		g.applyDisks()
		invalidate(hwnd)
		return 0
	case wmJobEvent:
		g.snap = g.job.Snapshot()
		invalidate(hwnd)
		return 0
	case wmQuitNow:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmClose:
		g.onClose()
		return 0
	case wmDestroy:
		pKillTimer.Call(hwnd, 1)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func crashReport(r any) {
	msg := fmt.Sprintf("%v", r)
	_ = os.WriteFile(filepath.Join(os.TempDir(), "Xboot-crash.log"), []byte(time.Now().Format(time.RFC3339)+"\r\n"+msg+"\r\n"), 0o644)
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16("Xboot hit an unexpected problem:\r\n\r\n"+msg))), uintptr(unsafe.Pointer(u16(appName))), 0x10)
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func clamp01(v float64) float64 { return minf(maxf(v, 0), 1) }
func sqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	z := v
	for i := 0; i < 20; i++ {
		z = (z + v/z) / 2
	}
	return z
}

func (g *guiApp) makeFonts() {
	S := g.S
	mk := func(px, weight int, face string) uintptr {
		h, _, _ := pCreateFontW.Call(uintptr(uint32(int32(-px))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16(face))))
		return h
	}
	// Roboto (bundled, Regular + Bold) everywhere; Segoe UI if it cannot be loaded.
	ui, bold, boldW := "Segoe UI", "Segoe UI", 700
	if loadEmbeddedFonts()["Roboto"] {
		t1, t2 := mk(S(14), 400, "Roboto"), mk(S(14), 700, "Roboto")
		if faceIs(t1, "Roboto") && faceIs(t2, "Roboto") {
			ui, bold = "Roboto", "Roboto"
		}
		pDeleteObject.Call(t1)
		pDeleteObject.Call(t2)
	}
	g.f.title = mk(S(38), boldW, bold)
	g.f.head = mk(S(16), boldW, bold)
	g.f.body = mk(S(14), 400, ui)
	g.f.small = mk(S(13), 400, ui)
	g.f.tiny = mk(S(12), 400, ui)
	g.f.big = mk(S(38), boldW, bold)
	dpi := int(96 * g.scale)
	g.f.ok = mk(18*dpi/72, boldW, bold) // 18 pt
	g.f.sym = mk(S(16), 400, "Segoe UI Symbol")
	g.f.symBig = mk(S(18), 400, "Segoe UI")
}

func appsUseLightTheme() bool {
	var v, sz uint32 = 1, 4
	r, _, _ := pRegGetValueW.Call(0x80000001, uintptr(unsafe.Pointer(u16(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`))),
		uintptr(unsafe.Pointer(u16("AppsUseLightTheme"))), 0x10, 0, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&sz)))
	if r != 0 {
		return true
	}
	return v != 0
}

func main() {
	runtime.LockOSThread()
	defer func() {
		if r := recover(); r != nil {
			crashReport(r)
		}
	}()
	platInit()

	logPath := filepath.Join(os.TempDir(), "Xboot.log")
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	g := &guiApp{logPath: logPath, mode: "uefi", sel: -1, locale: platLocale()}
	if g.locale == "" {
		g.locale = "en-US"
	}
	if logFile != nil {
		g.job = NewJob(logFile)
		defer logFile.Close()
	} else {
		g.job = NewJob(nil)
	}
	g.snap = g.job.Snapshot()
	app = g

	pSetProcessDPIAware.Call()
	hdc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pGetDeviceCaps.Call(hdc, 88) // LOGPIXELSX
	pReleaseDC.Call(0, hdc)
	if dpi == 0 {
		dpi = 96
	}
	g.scale = float64(dpi) / 96
	var wa rectW
	pSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&wa)), 0) // SPI_GETWORKAREA
	availH := float64(wa.bottom - wa.top)
	if availH > 0 {
		// leave ~8% of the work area free so the window can also sit in the bottom corners
		maxClient := (availH - 46*g.scale) * 0.92 // title bar + frame
		if float64(logicalH)*g.scale > maxClient {
			g.scale = maxClient / float64(logicalH)
		}
	}
	g.pal = lightPal
	if !appsUseLightTheme() {
		g.pal = darkPal
	}
	g.makeFonts()

	if gs := (gdipStartupInput{version: 1}); true {
		var token uintptr
		r, _, _ := pGdiplusStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&gs)), 0)
		g.gdip = r == 0
	}

	for _, a := range os.Args[1:] {
		if strings.EqualFold(filepath.Ext(a), ".iso") {
			g.setISO(a)
		}
	}

	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	cls := u16("XbootWindow")
	pSetAppModel.Call(uintptr(unsafe.Pointer(u16("Xboot.App"))))
	icBig, icSm := loadResIcon(32), loadResIcon(16)
	if icBig == 0 {
		icBig = makeAppIcon()
	}
	if icSm == 0 {
		icSm = icBig
	}
	wc := wndClassEx{
		hIcon:         icBig,
		hIconSm:       icSm,
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     inst,
		hCursor:       cur,
		lpszClassName: cls,
	}
	if r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		platFatal("Cannot register the window class.")
	}
	const style = 0x00C00000 | 0x00080000 | 0x00020000 // CAPTION | SYSMENU | MINIMIZEBOX
	cw, ch := g.S(logicalW), g.S(logicalH)
	rr := rectW{0, 0, int32(cw), int32(ch)}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rr)), style, 0, 0)
	ww, wh := int(rr.right-rr.left), int(rr.bottom-rr.top)
	x := int(wa.left) + (int(wa.right-wa.left)-ww)/2
	y := int(wa.top) + (int(wa.bottom-wa.top)-wh)/2
	if y < int(wa.top) {
		y = int(wa.top)
	}
	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16(appName))), style,
		uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if hwnd == 0 {
		platFatal("Cannot create the window.")
	}
	g.hwnd = hwnd
	g.refreshDisks()
	pShowWindow.Call(hwnd, 5)
	pUpdateWindow.Call(hwnd)

	var m winMsg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	g.job.Stop()
}

// modeSegs are the drive types in the order they appear in the segmented control.
var modeSegs = [5]struct {
	id  int
	r   rc
	txt string
	m   string
}{
	{idModeA, rc{}, "UEFI + Legacy", "uefi"},
	{idModeD, rc{}, "UEFI", "gpt"},
	{idModeB, rc{}, "Legacy", "bios"},
	{idModeC, rc{}, "Data", "data"},
	{idModeE, rc{}, "Multi-ISO", "multi"},
}
