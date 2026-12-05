package main

// Multi-ISO support. The drive is prepared with the official Ventoy boot
// loader (installed once); after that ISO files are simply copied to its large
// data partition and chosen from a menu at boot. Xboot does not ship Ventoy: it
// uses a copy next to the program, a cached copy, or downloads the official
// release once (checked against the SHA-256 sum published with it).

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var ventoyReleaseAPI = "https://api.github.com/repos/ventoy/Ventoy/releases/latest"

// VentoyState describes what is on the selected disk.
type VentoyState struct {
	Ours bool // installed by Xboot (marker file present): the loader mode is known

	Installed bool   // the Ventoy boot partition is present
	Root      string // drive root of the data partition, e.g. "E:\" ("" when it has no letter yet)
	Free      int64  // free bytes on the data partition
}

type ventoyRelease struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func exeDir() string {
	if p, err := os.Executable(); err == nil {
		return filepath.Dir(p)
	}
	return "."
}

// findVentoyExe returns the folder that contains Ventoy2Disk.exe and its "ventoy" data folder.
func findVentoyExe(root string, depth int) string {
	if st, err := os.Stat(filepath.Join(root, "Ventoy2Disk.exe")); err == nil && !st.IsDir() {
		if st2, err := os.Stat(filepath.Join(root, "ventoy")); err == nil && st2.IsDir() {
			return root
		}
	}
	if depth <= 0 {
		return ""
	}
	ents, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if e.IsDir() {
			if d := findVentoyExe(filepath.Join(root, e.Name()), depth-1); d != "" {
				return d
			}
		}
	}
	return ""
}

func ventoyCacheDir() string {
	if d := os.Getenv("XBOOT_CACHE"); d != "" {
		return d
	}
	if d, err := os.UserCacheDir(); err == nil {
		return filepath.Join(d, "Xboot", "ventoy")
	}
	return filepath.Join(os.TempDir(), "xboot-ventoy")
}

