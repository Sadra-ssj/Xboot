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
	procMessageBoxW         = user32.NewProc("MessageBoxW")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
	procNtSuspendProcess    = ntdll.NewProc("NtSuspendProcess")
	procNtResumeProcess     = ntdll.NewProc("NtResumeProcess")
)

func sysRoot() string {
	if r := os.Getenv("SystemRoot"); r != "" {
		return r
	}
	return `C:\Windows`
}

func utf16p(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// ------------------------------------------------------------ start-up

func platFatal(msg string) {
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(utf16p(msg))), uintptr(unsafe.Pointer(utf16p(appName))), 0x10|0x40000)
	os.Exit(1)
}

func isElevated() bool {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var tok syscall.Token
	if err := syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &tok); err != nil {
		return false
	}
	defer tok.Close()
	var elev, ret uint32
	if err := syscall.GetTokenInformation(tok, 20 /* TokenElevation */, (*byte)(unsafe.Pointer(&elev)), 4, &ret); err != nil {
		return false
	}
	return elev != 0
}

func relaunchElevated() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	var args []string
	for _, a := range os.Args[1:] {
		args = append(args, `"`+strings.ReplaceAll(a, `"`, "")+`"`)
	}
	var argp uintptr
	if len(args) > 0 {
		argp = uintptr(unsafe.Pointer(utf16p(strings.Join(args, " "))))
	}
	r, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(utf16p("runas"))),
		uintptr(unsafe.Pointer(utf16p(exe))),
		argp, 0, 1)
	return r > 32
}

func platInit() {
	if !isElevated() {
		if relaunchElevated() {
			os.Exit(0)
		}
		platFatal("Xboot needs administrator rights to prepare USB drives.\r\n\r\nRight-click Xboot.exe and choose \"Run as administrator\".")
	}
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16p(`Global\Xboot.Singleton`))))
	if h != 0 && err == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		platFatal("Xboot is already running.")
	}
}

// ------------------------------------------------------------ shell helpers

func shellOpen(target string) {
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16p("open"))), uintptr(unsafe.Pointer(utf16p(target))), 0, 0, 1)
}

func killTree(pid int) {
	c := exec.Command(filepath.Join(sysRoot(), "System32", "taskkill.exe"), "/PID", strconv.Itoa(pid), "/T", "/F")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = c.Run()
}

// ------------------------------------------------------------ helpers

func runCmd(ctx context.Context, exe string, args ...string) (string, int, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return buf.String(), ee.ExitCode(), nil
		}
		return buf.String(), -1, err
	}
	return buf.String(), 0, nil
}

func psq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func runPS(ctx context.Context, script string, sta bool) (string, error) {
	full := "[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false; $ErrorActionPreference = 'Stop'; " + script
	u := utf16.Encode([]rune(full))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	args := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass"}
	if sta {
		args = append(args, "-STA")
	}
	args = append(args, "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	ps := filepath.Join(sysRoot(), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, ps, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(se.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 600 {
			msg = msg[:600]
		}
		return so.String(), fmt.Errorf("PowerShell: %s", msg)
	}
	return strings.TrimPrefix(so.String(), "\ufeff"), nil
}

func compact(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 500 {
		s = s[:500] + "..."
	}
	return s
}

// ------------------------------------------------------------ disks / ISO

const listDisksScript = `
$r = @(Get-Disk | Where-Object { $_.BusType -eq 'USB' } | ForEach-Object {
  $n = $_.Number
  $l = @(Get-Partition -DiskNumber $n -ErrorAction SilentlyContinue | Where-Object { $_.DriveLetter } | ForEach-Object { [string]$_.DriveLetter }) -join ','
  [pscustomobject]@{ Number=[int]$n; Name=[string]$_.FriendlyName; Size=[int64]$_.Size; System=[bool]$_.IsSystem; Boot=[bool]$_.IsBoot; ReadOnly=[bool]$_.IsReadOnly; Style=[string]$_.PartitionStyle; Letters=[string]$l }
})
ConvertTo-Json -InputObject $r -Compress
`

