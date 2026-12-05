package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// executeMulti prepares a Ventoy style multi-ISO drive (installing the boot
// loader once) and copies the chosen ISO onto it. An ISO is optional: with none
// the drive is only prepared.
func (j *Job) executeMulti(ctx context.Context, p Params, ctl *Control) error {
	j.setStages([2]string{"prepare", "Prepare"})
	j.stageState("prepare", "active")
	j.setStatus("Checking the USB drive")
	j.setBase(1)

	var size int64
	isoName := ""
	if p.ISO != "" {
		st, err := os.Stat(p.ISO)
		if err != nil || st.IsDir() {
			return userErr("ISO file not found", p.ISO)
		}
		if !strings.EqualFold(filepath.Ext(p.ISO), ".iso") {
			return userErr("Please choose an .iso file", p.ISO)
		}
		size, isoName = st.Size(), filepath.Base(p.ISO)
	}
	disks, derr := platListDisks(ctx)
	if derr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return wrapErr("Cannot read the list of disks", derr)
	}
	var disk *Disk
	for i := range disks {
		if disks[i].Number == p.Disk {
			disk = &disks[i]
		}
	}
	if disk == nil {
		return userErr("The selected USB drive is no longer connected", "Plug it in again, press refresh and choose it again.")
	}
	if disk.System || disk.Boot {
		return userErr("Refusing to use a system disk", "Choose a removable USB drive.")
	}
	if p.DiskSize > 0 && absDiff(disk.Size, p.DiskSize) > 4<<20 {
		return userErr("The USB drive changed since you selected it", "Press refresh and choose the drive again.")
	}
	state, perr := probeMulti(ctx, disk.Number)
	if perr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return wrapErr("Cannot read the partitions of the USB drive", perr)
	}
	if state.Installed {
		j.logf("The drive already has Xboot multi-boot: nothing will be erased")
	}
	if p.ISO != "" {
		for _, l := range strings.Split(disk.Letters, ",") {
			if l != "" && len(p.ISO) > 1 && strings.EqualFold(p.ISO[:1], l) && p.ISO[1] == ':' {
				return userErr("The ISO file is already on this USB drive", "Choose an ISO that is stored somewhere else.")
			}
		}
		room := disk.Size - 80<<20
		if state.Installed && state.Root != "" {
			room = state.Free
		}
		if size > room {
			return userErr("The ISO does not fit on the USB drive", fmt.Sprintf("The ISO is %s, the drive has %s free.", humanSize(size), humanSize(room)))
		}
	}
	if err := ctl.Wait(ctx); err != nil {
		return err
	}
	stg := [][2]string{{"prepare", "Prepare"}}
	if !state.Installed {
		stg = append(stg, [2]string{"install", "Install"})
	}
	if p.ISO != "" {
		stg = append(stg, [2]string{"copy", "Copy"})
	}
	stg = append(stg, [2]string{"finish", "Finish"})
	j.setStages(stg...)
	j.stageState("prepare", "active")

	// ---------- install Ventoy once
	if !state.Installed {
		dir, err := ventoyEnsure(ctx, j, 1, 20)
		if err != nil {
			return err
		}
		if err := ctl.Wait(ctx); err != nil {
			return err
		}
		j.stageState("prepare", "done")
		j.stageState("install", "active")
		j.setStatus("Installing the multi-ISO boot loader")
		j.logf("Erasing Disk %d and installing Xboot multi-boot", disk.Number)
		hi := 94.0
		if p.ISO != "" {
			hi = 42
		}
		stop := j.creep(21, hi)
		ierr := platVentoyInstall(ctx, dir, disk.Number, false, multiSecureBoot, j.logf)
		stop()
		if ierr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return wrapErr("Xboot multi-boot could not be installed", ierr)
		}
		for i := 0; i < 30; i++ {
			state, perr = platVentoyProbe(ctx, disk.Number)
			if perr == nil && state.Installed && state.Root != "" {
				writeMultiMarker(state.Root)
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
		if perr != nil || !state.Installed || state.Root == "" {
			return &AppError{Msg: "Xboot multi-boot was not installed on the drive",
				Hint:   "Unplug the drive, plug it in again (another USB port may help) and press Restart. Antivirus software can also block Ventoy2Disk.exe.",
				Detail: "The Xboot multi-boot partitions were not found afterwards. See the log for the Xboot multi-boot output."}
		}
		j.logf("Xboot multi-boot installed, data volume %s", state.Root)
		if e := platRelabel(ctx, state.Root, multiLabel); e != nil {
			j.logf("Could not rename the data volume to XBOOT_MULTI (%v), the old name stays", e)
		}
		j.stageState("install", "done")
		if p.ISO != "" {
			j.mainLo = 45
		}
	} else {
		j.stageState("prepare", "done")
		if state.Root == "" {
			return userErr("The Xboot multi-boot data partition has no drive letter", "Unplug the drive, plug it in again and press Restart.")
		}
	}
	root := state.Root

	// ---------- copy the ISO
	if p.ISO != "" {
		j.stageState("copy", "active")
		name := isoName
		if st, e := os.Stat(filepath.Join(root, name)); e == nil {
			if st.Size() == size {
				j.warn("%s is already on the drive, so it was not copied again.", name)
				name = ""
			} else {
				name = uniqueName(root, name)
				j.logf("A different file named %s exists: saving as %s", isoName, name)
			}
		}
		if name != "" {
			j.setStatus("Copying the ISO")
			j.setBase(8)
			j.setTotals(size, 0, map[bool]int64{true: size, false: 0}[p.Verify])
			cp := &copier{j: j, ctx: ctx, ctl: ctl, root: root, crc: p.Verify}
			it := &fileItem{rel: name, src: p.ISO, size: size}
			if err := cp.copyItems([]*fileItem{it}); err != nil {
				return err
			}
			if err := quickCheck(root, []*fileItem{it}); err != nil {
				return err
			}
			if p.Verify {
				j.setStatus("Verifying the copy")
				if err := cp.verify([]*fileItem{it}); err != nil {
					return err
				}
			}
			isoName = name
		}
		j.stageState("copy", "done")
	}

	// ---------- Windows setup options for this ISO
	j.stageState("finish", "active")
	if p.ISO != "" && setupOptsOn(p) {
		j.setStatus("Adding the Windows setup options")
		isoRoot, mounted, merr := platMountISO(ctx, p.ISO)
		if merr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			j.warn("The ISO could not be opened to add the Windows setup options (%v).", merr)
		} else {
			if mounted {
				defer platDismountISO(context.Background(), p.ISO)
			}
			if _, e := os.Stat(filepath.Join(isoRoot, "sources", "setuphost.exe")); e != nil {
				j.warn("The Windows setup options only work with Windows 10 / 11 ISOs, so they were skipped.")
			} else if e := ventoyApplyAnswer(root, isoName, p, j); e != nil {
				j.warn("The Windows setup options could not be added: %v", e)
			} else {
				j.logf("Windows setup options registered for %s", isoName)
			}
		}
	}
	platHide(filepath.Join(root, "ventoy")) // the loader's own folder: needed, but no reason to show it
	platFlushVolume(root)
	j.stageState("finish", "done")
	if p.Eject {
		j.setStatus("Ejecting the drive")
		if e := platEject(root); e != nil {
			j.warn("The drive could not be ejected automatically (%v). Use 'Safely remove hardware' before unplugging it.", e)
		} else {
			j.logf("Drive ejected")
		}
	}
	j.setBase(99)
	return nil
}

// multiSecureBoot: install the loader with Secure Boot support (a signed shim
// that needs a one-time key enrolment on the PC). Off by default: many PCs
// reject the shim ("Failed to LoadImage ... grubx64_real.efi"), while the plain
// loader boots on every PC that has Secure Boot switched off.
const multiSecureBoot = false

// multiLabel is the volume name of a multi-boot drive; a single-Windows drive is named XBOOT_W10, XBOOT_W11 ...
const multiLabel = "XBOOT_MULTI"

func driveLabel(tag string) string {
	if tag == "" {
		return "XBOOT"
	}
	return "XBOOT_" + tag
}
