package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	mainStart = 8.0
	mainEnd   = 95.0
)

type stage struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	State string `json:"state"` // pending | active | done
}

type sample struct {
	t time.Time
	v float64
}

// Job is one "make a bootable USB" run, plus everything the UI wants to show.
type Job struct {
	mu     sync.Mutex
	logOut io.Writer

	phase  string // idle | running | done | error
	stages []stage
	status string

	errMsg, errHint, errDetail string
	warns                      []string
	lines                      []string
	params                     Params

	started, ended time.Time
	pausedAt       time.Time
	pausedTotal    time.Duration

	ctl    *Control
	cancel context.CancelFunc
	done   chan struct{}

	base                         float64
	pct                          float64
	mainOn                       bool
	mainLo                       float64 // where the main stage starts on the bar (0 = mainStart)
	totCopy, totSplit, totVerify float64
	dCopy, dSplit, dVerify       float64
	unitSamples                  []sample
	ioSamples                    []sample
	mainBegan                    time.Time
	copiedBytes                  float64
	finalSpeed                   float64
}

func NewJob(logOut io.Writer) *Job {
	return &Job{logOut: logOut, phase: "idle", status: ""}
}

// ---------------------------------------------------------------- logging

func (j *Job) logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	ts := time.Now().Format("15:04:05")
	j.mu.Lock()
	j.lines = append(j.lines, ts+"  "+line)
	if len(j.lines) > 600 {
		j.lines = j.lines[len(j.lines)-500:]
	}
	out := j.logOut
	j.mu.Unlock()
	if out != nil {
		fmt.Fprintf(out, "%s  %s\r\n", time.Now().Format("2006-01-02 15:04:05"), line)
	}
}

func (j *Job) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	j.logf("WARNING: %s", msg)
	j.mu.Lock()
	j.warns = append(j.warns, msg)
	j.mu.Unlock()
}

// -------------------------------------------------------------- progress

func (j *Job) setStages(items ...[2]string) {
	j.mu.Lock()
	j.stages = nil
	for _, it := range items {
		j.stages = append(j.stages, stage{Key: it[0], Name: it[1], State: "pending"})
	}
	j.mu.Unlock()
}

func (j *Job) stageState(key, state string) {
	j.mu.Lock()
	for i := range j.stages {
		if j.stages[i].Key == key {
			j.stages[i].State = state
		}
	}
	j.mu.Unlock()
}

func (j *Job) setStatus(s string) {
	j.mu.Lock()
	j.status = s
	j.mu.Unlock()
}

func (j *Job) setBase(p float64) {
	j.mu.Lock()
	if p > j.base {
		j.base = p
	}
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) setTotals(copyB, splitB, verifyB int64) {
	j.mu.Lock()
	j.totCopy, j.totSplit, j.totVerify = float64(copyB), float64(splitB), float64(verifyB)
	j.mainOn = true
	j.mainBegan = time.Now()
	j.unitSamples = nil
	j.ioSamples = nil
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) recalcLocked() {
	tot := j.totCopy + j.totSplit + j.totVerify
	p := j.base
	if j.mainOn && tot > 0 {
		f := (j.dCopy + j.dSplit + j.dVerify) / tot
		if f > 1 {
			f = 1
		}
		lo := mainStart
		if j.mainLo > 0 {
			lo = j.mainLo
		}
		p = lo + (mainEnd-lo)*f
		if j.base > p {
			p = j.base
		}
	}
	if p > j.pct {
		j.pct = p
	}
}

func (j *Job) pushSamples(now time.Time) {
	done := j.dCopy + j.dSplit + j.dVerify
	if n := len(j.unitSamples); n == 0 || now.Sub(j.unitSamples[n-1].t) >= 300*time.Millisecond {
		j.unitSamples = append(j.unitSamples, sample{now, done})
	}
	ioB := j.dCopy + j.dVerify
	if n := len(j.ioSamples); n == 0 || now.Sub(j.ioSamples[n-1].t) >= 300*time.Millisecond {
		j.ioSamples = append(j.ioSamples, sample{now, ioB})
	}
	cut := now.Add(-15 * time.Second)
	for len(j.unitSamples) > 2 && j.unitSamples[0].t.Before(cut) {
		j.unitSamples = j.unitSamples[1:]
	}
	for len(j.ioSamples) > 2 && j.ioSamples[0].t.Before(cut) {
		j.ioSamples = j.ioSamples[1:]
	}
}

