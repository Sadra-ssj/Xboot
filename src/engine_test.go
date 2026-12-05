//go:build !windows

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeRand(t *testing.T, path string, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	rand.Read(b)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return b
}

func fakeISO(t *testing.T, bigOther bool) (isoFile, root string, wim []byte) {
	dir := t.TempDir()
	root = filepath.Join(dir, "isoroot")
	writeRand(t, filepath.Join(root, "sources", "boot.wim"), 300_000)
	wim = writeRand(t, filepath.Join(root, "sources", "install.wim"), 3_500_000)
	writeRand(t, filepath.Join(root, "efi", "boot", "bootx64.efi"), 20_000)
	writeRand(t, filepath.Join(root, "boot", "bootsect.exe"), 10_000)
	writeRand(t, filepath.Join(root, "bootmgr"), 400_000)
	writeRand(t, filepath.Join(root, "sources", "setuphost.exe"), 5_000)
	for i := 0; i < 40; i++ {
		writeRand(t, filepath.Join(root, "support", "d", string(rune('a'+i%5)), "f"+string(rune('A'+i))+".bin"), 1000+i*977)
	}
	if bigOther {
		writeRand(t, filepath.Join(root, "sources", "extra.dat"), 2_000_000)
	}
	isoFile = filepath.Join(dir, "win.iso")
	os.WriteFile(isoFile, []byte("x"), 0o644)
	return
}

func runJob(t *testing.T, p Params) *Job {
	j := NewJob(os.Stderr)
	if err := j.Start(p); err != nil {
		t.Fatal(err)
	}
	select {
	case <-j.done:
	case <-time.After(60 * time.Second):
		t.Fatal("job timed out")
	}
	return j
}

func phaseOf(j *Job) string { s := j.Snapshot(); p, _ := s["phase"].(string); return p }

func TestSplitAndCopyAndVerify(t *testing.T) {
	old := fat32Max
	fat32Max = 1 << 20
	defer func() { fat32Max = old }()
	iso, root, wim := fakeISO(t, false)
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	t.Setenv("XBOOT_DEV_PART", "1000000")
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi", Verify: true})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s snapshot=%v", p, j.Snapshot())
	}
	// every file except install.wim must be identical
	n := 0
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == filepath.Join("sources", "install.wim") {
			return nil
		}
		a, _ := os.ReadFile(p)
		b, e := os.ReadFile(filepath.Join(usb, rel))
		if e != nil || !bytes.Equal(a, b) {
			t.Errorf("mismatch or missing: %s (%v)", rel, e)
		}
		n++
		return nil
	})
	if _, err := os.Stat(filepath.Join(usb, "sources", "install.wim")); err == nil {
		t.Error("install.wim must not be copied to FAT32")
	}
	// swm parts re-joined equal the wim
	var joined []byte
	for i := 1; ; i++ {
		name := "install.swm"
		if i > 1 {
			name = "install" + itoa(i) + ".swm"
		}
		b, err := os.ReadFile(filepath.Join(usb, "sources", name))
		if err != nil {
			break
		}
		if len(b) > 1<<20 {
			t.Errorf("part %s too big: %d", name, len(b))
		}
		joined = append(joined, b...)
	}
	if !bytes.Equal(joined, wim) {
		t.Errorf("split parts do not rebuild install.wim (%d vs %d bytes)", len(joined), len(wim))
	}
	t.Logf("%d files compared, %d split bytes", n, len(joined))
}

func itoa(i int) string {
	return string([]byte{byte('0' + i/10%10), byte('0' + i%10)})[map[bool]int{true: 1, false: 0}[i < 10]:]
}

func TestRefusesOversizedNonWimBeforeErasing(t *testing.T) {
	old := fat32Max
	fat32Max = 1 << 20
	defer func() { fat32Max = old }()
	iso, root, _ := fakeISO(t, true) // install.esd 2 MB > limit
	usb := filepath.Join(t.TempDir(), "usb")
	os.MkdirAll(usb, 0o755)
	canary := filepath.Join(usb, "keep.txt")
	os.WriteFile(canary, []byte("precious"), 0o644)
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi"})
	if p := phaseOf(j); p != "error" {
		t.Fatalf("expected error, got %s", p)
	}
	if _, err := os.Stat(canary); err != nil {
		t.Error("the drive was erased even though the ISO was refused")
	}
}

