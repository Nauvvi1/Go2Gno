package webapp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go2gno/internal/converter"
	"go2gno/internal/validator"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPI(t *testing.T) {
	h := Handler(validator.New("off"))
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if r := request("GET", "/", ""); r.Code != 200 || !strings.Contains(r.Body.String(), "Beyond conversion") {
		t.Fatal(r.Code)
	}
	if r := request("GET", "/api/health", ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"validator":false`) {
		t.Fatal(r.Body.String())
	}
	r := request("POST", "/api/convert", `{"files":[{"name":"main.go","content":"package p\nfunc F(a,b int)int{return max(a,b)}"}],"validate":true}`)
	var result converter.Result
	if e := json.Unmarshal(r.Body.Bytes(), &result); e != nil || r.Code != 200 || result.Changes != 1 || result.Validation.Status != "unavailable" {
		t.Fatal(r.Code, r.Body.String(), e)
	}
	b, _ := json.Marshal(map[string]any{"files": result.Files})
	r = request("POST", "/api/export", string(b))
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	z, e := zip.NewReader(bytes.NewReader(r.Body.Bytes()), int64(r.Body.Len()))
	if e != nil || len(z.File) != 2 {
		t.Fatal(e)
	}
	r = request("POST", "/api/convert", `{"files":[{"name":"../a.go","content":"package p"}]}`)
	if r.Code != 400 {
		t.Fatal(r.Code)
	}
	q := httptest.NewRequest(http.MethodPost, "/api/convert", strings.NewReader(`{}`))
	q.Header.Set("Origin", "https://evil.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestLargeProjectAPI(t *testing.T) {
	h := HandlerWithWorkers(validator.New("off"), 1)
	files := make([]converter.File, 500)
	for i := range files {
		files[i] = converter.File{Name: fmt.Sprintf("f%03d.go", i), Content: "package p\n"}
	}
	files[0].Content += "//" + strings.Repeat("x", 3<<20) + "\n"
	payload, _ := json.Marshal(converter.Request{Files: files})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/convert", bytes.NewReader(payload)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String()[:min(500, w.Body.Len())])
	}
	var res converter.Result
	if e := json.Unmarshal(w.Body.Bytes(), &res); e != nil || len(res.Files) != 501 || res.Errors != 0 {
		t.Fatal(e, len(res.Files), res.Errors)
	}
	files = append(files, converter.File{Name: "extra.go", Content: "package p"})
	payload, _ = json.Marshal(converter.Request{Files: files})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/convert", bytes.NewReader(payload)))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
func TestAdmissionBound(t *testing.T) {
	a := newAdmission(1)
	release, ok := a.acquire(context.Background())
	if !ok {
		t.Fatal("first task rejected")
	}
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok = a.acquire(ctx); ok {
		t.Fatal("canceled task admitted")
	}
	for i := 0; i < 4; i++ {
		a.pending <- struct{}{}
	}
	if _, ok = a.acquire(context.Background()); ok {
		t.Fatal("unbounded queue")
	}
	for i := 0; i < 4; i++ {
		<-a.pending
	}
	if len(a.pending) != 1 || len(a.running) != 1 {
		t.Fatal("slot leak")
	}
}

// A fresh editor paste must work without choosing closed-world settings.
func TestV12PasteExecutable(t *testing.T) {
	h := Handler(validator.New("off"))
	payload, _ := json.Marshal(converter.Request{Files: []converter.File{{Name: "main.go", Content: `package main;import "fmt";func Sum[T ~int|~int64](a,b T)T{return a+b};func main(){fmt.Printf("sum=%d\n",Sum(2,3))}`}}})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/convert", bytes.NewReader(payload)))
	var r converter.Result
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || w.Code != 200 || r.Errors != 0 || r.Validation.Status != "not_requested" {
		t.Fatal(w.Code, w.Body.String(), err)
	}
}
