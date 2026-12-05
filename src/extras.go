package main

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
)

// setupOptsOn reports whether any Windows-setup answer-file option is on.
func setupOptsOn(p Params) bool {
	return p.Win11Bypass || p.SkipMSA || p.LocalUser != "" || p.Locale != "" || p.NoPrivacy || p.NoBitLocker || p.TimeZone != ""
}

func xmlEsc(s string) string {
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		return ""
	}
	return b.String()
}

const (
	nsAttr = ` processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS" xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`
)

// buildAnswerFile creates a Windows Setup answer file (autounattend.xml) from
// the chosen options. Only the chosen settings are written, so Setup stays
// interactive for everything else.
func buildAnswerFile(p Params) string {
	var b strings.Builder
	w := func(s string) { b.WriteString(s + "\n") }
	reg := func(order int, key, name string, val int) string {
		return fmt.Sprintf(`        <RunSynchronousCommand wcm:action="add"><Order>%d</Order><Path>reg add %s /v %s /t REG_DWORD /d %d /f</Path></RunSynchronousCommand>`, order, key, name, val)
	}
	w(`<?xml version="1.0" encoding="utf-8"?>`)
	w(`<unattend xmlns="urn:schemas-microsoft-com:unattend">`)
	if p.Win11Bypass {
		w(`  <settings pass="windowsPE">`)
		w(`    <component name="Microsoft-Windows-Setup"` + nsAttr + `>`)
		w(`      <RunSynchronous>`)
		for i, n := range []string{"BypassTPMCheck", "BypassSecureBootCheck", "BypassRAMCheck", "BypassCPUCheck", "BypassStorageCheck"} {
			w(reg(i+1, `HKLM\SYSTEM\Setup\LabConfig`, n, 1))
		}
		w(`      </RunSynchronous>`)
		w(`    </component>`)
		w(`  </settings>`)
	}
	if p.SkipMSA || p.NoBitLocker {
		w(`  <settings pass="specialize">`)
		w(`    <component name="Microsoft-Windows-Deployment"` + nsAttr + `>`)
		w(`      <RunSynchronous>`)
		o := 1
		if p.SkipMSA {
			w(reg(o, `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\OOBE`, "BypassNRO", 1))
			o++
		}
		if p.NoBitLocker {
			w(reg(o, `HKLM\SYSTEM\CurrentControlSet\Control\BitLocker`, "PreventDeviceEncryption", 1))
		}
		w(`      </RunSynchronous>`)
		w(`    </component>`)
		w(`  </settings>`)
	}
	if p.SkipMSA || p.LocalUser != "" || p.NoPrivacy || p.Locale != "" || p.TimeZone != "" {
		w(`  <settings pass="oobeSystem">`)
		if p.Locale != "" {
			l := xmlEsc(p.Locale)
			w(`    <component name="Microsoft-Windows-International-Core"` + nsAttr + `>`)
			il, sl, ui := l, l, l
			if p.InputLocales != "" {
				il = xmlEsc(p.InputLocales)
			}
			if p.SystemLocale != "" {
				sl = xmlEsc(p.SystemLocale)
			}
			if p.UILanguage != "" {
				ui = xmlEsc(p.UILanguage)
			}
			line := `      <InputLocale>` + il + `</InputLocale><SystemLocale>` + sl + `</SystemLocale><UserLocale>` + l + `</UserLocale>`
			if p.UILanguage != "" {
				line += `<UILanguage>` + ui + `</UILanguage>`
			}
			w(line)
			w(`    </component>`)
		}
		if p.SkipMSA || p.LocalUser != "" || p.NoPrivacy || p.TimeZone != "" {
			w(`    <component name="Microsoft-Windows-Shell-Setup"` + nsAttr + `>`)
			if p.TimeZone != "" {
				w(`      <TimeZone>` + xmlEsc(p.TimeZone) + `</TimeZone>`)
			}
			w(`      <OOBE>`)
			w(`        <HideEULAPage>true</HideEULAPage>`)
			if p.SkipMSA || p.LocalUser != "" {
				w(`        <HideLocalAccountScreen>true</HideLocalAccountScreen>`)
				w(`        <HideOnlineAccountScreens>true</HideOnlineAccountScreens>`)
			}
			if p.SkipMSA {
				// no Wi-Fi / network page and no "you've lost internet connection" stop (Surface, PCs whose
				// network driver is not in Windows Setup)
				w(`        <HideWirelessSetupInOOBE>true</HideWirelessSetupInOOBE>`)
				w(`        <NetworkLocation>Other</NetworkLocation>`)
			}
			if p.NoPrivacy {
				w(`        <ProtectYourPC>3</ProtectYourPC>`)
			}
			w(`      </OOBE>`)
			// the local account defined here is what lets newer Windows 11 builds (24H2 and later, where the old
			// BypassNRO switch no longer works) go through OOBE without a network or a Microsoft account
			user := p.LocalUser
			if user == "" && p.SkipMSA {
				user = "User"
			}
			if user != "" {
				u := xmlEsc(user)
				w(`      <UserAccounts><LocalAccounts><LocalAccount wcm:action="add">`)
				w(`        <Name>` + u + `</Name><DisplayName>` + u + `</DisplayName><Group>Administrators</Group>`)
				w(`        <Password><Value></Value><PlainText>true</PlainText></Password>`)
				w(`      </LocalAccount></LocalAccounts></UserAccounts>`)
			}
			w(`    </component>`)
		}
		w(`  </settings>`)
	}
	w(`</unattend>`)
	return b.String()
}