func (j *Job) addCopy(n int64) {
	j.mu.Lock()
	j.dCopy += float64(n)
	j.copiedBytes += float64(n)
	j.pushSamples(time.Now())
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) addVerify(n int64) {
	j.mu.Lock()
	j.dVerify += float64(n)
	j.pushSamples(time.Now())
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) setSplit(done float64) {
	j.mu.Lock()
	if done > j.dSplit {
		j.dSplit = done
	}
	j.pushSamples(time.Now())
	j.recalcLocked()
	j.mu.Unlock()
}

// creep moves the progress bar slowly while an operation of unknown length runs.
func (j *Job) creep(from, to float64) (stop func()) {
	ch := make(chan struct{})
	go func() {
		p := from
		t := time.NewTicker(400 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ch:
				return
			case <-t.C:
				p += (to - p) * 0.05
				j.setBase(p)
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(ch) }) }
}

func windowRate(s []sample, win time.Duration) float64 {
	if len(s) < 2 {
		return 0
	}
	last := s[len(s)-1]
	first := s[0]
	for _, x := range s {
		if last.t.Sub(x.t) <= win {
			first = x
			break
		}
	}
	dt := last.t.Sub(first.t).Seconds()
	if dt < 0.8 {
		return 0
	}
	return (last.v - first.v) / dt
}

// ---------------------------------------------------------------- state

func (j *Job) elapsedLocked() time.Duration {
	if j.started.IsZero() {
		return 0
	}
	end := time.Now()
	if !j.ended.IsZero() {
		end = j.ended
	}
	d := end.Sub(j.started) - j.pausedTotal
	if !j.pausedAt.IsZero() {
		d -= time.Since(j.pausedAt)
	}
	if d < 0 {
		d = 0
	}
	return d
}

func (j *Job) Snapshot() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	paused := j.ctl != nil && j.phase == "running" && j.ctl.IsPaused()
	phase := j.phase
	if paused {
		phase = "paused"
	}
	speed := 0.0
	eta := -1
	if j.phase == "running" && !paused {
		speed = windowRate(j.ioSamples, 5*time.Second) / (1 << 20)
		tot := j.totCopy + j.totSplit + j.totVerify
		done := j.dCopy + j.dSplit + j.dVerify
		if j.mainOn && tot > done && time.Since(j.mainBegan) > 5*time.Second {
			if r := windowRate(j.unitSamples, 12*time.Second); r > 0 {
				eta = int((tot - done) / r)
			}
		}
	}
	lines := j.lines
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	st := make([]stage, len(j.stages))
	copy(st, j.stages)
	m := map[string]any{
		"phase":   phase,
		"stages":  st,
		"percent": j.pct,
		"status":  j.status,
		"speed":   speed,
		"eta":     eta,
		"elapsed": int(j.elapsedLocked().Seconds()),
		"error":   j.errMsg,
		"hint":    j.errHint,
		"detail":  j.errDetail,
		"warns":   append([]string(nil), j.warns...),
		"log":     append([]string(nil), lines...),
		"version": appVersion,
	}
	if j.phase == "done" {
		m["avg"] = j.finalSpeed
	}
	return m
}

// -------------------------------------------------------------- lifecycle

