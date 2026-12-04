// Package validator executes the official Gno toolchain, never arbitrary host code.
package validator

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"go2gno/internal/converter"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const Image = "ghcr.io/gnolang/gno/gno:v1.8.1"

type Runner struct {
	Mode  string
	Image string
	Slots chan struct{}
}

func New(mode string) *Runner {
	if mode == "" {
		mode = "docker"
	}
	return &Runner{Mode: mode, Image: Image, Slots: make(chan struct{}, 1)}
}
func (r *Runner) Available() bool {
	if r.Mode == "off" {
		return false
	}
	if r.Mode == "local" {
		_, e := exec.LookPath("gno")
		return e == nil
	}
	if r.Mode != "docker" {
		return false
	}
	_, e := exec.LookPath("docker")
	return e == nil
}

type limited struct {
	b         strings.Builder
	truncated bool
}

func (l *limited) Write(p []byte) (int, error) {
	n := len(p)
	if n > 131072-l.b.Len() {
		l.truncated = true
	}
	if remain := 131072 - l.b.Len(); remain > 0 {
		if len(p) > remain {
			p = p[:remain]
		}
		l.b.Write(p)
	}
	return n, nil
}
func (r *Runner) Validate(ctx context.Context, result converter.Result) converter.Validation {
	v := converter.Validation{Status: "unavailable"}
	if result.Errors > 0 {
		v.Status = "blocked"
		v.Output = "Resolve conversion errors before running Gno validation."
		return v
	}
	if !r.Available() {
		v.Output = "Gno validator unavailable. Install Docker and pull the official Gno image (see README). No Gno checks have been run."
		return v
	}
	select {
	case r.Slots <- struct{}{}:
		defer func() { <-r.Slots }()
	default:
		v.Status = "busy"
		v.Output = "Validator is busy. Try again shortly."
		return v
	}
	dir, e := os.MkdirTemp("", "go2gno-validate-")
	if e != nil {
		v.Output = e.Error()
		return v
	}
	defer os.RemoveAll(dir)
	// Keep the host parent private. Only the disposable child tree is mounted.
	dir = filepath.Join(dir, "src")
	if e = os.Mkdir(dir, 0700); e != nil {
		v.Output = e.Error()
		return v
	}
	if e = os.Chmod(dir, 0777); e != nil {
		v.Output = e.Error()
		return v
	}
	dirs := []string{}
	for _, f := range result.Files {
		if !converter.SafePath(f.Name) {
			v.Output = "Unsafe path"
			return v
		}
		n := filepath.Join(dir, filepath.FromSlash(f.Name))
		if e = os.MkdirAll(filepath.Dir(n), 0755); e != nil {
			v.Output = e.Error()
			return v
		}
		if e = os.WriteFile(n, []byte(f.Content), 0644); e != nil {
			v.Output = e.Error()
			return v
		}
		if e = os.Chmod(n, 0666); e != nil {
			v.Output = e.Error()
			return v
		}
		if path.Base(f.Name) == "gnomod.toml" {
			dirs = append(dirs, path.Dir(f.Name))
		}
	}
	if e = filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return os.Chmod(p, 0777)
		}
		return nil
	}); e != nil {
		v.Output = e.Error()
		return v
	}
	if len(dirs) == 0 || len(dirs) > 12 {
		v.Status = "blocked"
		v.Output = "Validation supports 1–12 packages per run."
		return v
	}
	sort.Strings(dirs)
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	log := &limited{}
	v.Status = "passed"
	for _, d := range dirs {
		for _, action := range []string{"lint", "test"} {
			args := []string{action, "."}
			if action == "test" {
				args = append(args, "-v")
			}
			fmt.Fprintf(log, "\n$ gno %s   [%s]\n", strings.Join(args, " "), d)
			var cmd *exec.Cmd
			name := ""
			if r.Mode == "local" {
				cmd = exec.CommandContext(ctx, "gno", args...)
				cmd.Dir = filepath.Join(dir, d)
			} else {
				var id [12]byte
				rand.Read(id[:])
				name = "go2gno-" + hex.EncodeToString(id[:])
				cmd = exec.CommandContext(ctx, "docker", "run", "--rm", "--pull=never", "--name", name, "--network=none", "--memory=512m", "--memory-swap=512m", "--cpus=1", "--pids-limit=64", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=64m", "--user=65534:65534", "-e", "HOME=/tmp", "-e", "GNOHOME=/tmp/gnohome", "-e", "GOMAXPROCS=2", "--mount", "type=bind,src="+dir+",dst=/src", "-w", path.Join("/src", d), r.Image)
				cmd.Args = append(cmd.Args, args...)
			}
			cmd.Stdout = log
			cmd.Stderr = log
			err := cmd.Run()
			if name != "" && ctx.Err() != nil {
				c, stop := context.WithTimeout(context.Background(), 4*time.Second)
				_ = exec.CommandContext(c, "docker", "rm", "-f", name).Run()
				stop()
			}
			if err != nil {
				v.Status = "failed"
				if ctx.Err() != nil {
					v.Status = "timeout"
				} else if r.Mode == "docker" && (strings.Contains(log.b.String(), "Cannot connect to the Docker daemon") || strings.Contains(log.b.String(), "No such image") || strings.Contains(log.b.String(), "permission denied while trying to connect")) {
					v.Status = "unavailable"
				}
				fmt.Fprintf(log, "\n%s\n", err)
				finishLog(&v, log)
				return v
			}
		}
		v.Packages++
	}
	finishLog(&v, log)
	return v
}

var testOutcome = regexp.MustCompile(`(?m)^\s*--- (PASS|FAIL|SKIP):\s`)

func finishLog(v *converter.Validation, l *limited) {
	v.Output = l.b.String()
	v.OutputTruncated = l.truncated
	if l.truncated {
		v.Output += "\n[Tool output truncated; test counters unavailable.]\n"
		return
	}
	for _, m := range testOutcome.FindAllStringSubmatch(v.Output, -1) {
		switch m[1] {
		case "PASS":
			v.TestsPassed++
		case "FAIL":
			v.TestsFailed++
		case "SKIP":
			v.TestsSkipped++
		}
	}
}