func platListDisks(ctx context.Context) ([]Disk, error) {
	out, err := runPS(ctx, listDisksScript, false)
	if err != nil {
		return nil, err
	}
	out = strings.TrimSpace(out)
	if out == "" || out == "null" {
		return nil, nil
	}
	var ds []Disk
	if strings.HasPrefix(out, "{") {
		var d Disk
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			return nil, err
		}
		return []Disk{d}, nil
	}
	if err := json.Unmarshal([]byte(out), &ds); err != nil {
		return nil, err
	}
	return ds, nil
}

func platMountISO(ctx context.Context, iso string) (string, bool, error) {
	script := `$iso = ` + psq(iso) + `
$img = Get-DiskImage -ImagePath $iso
$was = [bool]$img.Attached
if (-not $was) { Mount-DiskImage -ImagePath $iso | Out-Null }
$letter = ''
for ($i = 0; $i -lt 80 -and -not $letter; $i++) {
  $v = Get-DiskImage -ImagePath $iso | Get-Volume -ErrorAction SilentlyContinue | Where-Object { $_.DriveLetter } | Select-Object -First 1
  if ($v) { $letter = [string]$v.DriveLetter } else { Start-Sleep -Milliseconds 250 }
}
ConvertTo-Json -Compress @{ Letter = $letter; Was = $was }`
	out, err := runPS(ctx, script, false)
	if err != nil {
		return "", false, err
	}
	var r struct {
		Letter string
		Was    bool
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &r); err != nil || r.Letter == "" {
		return "", !r.Was, errors.New("Windows did not assign a drive letter to the mounted ISO")
	}
	return r.Letter + `:\`, !r.Was, nil
}

func platDismountISO(ctx context.Context, iso string) {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, _ = runPS(c, `Dismount-DiskImage -ImagePath `+psq(iso)+` | Out-Null`, false)
}

// ------------------------------------------------------------ format

func platPrepareDisk(ctx context.Context, disk int, diskSize int64, scheme, fsName string, full bool, label string, logf func(string, ...any)) (string, error) {
	sizeClause := ""
	if fsName == "fat32" && diskSize > 32000<<20 {
		sizeClause = " size=32000" // FAT32 formatting by Windows is limited to 32 GB
		logf("The drive is larger than 32 GB: a 32 GB FAT32 partition will be created")
	}
	diskpart := filepath.Join(sysRoot(), "System32", "diskpart.exe")
	script := filepath.Join(os.TempDir(), fmt.Sprintf("xboot-dp-%d.txt", os.Getpid()))
	defer os.Remove(script)

	build := func(method int) []string {
		lines := []string{
			fmt.Sprintf("select disk %d", disk),
			"online disk noerr",
			"attributes disk clear readonly noerr",
			"clean",
			"convert " + scheme,
			"create partition primary" + sizeClause,
		}
		if method < 2 {
			f := "format fs=" + fsName
			if !full {
				f += " quick"
			}
			if method == 0 && fsName == "fat32" {
				f += " unit=32768"
			}
			lines = append(lines, f+" label="+label)
		}
		if scheme == "mbr" {
			lines = append(lines, "active")
		}
		return append(lines, "assign", "exit")
	}

	var lastErr error
	for method := 0; method < 3; method++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if fsName != "fat32" && method == 1 {
			continue // the unit-size variant only exists for FAT32
		}
		if err := os.WriteFile(script, []byte(strings.Join(build(method), "\r\n")+"\r\n"), 0o600); err != nil {
			return "", err
		}
		out, code, err := runCmd(ctx, diskpart, "/s", script)
		logf("diskpart (method %d): exit %d  %s", method+1, code, compact(out))
		if err != nil {
			lastErr = err
			continue
		}
		if code != 0 {
			lastErr = &AppError{Msg: "diskpart could not prepare the drive", Detail: compact(out),
				Hint: "Unplug the drive, plug it in again (another USB port may help) and press Restart."}
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		letter, err := waitVolume(ctx, disk)
		if err != nil {
			lastErr = err
			continue
		}
		if method == 2 { // diskpart only partitioned; let format.com do the formatting
			args := []string{letter + ":", "/FS:" + strings.ToUpper(fsName), "/V:" + label, "/Y"}
			if !full {
				args = append(args, "/Q")
			}
			if fsName == "fat32" {
				args = append(args, "/A:32K")
			}
			o, c, e := runCmd(ctx, filepath.Join(sysRoot(), "System32", "format.com"), args...)
			logf("format.com: exit %d  %s", c, compact(o))
			if e != nil || c != 0 {
				lastErr = &AppError{Msg: "Windows could not format the drive", Detail: compact(o)}
				continue
			}
		}
		fsReal, err := volumeFS(ctx, letter)
		if err != nil || !strings.EqualFold(fsReal, fsName) {
			lastErr = &AppError{Msg: "The drive was not formatted as " + strings.ToUpper(fsName), Detail: fsReal,
				Hint: "Unplug the drive, plug it in again and press Restart."}
			continue
		}
		return letter + `:\`, nil
	}
	if lastErr == nil {
		lastErr = errors.New("formatting failed")
	}
	return "", lastErr
}

func waitVolume(ctx context.Context, disk int) (string, error) {
	script := fmt.Sprintf(`Update-HostStorageCache -ErrorAction SilentlyContinue
$letter = ''
for ($i = 0; $i -lt 60 -and -not $letter; $i++) {
  $p = Get-Partition -DiskNumber %d -ErrorAction SilentlyContinue | Where-Object { $_.DriveLetter } | Select-Object -First 1
  if ($p) { $letter = [string]$p.DriveLetter } else { Start-Sleep -Milliseconds 500 }
}
$letter`, disk)
	out, err := runPS(ctx, script, false)
	if err != nil {
		return "", err
	}
	l := strings.TrimSpace(out)
	if len(l) != 1 {
		return "", &AppError{Msg: "The USB drive did not get a drive letter after formatting",
			Hint: "Unplug the drive, plug it in again and press Restart."}
	}
	return l, nil
}

func volumeFS(ctx context.Context, letter string) (string, error) {
	script := fmt.Sprintf(`$v = $null
for ($i = 0; $i -lt 30 -and -not ($v -and $v.FileSystem); $i++) { $v = Get-Volume -DriveLetter %s -ErrorAction SilentlyContinue; if (-not ($v -and $v.FileSystem)) { Start-Sleep -Milliseconds 500 } }
if ($v) { [string]$v.FileSystem }`, psq(letter))
	out, err := runPS(ctx, script, false)
	return strings.TrimSpace(out), err
}

// ------------------------------------------------------------ split / boot

var pctRe = regexp.MustCompile(`(\d{1,3}(?:\.\d+)?)\s*%`)

func suspendProcess(pid int) {
	h, err := syscall.OpenProcess(processSuspendResume, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	procNtSuspendProcess.Call(uintptr(h))
}

func resumeProcess(pid int) {
	h, err := syscall.OpenProcess(processSuspendResume, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	procNtResumeProcess.Call(uintptr(h))
}

func platSplitWim(ctx context.Context, ctl *Control, src, dst string, sizeMB int, onPct func(float64)) error {
	dism := filepath.Join(sysRoot(), "System32", "dism.exe")
	cmd := exec.Command(dism)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
		CmdLine:       fmt.Sprintf(`"%s" /Split-Image /ImageFile:"%s" /SWMFile:"%s" /FileSize:%d`, dism, src, dst, sizeMB),
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return err
	}
	w.Close()
	pid := cmd.Process.Pid
	remove := ctl.AddHook(func() { suspendProcess(pid) }, func() { resumeProcess(pid) })
	defer remove()

	stopKill := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			killTree(pid)
		case <-stopKill:
		}
	}()

	var tail []string
	var cur []byte
	flush := func() {
		line := strings.TrimSpace(string(cur))
		cur = cur[:0]
		if line == "" {
			return
		}
		if m := pctRe.FindStringSubmatch(line); m != nil {
			if v, e := strconv.ParseFloat(m[1], 64); e == nil {
				onPct(v)
			}
			return
		}
		tail = append(tail, line)
		if len(tail) > 12 {
			tail = tail[1:]
		}
	}
	br := bufio.NewReader(r)
	for {
		b, e := br.ReadByte()
		if e != nil {
			break
		}
		if b == '\r' || b == '\n' {
			flush()
		} else {
			cur = append(cur, b)
		}
	}
	flush()
	r.Close()
	werr := cmd.Wait()
	close(stopKill)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if werr != nil {
		return &AppError{Msg: "DISM returned an error", Detail: dismDetail(tail)}
	}
	return nil
}

func platBootCode(ctx context.Context, isoRoot, usbRoot string) error {
	bs := filepath.Join(isoRoot, "boot", "bootsect.exe")
	if _, err := os.Stat(bs); err != nil {
		return errors.New("bootsect.exe was not found on the ISO")
	}
	out, code, err := runCmd(ctx, bs, "/nt60", usbRoot[:2], "/force", "/mbr")
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("bootsect exit code %d: %s", code, compact(out))
	}
	return nil
}

func platFlushVolume(root string) {
	if len(root) < 2 {
		return
	}
	h, err := syscall.CreateFile(utf16p(`\\.\`+root[:2]), syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return
	}
	_ = syscall.FlushFileBuffers(h)
	syscall.CloseHandle(h)
}

// platEject locks, dismounts and ejects the volume so the drive can be
// unplugged straight away.
func platEject(root string) error {
	if len(root) < 2 {
		return errors.New("invalid drive path")
	}
	h, err := syscall.CreateFile(utf16p(`\\.\`+root[:2]), syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	var n uint32
	ioctl := func(code uint32, in *byte, inN uint32) error {
		return syscall.DeviceIoControl(h, code, in, inN, nil, 0, &n, nil)
	}
	var lockErr error
	for i := 0; i < 5; i++ { // another program may hold the volume for a moment
		if lockErr = ioctl(0x00090018, nil, 0); lockErr == nil { // FSCTL_LOCK_VOLUME
			break
		}
		time.Sleep(600 * time.Millisecond)
	}
	if lockErr != nil {
		return lockErr
	}
	if err := ioctl(0x00090020, nil, 0); err != nil { // FSCTL_DISMOUNT_VOLUME
		return err
	}
	allow := []byte{0}                  // PREVENT_MEDIA_REMOVAL { PreventMediaRemoval = FALSE }
	_ = ioctl(0x002D4804, &allow[0], 1) // IOCTL_STORAGE_MEDIA_REMOVAL
	return ioctl(0x002D4808, nil, 0)    // IOCTL_STORAGE_EJECT_MEDIA
}

func platFreeSpace(dir string) (int64, error) {
	var avail, total, free uint64
	r, _, err := procGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(utf16p(dir))),
		uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0, err
	}
	return int64(avail), nil
}

func platTempCandidates(iso string) []string {
	c := []string{os.TempDir()}
	if exe, err := os.Executable(); err == nil {
		c = append(c, filepath.Dir(exe))
	}
	if iso != "" {
		c = append(c, filepath.Dir(iso))
	}
	return c
}

func platSameVolume(a, b string) bool {
	return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b))
}

// ------------------------------------------------------------ files

type winFile struct{ h syscall.Handle }

func openWriteRaw(path string, direct bool) (rawW, error) {
	flags := uint32(syscall.FILE_ATTRIBUTE_NORMAL)
	if direct {
		flags |= fileFlagNoBuffering
	}
	h, err := syscall.CreateFile(utf16p(path), syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ,
		nil, syscall.CREATE_ALWAYS, flags, 0)
	if err != nil {
		return nil, err
	}
	return &winFile{h}, nil
}

func openReadRaw(path string, direct bool) (rawR, error) {
	flags := uint32(syscall.FILE_ATTRIBUTE_NORMAL)
	if direct {
		flags |= fileFlagNoBuffering
	} else {
		flags |= fileFlagSequential
	}
	h, err := syscall.CreateFile(utf16p(path), syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, flags, 0)
	if err != nil {
		return nil, err
	}
	return &winFile{h}, nil
}

func (f *winFile) WriteAt(p []byte, off int64) error {
	var done uint32
	ov := syscall.Overlapped{Offset: uint32(off), OffsetHigh: uint32(off >> 32)}
	if err := syscall.WriteFile(f.h, p, &done, &ov); err != nil {
		return err
	}
	if int(done) != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

func (f *winFile) ReadAt(p []byte, off int64) (int, error) {
	var done uint32
	ov := syscall.Overlapped{Offset: uint32(off), OffsetHigh: uint32(off >> 32)}
	err := syscall.ReadFile(f.h, p, &done, &ov)
	if err != nil {
		if err == syscall.Errno(38) { // ERROR_HANDLE_EOF
			return int(done), io.EOF
		}
		return int(done), err
	}
	if int(done) < len(p) {
		return int(done), io.EOF
	}
	return int(done), nil
}

func (f *winFile) SetSize(n int64) error {
	if _, err := syscall.Seek(f.h, n, 0); err != nil {
		return err
	}
	return syscall.SetEndOfFile(f.h)
}

func (f *winFile) Close() error { return syscall.CloseHandle(f.h) }

// platTruncate sets the length of an existing file through a normal
// (buffered) handle.
func platTruncate(path string, n int64) error {
	h, err := syscall.CreateFile(utf16p(path), syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	if _, err := syscall.Seek(h, n, 0); err != nil {
		return err
	}
	return syscall.SetEndOfFile(h)
}

// ------------------------------------------------------------ messages

func platExplainErr(err error) string {
	var en syscall.Errno
	if !errors.As(err, &en) {
		return ""
	}
	switch en {
	case 112:
		return "The USB drive is full."
	case 19:
		return "The USB drive is write-protected. Check for a lock switch on the drive."
	case 121, 1117, 23, 21, 1167, 55, 1006, 483:
		return "The USB drive stopped responding or is failing. Plug it directly into a USB port on the PC (no hub or extension cable), or try another drive."
	case 5:
		return "Access was denied. Close other programs that use the drive (Explorer windows, antivirus scans) and press Restart."
	case 32, 33:
		return "Another program is using the drive. Close it and press Restart."
	}
	return ""
}

// platLocale returns the regional setting of this PC, e.g. "en-US".
func platLocale() string {
	buf := make([]uint16, 85)
	n, _, _ := kernel32.NewProc("GetUserDefaultLocaleName").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// platExportESD exports the images of install.esd / install.wim into a normal
// install.wim with DISM (one image after the other), so that it can be split for
// FAT32. With onlyPro just the plain "Windows Pro" and "Windows Enterprise" images are exported (if there
// are none, every image is exported). It returns the names of the exported images.
func platExportESD(ctx context.Context, ctl *Control, esd, dst string, onlyPro bool, onPct func(float64)) ([]string, error) {
	dism := filepath.Join(sysRoot(), "System32", "dism.exe")
	out, _, err := runCmd(ctx, dism, "/English", "/Get-WimInfo", "/WimFile:"+esd)
	if err != nil {
		return nil, err
	}
	type img struct {
		idx  int
		name string
	}
	var all []img
	cur := -1
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		k, v, ok := strings.Cut(ln, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "Index":
			if n, e := strconv.Atoi(v); e == nil {
				cur = n
				all = append(all, img{idx: n})
			}
		case "Name":
			if cur >= 0 && len(all) > 0 && all[len(all)-1].idx == cur && all[len(all)-1].name == "" {
				all[len(all)-1].name = v
			}
		}
	}
	if len(all) == 0 {
		return nil, &AppError{Msg: "DISM could not read the Windows image", Detail: strings.TrimSpace(out)}
	}
	pick := all
	if onlyPro {
		var pro []img
		for _, im := range all {
			if proEntRe.MatchString(im.name) {
				pro = append(pro, im)
			}
		}
		if len(pro) > 0 {
			pick = pro
		}
	}
	var names []string
	for k, im := range pick {
		args := fmt.Sprintf(`"%s" /English /Export-Image /SourceImageFile:"%s" /SourceIndex:%d /DestinationImageFile:"%s" /Compress:fast`, dism, esd, im.idx, dst)
		k := k
		if err := runDismPct(ctx, ctl, dism, args, func(p float64) { onPct((float64(k) + p/100) / float64(len(pick)) * 100) }); err != nil {
			return nil, err
		}
		onPct(float64(k+1) / float64(len(pick)) * 100)
		names = append(names, im.name)
	}
	return names, nil
}

// runDismPct runs dism.exe, reports the percentages it prints, and supports pause / stop.
func runDismPct(ctx context.Context, ctl *Control, dism, cmdline string, onPct func(float64)) error {
	cmd := exec.Command(dism)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow, CmdLine: cmdline}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return err
	}
	w.Close()
	pid := cmd.Process.Pid
	remove := ctl.AddHook(func() { suspendProcess(pid) }, func() { resumeProcess(pid) })
	defer remove()
	stopKill := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			killTree(pid)
		case <-stopKill:
		}
	}()
	var tail []string
	var cur []byte
	flush := func() {
		line := strings.TrimSpace(string(cur))
		cur = cur[:0]
		if line == "" {
			return
		}
		if m := pctRe.FindStringSubmatch(line); m != nil {
			if v, e := strconv.ParseFloat(m[1], 64); e == nil {
				onPct(v)
			}
			return
		}
		tail = append(tail, line)
		if len(tail) > 12 {
			tail = tail[1:]
		}
	}
	br := bufio.NewReader(r)
	for {
		b, e := br.ReadByte()
		if e != nil {
			break
		}
		if b == '\r' || b == '\n' {
			flush()
		} else {
			cur = append(cur, b)
		}
	}
	flush()
	r.Close()
	werr := cmd.Wait()
	close(stopKill)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if werr != nil {
		return &AppError{Msg: "DISM returned an error", Detail: dismDetail(tail)}
	}
	return nil
}

// dismDetail keeps the useful lines of DISM's output (the error), not its banner.
func dismDetail(tail []string) string {
	var keep []string
	for _, l := range tail {
		low := strings.ToLower(l)
		if strings.HasPrefix(low, "deployment image servicing") || strings.HasPrefix(low, "version:") ||
			strings.HasPrefix(low, "image version") || strings.HasPrefix(low, "exporting image") ||
			strings.HasPrefix(low, "splitting image") {
			continue
		}
		keep = append(keep, l)
	}
	if len(keep) == 0 {
		keep = tail
	}
	return strings.Join(keep, " | ")
}

// pcRegional returns this PC's keyboard layouts (joined by ";"), its system
// locale name, and its Windows time-zone id. Empty strings on any failure.
func pcRegional() (inputLocales, systemLocale, timeZone string) {
	ctx, cancel := ctxTimeout(15 * time.Second)
	defer cancel()
	const ps = `((Get-WinUserLanguageList | ForEach-Object { $_.InputMethodTips } | Select-Object -First 5) -join ';'); (Get-WinSystemLocale).Name; (Get-TimeZone).Id`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", "", ""
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	get := func(i int) string {
		if i < len(lines) {
			return strings.TrimSpace(lines[i])
		}
		return ""
	}
	return get(0), get(1), get(2)
}