func (j *Job) Start(p Params) error {
	j.mu.Lock()
	if j.phase == "running" {
		j.mu.Unlock()
		return errors.New("a job is already running")
	}
	j.phase = "running"
	j.params = p
	j.stages = nil
	j.status = "Starting"
	j.errMsg, j.errHint, j.errDetail = "", "", ""
	j.warns = nil
	j.lines = nil
	j.started = time.Now()
	j.ended = time.Time{}
	j.pausedAt = time.Time{}
	j.pausedTotal = 0
	j.base, j.pct, j.mainOn, j.mainLo = 0, 0, false, 0
	j.totCopy, j.totSplit, j.totVerify = 0, 0, 0
	j.dCopy, j.dSplit, j.dVerify = 0, 0, 0
	j.unitSamples, j.ioSamples = nil, nil
	j.copiedBytes, j.finalSpeed = 0, 0
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	j.ctl = NewControl()
	ctl := j.ctl
	done := make(chan struct{})
	j.done = done
	j.mu.Unlock()

	go func() {
		err := j.execute(ctx, p, ctl)
		j.finish(ctx, err)
		close(done)
	}()
	return nil
}

func (j *Job) finish(ctx context.Context, err error) {
	j.mu.Lock()
	j.ended = time.Now()
	switch {
	case err == nil:
		j.phase = "done"
		j.status = "Ready to use"
		j.pct = 100
		for i := range j.stages {
			j.stages[i].State = "done"
		}
		el := j.elapsedLocked().Seconds()
		if el > 0 {
			j.finalSpeed = (j.copiedBytes + j.totSplit) / el / (1 << 20) // the split install.wim is data written too
		}
	case ctx.Err() != nil:
		j.phase = "idle"
		j.status = "Stopped"
		j.pct = 0
		j.stages = nil
	default:
		j.phase = "error"
		var ae *AppError
		if errors.As(err, &ae) {
			j.errMsg, j.errHint, j.errDetail = ae.Msg, ae.Hint, ae.Detail
		} else {
			j.errMsg = err.Error()
		}
		j.status = "Error"
	}
	phase, em, ed := j.phase, j.errMsg, j.errDetail
	j.mu.Unlock()
	switch phase {
	case "done":
		j.logf("Finished successfully in %s", fmtDur(int(j.snapshotElapsed().Seconds())))
	case "error":
		j.logf("ERROR: %s %s", em, ed)
	default:
		j.logf("Stopped by the user")
	}
}

func (j *Job) snapshotElapsed() time.Duration {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.elapsedLocked()
}

func (j *Job) waitDone(done chan struct{}) {
	select {
	case <-done:
	case <-time.After(20 * time.Second):
	}
}

func (j *Job) Stop() {
	j.mu.Lock()
	running := j.phase == "running"
	cancel, done := j.cancel, j.done
	j.mu.Unlock()
	if !running || cancel == nil {
		return
	}
	cancel()
	j.waitDone(done)
}

func (j *Job) Reset() {
	j.mu.Lock()
	if j.phase == "done" || j.phase == "error" {
		j.phase = "idle"
		j.stages = nil
		j.pct = 0
		j.status = ""
		j.errMsg, j.errHint, j.errDetail = "", "", ""
		j.warns = nil
	}
	j.mu.Unlock()
}

func (j *Job) Restart() error {
	j.mu.Lock()
	p := j.params
	j.mu.Unlock()
	j.Stop()
	return j.Start(p)
}

func (j *Job) Pause() {
	j.mu.Lock()
	ctl := j.ctl
	ok := j.phase == "running" && ctl != nil && !ctl.IsPaused()
	if ok {
		j.pausedAt = time.Now()
	}
	j.mu.Unlock()
	if ok {
		j.logf("Paused")
		ctl.Pause()
	}
}

func (j *Job) Resume() {
	j.mu.Lock()
	ctl := j.ctl
	ok := j.phase == "running" && ctl != nil && ctl.IsPaused()
	if ok && !j.pausedAt.IsZero() {
		j.pausedTotal += time.Since(j.pausedAt)
		j.pausedAt = time.Time{}
	}
	j.mu.Unlock()
	if ok {
		j.logf("Resumed")
		ctl.Resume()
	}
}

func (j *Job) Running() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.phase == "running"
}

// ----------------------------------------------------------------- work

