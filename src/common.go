package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unsafe"
)

const (
	appName    = ".Xboot"
	appVersion = "1.1"

	blockSize = 4 << 20 // size of one copy chunk
	align     = 4096    // buffer / length alignment used for unbuffered I/O
	directMin = 1 << 20 // files at least this big use unbuffered I/O
)

// fat32Max is the largest file FAT32 can hold (a variable so tests can lower it).
var fat32Max int64 = 4294967295

// allocAligned returns a slice of n bytes whose address is a multiple of align.
func allocAligned(n int) []byte {
	b := make([]byte, n+align)
	off := 0
	if r := int(uintptr(unsafe.Pointer(&b[0])) % align); r != 0 {
		off = align - r
	}
	return b[off : off+n : off+n]
}

func roundUp(n, a int) int { return (n + a - 1) / a * a }

func humanSize(n int64) string {
	const k = 1024.0
	f := float64(n)
	switch {
	case f >= k*k*k:
		return fmt.Sprintf("%.1f GB", f/(k*k*k))
	case f >= k*k:
		return fmt.Sprintf("%.0f MB", f/(k*k))
	case f >= k:
		return fmt.Sprintf("%.0f KB", f/k)
	}
	return fmt.Sprintf("%d B", n)
}

func fmtDur(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func absDiff(a, b int64) int64 {
	if a > b {
		return a - b
	}
	return b - a
}

// AppError is an error with a user-friendly message and an optional hint.
type AppError struct {
	Msg    string
	Hint   string
	Detail string
}

func (e *AppError) Error() string {
	if e.Detail != "" {
		return e.Msg + ": " + e.Detail
	}
	return e.Msg
}

func userErr(msg, hint string) error { return &AppError{Msg: msg, Hint: hint} }

func wrapErr(msg string, err error) error {
	var ae *AppError
	if errors.As(err, &ae) {
		return &AppError{Msg: msg + ": " + ae.Msg, Hint: ae.Hint, Detail: ae.Detail}
	}
	hint := platExplainErr(err)
	return &AppError{Msg: msg, Hint: hint, Detail: strings.TrimSpace(err.Error())}
}

// Disk describes a removable USB disk.
type Disk struct {
	Number   int    `json:"Number"`
	Name     string `json:"Name"`
	Size     int64  `json:"Size"`
	System   bool   `json:"System"`
	Boot     bool   `json:"Boot"`
	ReadOnly bool   `json:"ReadOnly"`
	Style    string `json:"Style"`
	Letters  string `json:"Letters"`
}

// Params are the options chosen in the UI.
type Params struct {
	ISO        string `json:"iso"`
	Disk       int    `json:"disk"`
	DiskSize   int64  `json:"diskSize"`
	DiskName   string `json:"diskName"`
	Mode       string `json:"mode"` // "uefi" = FAT32 (UEFI + Legacy), "gpt" = FAT32 on GPT (UEFI only), "multi" = Ventoy-style multi-ISO drive, "bios" = NTFS (Legacy only), "data" = plain exFAT data drive
	Verify     bool   `json:"verify"`
	FullFormat bool   `json:"fullFormat"`

	Win11Bypass bool   `json:"win11Bypass"` // skip the Windows 11 TPM / Secure Boot / RAM checks
	SkipMSA     bool   `json:"skipMSA"`     // do not force an online Microsoft account
	LocalUser   string `json:"localUser"`   // create a local account with this name ("" = off)
	Locale      string `json:"locale"`      // regional settings to preset, e.g. "en-US" ("" = off)
	InputLocales string `json:"inputLocales"` // keyboards of this PC, e.g. "0409:00000409;0429:00000429" ("" = use Locale)
	SystemLocale string `json:"systemLocale"` // system locale of this PC ("" = use Locale)
	TimeZone     string `json:"timeZone"`     // Windows time-zone ID of this PC ("" = off)
	UILanguage   string `json:"uiLanguage"`   // display language that exists in the ISO ("" = do not set)
	NoPrivacy   bool   `json:"noPrivacy"`   // skip the privacy / data-collection questions
	NoBitLocker bool   `json:"noBitLocker"` // turn off automatic BitLocker device encryption
	ProOnly     bool   `json:"proOnly"`     // keep only the plain "Windows Pro" and "Windows Enterprise" editions (faster for All-in-One ISOs)
	Eject       bool   `json:"eject"`       // eject the drive when finished
}

type fileItem struct {
	rel  string // relative path (OS separators)
	src  string // absolute source path
	size int64
	crc  uint32
}

// proEntRe matches the plain "Windows 10/11 Pro" and "Windows 10/11 Enterprise" edition names
// (not Pro N, Pro for Workstations, Enterprise N, Education ...).
var proEntRe = regexp.MustCompile(`(?i)^Windows\s+[\d.]+\s+(Pro|Enterprise)$`)