func TestRefusesSystemDisk(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", filepath.Join(t.TempDir(), "usb"))
	j := runJob(t, Params{ISO: iso, Disk: 0, DiskSize: 500107862016, Mode: "uefi"})
	if p := phaseOf(j); p != "error" {
		t.Fatalf("expected error for system disk, got %s", p)
	}
}

func TestFormatFailureIsReported(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", filepath.Join(t.TempDir(), "usb"))
	t.Setenv("XBOOT_DEV_FAIL", "format")
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi"})
	if p := phaseOf(j); p != "error" {
		t.Fatalf("expected error, got %s", p)
	}
}

func TestPauseResumeAndRestart(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	t.Setenv("XBOOT_DEV_MBPS", "2")
	j := NewJob(os.Stderr)
	p := Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi"}
	if err := j.Start(p); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	j.Pause()
	time.Sleep(300 * time.Millisecond)
	if got := phaseOf(j); got != "paused" && got != "running" {
		t.Fatalf("unexpected phase while paused: %s", got)
	}
	j.Resume()
	if err := j.Restart(); err != nil {
		t.Logf("restart: %v", err)
	}
	t.Setenv("XBOOT_DEV_MBPS", "")
	select {
	case <-j.done:
	case <-time.After(90 * time.Second):
		t.Fatal("timed out after restart")
	}
	if got := phaseOf(j); got != "done" {
		t.Fatalf("after restart phase=%s %v", got, j.Snapshot())
	}
}

func TestWin11BypassEjectAndUEFIWarning(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	os.Remove(filepath.Join(root, "efi", "boot", "bootx64.efi")) // like a Windows 7 ISO
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi", Win11Bypass: true, Eject: true})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s %v", p, j.Snapshot())
	}
	b, err := os.ReadFile(filepath.Join(usb, "autounattend.xml"))
	if err != nil || !bytes.Contains(b, []byte("BypassTPMCheck")) || !bytes.Contains(b, []byte("BypassSecureBootCheck")) {
		t.Fatalf("autounattend.xml missing or incomplete: %v", err)
	}
	warns, _ := j.Snapshot()["warns"].([]string)
	found := false
	for _, w := range warns {
		if bytes.Contains([]byte(w), []byte("no UEFI boot loader")) {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a 'no UEFI boot loader' warning, got %v", warns)
	}
}

func TestBypassNeverOverwritesISOAnswerFile(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	mine := writeRand(t, filepath.Join(root, "autounattend.xml"), 321)
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi", Win11Bypass: true})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s", p)
	}
	got, _ := os.ReadFile(filepath.Join(usb, "autounattend.xml"))
	if !bytes.Equal(got, mine) {
		t.Error("the ISO's own autounattend.xml was overwritten")
	}
}

func TestQuickCheckDetectsTruncatedFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.bin"), []byte("12345"), 0o644)
	if err := quickCheck(dir, []*fileItem{{rel: "a.bin", size: 5}}); err != nil {
		t.Fatal(err)
	}
	if err := quickCheck(dir, []*fileItem{{rel: "a.bin", size: 9}}); err == nil {
		t.Error("size mismatch not detected")
	}
	if err := quickCheck(dir, []*fileItem{{rel: "missing.bin", size: 1}}); err == nil {
		t.Error("missing file not detected")
	}
}

func TestAnswerFileIsValidXML(t *testing.T) {
	for _, p := range []Params{
		{Win11Bypass: true},
		{SkipMSA: true, NoBitLocker: true},
		{LocalUser: `A&B <"x">`, Locale: "fa-IR", NoPrivacy: true},
		{Win11Bypass: true, SkipMSA: true, LocalUser: "Jik", Locale: "en-US", NoPrivacy: true, NoBitLocker: true},
	} {
		s := buildAnswerFile(p)
		var v struct{ XMLName xml.Name }
		if err := xml.Unmarshal([]byte(s), &v); err != nil {
			t.Fatalf("%+v: invalid XML: %v\n%s", p, err, s)
		}
	}
	full := buildAnswerFile(Params{Win11Bypass: true, SkipMSA: true, LocalUser: "Jik", NoBitLocker: true})
	for _, w := range []string{"BypassTPMCheck", "BypassNRO", "PreventDeviceEncryption", "<Name>Jik</Name>", "HideWirelessSetupInOOBE", "HideLocalAccountScreen"} {
		if !strings.Contains(full, w) {
			t.Errorf("missing %s", w)
		}
	}
}