func scanISO(root string) (items []*fileItem, dirs []string, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, e := filepath.Rel(root, path)
		if e != nil || rel == "." {
			return e
		}
		if d.IsDir() {
			dirs = append(dirs, rel)
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		items = append(items, &fileItem{rel: rel, src: path, size: info.Size()})
		return nil
	})
	return
}

func isRel(it *fileItem, name string) bool {
	return strings.EqualFold(filepath.ToSlash(it.rel), name)
}

func pickTemp(need int64, usbRoot, iso string) string {
	for _, d := range platTempCandidates(iso) {
		if d == "" {
			continue
		}
		if platSameVolume(d, usbRoot) {
			continue
		}
		if free, err := platFreeSpace(d); err == nil && free >= need {
			return d
		}
	}
	return ""
}

func (j *Job) execute(ctx context.Context, p Params, ctl *Control) (err error) {
	defer func() {
		if r := recover(); r != nil {
			j.logf("PANIC: %v\n%s", r, debug.Stack())
			err = &AppError{Msg: "Unexpected internal error", Detail: fmt.Sprint(r)}
		}
	}()

	useSplit := p.Mode != "bios"
	var stg [][2]string
	j.logf("%s %s", appName, appVersion)
	j.logf("ISO: %s", p.ISO)
	j.logf("Target: Disk %d (%s, %s)  mode=%s verify=%v fullFormat=%v", p.Disk, p.DiskName, humanSize(p.DiskSize), p.Mode, p.Verify, p.FullFormat)
	if p.Mode == "data" {
		return j.executeData(ctx, p, ctl)
	}
	if p.Mode == "multi" {
		return j.executeMulti(ctx, p, ctl)
	}

	// ---------- 1. checks (nothing is erased before the ISO has been validated)
	j.setStages([2]string{"prepare", "Prepare"}, [2]string{"copy", "Copy"}, [2]string{"boot", "Boot"})
	j.stageState("prepare", "active")
	j.setStatus("Checking ISO and USB drive")
	j.setBase(1)

	st, serr := os.Stat(p.ISO)
	if serr != nil || st.IsDir() {
		return userErr("ISO file not found", p.ISO)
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
		return userErr("Refusing to erase a system disk", "Choose a removable USB drive.")
	}
	if p.DiskSize > 0 && absDiff(disk.Size, p.DiskSize) > 4<<20 {
		return userErr("The USB drive changed since you selected it", "Press refresh and choose the drive again.")
	}
	for _, l := range strings.Split(disk.Letters, ",") {
		if l != "" && len(p.ISO) > 1 && strings.EqualFold(p.ISO[:1], l) && p.ISO[1] == ':' {
			return userErr("The ISO file is stored on the USB drive you chose", "Move the ISO to another drive first, because the USB drive will be erased.")
		}
	}
	if err := ctl.Wait(ctx); err != nil {
		return err
	}

	// ---------- 2. mount + scan the ISO
	j.setStatus("Reading the ISO")
	isoRoot, mountedByUs, merr := platMountISO(ctx, p.ISO)
	if merr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return wrapErr("Could not mount the ISO", merr)
	}
	if mountedByUs {
		defer platDismountISO(context.Background(), p.ISO)
	}
	j.logf("ISO mounted at %s", isoRoot)
	j.setBase(2)

	items, dirs, serr2 := scanISO(isoRoot)
	if serr2 != nil {
		return wrapErr("Could not read the files inside the ISO", serr2)
	}
	var wim *fileItem
	var hasBootWim, hasInstall bool
	var total int64
	for _, it := range items {
		total += it.size
		switch {
		case isRel(it, "sources/install.wim"):
			wim = it
			hasInstall = true
		case isRel(it, "sources/install.esd"), isRel(it, "sources/install.swm"):
			hasInstall = true
		case isRel(it, "sources/boot.wim"):
			hasBootWim = true
		}
	}
	if !hasBootWim || !hasInstall {
		return userErr("This does not look like a Windows installation ISO", "sources\\boot.wim or sources\\install.wim is missing.")
	}
	hasEFI, modern := false, false
	for _, it := range items {
		if isRel(it, "efi/boot/bootx64.efi") {
			hasEFI = true
		}
		if isRel(it, "sources/setuphost.exe") {
			modern = true // Windows 10 / 11 setup
		}
	}
	if !hasEFI && p.Mode == "gpt" {
		return userErr("This ISO has no UEFI boot loader", "efi\\boot\\bootx64.efi is missing (typical for Windows 7). Choose the UEFI + Legacy or Legacy drive type instead.")
	}
	if !hasEFI && p.Mode != "bios" {
		j.warn("This ISO has no UEFI boot loader (typical for Windows 7), so the drive will start in Legacy BIOS mode only.")
	}
	needSplit, needConvert := false, false
	var esd *fileItem
	var convW int64 // progress weight of the ESD -> WIM conversion
	if useSplit {
		for _, it := range items {
			if it.size > fat32Max {
				isEsd := isRel(it, "sources/install.esd") && wim == nil
				if it == wim && !p.ProOnly {
					needSplit = true
					continue
				}
				if isEsd || (it == wim && p.ProOnly) {
					// install.esd cannot be split directly (and "Pro only" needs a new image): export the
					// wanted image(s) to a temporary WIM first, then split that
					esd, needConvert, needSplit = it, true, true
					est := it.size
					if isEsd {
						est = it.size / 2 * 3
					}
					if p.ProOnly && est > 5<<30 {
						est = 5 << 30
					}
					wim = &fileItem{rel: "sources/install.wim", size: est}
					convW = it.size
					j.logf("%s is larger than 4 GB: it will be converted to install.wim and split (extra time)", filepath.Base(it.rel))
					continue
				}
				return userErr("A file in the ISO is larger than 4 GB: "+it.rel,
					"FAT32 cannot hold it. Open Options and choose the NTFS (BIOS only) mode instead.")
			}
		}
	}
	// minimum size check
	capacity := disk.Size
	if useSplit && capacity > 32000<<20 {
		capacity = 32000 << 20
	}
	need := total
	if needConvert {
		need = total - esd.size + wim.size // the converted image replaces the ESD
	}
	if need+96<<20 > capacity {
		return userErr("The USB drive is too small for this ISO",
			fmt.Sprintf("The ISO needs about %s, the drive offers %s.", humanSize(need), humanSize(capacity)))
	}
	if needConvert {
		stg = [][2]string{{"prepare", "Prepare"}, {"copy", "Copy"}, {"convert", "Convert"}, {"split", "Split"}, {"boot", "Boot"}}
	} else if needSplit {
		stg = [][2]string{{"prepare", "Prepare"}, {"copy", "Copy"}, {"split", "Split"}, {"boot", "Boot"}}
	} else {
		stg = [][2]string{{"prepare", "Prepare"}, {"copy", "Copy"}, {"boot", "Boot"}}
	}
	if p.Verify {
		stg = append(stg, [2]string{"verify", "Verify"})
	}
	j.setStages(stg...)
	j.stageState("prepare", "active")
	j.logf("ISO contains %d files, %s%s", len(items), humanSize(total), map[bool]string{true: " (install.wim is larger than 4 GB and will be split)", false: ""}[needSplit])
	if err := ctl.Wait(ctx); err != nil {
		return err
	}

	// ---------- 3. partition + format
	j.setStatus("Formatting the USB drive")
	fsName := "fat32"
	if p.Mode == "bios" {
		fsName = "ntfs"
	}
	scheme := "mbr"
	if p.Mode == "gpt" {
		scheme = "gpt"
	}
	j.logf("Erasing Disk %d and creating a %s + %s partition", disk.Number, strings.ToUpper(scheme), strings.ToUpper(fsName))
	stop := j.creep(2, 7)
	root, ferr := platPrepareDisk(ctx, disk.Number, disk.Size, scheme, fsName, p.FullFormat, driveLabel(isoWindowsTag(isoRoot, p.ISO)), j.logf)
	stop()
	if ferr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return wrapErr("Could not format the USB drive", ferr)
	}
	j.logf("USB drive ready as %s", root)
	if ents, e := os.ReadDir(root); e == nil {
		for _, en := range ents {
			switch strings.ToLower(en.Name()) {
			case "system volume information", "$recycle.bin", ".xboot-test.tmp":
			default:
				return userErr("The USB drive was not erased properly",
					"Unplug the drive, plug it in again (another USB port may help) and press Restart.")
			}
		}
	}
	j.setBase(7)

	cp := &copier{j: j, ctx: ctx, ctl: ctl, root: root, crc: p.Verify}
	if free, e := platFreeSpace(root); e == nil && free < total+16<<20 {
		return userErr("The formatted drive has too little free space",
			fmt.Sprintf("Needed %s, available %s.", humanSize(total), humanSize(free)))
	}
	j.setStatus("Testing the drive")
	if err := cp.probe(); err != nil {
		return err
	}
	j.setBase(mainStart)
	j.stageState("prepare", "done")

	// ---------- 4. directories
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return wrapErr("Cannot create folder "+d+" on the USB drive", err)
		}
	}

	// ---------- 5. plan the copy
	var itemsB []*fileItem
	var sizeB int64
	for _, it := range items {
		if needSplit && (it == wim || it == esd) {
			continue
		}
		itemsB = append(itemsB, it)
		sizeB += it.size
	}
	sort.SliceStable(itemsB, func(a, b int) bool { return itemsB[a].size < itemsB[b].size })

	var splitDir string
	var convTmp string // temporary folder that holds the converted install.wim
	useTemp := false
	if needConvert {
		base := pickTemp(wim.size+512<<20, root, p.ISO)
		if base == "" {
			return userErr("Not enough free space to convert install.esd",
				fmt.Sprintf("Converting needs about %s of free space on a hard drive (for example C:). Free some space and press Restart.", humanSize(wim.size+512<<20)))
		}
		convTmp = filepath.Join(base, fmt.Sprintf("xboot-convert-%d", os.Getpid()))
		if e := os.MkdirAll(convTmp, 0o755); e != nil {
			return wrapErr("Cannot create a temporary folder", e)
		}
		defer os.RemoveAll(convTmp)
		splitDir = filepath.Join(root, "sources") // the split parts go straight to the USB drive
		j.logf("Converting install.esd to install.wim in %s, then splitting it onto the USB drive", convTmp)
	} else if needSplit {
		if base := pickTemp(wim.size+256<<20, root, p.ISO); base != "" {
			splitDir = filepath.Join(base, fmt.Sprintf("xboot-split-%d", os.Getpid()))
			if e := os.MkdirAll(splitDir, 0o755); e == nil {
				useTemp = true
				defer os.RemoveAll(splitDir)
			}
		}
		if useTemp {
			j.logf("Splitting install.wim in %s while the other files are copied (parallel mode)", splitDir)
		} else {
			splitDir = filepath.Join(root, "sources")
			j.logf("Not enough temporary space, splitting install.wim directly on the USB drive (slower)")
		}
	}

	var totCopy, totSplit, totVerify int64
	totCopy = sizeB
	if needSplit {
		totSplit = convW + wim.size
		if useTemp {
			totCopy += wim.size
		}
	}
	if p.Verify {
		totVerify = sizeB
		if needSplit && useTemp {
			totVerify += wim.size
		}
	}
	j.setTotals(totCopy, totSplit, totVerify)

	// ---------- 6. copy (+ split in parallel)
	j.stageState("copy", "active")
	j.setStatus("Copying Windows files")
	splitErr := make(chan error, 1)
	var convSize atomic.Int64
	if needSplit {
		if needConvert {
			j.stageState("convert", "active")
		} else {
			j.stageState("split", "active")
		}
		sctx, scancel := context.WithCancel(ctx)
		splitExited := make(chan struct{})
		go func() {
			defer close(splitExited)
			defer func() {
				if r := recover(); r != nil {
					splitErr <- &AppError{Msg: "Unexpected error while splitting install.wim", Detail: fmt.Sprint(r)}
				}
			}()
			dst := filepath.Join(splitDir, "install.swm")
			src := wim.src
			wsize := float64(wim.size)
			base := 0.0
			if needConvert {
				tmpWim := filepath.Join(convTmp, "install.wim")
				j.setStatus("Converting install.esd (this is the slow part)")
				cw := float64(convW)
				names, e := platExportESD(sctx, ctl, esd.src, tmpWim, p.ProOnly, func(pct float64) { j.setSplit(pct / 100 * cw) })
				if e == nil {
					j.logf("Editions on the drive: %s", strings.Join(names, ", "))
					for _, n := range names {
						if p.ProOnly && !proEntRe.MatchString(n) {
							j.warn("No plain \"Windows Pro\" or \"Windows Enterprise\" edition was found in this ISO, so all editions were kept.")
							break
						}
					}
				}
				if e != nil {
					splitErr <- convertErr(e)
					return
				}
				fi, e := os.Stat(tmpWim)
				if e != nil {
					splitErr <- e
					return
				}
				src, wsize, base = tmpWim, float64(fi.Size()), cw
				convSize.Store(fi.Size())
				j.logf("install.esd converted: %s", humanSize(fi.Size()))
				j.stageState("convert", "done")
				j.stageState("split", "active")
				j.setStatus("Splitting install.wim")
			}
			e := platSplitWim(sctx, ctl, src, dst, 3800, func(pct float64) { j.setSplit(base + pct/100*wsize) })
			if e == nil {
				j.setSplit(base + wsize)
			}
			splitErr <- e
		}()
		// DISM reports its progress only in coarse steps, so also follow the size of
		// the parts it has written: that moves smoothly from 0 to 100 %.
		go func() {
			t := time.NewTicker(400 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-splitExited:
					return
				case <-sctx.Done():
					return
				case <-t.C:
					var written int64
					if ents, e := os.ReadDir(splitDir); e == nil {
						for _, en := range ents {
							if strings.HasSuffix(strings.ToLower(en.Name()), ".swm") {
								if fi, e := en.Info(); e == nil {
									written += fi.Size()
								}
							}
						}
					}
					if written > 0 {
						ws := float64(wim.size)
						base := 0.0
						if needConvert {
							cs := convSize.Load()
							if cs == 0 {
								continue // still converting
							}
							ws, base = float64(cs), float64(convW)
						}
						if f := float64(written); f < ws*0.995 {
							j.setSplit(base + f)
						}
					}
				}
			}
		}()
		// Whatever happens next (error, stop), make sure DISM is not left running
		// before the temporary folder is removed.
		defer func() {
			scancel()
			select {
			case <-splitExited:
			case <-time.After(15 * time.Second):
			}
		}()
	}

	if err := cp.copyItems(itemsB); err != nil {
		return err
	}
	j.logf("Copied %d files", len(itemsB))
	allVerify := append([]*fileItem(nil), itemsB...)

	if needSplit {
		j.setStatus("Splitting install.wim")
		var serr error
		select {
		case serr = <-splitErr:
		case <-ctx.Done():
			return ctx.Err()
		}
		if serr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			var ce *convertError
			if errors.As(serr, &ce) {
				return wrapErr("Converting the Windows image failed", ce.err)
			}
			return wrapErr("Splitting install.wim failed", serr)
		}
		j.logf("install.wim split finished")
		j.stageState("split", "done")
		if useTemp {
			j.setStatus("Copying install.swm parts")
			ents, e := os.ReadDir(splitDir)
			if e != nil {
				return wrapErr("Cannot read the split image folder", e)
			}
			var itemsC []*fileItem
			for _, en := range ents {
				name := en.Name()
				if en.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".swm") {
					continue
				}
				info, e := en.Info()
				if e != nil {
					return wrapErr("Cannot read "+name, e)
				}
				itemsC = append(itemsC, &fileItem{rel: filepath.Join("sources", name), src: filepath.Join(splitDir, name), size: info.Size()})
			}
			if len(itemsC) == 0 {
				return userErr("Splitting install.wim produced no files", "")
			}
			sort.SliceStable(itemsC, func(a, b int) bool { return itemsC[a].rel < itemsC[b].rel })
			if err := cp.copyItems(itemsC); err != nil {
				return err
			}
			j.logf("Copied %d install.swm parts", len(itemsC))
			allVerify = append(allVerify, itemsC...)
		} else {
			j.logf("install.swm parts were written straight to the USB drive")
		}
	}
	j.stageState("copy", "done")
	if err := ctl.Wait(ctx); err != nil {
		return err
	}
	if err := quickCheck(root, allVerify); err != nil {
		return err
	}
	j.logf("Quick check passed for %d files", len(allVerify))
	if setupOptsOn(p) {
		if langs := isoUILanguages(isoRoot); modern && len(langs) > 1 {
			// An answer file makes Windows Setup skip its language chooser and
			// start in the default language, so multi-language ISOs keep their
			// chooser and the setup options are left out.
			j.warn("This ISO has %d setup languages (%s). The Windows setup options were skipped so the language choice stays.", len(langs), strings.Join(langs, ", "))
		} else if modern {
			writeAnswerFile(root, p, j)
		} else {
			j.warn("The Windows setup options only work with Windows 10 / 11 ISOs, so they were skipped.")
		}
	}

	// ---------- 7. boot code
	j.stageState("boot", "active")
	j.setStatus("Writing boot code")
	if p.Mode == "gpt" {
		j.logf("UEFI-only drive: no Legacy boot code needed")
	} else if e := platBootCode(ctx, isoRoot, root); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		j.warn("Legacy BIOS boot code could not be written (%v). UEFI boot will still work.", e)
	} else {
		j.logf("Boot code written")
	}
	platFlushVolume(root)
	j.stageState("boot", "done")

	// ---------- 8. optional verification
	if p.Verify {
		j.stageState("verify", "active")
		j.setStatus("Verifying files on the USB drive")
		if err := cp.verify(allVerify); err != nil {
			return err
		}
		j.logf("Verification passed for %d files", len(allVerify))
		j.stageState("verify", "done")
	}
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

