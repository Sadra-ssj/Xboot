package main

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed ui/index.html
var indexHTML string

// App ties the local web server, the job and the window together.
type App struct {
	token    string
	port     int
	job      *Job
	quit     chan struct{}
	quitOnce sync.Once
	lastSeen atomic.Int64
	logPath  string
}

func (a *App) Quit() { a.quitOnce.Do(func() { close(a.quit) }) }

func (a *App) hostOK(r *http.Request) bool {
	h := strings.ToLower(r.Host)
	return h == fmt.Sprintf("127.0.0.1:%d", a.port) || h == fmt.Sprintf("localhost:%d", a.port)
}

func (a *App) tokenOK(v string) bool {
	return subtle.ConstantTimeCompare([]byte(v), []byte(a.token)) == 1
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) api(post bool, h func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.hostOK(r) || !a.tokenOK(r.Header.Get("X-K")) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if post && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a.touch()
		h(w, r)
	}
}

func (a *App) touch() { a.lastSeen.Store(nowUnix()) }

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || !a.hostOK(r) || !a.tokenOK(r.URL.Query().Get("k")) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		a.touch()
		page := strings.NewReplacer("{{TOKEN}}", a.token, "{{VERSION}}", appVersion).Replace(indexHTML)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src data:")
		_, _ = w.Write([]byte(page))
	})

	mux.HandleFunc("/api/state", a.api(false, func(w http.ResponseWriter, r *http.Request) {
		s := a.job.Snapshot()
		s["logPath"] = a.logPath
		writeJSON(w, 200, s)
	}))

	mux.HandleFunc("/api/disks", a.api(false, func(w http.ResponseWriter, r *http.Request) {
		ds, err := platListDisks(r.Context())
		if err != nil {
			writeJSON(w, 200, map[string]any{"disks": []any{}, "error": err.Error()})
			return
		}
		out := make([]map[string]any, 0, len(ds))
		for _, d := range ds {
			if d.System || d.Boot {
				continue
			}
			out = append(out, map[string]any{
				"number": d.Number, "name": strings.TrimSpace(d.Name), "size": d.Size,
				"letters": d.Letters, "readOnly": d.ReadOnly, "style": d.Style,
			})
		}
		writeJSON(w, 200, map[string]any{"disks": out})
	}))

	mux.HandleFunc("/api/iso", a.api(true, func(w http.ResponseWriter, r *http.Request) {
		path, err := platPickISO(r.Context())
		if err != nil {
			writeJSON(w, 200, map[string]any{"error": err.Error()})
			return
		}
		if path == "" {
			writeJSON(w, 200, map[string]any{"cancelled": true})
			return
		}
		st, err := os.Stat(path)
		if err != nil || st.IsDir() {
			writeJSON(w, 200, map[string]any{"error": "The chosen file cannot be read"})
			return
		}
		writeJSON(w, 200, map[string]any{"path": path, "name": filepath.Base(path), "size": st.Size()})
	}))

	mux.HandleFunc("/api/start", a.api(true, func(w http.ResponseWriter, r *http.Request) {
		var p Params
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&p); err != nil {
			writeJSON(w, 400, map[string]any{"error": "bad request"})
			return
		}
		if p.Mode != "uefi" && p.Mode != "bios" {
			p.Mode = "uefi"
		}
		if p.ISO == "" || p.Disk < 0 {
			writeJSON(w, 400, map[string]any{"error": "choose an ISO file and a USB drive first"})
			return
		}
		if err := a.job.Start(p); err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}))

	simple := func(path string, fn func()) {
		mux.HandleFunc(path, a.api(true, func(w http.ResponseWriter, r *http.Request) {
			fn()
			writeJSON(w, 200, map[string]any{"ok": true})
		}))
	}
	simple("/api/pause", a.job.Pause)
	simple("/api/resume", a.job.Resume)
	simple("/api/stop", a.job.Stop)
	simple("/api/reset", a.job.Reset)
	mux.HandleFunc("/api/restart", a.api(true, func(w http.ResponseWriter, r *http.Request) {
		if err := a.job.Restart(); err != nil {
			writeJSON(w, 409, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	mux.HandleFunc("/api/quit", a.api(true, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true})
		go a.Quit()
	}))

	return mux
}
