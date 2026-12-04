package converter

import (
	"go/build"
	"go/version"
	"path"
	"runtime"
	"strings"
)

// Read module identity only. We never execute go.mod, run go generate, or
// follow local paths outside the supplied in-memory file tree.
func moduleIdentity(src string) string {
	for _, line := range strings.Split(src, "\n") {
		v := strings.Fields(line)
		if len(v) >= 2 && v[0] == "module" {
			return strings.Trim(v[1], `"`)
		}
	}
	return ""
}
func packageImportPath(dir string, modules map[string]string) string {
	for d := dir; ; d = path.Dir(d) {
		if mod := modules[d]; mod != "" {
			if d == dir {
				return mod
			}
			if d == "." {
				return mod + "/" + dir
			}
			return mod + "/" + strings.TrimPrefix(dir, d+"/")
		}
		if d == "." {
			break
		}
	}
	if dir == "." {
		return "migration.local/project"
	}
	return "migration.local/project/" + dir
}

// Use the toolchain that built the analyzer; do not pretend to type-check newer Go semantics.
func releaseTags() []string {
	return append([]string(nil), build.Default.ReleaseTags...)
}

func analyzerVersion() string {
	v := version.Lang(runtime.Version())
	if v == "" {
		return "go1.23"
	}
	return v
}
func requiredGo(src string) string {
	for _, line := range strings.Split(src, "\n") {
		p := strings.Fields(line)
		if len(p) >= 2 && p[0] == "go" {
			v := "go" + p[1]
			if version.IsValid(v) {
				return v
			}
		}
	}
	return ""
}
