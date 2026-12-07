package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"go2gno/internal/converter"
	"go2gno/internal/projectio"
	"go2gno/internal/validator"
	"go2gno/internal/webapp"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	// Trimpath release binaries do not embed GOROOT. Discover the installed Go
	// toolchain once, so the standard-library type importer works after relocation.
	if build.Default.GOROOT == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		cmd := exec.CommandContext(ctx, "go", "env", "GOROOT")
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOWORK=off")
		if b, e := cmd.Output(); e == nil {
			root := strings.TrimSpace(string(b))
			if info, e := os.Stat(filepath.Join(root, "src")); e == nil && info.IsDir() {
				build.Default.GOROOT = root
			}
		}
		cancel()
	}
	if len(os.Args) < 2 {
		usage()
		return
	}
	var e error
	switch os.Args[1] {
	case "serve":
		e = serve(os.Args[2:])
	case "convert":
		e = convert(os.Args[2:])
	case "version", "--version":
		fmt.Println("go2gno 0.14.0")
	case "help", "-h", "--help":
		usage()
	default:
		e = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func usage() {
	fmt.Println("Go2Gno 0.14.0\n  go2gno serve [-addr 127.0.0.1:8080] [-validator docker|sandbox|off] [-workers 1..4]\n  go2gno convert [-out migrated] [-module gno.land/p/demo/go2gno_migrated] [-architecture auto|pure|realm] [-build-tags appengine,safe,noasm] [-validate] [-packages .,subdir] [-exclude-functions file_test.go:TestName] [-closed-world] [-prune-unused-generics] [-fetch-deps] [-save-source input.zip] [-revision commit] [-skip-tests] [-exclude-tests file_test.go] [-validator docker|local] [-validation-packages 64] [-validation-timeout 5m] <file|directory|zip|github-url>\n  go2gno version")
}
func serve(args []string) error {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := f.String("addr", "127.0.0.1:8080", "listen address")
	mode := f.String("validator", "docker", "docker, sandbox or off")
	workers := f.Int("workers", 2, "maximum concurrent API jobs (1-4)")
	if e := f.Parse(args); e != nil {
		return e
	}
	if *mode != "docker" && *mode != "off" && *mode != "sandbox" {
		return errors.New("server permits docker, sandbox or off only; local validation is CLI-only")
	}
	if *workers < 1 || *workers > 4 {
		return fmt.Errorf("workers must be between 1 and 4")
	}
	s := http.Server{Addr: *addr, Handler: webapp.HandlerWithWorkers(validator.New(*mode), *workers), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 90 * time.Second, WriteTimeout: 240 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 16}
	log.Printf("Go2Gno listening on http://%s", *addr)
	return s.ListenAndServe()
}
func readInput(src string) ([]converter.File, error) {
	if strings.HasPrefix(src, "https://github.com/") {
		return projectio.FetchGitHub(context.Background(), src)
	}
	st, e := os.Stat(src)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() {
		if st.Size() > projectio.MaxArchive {
			return nil, fmt.Errorf("input too large")
		}
		b, e := os.ReadFile(src)
		if e != nil {
			return nil, e
		}
		if strings.HasSuffix(src, ".zip") {
			return projectio.ReadZip(b, false)
		}
		return []converter.File{{Name: filepath.Base(src), Content: string(b)}}, nil
	}
	out := []converter.File{}
	total := 0
	e = filepath.WalkDir(src, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if p != src && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !converter.AllowedName(d.Name()) {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if info.Size() > int64(converter.MaxBytes-total) || len(out) >= converter.MaxFiles {
			return fmt.Errorf("source too large")
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		total += len(b)
		rel, _ := filepath.Rel(src, p)
		out = append(out, converter.File{Name: filepath.ToSlash(rel), Content: string(b)})
		return nil
	})
	return out, e
}
func convert(args []string) error {
	f := flag.NewFlagSet("convert", flag.ContinueOnError)
	out := f.String("out", "migrated", "new output directory")
	mod := f.String("module", converter.DefaultModule, "Gno package path")
	buildTags := f.String("build-tags", "", "comma-separated opt-in portable build tags: appengine,safe,noasm")
	architecture := f.String("architecture", "auto", "target architecture: auto, pure or realm")
	check := f.Bool("validate", false, "run official Gno lint/test")
	skipTests := f.Bool("skip-tests", false, "exclude tests from migration and preserve originals")
	excludeTests := f.String("exclude-tests", "", "comma-separated relative _test.go paths to preserve but exclude")
	include := f.String("packages", "", "comma-separated root package directories and their bundled dependencies, . for root")
	excludeFuncs := f.String("exclude-functions", "", "comma-separated relative _test.go:FunctionName")
	closed := f.Bool("closed-world", false, "specialize exported generic declarations and supported math/big.Int API for observed uses; changes public API")
	fetchDeps := f.Bool("fetch-deps", false, "download checksum-pinned dependency packages from Go proxy")
	revision := f.String("revision", "", "pin GitHub import to commit hash")
	prune := f.Bool("prune-unused-generics", false, "explicitly omit uninstantiated generic declarations in closed-world groups, retaining originals")
	snapshot := f.String("save-source", "", "save original imported source ZIP for reproducible QA")
	mode := f.String("validator", "docker", "docker or local (trusted code only)")
	maxValidationPackages := f.Int("validation-packages", 64, "CLI maximum Gno packages (1-64)")
	validationTimeout := f.Duration("validation-timeout", 300*time.Second, "CLI total Gno validation budget (1s-10m)")
	if e := f.Parse(args); e != nil {
		return e
	}
	if f.NArg() != 1 {
		return fmt.Errorf("specify one input path or GitHub URL")
	}
	if *maxValidationPackages < 1 || *maxValidationPackages > 64 || *validationTimeout < time.Second || *validationTimeout > 10*time.Minute {
		return fmt.Errorf("invalid CLI validation limits")
	}
	if *mode != "docker" && *mode != "local" {
		return fmt.Errorf("invalid validator mode")
	}
	var files []converter.File
	var e error
	if *revision != "" {
		if !strings.HasPrefix(f.Arg(0), "https://github.com/") {
			return fmt.Errorf("revision requires a GitHub URL")
		}
		files, e = projectio.FetchGitHubRevision(context.Background(), f.Arg(0), *revision)
	} else {
		files, e = readInput(f.Arg(0))
	}
	if e != nil {
		return e
	}
	var excluded []string
	for _, p := range strings.Split(*excludeTests, ",") {
		if p = strings.TrimSpace(p); p != "" {
			excluded = append(excluded, p)
		}
	}
	var tags []string
	for _, tag := range strings.Split(*buildTags, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	split := func(s string) []string {
		var a []string
		for _, v := range strings.Split(s, ",") {
			if v = strings.TrimSpace(v); v != "" {
				a = append(a, v)
			}
		}
		return a
	}
	if *fetchDeps {
		bundle, e := projectio.BundleDependencies(context.Background(), files, split(*include), *skipTests)
		if e != nil {
			return fmt.Errorf("dependency import: %w", e)
		}
		files = bundle.Files
		*include = strings.Join(bundle.Packages, ",")
		for _, dep := range bundle.Dependencies {
			fmt.Fprintf(os.Stderr, "Bundled %s@%s (%s)\n", dep.Module, dep.Version, dep.Sum)
		}
	}
	if *snapshot != "" {
		b, e := projectio.WriteZip(files)
		if e != nil {
			return e
		}
		f, e := os.OpenFile(*snapshot, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if e != nil {
			return e
		}
		_, e = f.Write(b)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	r, e := converter.Convert(converter.Request{Files: files, IncludePackages: split(*include), ExcludeFunctions: split(*excludeFuncs), ClosedWorld: *closed, PruneUnusedGenerics: *prune, Module: *mod, Architecture: *architecture, BuildTags: tags, SkipTests: *skipTests, ExcludeTests: excluded})
	if e != nil {
		return e
	}
	if *check {
		runner := validator.New(*mode)
		runner.MaxPackages = *maxValidationPackages
		runner.Timeout = *validationTimeout
		runner.LogLimit = 1 << 20
		r.Validation = runner.Validate(context.Background(), r)
	}
	if e = os.Mkdir(*out, 0755); e != nil {
		return fmt.Errorf("output must be a new directory: %w", e)
	}
	for _, file := range r.Files {
		n := filepath.Join(*out, filepath.FromSlash(file.Name))
		if e = os.MkdirAll(filepath.Dir(n), 0755); e != nil {
			return e
		}
		if e = os.WriteFile(n, []byte(file.Content), 0644); e != nil {
			return e
		}
	}
	b, _ := json.MarshalIndent(r, "", "  ")
	if e = os.WriteFile(filepath.Join(*out, "go2gno-report.json"), b, 0644); e != nil {
		return e
	}
	for _, d := range r.Diagnostics {
		fmt.Printf("%s:%d:%d [%s] %s\n", d.File, d.Line, d.Column, d.Severity, d.Message)
	}
	fmt.Printf("%d changes, %d warnings, %d errors; validation: %s\nArchitecture: %s; module: %s\nOutput: %s\n", r.Changes, r.Warnings, r.Errors, r.Validation.Status, r.Architecture, r.Module, *out)
	if *check {
		fmt.Println(r.Validation.Output)
		if !r.Validation.OutputTruncated {
			fmt.Printf("Test outcomes (including subtests): %d passed, %d failed, %d skipped\n", r.Validation.TestsPassed, r.Validation.TestsFailed, r.Validation.TestsSkipped)
			if len(r.Validation.GasSamples) > 0 {
				fmt.Printf("GAS: %d top-level test measurements saved in report (not per-call costs)\n", len(r.Validation.GasSamples))
			}
		}
	}
	if r.Errors > 0 || (*check && r.Validation.Status != "passed") {
		return fmt.Errorf("migration requires review; draft files were exported")
	}
	return nil
}