func TestSetupOptionsSkippedOnOldISO(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	os.Remove(filepath.Join(root, "sources", "setuphost.exe"))
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi", SkipMSA: true})
	if phaseOf(j) != "done" {
		t.Fatalf("%v", j.Snapshot())
	}
	if _, err := os.Stat(filepath.Join(usb, "autounattend.xml")); err == nil {
		t.Error("answer file written for a non-Windows-10/11 ISO")
	}
}

func TestDataDriveMode(t *testing.T) {
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_USB", usb)
	j := runJob(t, Params{Disk: 2, DiskSize: 30752636928, Mode: "data"})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s %v", p, j.Snapshot())
	}
	j2 := runJob(t, Params{Disk: 0, DiskSize: 500107862016, Mode: "data"})
	if p := phaseOf(j2); p != "error" {
		t.Fatalf("system disk not refused: %s", p)
	}
}

func TestEsdIsConvertedAndSplit(t *testing.T) {
	old := fat32Max
	fat32Max = 1 << 20
	defer func() { fat32Max = old }()
	iso, root, _ := fakeISO(t, false)
	os.Remove(filepath.Join(root, "sources", "install.wim"))
	esd := writeRand(t, filepath.Join(root, "sources", "install.esd"), 2_500_000)
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	t.Setenv("XBOOT_DEV_PART", "1000000")
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "uefi"})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s %v", p, j.Snapshot())
	}
	var got []byte
	for _, n := range []string{"install.swm", "install2.swm", "install3.swm"} {
		b, err := os.ReadFile(filepath.Join(usb, "sources", n))
		if err != nil {
			t.Fatalf("missing %s: %v", n, err)
		}
		got = append(got, b...)
	}
	if !bytes.Equal(got, esd) {
		t.Error("converted + split image does not match the ESD content")
	}
	if _, err := os.Stat(filepath.Join(usb, "sources", "install.esd")); err == nil {
		t.Error("install.esd must not be copied to FAT32")
	}
}

func TestUEFIOnlyModeHasNoLegacyBootAndRefusesIsoWithoutEFI(t *testing.T) {
	iso, root, _ := fakeISO(t, false)
	usb := filepath.Join(t.TempDir(), "usb")
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	t.Setenv("XBOOT_DEV_USB", usb)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "gpt"})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s %v", p, j.Snapshot())
	}
	if _, err := os.Stat(filepath.Join(usb, "efi", "boot", "bootx64.efi")); err != nil {
		t.Fatalf("UEFI loader was not copied: %v", err)
	}
	os.Remove(filepath.Join(root, "efi", "boot", "bootx64.efi"))
	os.WriteFile(filepath.Join(usb, "marker"), []byte("keep"), 0o644)
	j2 := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "gpt"})
	if p := phaseOf(j2); p != "error" {
		t.Fatalf("an ISO without UEFI loader must be refused in UEFI-only mode, phase=%s", p)
	}
	if _, err := os.Stat(filepath.Join(usb, "marker")); err != nil {
		t.Fatalf("the drive was erased before the ISO was refused")
	}
}

func multiEnv(t *testing.T) (vt, pkg string) {
	vt = filepath.Join(t.TempDir(), "ventoydata")
	pkg = filepath.Join(t.TempDir(), "pkg")
	os.MkdirAll(filepath.Join(pkg, "ventoy"), 0o755)
	os.WriteFile(filepath.Join(pkg, "Ventoy2Disk.exe"), []byte("MZ"), 0o644)
	t.Setenv("XBOOT_DEV_VENTOY", vt)
	t.Setenv("XBOOT_VENTOY_DIR", pkg)
	return
}