// writeAnswerFile adds autounattend.xml to the root of the USB drive, unless
// the ISO already ships its own answer file (which is never overwritten).
func writeAnswerFile(root string, p Params, j *Job) {
	dst := filepath.Join(root, "autounattend.xml")
	if _, err := os.Stat(dst); err == nil {
		j.warn("The ISO already contains autounattend.xml, so the Windows setup options were not added.")
		return
	}
	if p.Locale != "" {
		if langs := isoUILanguages(root); len(langs) > 0 {
			p.UILanguage = langs[0]
		}
	}
	if err := os.WriteFile(dst, []byte(strings.ReplaceAll(buildAnswerFile(p), "\n", "\r\n")), 0o644); err != nil {
		j.warn("Could not write the Windows setup options (%v).", err)
		return
	}
	j.logf("Windows setup options written (autounattend.xml)")
}

// quickCheck makes sure every copied file exists on the drive with the right
// size. It only reads directory data, so it takes a moment even for thousands
// of files.
func quickCheck(root string, items []*fileItem) error {
	for _, it := range items {
		st, err := os.Stat(filepath.Join(root, it.rel))
		if err != nil {
			return wrapErr("Check failed: "+it.rel+" is missing on the USB drive", err)
		}
		if st.Size() != it.size {
			return &AppError{Msg: "Check failed: " + it.rel + " has the wrong size on the USB drive",
				Hint: "The USB drive may be faulty or fake-capacity. Try another drive."}
		}
	}
	return nil
}

// isoUILanguages lists the setup languages of a Windows ISO (sources\lang.ini).
func isoUILanguages(isoRoot string) []string {
	data, err := os.ReadFile(filepath.Join(isoRoot, "sources", "lang.ini"))
	if err != nil {
		return nil
	}
	if len(data) >= 2 && ((data[0] == 0xFF && data[1] == 0xFE) || (len(data) > 3 && data[1] == 0 && data[3] == 0)) {
		var u []byte // UTF-16LE -> ASCII is enough for language tags
		for i := 0; i+1 < len(data); i += 2 {
			if data[i+1] == 0 && data[i] < 0x80 {
				u = append(u, data[i])
			}
		}
		data = u
	}
	var langs []string
	in := false
	for _, ln := range strings.Split(string(data), "\n") {
		ln = strings.TrimSpace(strings.TrimPrefix(ln, "\ufeff"))
		switch {
		case strings.HasPrefix(ln, "["):
			in = strings.EqualFold(ln, "[Available UI Languages]")
		case in && strings.Contains(ln, "="):
			if k := strings.TrimSpace(strings.SplitN(ln, "=", 2)[0]); k != "" {
				langs = append(langs, k)
			}
		}
	}
	return langs
}

