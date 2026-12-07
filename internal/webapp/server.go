package webapp

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"go2gno/internal/converter"
	"go2gno/internal/projectio"
	"go2gno/internal/validator"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

//go:embed static/*
var static embed.FS

func Handler(v *validator.Runner) http.Handler { return HandlerWithWorkers(v, 2) }

// A shared admission gate bounds all expensive requests, including their bodies.
// A short, bounded waiting room prevents a burst of uploads from exhausting RAM.
type admission struct{ running, pending chan struct{} }

func newAdmission(workers int) *admission {
	if workers < 1 {
		workers = 1
	}
	if workers > 4 {
		workers = 4
	}
	return &admission{make(chan struct{}, workers), make(chan struct{}, workers+4)}
}
func (a *admission) acquire(ctx context.Context) (func(), bool) {
	select {
	case a.pending <- struct{}{}:
	default:
		return nil, false
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case a.running <- struct{}{}:
		if ctx.Err() != nil {
			<-a.running
			<-a.pending
			return nil, false
		}
		return func() { <-a.running; <-a.pending }, true
	case <-ctx.Done():
		<-a.pending
		return nil, false
	case <-timer.C:
		<-a.pending
		return nil, false
	}
}
func HandlerWithWorkers(v *validator.Runner, workers int) http.Handler {
	mux := http.NewServeMux()
	gate := newAdmission(workers)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, map[string]any{"status": "ok", "version": "0.13.0", "maxFiles": converter.MaxFiles, "maxSourceBytes": converter.MaxBytes, "maxArchiveBytes": projectio.MaxArchive, "workers": cap(gate.running), "active": len(gate.running), "queued": max(0, len(gate.pending)-len(gate.running)), "validator": v.Available(), "validationMode": v.Mode})
	})
	mux.HandleFunc("POST /api/convert", func(w http.ResponseWriter, r *http.Request) {
		var q converter.Request
		if !decode(w, r, &q, 64<<20) {
			return
		}
		result, err := converter.ConvertContext(r.Context(), q)
		if err != nil {
			fail(w, 400, err)
			return
		}
		if q.Validate {
			result.Validation = v.Validate(r.Context(), result)
		}
		send(w, 200, result)
	})
	mux.HandleFunc("POST /api/import/github", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			URL string `json:"url"`
		}
		if !decode(w, r, &q, 4096) {
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 65*time.Second)
		defer cancel()
		files, e := projectio.FetchGitHub(ctx, q.URL)
		if e != nil {
			fail(w, 400, e)
			return
		}
		send(w, 200, map[string]any{"files": files})
	})
	mux.HandleFunc("POST /api/import/deps", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Files     []converter.File `json:"files"`
			Packages  []string         `json:"packages"`
			SkipTests bool             `json:"skipTests"`
		}
		if !decode(w, r, &q, 64<<20) {
			return
		}
		bundle, e := projectio.BundleDependencies(r.Context(), q.Files, q.Packages, q.SkipTests)
		if e != nil {
			fail(w, 400, e)
			return
		}
		send(w, 200, bundle)
	})
	mux.HandleFunc("POST /api/import/zip", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, projectio.MaxArchive)
		b, e := io.ReadAll(r.Body)
		if e != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(e, &tooLarge) {
				fail(w, 413, fmt.Errorf("ZIP exceeds 32 MiB"))
				return
			}
			fail(w, 400, e)
			return
		}
		files, e := projectio.ReadZip(b, false)
		if e != nil {
			fail(w, 400, e)
			return
		}
		send(w, 200, map[string]any{"files": files})
	})
	mux.HandleFunc("POST /api/export", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Files []converter.File `json:"files"`
		}
		if !decode(w, r, &q, 192<<20) {
			return
		}
		b, e := projectio.WriteZip(q.Files)
		if e != nil {
			fail(w, 400, e)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="go2gno-project.zip"`)
		w.Write(b)
	})
	web, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == "POST" {
				origin := r.Header.Get("Origin")
				if origin != "" && origin != "http://"+r.Host && origin != "https://"+r.Host {
					fail(w, 403, fmt.Errorf("cross-origin request blocked"))
					return
				}
			}
		}
		defer func() {
			if recover() != nil {
				fail(w, 500, fmt.Errorf("internal conversion error"))
			}
		}()
		if r.Method == "POST" && (r.URL.Path == "/api/convert" || r.URL.Path == "/api/import/github" || r.URL.Path == "/api/import/zip" || r.URL.Path == "/api/import/deps" || r.URL.Path == "/api/export") {
			release, ok := gate.acquire(r.Context())
			if !ok {
				w.Header().Set("Retry-After", "3")
				fail(w, http.StatusTooManyRequests, fmt.Errorf("server busy; retry in a few seconds"))
				return
			}
			defer release()
		}
		mux.ServeHTTP(w, r)
	})
}
func decode(w http.ResponseWriter, r *http.Request, d any, n int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, n)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if e := dec.Decode(d); e != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(e, &tooLarge) {
			fail(w, 413, fmt.Errorf("request body too large"))
		} else {
			fail(w, 400, e)
		}
		return false
	}
	if e := dec.Decode(new(any)); e != io.EOF {
		fail(w, 400, fmt.Errorf("unexpected trailing JSON"))
		return false
	}
	return true
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, e error) {
	send(w, status, map[string]string{"error": e.Error()})
}