func TestMultiISOInstallThenAddWithoutErasing(t *testing.T) {
	vt, _ := multiEnv(t)
	dir := t.TempDir()
	a := filepath.Join(dir, "a.iso")
	b := filepath.Join(dir, "b.iso")
	da := writeRand(t, a, 3_000_000)
	writeRand(t, b, 1_000_000)
	j := runJob(t, Params{ISO: a, Disk: 2, DiskSize: 30752636928, Mode: "multi", Verify: true})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("first run: phase=%s %v", p, j.Snapshot())
	}
	got, err := os.ReadFile(filepath.Join(vt, "a.iso"))
	if err != nil || !bytes.Equal(got, da) {
		t.Fatalf("ISO was not copied correctly: %v", err)
	}
	// second run: Ventoy is already there, so nothing is erased and the first ISO stays
	j2 := runJob(t, Params{ISO: b, Disk: 2, DiskSize: 30752636928, Mode: "multi"})
	if p := phaseOf(j2); p != "done" {
		t.Fatalf("second run: phase=%s %v", p, j2.Snapshot())
	}
	if _, err := os.Stat(filepath.Join(vt, "a.iso")); err != nil {
		t.Fatalf("the first ISO was lost: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vt, "b.iso")); err != nil {
		t.Fatalf("the second ISO is missing: %v", err)
	}
	// same file again: skipped with a note; a different file with the same name: saved under a new name
	j3 := runJob(t, Params{ISO: b, Disk: 2, DiskSize: 30752636928, Mode: "multi"})
	if p := phaseOf(j3); p != "done" {
		t.Fatalf("third run: phase=%s", p)
	}
	other := filepath.Join(t.TempDir(), "b.iso")
	writeRand(t, other, 1_500_000)
	j4 := runJob(t, Params{ISO: other, Disk: 2, DiskSize: 30752636928, Mode: "multi"})
	if p := phaseOf(j4); p != "done" {
		t.Fatalf("fourth run: phase=%s", p)
	}
	if _, err := os.Stat(filepath.Join(vt, "b (2).iso")); err != nil {
		t.Fatalf("a different ISO with the same name must get a new name: %v", err)
	}
}

func TestMultiISOWindowsOptionsAreRegisteredWithoutLosingOldConfig(t *testing.T) {
	vt, _ := multiEnv(t)
	os.MkdirAll(filepath.Join(vt, "ventoy"), 0o755)
	os.WriteFile(filepath.Join(vt, ".vtoy-installed"), nil, 0o644)
	os.MkdirAll(filepath.Join(vt, "ventoy"), 0o755)
	os.WriteFile(filepath.Join(vt, "ventoy", multiMarker), nil, 0o644)
	old := `{"control":[{"VTOY_DEFAULT_MENU_MODE":"1"}],"auto_install":[{"image":"/other.iso","template":["/ventoy/script/x.xml"]}]}`
	os.WriteFile(filepath.Join(vt, "ventoy", "ventoy.json"), []byte(old), 0o644)
	_, root, _ := fakeISO(t, false)
	t.Setenv("XBOOT_DEV_ISOROOT", root)
	iso := filepath.Join(t.TempDir(), "Win 11 (x64).iso")
	writeRand(t, iso, 2_000_000)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "multi", Win11Bypass: true})
	if p := phaseOf(j); p != "done" {
		t.Fatalf("phase=%s %v", p, j.Snapshot())
	}
	b, err := os.ReadFile(filepath.Join(vt, "ventoy", "ventoy.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatalf("ventoy.json is not valid JSON: %v\n%s", err, b)
	}
	if cfg["control"] == nil {
		t.Errorf("existing settings were lost: %s", b)
	}
	list, _ := cfg["auto_install"].([]any)
	if len(list) != 2 {
		t.Fatalf("expected the old and the new entry, got %s", b)
	}
	tpls, _ := filepath.Glob(filepath.Join(vt, "ventoy", "script", "xboot_*.xml"))
	if len(tpls) != 1 {
		t.Fatalf("answer file not written: %v", tpls)
	}
	x, _ := os.ReadFile(tpls[0])
	if !bytes.Contains(x, []byte("BypassTPMCheck")) {
		t.Errorf("answer file is incomplete")
	}
}

