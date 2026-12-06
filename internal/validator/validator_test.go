package validator

import (
	"context"
	"go2gno/internal/converter"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHonestStatus(t *testing.T) {
	v := New("off")
	if x := v.Validate(context.Background(), converter.Result{}); x.Status != "unavailable" {
		t.Fatal(x)
	}
	if x := v.Validate(context.Background(), converter.Result{Errors: 1}); x.Status != "blocked" {
		t.Fatal(x)
	}
}

func TestV03WritableScratchAndLog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
set -eu
if [ "$1" = lint ]; then
  test -w LICENSE
  printf '\nfixture lint\n' >> LICENSE
else
  test "$3" = -v
  grep -q 'fixture lint' LICENSE
  printf '%s\n' '=== RUN   TestOne' '--- PASS: TestOne (0.00s)' '--- PASS: TestOne/sub (0.00s)' '--- SKIP: TestTwo (0.00s)' 'ok . 1.0s'
fi`
	if e := os.WriteFile(filepath.Join(dir, "gno"), []byte(script), 0755); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := converter.Result{Files: []converter.File{{Name: "LICENSE", Content: "original"}, {Name: "gnomod.toml", Content: "module = \"gno.land/p/demo/p\""}}}
	v := New("local").Validate(context.Background(), r)
	if v.Status != "passed" || v.TestsPassed != 2 || v.TestsSkipped != 1 || v.Packages != 1 || r.Files[0].Content != "original" {
		t.Fatal(v)
	}
}
func TestV03TruncatedLog(t *testing.T) {
	l := &limited{}
	l.Write([]byte(strings.Repeat("a", 150000)))
	v := converter.Validation{}
	finishLog(&v, l)
	if !v.OutputTruncated || !strings.Contains(v.Output, "truncated") || v.TestsPassed != 0 {
		t.Fatal("incorrect truncation status")
	}
}

func TestV06Gas(t *testing.T) {
	s := parseGas("$ gno test . -v   [.]\n--- PASS: TestA/sub (0.00s)\n--- PASS: TestA (0.00s)\n--- GAS:  12\n--- GAS:  15\n$ gno test . -v   [deps/x]\n--- PASS: TestB (0.00s)\n--- GAS:  99\n")
	if len(s) != 2 || s[0].Test != "TestA" || s[0].Gas != 12 || s[1].Package != "deps/x" || s[1].Gas != 99 {
		t.Fatal(s)
	}
}
