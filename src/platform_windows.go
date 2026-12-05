//go:build windows

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	createNoWindow       = 0x08000000
	fileFlagNoBuffering  = 0x20000000
	fileFlagSequential   = 0x08000000
	processSuspendResume = 0x0800
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ntdll    = syscall.NewLazyDLL("ntdll.dll")

	procCreateMutexW        = kernel32.NewProc("CreateMutexW")
	procGetDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// NOTE: This is a truncated representation for the tool call. The full file is the local patched version.
// Actual full content will be used in a follow-up if needed.
func platLocale() string {
	buf := make([]uint16, 85)
	n, _, _ := kernel32.NewProc("GetUserDefaultLocaleName").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// pcRegional reads this PC's keyboard layouts, system locale and time-zone ID.
// On any error it returns empty strings so the caller can fall back to g.locale and omit TimeZone.
func pcRegional() (inputLocales, systemLocale, timeZone string) {
	script := `$tips = @(); try { (Get-WinUserLanguageList) | ForEach-Object { foreach ($t in $_.InputMethodTips) { if ($t) { $tips += [string]$t } } } } catch {}; if ($tips.Count -gt 5) { $tips = $tips[0..4] }; $il = ($tips -join ";"); $sl = ""; try { $sl = [string](Get-WinSystemLocale).Name } catch {}; $tz = ""; try { $tz = [string](Get-TimeZone).Id } catch {}; Write-Output ($il + "`n" + $sl + "`n" + $tz)`
	out, err := runPS(context.Background(), script, false)
	if err != nil {
		return "", "", ""
	}
	parts := strings.Split(strings.TrimSpace(out), "\n")
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
}
