package webapp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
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
