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
	"sort"
	"strings"
	"time"
)

const Image = "ghcr.io/gnolang/gno/gno:v1.8.0"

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

type limited struct{ b strings.Builder }

func (l *limited) Write(p []byte) (int, error) {
	n := len(p)
	if remain := 32768 - l.b.Len(); remain > 0 {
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
	os.Chmod(dir, 0755)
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
		if path.Base(f.Name) == "gnomod.toml" {
			dirs = append(dirs, path.Dir(f.Name))
		}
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
			fmt.Fprintf(log, "\n$ gno %s .   [%s]\n", action, d)
			var cmd *exec.Cmd
			name := ""
			if r.Mode == "local" {
				cmd = exec.CommandContext(ctx, "gno", action, ".")
				cmd.Dir = filepath.Join(dir, d)
			} else {
				var id [12]byte
				rand.Read(id[:])
				name = "go2gno-" + hex.EncodeToString(id[:])
				cmd = exec.CommandContext(ctx, "docker", "run", "--rm", "--pull=never", "--name", name, "--network=none", "--memory=384m", "--memory-swap=384m", "--cpus=1", "--pids-limit=64", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=64m", "--user=65534:65534", "-e", "HOME=/tmp", "-e", "GNOHOME=/tmp/gnohome", "-e", "GOMAXPROCS=2", "--mount", "type=bind,src="+dir+",dst=/src,readonly", "-w", path.Join("/src", d), r.Image, action, ".")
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
				v.Output = log.b.String()
				return v
			}
		}
		v.Packages++
	}
	v.Output = log.b.String()
	return v
}
