package converter

import (
	"fmt"
	"path"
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

// Pin the input build profile to the supported Go 1.23 analyzer regardless of host toolchain.
func releaseTags() []string {
	r := []string{}
	for i := 1; i <= 23; i++ {
		r = append(r, fmt.Sprintf("go1.%d", i))
	}
	return r
}
