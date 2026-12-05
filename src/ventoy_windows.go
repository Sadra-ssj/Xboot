//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// platVentoyProbe looks for the Ventoy partitions on a disk and finds the data volume.
func platVentoyProbe(ctx context.Context, disk int) (VentoyState, error) {
	script := fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
$efi = $false; $letter = ''; $free = [int64]0
foreach ($p in Get-Partition -DiskNumber %d) {
  $v = $p | Get-Volume
  if ($v) {
    if ($v.FileSystemLabel -eq 'VTOYEFI') { $efi = $true }
    if ($v.FileSystemLabel -eq 'Ventoy' -or $v.FileSystemLabel -like 'XBOOT*') {
      if (-not $p.DriveLetter) {
        try { $p | Add-PartitionAccessPath -AssignDriveLetter } catch {}
        $p = Get-Partition -DiskNumber %d -PartitionNumber $p.PartitionNumber
        $v = $p | Get-Volume
      }
      $letter = [string]$p.DriveLetter; $free = [int64]$v.SizeRemaining
    }
  }
}
ConvertTo-Json -Compress @{ Efi = $efi; Letter = $letter; Free = $free }`, disk, disk)
	out, err := runPS(ctx, script, false)
	if err != nil {
		return VentoyState{}, err
	}
	var r struct {
		Efi    bool
		Letter string
		Free   int64
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &r); err != nil {
		return VentoyState{}, err
	}
	st := VentoyState{Installed: r.Efi, Free: r.Free}
	if r.Letter != "" {
		st.Root = r.Letter + `:\`
	}
	return st, nil
}

// platVentoyInstall runs the official Ventoy2Disk.exe in command-line mode.
func platVentoyInstall(ctx context.Context, dir string, disk int, gpt, secureBoot bool, logf func(string, ...any)) error {
	exe := filepath.Join(dir, "Ventoy2Disk.exe")
	args := []string{"VTOYCLI", "/I", fmt.Sprintf("/PhyDrive:%d", disk)}
	if gpt {
		args = append(args, "/GPT")
	}
	if !secureBoot {
		args = append(args, "/NOSB")
	}
	c, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	logf("Running %s %s", filepath.Base(exe), strings.Join(args, " "))
	cmd := exec.CommandContext(c, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	logf("Ventoy2Disk: %s", compact(string(out)))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// the exit code is not reliable in every release: the caller checks the partitions afterwards
	if err != nil {
		logf("Ventoy2Disk ended with: %v", err)
	}
	if b, e := os.ReadFile(filepath.Join(dir, "log.txt")); e == nil {
		s := string(b)
		if len(s) > 1500 {
			s = s[len(s)-1500:]
		}
		logf("Xboot multi-boot log tail: %s", compact(s))
	}
	return nil
}

// platRelabel renames the data volume (the loader itself does not depend on its label).
func platRelabel(ctx context.Context, root, label string) error {
	if len(root) < 1 {
		return nil
	}
	_, err := runPS(ctx, fmt.Sprintf(`Set-Volume -DriveLetter %s -NewFileSystemLabel '%s'`, root[:1], label), false)
	return err
}
