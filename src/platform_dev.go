//go:build !windows

package main

// Development stand-ins so the whole program (copy pipeline, job logic, UI)
// can be built and tested on a non-Windows machine. Nothing here ships in
// the Windows executable.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
)

func platInit()                          {}
func platFatal(msg string)               { fmt.Fprintln(os.Stderr, msg); os.Exit(1) }
func platExplainErr(err error) string    { return "" }
func platTempCandidates(string) []string { return []string{os.TempDir()} }
func platSameVolume(a, b string) bool    { return os.Getenv("XBOOT_DEV_SAMEVOL") == "1" }
func platEject(string) error             { return nil }
func platFlushVolume(string)             {}

func platFreeSpace(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

func platListDisks(ctx context.Context) ([]Disk, error) {
	if os.Getenv("XBOOT_DEV_NODISK") == "1" {
		return nil, nil
	}
	return []Disk{
		{Number: 2, Name: "SanDisk USB 3.2Gen1", Size: 30752636928, Style: "MBR", Letters: "E"},
		{Number: 3, Name: "Kingston DataTraveler 3.0", Size: 15509889024, Style: "RAW"},
		{Number: 0, Name: "System disk", Size: 500107862016, System: true, Boot: true},
	}, nil
}

func platMountISO(ctx context.Context, iso string) (string, bool, error) {
	time.Sleep(300 * time.Millisecond)
	return os.Getenv("XBOOT_DEV_ISOROOT"), false, nil
}

func platDismountISO(ctx context.Context, iso string) {}

func platPrepareDisk(ctx context.Context, disk int, size int64, scheme, fsName string, full bool, label string, logf func(string, ...any)) (string, error) {
	root := os.Getenv("XBOOT_DEV_USB")
	logf("(dev) pretend to format disk %d as %s (%s)", disk, fsName, scheme)
	select {
	case <-time.After(1500 * time.Millisecond):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if os.Getenv("XBOOT_DEV_FAIL") == "format" {
		return "", &AppError{Msg: "diskpart could not format the drive", Hint: "Unplug the drive, plug it in again and press Restart.", Detail: "DiskPart has encountered an error: The device is not ready."}
	}
	_ = os.RemoveAll(root)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	return root, nil
}

func platSplitWim(ctx context.Context, ctl *Control, src, dst string, sizeMB int, onPct func(float64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 1<<20)
	var written int64
	st, _ := in.Stat()
	total := st.Size()
	for {
		if err := ctl.Wait(ctx); err != nil {
			return err
		}
		n, err := in.Read(buf)
		if n > 0 {
			if _, e := out.Write(buf[:n]); e != nil {
				return e
			}
			written += int64(n)
			if total > 0 {
				onPct(float64(written) / float64(total) * 100)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func platBootCode(ctx context.Context, isoRoot, usbRoot string) error { return nil }

type devW struct{ f *os.File }

func (d *devW) WriteAt(p []byte, off int64) error {
	_, err := d.f.WriteAt(p, off)
	return err
}
func (d *devW) SetSize(n int64) error { return d.f.Truncate(n) }

func platTruncate(path string, n int64) error { return os.Truncate(path, n) }
func (d *devW) Close() error                  { return d.f.Close() }

func openWriteRaw(path string, direct bool) (rawW, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &devW{f}, nil
}

type devR struct{ f *os.File }

func (d *devR) ReadAt(p []byte, off int64) (int, error) { return d.f.ReadAt(p, off) }
func (d *devR) Close() error                            { return d.f.Close() }

func openReadRaw(path string, direct bool) (rawR, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &devR{f}, nil
}

var _ = io.EOF

func platLocale() string { return "en-US" }
func pcRegional() (inputLocales, systemLocale, timeZone string) { return "", "", "" }

// platExportESD (dev stand-in): the "converted" WIM is a copy of the ESD.
func platExportESD(ctx context.Context, ctl *Control, esd, dst string, onlyPro bool, onPct func(float64)) ([]string, error) {
	b, err := os.ReadFile(esd)
	if err != nil {
		return nil, err
	}
	for i := 1; i <= 4; i++ {
		if err := ctl.Wait(ctx); err != nil {
			return nil, err
		}
		onPct(float64(i) * 25)
	}
	return []string{"Windows 10 Pro"}, os.WriteFile(dst, b, 0o644)
}

// ---- Multi-ISO stand-ins for development and tests
// XBOOT_DEV_VENTOY is a folder that plays the role of the Ventoy data partition;
// the file ".vtoy-installed" inside it means "Ventoy is already installed".

func platVentoyProbe(ctx context.Context, disk int) (VentoyState, error) {
	root := os.Getenv("XBOOT_DEV_VENTOY")
	st := VentoyState{Root: root, Free: 64 << 30}
	if _, err := os.Stat(filepath.Join(root, ".vtoy-installed")); err == nil {
		st.Installed = true
	}
	return st, nil
}

func platVentoyInstall(ctx context.Context, dir string, disk int, gpt, secureBoot bool, logf func(string, ...any)) error {
	root := os.Getenv("XBOOT_DEV_VENTOY")
	logf("(dev) pretend to run Ventoy2Disk in %s", dir)
	if os.Getenv("XBOOT_DEV_FAIL") == "ventoy" {
		return nil // leaves the drive without the Ventoy partitions
	}
	_ = os.RemoveAll(root)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, ".vtoy-installed"), nil, 0o644)
}

func platRelabel(ctx context.Context, root, label string) error { return nil }

func platHide(path string) {}
