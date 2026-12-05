package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func nowUnix() int64 { return time.Now().Unix() }

func main() {
	platInit() // Windows: make sure we run elevated and only once

	logPath := filepath.Join(os.TempDir(), "Xboot.log")
	logFile, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)

	tok := make([]byte, 16)
	if _, err := rand.Read(tok); err != nil {
		platFatal("Cannot create a security token: " + err.Error())
	}
	token := hex.EncodeToString(tok)
	if t := os.Getenv("XBOOT_TOKEN"); t != "" && os.Getenv("XBOOT_DEV") == "1" {
		token = t
	}

	addr := "127.0.0.1:0"
	if p := os.Getenv("XBOOT_PORT"); p != "" && os.Getenv("XBOOT_DEV") == "1" {
		addr = "127.0.0.1:" + p
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		platFatal("Cannot start the local interface: " + err.Error())
	}
	port := ln.Addr().(*net.TCPAddr).Port

	app := &App{token: token, port: port, quit: make(chan struct{}), logPath: logPath}
	if logFile != nil {
		app.job = NewJob(logFile)
	} else {
		app.job = NewJob(nil)
	}
	app.touch()

	srv := &http.Server{Handler: app.handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()

	url := fmt.Sprintf("http://127.0.0.1:%d/?k=%s", port, token)
	if os.Getenv("XBOOT_DEV") == "1" {
		fmt.Println(url)
	}

	var ui *uiHandle
	if os.Getenv("XBOOT_NOUI") != "1" {
		ui, err = platOpenUI(url)
		if err != nil {
			platFatal("Cannot open the window: " + err.Error())
		}
	}

	started := time.Now()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var uiDone <-chan struct{}
	if ui != nil {
		uiDone = ui.done
	}
	dev := os.Getenv("XBOOT_DEV") == "1"
	for loop := true; loop; {
		select {
		case <-app.quit:
			loop = false
		case <-uiDone:
			if time.Since(started) > 8*time.Second {
				loop = false
			} else {
				uiDone = nil // the browser handed over to another process: rely on heartbeats instead
			}
		case <-tick.C:
			// Only when we have no handle on the window (default-browser fallback):
			// leave after 3 minutes without any request from the page.
			if !dev && ui != nil && !ui.hasProcess && nowUnix()-app.lastSeen.Load() > 180 {
				loop = false
			}
		}
	}

	// ---- shutdown: stop work, close the window, clean up
	app.job.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = srv.Shutdown(ctx)
	cancel()
	if ui != nil {
		ui.Close()
	}
	if logFile != nil {
		logFile.Close()
	}
	os.Exit(0)
}

// uiHandle represents the window that shows the interface.
type uiHandle struct {
	done       chan struct{} // closed when the window process ends
	hasProcess bool
	kill       func()
	cleanup    func()
}

func (u *uiHandle) Close() {
	if u.kill != nil {
		u.kill()
	}
	if u.cleanup != nil {
		u.cleanup()
	}
}
