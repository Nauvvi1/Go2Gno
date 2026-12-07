package validator

import (
	"context"
	"go2gno/internal/converter"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSandboxMissingConfig(t *testing.T) {
	t.Setenv("GO2GNO_SANDBOX_IMAGE", "")
	r := New("sandbox")
	if r.Available() {
		t.Fatal("unconfigured sandbox available")
	}
	if v := r.Validate(context.Background(), converter.Result{}); v.Status != "unavailable" {
		t.Fatal(v)
	}
	if v := r.Validate(context.Background(), converter.Result{Errors: 1}); v.Status != "blocked" {
		t.Fatal(v)
	}
}
func TestSandboxBridgeProtocol(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node is required for cloud adapter protocol test")
	}
	t.Setenv("GO2GNO_SANDBOX_IMAGE", "test:v1")
	t.Setenv("VERCEL_OIDC_TOKEN", "fake-not-a-real-credential")
	script := filepath.Join(t.TempDir(), "fake.mjs")
	t.Setenv("GO2GNO_SANDBOX_BRIDGE", script)
	r := New("sandbox")
	src := converter.Result{Files: []converter.File{{Name: "gnomod.toml", Content: "module = \"gno.land/p/demo/test\""}, {Name: "main.gno", Content: "package test\n"}}}
	for _, tc := range []struct {
		name, code, want string
		pass             int
	}{
		{"success", `process.stdout.write(JSON.stringify({status:'passed',packages:1,output:'$ gno test . -v   [.]\n--- PASS: TestA (0.00s)\n--- GAS: 123\n',truncated:false}))`, "passed", 1},
		{"failed", `process.stdout.write(JSON.stringify({status:'failed',packages:0,output:'build error',truncated:false}))`, "failed", 0},
		{"incomplete", `process.stdout.write(JSON.stringify({status:'passed',packages:0,output:'',truncated:false}))`, "unavailable", 0},
		{"invalid", `process.stdout.write('garbage')`, "unavailable", 0},
		{"bridge-error", `process.stderr.write('secret-token-not-for-browser');process.exitCode=1`, "unavailable", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if e := os.WriteFile(script, []byte(tc.code), 0600); e != nil {
				t.Fatal(e)
			}
			if !r.Available() {
				t.Fatal("test bridge unavailable")
			}
			v := r.Validate(context.Background(), src)
			if v.Status != tc.want || v.TestsPassed != tc.pass {
				t.Fatal(v)
			}
			if tc.pass == 1 && (len(v.GasSamples) != 1 || v.GasSamples[0].Gas != 123) {
				t.Fatal(v)
			}
		})
	}
	r.Timeout = 500 * time.Millisecond
	v := r.Validate(context.Background(), src)
	if v.Status != "timeout" {
		t.Fatal(v)
	}
}