func TestMultiISOFailureIsReported(t *testing.T) {
	multiEnv(t)
	t.Setenv("XBOOT_DEV_FAIL", "ventoy")
	iso := filepath.Join(t.TempDir(), "a.iso")
	writeRand(t, iso, 100_000)
	j := runJob(t, Params{ISO: iso, Disk: 2, DiskSize: 30752636928, Mode: "multi"})
	if p := phaseOf(j); p != "error" {
		t.Fatalf("a missing Ventoy partition must be an error, phase=%s", p)
	}
	j2 := runJob(t, Params{ISO: iso, Disk: 0, DiskSize: 500107862016, Mode: "multi"})
	if p := phaseOf(j2); p != "error" {
		t.Fatalf("system disk not refused")
	}
}

func TestSumForAndUnzipSafety(t *testing.T) {
	txt := "aaaa  other.zip\n" + strings.Repeat("ab", 32) + "  ventoy-1.0.99-windows.zip\n"
	if got := sumFor(txt, "ventoy-1.0.99-windows.zip"); got != strings.Repeat("ab", 32) {
		t.Fatalf("sumFor = %q", got)
	}
	zp := filepath.Join(t.TempDir(), "evil.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../escape.txt")
	w.Write([]byte("x"))
	zw.Close()
	f.Close()
	if err := unzipSafe(zp, filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("a zip path escaping the target folder must be refused")
	}
}

func TestVentoyDownloadIsVerified(t *testing.T) {
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for _, n := range []string{"ventoy-1.0.99/Ventoy2Disk.exe", "ventoy-1.0.99/ventoy/core.img"} {
		w, _ := zw.Create(n)
		w.Write([]byte("data"))
	}
	zw.Close()
	sum := sha256.Sum256(zbuf.Bytes())
	good := hex.EncodeToString(sum[:])
	bad := strings.Repeat("0", 64)
	var shaText string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			fmt.Fprintf(w, `{"tag_name":"v1.0.99","assets":[{"name":"ventoy-1.0.99-windows.zip","browser_download_url":"%s/zip"},{"name":"sha256.txt","browser_download_url":"%s/sha"}]}`, srv.URL, srv.URL)
		case "/zip":
			w.Header().Set("Content-Length", fmt.Sprint(zbuf.Len()))
			w.Write(zbuf.Bytes())
		case "/sha":
			fmt.Fprint(w, shaText)
		}
	}))
	defer srv.Close()
	old := ventoyReleaseAPI
	ventoyReleaseAPI = srv.URL + "/api"
	defer func() { ventoyReleaseAPI = old }()
	t.Setenv("XBOOT_CACHE", t.TempDir())
	t.Setenv("XBOOT_VENTOY_DIR", "")
	embedded := ventoyEmbedded
	ventoyEmbedded = nil
	defer func() { ventoyEmbedded = embedded }()

	j := NewJob(os.Stderr)
	shaText = bad + "  ventoy-1.0.99-windows.zip\n"
	if _, err := ventoyEnsure(context.Background(), j, 1, 20); err == nil {
		t.Fatal("a download whose SHA-256 does not match must be refused")
	}
	shaText = good + "  ventoy-1.0.99-windows.zip\n"
	dir, err := ventoyEnsure(context.Background(), j, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(filepath.Join(dir, "Ventoy2Disk.exe")); e != nil {
		t.Fatal("Ventoy2Disk.exe not unpacked")
	}
	// the second call uses the cache, even when the server has nothing
	ventoyReleaseAPI = "http://127.0.0.1:1/none"
	if d2, err := ventoyEnsure(context.Background(), j, 1, 20); err != nil || d2 != dir {
		t.Fatalf("cache not used: %v %s", err, d2)
	}
}

func TestEmbeddedVentoyIsUnpackedOnce(t *testing.T) {
	if len(ventoyEmbedded) == 0 {
		t.Skip("no embedded package")
	}
	t.Setenv("XBOOT_CACHE", t.TempDir())
	t.Setenv("XBOOT_VENTOY_DIR", "")
	j := NewJob(os.Stderr)
	dir, err := ventoyEnsure(context.Background(), j, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Ventoy2Disk.exe", "boot/boot.img", "boot/core.img.xz", "ventoy/ventoy.disk.img.xz", "ventoy/version"} {
		if _, e := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); e != nil {
			t.Fatalf("%s missing from the unpacked package", f)
		}
	}
	if d2, err := ventoyEnsure(context.Background(), j, 1, 20); err != nil || d2 != dir {
		t.Fatalf("second call must reuse the unpacked copy: %v", err)
	}
}

