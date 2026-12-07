package validator

import (
	"context"
	"encoding/json"
	"fmt"
	"go2gno/internal/converter"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The cloud runner is an adapter only. It never falls back to local execution.
// The bridge creates a disposable network-denied Vercel Sandbox per validation.
func sandboxBridge() string {
	if p := os.Getenv("GO2GNO_SANDBOX_BRIDGE"); p != "" {
		return p
	}
	return "/opt/go2gno/sandbox/run.mjs"
}
func sandboxAvailable() bool {
	if strings.TrimSpace(os.Getenv("GO2GNO_SANDBOX_IMAGE")) == "" {
		return false
	}
	if os.Getenv("VERCEL_OIDC_TOKEN") == "" && (os.Getenv("VERCEL_TOKEN") == "" || os.Getenv("VERCEL_TEAM_ID") == "" || os.Getenv("VERCEL_PROJECT_ID") == "") {
		return false
	}
	_, e := exec.LookPath("node")
	if e != nil {
		return false
	}
	st, e := os.Stat(sandboxBridge())
	return e == nil && st.Mode().IsRegular()
}

type sandboxRequest struct {
	Root     string   `json:"root"`
	Dirs     []string `json:"dirs"`
	BudgetMS int64    `json:"budgetMs"`
	LogLimit int      `json:"logLimit"`
}
type sandboxResponse struct {
	Status    string `json:"status"`
	Packages  int    `json:"packages"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated"`
}

func (r *Runner) validateSandbox(ctx context.Context, dir string, dirs []string) converter.Validation {
	v := converter.Validation{Status: "unavailable"}
	budget := r.Timeout
	if budget <= 0 {
		budget = 75 * time.Second
	}
	limit := r.LogLimit
	if limit <= 0 {
		limit = 131072
	}
	if limit > 131072 {
		limit = 131072
	}
	// Reserve time for stop/cleanup, with a separate hard process deadline.
	if budget > 75*time.Second {
		budget = 75 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	deadline, _ := ctx.Deadline()
	ms := time.Until(deadline).Milliseconds() - 5000
	if ms < 1000 {
		v.Status = "timeout"
		v.Output = "Gno Sandbox deadline expired."
		return v
	}
	abs, e := filepath.Abs(dir)
	if e != nil {
		v.Output = "Gno Sandbox source staging failed."
		return v
	}
	input, e := json.Marshal(sandboxRequest{Root: abs, Dirs: dirs, BudgetMS: ms, LogLimit: limit})
	if e != nil {
		v.Output = "Gno Sandbox request encoding failed."
		return v
	}
	cmd := exec.CommandContext(ctx, "node", sandboxBridge())
	cmd.Stdin = strings.NewReader(string(input))
	// JSON escapes can expand the bounded log up to six times. Do not retain
	// unlimited helper output, or expose authentication errors to the browser.
	stdout := &limited{limit: 8*limit + 4096}
	stderr := &limited{limit: 4096}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if e = cmd.Run(); e != nil || stdout.truncated {
		if ctx.Err() != nil {
			v.Status = "timeout"
			v.Output = "Gno Sandbox validation timed out."
		} else {
			v.Output = "Gno Sandbox bridge failed. Check project OIDC, image availability and function logs."
		}
		return v
	}
	var res sandboxResponse
	if e = json.Unmarshal([]byte(stdout.b.String()), &res); e != nil {
		v.Output = "Invalid Gno Sandbox response."
		return v
	}
	switch res.Status {
	case "passed", "failed", "timeout", "unavailable":
	default:
		v.Output = "Unknown Gno Sandbox result."
		return v
	}
	if res.Packages < 0 || res.Packages > len(dirs) || (res.Status == "passed" && res.Packages != len(dirs)) {
		v.Output = "Incomplete Gno Sandbox result."
		return v
	}
	v.Status = res.Status
	v.Packages = res.Packages
	log := &limited{limit: limit}
	fmt.Fprint(log, res.Output)
	log.truncated = log.truncated || res.Truncated
	finishLog(&v, log)
	return v
}