// executeData turns the drive into a plain, non-bootable exFAT data drive.
func (j *Job) executeData(ctx context.Context, p Params, ctl *Control) error {
	j.setStages([2]string{"prepare", "Prepare"}, [2]string{"format", "Format"})
	j.stageState("prepare", "active")
	j.setStatus("Checking the USB drive")
	j.setBase(1)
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
		return userErr("Refusing to erase a system disk", "Choose a removable USB drive.")
	}
	if p.DiskSize > 0 && absDiff(disk.Size, p.DiskSize) > 4<<20 {
		return userErr("The USB drive changed since you selected it", "Press refresh and choose the drive again.")
	}
	if err := ctl.Wait(ctx); err != nil {
		return err
	}
	j.stageState("prepare", "done")
	j.stageState("format", "active")
	j.setStatus("Formatting the USB drive")
	j.logf("Erasing Disk %d and creating one exFAT partition (data drive, not bootable)", disk.Number)
	stop := j.creep(2, 95)
	root, ferr := platPrepareDisk(ctx, disk.Number, disk.Size, "mbr", "exfat", p.FullFormat, "DATA", j.logf)
	stop()
	if ferr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return wrapErr("Could not format the USB drive", ferr)
	}
	j.logf("USB drive ready as %s", root)
	platFlushVolume(root)
	j.stageState("format", "done")
	if p.Eject {
		j.setStatus("Ejecting the drive")
		if e := platEject(root); e != nil {
			j.warn("The drive could not be ejected automatically (%v). Use 'Safely remove hardware' before unplugging it.", e)
		}
	}
	j.setBase(99)
	return nil
}

// convertError marks a failure of the ESD -> WIM conversion (not of the split).
type convertError struct{ err error }

func (c *convertError) Error() string { return c.err.Error() }
func convertErr(e error) error {
	if e == nil || errors.Is(e, context.Canceled) {
		return e
	}
	return &convertError{e}
}
