package compatstdlib

import (
	"bytes"
	stdflate "compress/flate"
	stdgzip "compress/gzip"
	"fmt"
	flate "go2gno/internal/compatstdlib/ports/flate"
	gzip "go2gno/internal/compatstdlib/ports/gzip"
	tmpl "go2gno/internal/compatstdlib/ports/template"
	"io"
	"math/rand"
	"runtime"
	"testing"
	stdtemplate "text/template"
)

func TestV14CompressionDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(14002))
	for i := 0; i < 100; i++ {
		t.Run(fmt.Sprintf("case%03d", i), func(t *testing.T) {
			size := rng.Intn(8192)
			raw := make([]byte, size)
			if i%3 == 0 {
				for j := range raw {
					raw[j] = byte(j % 13)
				}
			} else {
				rng.Read(raw)
			}
			level := i%12 - 2
			var a, b bytes.Buffer
			wa, e := stdflate.NewWriter(&a, level)
			if e != nil {
				t.Fatal(e)
			}
			wb, e := flate.NewWriter(&b, level)
			if e != nil {
				t.Fatal(e)
			}
			cut := size / 2
			for _, w := range []io.WriteCloser{wa, wb} {
				if _, e = w.Write(raw[:cut]); e != nil {
					t.Fatal(e)
				}
				if _, e = w.Write(raw[cut:]); e != nil {
					t.Fatal(e)
				}
				if e = w.Close(); e != nil {
					t.Fatal(e)
				}
			}
			if runtime.Version() == "go1.23.2" && !bytes.Equal(a.Bytes(), b.Bytes()) {
				t.Fatal("deflate bytes differ on pinned port version", level, size)
			}
			// Compression output can change between Go versions while remaining
			// fully interoperable. Require decoding in both directions.
			hostReader := stdflate.NewReader(bytes.NewReader(b.Bytes()))
			hostDecoded, hostErr := io.ReadAll(hostReader)
			hostReader.Close()
			if hostErr != nil || !bytes.Equal(hostDecoded, raw) {
				t.Fatal("host deflate decode", hostErr)
			}
			r := flate.NewReader(bytes.NewReader(a.Bytes()))
			got, e := io.ReadAll(r)
			r.Close()
			if e != nil || !bytes.Equal(got, raw) {
				t.Fatal("deflate roundtrip", e)
			}
			a.Reset()
			b.Reset()
			ga, e := stdgzip.NewWriterLevel(&a, level)
			if e != nil {
				t.Fatal(e)
			}
			gb, e := gzip.NewWriterLevel(&b, level)
			if e != nil {
				t.Fatal(e)
			}
			ga.Name = "sample"
			gb.Name = "sample"
			for _, w := range []io.WriteCloser{ga, gb} {
				if _, e = w.Write(raw); e != nil {
					t.Fatal(e)
				}
				if e = w.Close(); e != nil {
					t.Fatal(e)
				}
			}
			if runtime.Version() == "go1.23.2" && !bytes.Equal(a.Bytes(), b.Bytes()) {
				t.Fatal("gzip bytes differ on pinned port version", level, size)
			}
			hostGzip, hostErr := stdgzip.NewReader(bytes.NewReader(b.Bytes()))
			if hostErr != nil {
				t.Fatal(hostErr)
			}
			hostDecoded, hostErr = io.ReadAll(hostGzip)
			hostGzip.Close()
			if hostErr != nil || !bytes.Equal(hostDecoded, raw) {
				t.Fatal("host gzip decode", hostErr)
			}
			gr, e := gzip.NewReader(bytes.NewReader(a.Bytes()))
			if e != nil {
				t.Fatal(e)
			}
			got, e = io.ReadAll(gr)
			gr.Close()
			if e != nil || !bytes.Equal(got, raw) {
				t.Fatal("gzip roundtrip", e)
			}
		})
	}
}
func TestV14TemplateDifferential(t *testing.T) {
	templates := []string{"Hello {{.}}!", "{{if .}}yes:{{.}}{{else}}none{{end}}", "{{with .}}[{{.}}]{{else}}empty{{end}}", "a  {{- . -}}  b", "a{{/* comment }} inside */}}b{{.}}", "{{range .}}[{{.}}]{{else}}empty{{end}}", "{{if .}}{{range .}}{{.}};{{end}}{{end}}"}
	data := []interface{}{"Ada", "", true, false, 12, -5, 0, int64(-123), float64(1.25), []string{"a", "b"}, []string{}, []int{1, 2, -3}, []bool{true, false}, []float64{1.25, 2.5}}
	for i, src := range templates {
		for j, v := range data {
			t.Run(fmt.Sprintf("%d_%d", i, j), func(t *testing.T) {
				a, e := stdtemplate.New("x").Parse(src)
				if e != nil {
					t.Fatal(e)
				}
				b, e := tmpl.New("x").Parse(src)
				if e != nil {
					t.Fatal(e)
				}
				var x, y bytes.Buffer
				ea, eb := a.Execute(&x, v), b.Execute(&y, v)
				if (ea == nil) != (eb == nil) || x.String() != y.String() {
					t.Fatalf("%q %v: %q %v != %q %v", src, v, x.String(), ea, y.String(), eb)
				}
			})
		}
	}
}
