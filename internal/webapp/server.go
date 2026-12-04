package webapp

import (
	"context"
	"embed"
	"encoding/json"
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

func Handler(v *validator.Runner) http.Handler {
	mux := http.NewServeMux()
	slots := make(chan struct{}, 2)
	imports := make(chan struct{}, 2)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, map[string]any{"status": "ok", "version": "0.1.0", "validator": v.Available(), "validationMode": v.Mode})
	})
	mux.HandleFunc("POST /api/convert", func(w http.ResponseWriter, r *http.Request) {
		var q converter.Request
		if !decode(w, r, &q, 5<<20) {
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			fail(w, 429, fmt.Errorf("converter is busy; retry shortly"))
			return
		}
		var result converter.Result
		var err error
		func() { defer func() { <-slots }(); result, err = converter.Convert(q) }()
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
		select {
		case imports <- struct{}{}:
			defer func() { <-imports }()
		default:
			fail(w, 429, fmt.Errorf("import queue is busy"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		files, e := projectio.FetchGitHub(ctx, q.URL)
		if e != nil {
			fail(w, 400, e)
			return
		}
		send(w, 200, map[string]any{"files": files})
	})
	mux.HandleFunc("POST /api/import/zip", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, projectio.MaxArchive)
		b, e := io.ReadAll(r.Body)
		if e != nil {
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
		if !decode(w, r, &q, 10<<20) {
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
		mux.ServeHTTP(w, r)
	})
}
func decode(w http.ResponseWriter, r *http.Request, d any, n int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, n)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if e := dec.Decode(d); e != nil {
		fail(w, 400, e)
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