// ventoyEnsure makes sure an official Ventoy package is available and returns its folder.
func ventoyEnsure(ctx context.Context, j *Job, from, to float64) (string, error) {
	if d := os.Getenv("XBOOT_VENTOY_DIR"); d != "" {
		if f := findVentoyExe(d, 2); f != "" {
			return f, nil
		}
	}
	// 1. next to Xboot (a folder, or the downloaded zip)
	if f := findVentoyExe(exeDir(), 2); f != "" {
		j.logf("Using Xboot multi-boot found next to Xboot: %s", f)
		return f, nil
	}
	cache := ventoyCacheDir()
	if zips, _ := filepath.Glob(filepath.Join(exeDir(), "ventoy-*-windows.zip")); len(zips) > 0 {
		dst := filepath.Join(cache, strings.TrimSuffix(filepath.Base(zips[0]), ".zip"))
		if f := findVentoyExe(dst, 2); f != "" {
			return f, nil
		}
		j.logf("Unpacking %s", zips[0])
		if err := unzipSafe(zips[0], dst); err != nil {
			return "", wrapErr("Could not unpack the Xboot multi-boot package", err)
		}
		if f := findVentoyExe(dst, 2); f != "" {
			return f, nil
		}
	}
	// 2. the package built into Xboot
	if len(ventoyEmbedded) > 0 {
		sum := sha256.Sum256(ventoyEmbedded)
		dst := filepath.Join(cache, "embedded-"+hex.EncodeToString(sum[:6]))
		if f := findVentoyExe(dst, 2); f != "" {
			return f, nil
		}
		j.setStatus("Unpacking the multi-ISO boot loader")
		if err := os.MkdirAll(cache, 0o755); err != nil {
			return "", wrapErr("Cannot create the cache folder", err)
		}
		tmp := filepath.Join(cache, "embedded.zip.part")
		if err := os.WriteFile(tmp, ventoyEmbedded, 0o644); err != nil {
			return "", wrapErr("Cannot unpack the Xboot multi-boot package", err)
		}
		defer os.Remove(tmp)
		_ = os.RemoveAll(dst)
		if err := unzipSafe(tmp, dst); err != nil {
			_ = os.RemoveAll(dst)
			return "", wrapErr("Cannot unpack the Xboot multi-boot package", err)
		}
		if f := findVentoyExe(dst, 2); f != "" {
			j.logf("Unpacked the built-in Xboot multi-boot to %s", f)
			return f, nil
		}
	}
	// 3. cache from an earlier download
	if f := findVentoyExe(cache, 3); f != "" {
		j.logf("Using the cached Xboot multi-boot package: %s", f)
		return f, nil
	}
	// 4. download the official release (only when this build has no package inside)
	j.setStatus("Downloading Xboot multi-boot (one time)")
	rel, err := ventoyLatest(ctx)
	if err != nil {
		return "", &AppError{Msg: "Xboot multi-boot could not be downloaded", Detail: err.Error(),
			Hint: "Check the internet connection, or download ventoy-x.y.z-windows.zip from ventoy.net / GitHub and put it next to Xboot.exe."}
	}
	var zipURL, zipName, shaURL string
	for _, a := range rel.Assets {
		switch {
		case strings.HasSuffix(a.Name, "-windows.zip"):
			zipURL, zipName = a.URL, a.Name
		case strings.EqualFold(a.Name, "sha256.txt"):
			shaURL = a.URL
		}
	}
	if zipURL == "" {
		return "", userErr("Xboot multi-boot could not be downloaded", "The latest release has no Windows package. Put ventoy-x.y.z-windows.zip next to Xboot.exe.")
	}
	j.logf("Downloading %s (%s)", zipName, rel.Tag)
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", wrapErr("Cannot create the cache folder", err)
	}
	tmp := filepath.Join(cache, zipName+".part")
	defer os.Remove(tmp)
	sum, err := httpDownload(ctx, zipURL, tmp, func(frac float64) { j.setBase(from + (to-from)*0.9*frac) })
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &AppError{Msg: "Xboot multi-boot could not be downloaded", Detail: err.Error(), Hint: "Check the internet connection and try again."}
	}
	if shaURL != "" {
		want, e := ventoyWantedSum(ctx, shaURL, zipName)
		switch {
		case e != nil:
			j.warn("The download could not be checked against the published SHA-256 sum (%v).", e)
		case want == "":
			j.warn("The published SHA-256 list does not mention %s, so the download was not checked.", zipName)
		case !strings.EqualFold(want, sum):
			return "", userErr("The downloaded Xboot multi-boot package is damaged", "Its SHA-256 sum does not match the published one. Try again.")
		default:
			j.logf("SHA-256 of the download matches the published sum")
		}
	} else {
		j.warn("No SHA-256 list is published with this Xboot multi-boot release, so the download was not checked.")
	}
	dst := filepath.Join(cache, strings.TrimSuffix(zipName, ".zip"))
	if err := unzipSafe(tmp, dst); err != nil {
		return "", wrapErr("Could not unpack the Xboot multi-boot package", err)
	}
	j.setBase(to)
	f := findVentoyExe(dst, 2)
	if f == "" {
		return "", userErr("The Xboot multi-boot package looks wrong", "Ventoy2Disk.exe was not found in it.")
	}
	return f, nil
}

func ventoyLatest(ctx context.Context) (*ventoyRelease, error) {
	c, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(c, "GET", ventoyReleaseAPI, nil)
	req.Header.Set("User-Agent", "Xboot")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("release list: HTTP %d", resp.StatusCode)
	}
	var r ventoyRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func ventoyWantedSum(ctx context.Context, url, name string) (string, error) {
	c, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(c, "GET", url, nil)
	req.Header.Set("User-Agent", "Xboot")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("sum list: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return sumFor(string(b), name), nil
}

var hexRe = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)