func TestIsoUILanguagesReadsLangIni(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "sources"), 0o755)
	ini := "[Available UI Languages]\r\nen-us = 3\r\nru-ru = 3\r\n\r\n[Fallback Languages]\r\nen-us = en-us\r\n"
	os.WriteFile(filepath.Join(d, "sources", "lang.ini"), []byte(ini), 0o644)
	if l := isoUILanguages(d); len(l) != 2 || l[0] != "en-us" || l[1] != "ru-ru" {
		t.Fatalf("got %v", l)
	}
	var u []byte
	u = append(u, 0xFF, 0xFE)
	for _, r := range ini {
		u = append(u, byte(r), 0)
	}
	os.WriteFile(filepath.Join(d, "sources", "lang.ini"), u, 0o644)
	if l := isoUILanguages(d); len(l) != 2 {
		t.Fatalf("utf16: got %v", l)
	}
}

func TestIsoWindowsTag(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sources"), 0o755); err != nil {
		t.Fatal(err)
	}
	u16 := func(s string) []byte {
		var b []byte
		for _, r := range s {
			b = append(b, byte(r), 0)
		}
		return b
	}
	mk := func(ver string) {
		data := append([]byte("MZ junk"), u16("ProductVersion")...)
		data = append(data, 0, 0, 0, 0)
		data = append(data, u16(ver)...)
		data = append(data, 0, 0, 'x', 0)
		if err := os.WriteFile(filepath.Join(dir, "sources", "setuphost.exe"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for ver, want := range map[string]string{"10.0.19045.1": "W10", "10.0.22631.2": "W11", "6.1.7601.1": "W7", "6.3.9600.1": "W8"} {
		mk(ver)
		if got := isoWindowsTag(dir, "x.iso"); got != want {
			t.Errorf("%s: got %q want %q", ver, got, want)
		}
	}
	_ = os.Remove(filepath.Join(dir, "sources", "setuphost.exe"))
	if got := isoWindowsTag(dir, `D:\en_windows_11_x64.iso`); got != "W11" {
		t.Errorf("name fallback: %q", got)
	}
	if got := isoWindowsTag(dir, "mystery.iso"); got != "" {
		t.Errorf("unknown: %q", got)
	}
	if driveLabel("W10") != "XBOOT_W10" || driveLabel("") != "XBOOT" {
		t.Error("driveLabel")
	}
}

func TestIsoWindowsTagFromWim(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sources"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a Windows 7 install image next to a Windows 10 style setup program: the image wins
	xmlText := "<WIM><IMAGE INDEX=\"1\"><WINDOWS><VERSION><MAJOR>6</MAJOR><MINOR>1</MINOR><BUILD>7601</BUILD></VERSION></WINDOWS></IMAGE></WIM>"
	var x []byte
	x = append(x, 0xFF, 0xFE)
	for _, r := range xmlText {
		x = append(x, byte(r), 0)
	}
	hdr := make([]byte, 208)
	copy(hdr, "MSWIM\x00\x00\x00")
	binary.LittleEndian.PutUint64(hdr[72:], uint64(len(x)))
	binary.LittleEndian.PutUint64(hdr[80:], 208)
	if err := os.WriteFile(filepath.Join(dir, "sources", "install.wim"), append(hdr, x...), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := isoWindowsTag(dir, "D:\\x\\WIN7X64.ENU.iso"); got != "W7" {
		t.Errorf("got %q want W7", got)
	}
}

func TestSkipMSACreatesLocalAccount(t *testing.T) {
	s := buildAnswerFile(Params{SkipMSA: true})
	for _, w := range []string{"<LocalAccount ", "<Name>User</Name>", "HideWirelessSetupInOOBE", "HideOnlineAccountScreens"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %s in\n%s", w, s)
		}
	}
}

func TestProEntRe(t *testing.T) {
	for n, want := range map[string]bool{"Windows 11 Pro": true, "Windows 10 Enterprise": true, "Windows 11 Home": false, "Windows 11 Pro N": false,
		"Windows 11 Pro for Workstations": false, "Windows 11 Enterprise N": false, "Windows 11 Education": false} {
		if proEntRe.MatchString(n) != want {
			t.Errorf("%q: want %v", n, want)
		}
	}
}