// isoWindowsTag names the Windows release of an ISO for the drive label ("W7", "W8", "W10", "W11").
// It reads the product version out of sources\setuphost.exe (or setup.exe) and falls back to the file name.
func isoWindowsTag(isoRoot, isoPath string) string {
	// 1. what is really inside: the OS version stored in the install image (a Windows 7 ISO whose boot files
	//    were swapped for Windows 10's still carries 6.1 here)
	for _, n := range []string{"install.wim", "install.esd"} {
		if tag := windowsTagFromVersion(wimWindowsVersion(filepath.Join(isoRoot, "sources", n))); tag != "" {
			return tag
		}
	}
	// 2. the file name
	name := strings.ToLower(filepath.Base(isoPath))
	for _, c := range []struct{ re, tag string }{
		{`(win(dows)?[ _.\-]*11|w11|win11)`, "W11"}, {`(win(dows)?[ _.\-]*10|w10|win10)`, "W10"},
		{`(win(dows)?[ _.\-]*8|w8|win8)`, "W8"}, {`(win(dows)?[ _.\-]*7|w7|win7)`, "W7"},
	} {
		if regexp.MustCompile(c.re).MatchString(name) {
			return c.tag
		}
	}
	// 3. the setup program's version
	for _, n := range []string{"setuphost.exe", "setup.exe"} {
		if tag := windowsTagFromVersion(peProductVersion(filepath.Join(isoRoot, "sources", n))); tag != "" {
			return tag
		}
	}
	return ""
}

// wimWindowsVersion returns the highest "major.minor.build" in the XML description of a WIM/ESD file.
func wimWindowsVersion(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	hdr := make([]byte, 208)
	if _, err := io.ReadFull(f, hdr); err != nil || string(hdr[:5]) != "MSWIM" {
		return ""
	}
	// XML resource header at offset 72: 8 bytes size+flags, 8 bytes offset, 8 bytes original size
	size := binary.LittleEndian.Uint64(hdr[72:80]) & 0x00FFFFFFFFFFFFFF
	off := binary.LittleEndian.Uint64(hdr[80:88])
	if size == 0 || size > 32<<20 {
		return ""
	}
	buf := make([]byte, size)
	if _, err := f.ReadAt(buf, int64(off)); err != nil && err != io.EOF {
		return ""
	}
	if len(buf) >= 2 && buf[0] == 0xFF && buf[1] == 0xFE {
		buf = buf[2:]
	}
	u := make([]uint16, len(buf)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(buf[2*i:])
	}
	xmlText := string(utf16.Decode(u))
	best, bestKey := "", -1
	re := regexp.MustCompile(`(?s)<VERSION>\s*<MAJOR>(\d+)</MAJOR>\s*<MINOR>(\d+)</MINOR>\s*<BUILD>(\d+)</BUILD>`)
	for _, m := range re.FindAllStringSubmatch(xmlText, -1) {
		var a, b, c int
		fmt.Sscanf(m[1], "%d", &a)
		fmt.Sscanf(m[2], "%d", &b)
		fmt.Sscanf(m[3], "%d", &c)
		if key := a*1e9 + b*1e6 + c; key > bestKey {
			bestKey, best = key, fmt.Sprintf("%d.%d.%d", a, b, c)
		}
	}
	return best
}

func windowsTagFromVersion(v string) string {
	var maj, min, build int
	if n, _ := fmt.Sscanf(v, "%d.%d.%d", &maj, &min, &build); n < 2 {
		return ""
	}
	switch {
	case maj == 10 && build >= 22000:
		return "W11"
	case maj == 10:
		return "W10"
	case maj == 6 && min >= 2:
		return "W8"
	case maj == 6 && min == 1:
		return "W7"
	}
	return ""
}

// peProductVersion finds the "ProductVersion" string of a Windows executable (UTF-16 inside the version resource).
func peProductVersion(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16<<20))
	if err != nil {
		return ""
	}
	key := []byte{}
	for _, r := range "ProductVersion" {
		key = append(key, byte(r), 0)
	}
	i := bytes.Index(data, key)
	if i < 0 {
		return ""
	}
	i += len(key)
	for i+1 < len(data) && data[i] == 0 && data[i+1] == 0 {
		i += 2
	}
	var sb strings.Builder
	for ; i+1 < len(data) && sb.Len() < 24; i += 2 {
		c := data[i]
		if data[i+1] != 0 || !(c == '.' || (c >= '0' && c <= '9')) {
			break
		}
		sb.WriteByte(c)
	}
	return sb.String()
}