// sumFor finds the SHA-256 listed for name in a "sha256sum" style text.
func sumFor(text, name string) string {
	for _, ln := range strings.Split(text, "\n") {
		if strings.Contains(ln, name) {
			if m := hexRe.FindString(ln); m != "" {
				return strings.ToLower(m)
			}
		}
	}
	return ""
}

// httpDownload saves url to path and returns the SHA-256 of what was saved.
func httpDownload(ctx context.Context, url, path string, onFrac func(float64)) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "Xboot")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var done int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", werr
			}
			h.Write(buf[:n])
			done += int64(n)
			if resp.ContentLength > 0 && onFrac != nil {
				onFrac(float64(done) / float64(resp.ContentLength))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", rerr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if resp.ContentLength > 0 && done != resp.ContentLength {
		return "", errors.New("the download was cut off")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// unzipSafe unpacks a zip into dst and refuses paths that escape it.
func unzipSafe(zipPath, dst string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	base, _ := filepath.Abs(dst)
	for _, f := range r.File {
		target := filepath.Join(base, filepath.FromSlash(f.Name))
		if target != base && !strings.HasPrefix(target, base+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe path in the zip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, cerr := io.Copy(out, io.LimitReader(rc, 2<<30))
		rc.Close()
		if e := out.Close(); cerr == nil {
			cerr = e
		}
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

var badName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// ventoyApplyAnswer registers an unattended-setup answer file for one Windows ISO.
func ventoyApplyAnswer(root, isoName string, p Params, j *Job) error {
	scripts := filepath.Join(root, "ventoy", "script")
	if err := os.MkdirAll(scripts, 0o755); err != nil {
		return err
	}
	tpl := "xboot_" + badName.ReplaceAllString(strings.TrimSuffix(isoName, filepath.Ext(isoName)), "_") + ".xml"
	xml := strings.ReplaceAll(buildAnswerFile(p), "\n", "\r\n")
	if err := os.WriteFile(filepath.Join(scripts, tpl), []byte(xml), 0o644); err != nil {
		return err
	}
	cfgPath := filepath.Join(root, "ventoy", "ventoy.json")
	cfg := map[string]any{}
	if b, err := os.ReadFile(cfgPath); err == nil {
		b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
		if err := json.Unmarshal(b, &cfg); err != nil {
			return fmt.Errorf("the existing ventoy.json is not valid JSON, so it was left untouched: %w", err)
		}
	}
	var list []any
	if cur, ok := cfg["auto_install"].([]any); ok {
		for _, e := range cur {
			if m, ok := e.(map[string]any); ok && m["image"] == "/"+isoName {
				continue
			}
			list = append(list, e)
		}
	}
	list = append(list, map[string]any{"image": "/" + isoName, "template": []string{"/ventoy/script/" + tpl}, "autosel": 1, "timeout": 5})
	cfg["auto_install"] = list
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(cfgPath, out, 0o644)
}

// uniqueName returns a file name that does not exist yet in dir.
func uniqueName(dir, name string) string {
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		n := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			return n
		}
	}
	return name
}

const multiMarker = "xboot_loader.txt"

// probeMulti reads the drive and tells whether our own marker is present. A
// drive prepared by an older build (loader with Secure Boot shim) or by another
// tool counts as not prepared, so it is set up again after the usual warning.
func probeMulti(ctx context.Context, disk int) (VentoyState, error) {
	st, err := platVentoyProbe(ctx, disk)
	if err != nil || !st.Installed || st.Root == "" {
		return st, err
	}
	if _, e := os.Stat(filepath.Join(st.Root, "ventoy", multiMarker)); e == nil {
		st.Ours = true
	} else {
		st.Installed = false
	}
	return st, nil
}

func writeMultiMarker(root string) {
	_ = os.MkdirAll(filepath.Join(root, "ventoy"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "ventoy", multiMarker), []byte("Xboot multi-ISO drive, plain loader (no Secure Boot shim)\r\n"), 0o644)
}
