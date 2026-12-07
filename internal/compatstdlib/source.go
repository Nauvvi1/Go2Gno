// Package compatstdlib bundles selected pure Go standard-library ports.
package compatstdlib

import "embed"

//go:embed ports/heap/heap.go ports/list/list.go ports/ring/ring.go ports/ascii85/ascii85.go ports/fnv/fnv.go ports/crc32/crc32.go ports/crc64/crc64.go ports/rand/rand.go ports/pem/pem.go ports/sha256/sha256.go ports/sha512/sha512.go ports/hmac/hmac.go ports/md5/md5.go ports/flate/flate.go ports/gzip/gzip.go ports/template/template.go LICENSE
var sources embed.FS
var imports = map[string]string{"container/heap": "heap", "container/list": "list", "container/ring": "ring", "encoding/ascii85": "ascii85", "hash/fnv": "fnv", "hash/crc32": "crc32", "hash/crc64": "crc64", "math/rand": "rand", "encoding/pem": "pem", "crypto/sha256": "sha256", "crypto/sha512": "sha512", "crypto/hmac": "hmac", "crypto/md5": "md5", "compress/flate": "flate", "compress/gzip": "gzip", "text/template": "template"}

func Source(ip string) (name, src, license string, ok bool) {
	name, ok = imports[ip]
	if !ok {
		return
	}
	b, e := sources.ReadFile("ports/" + name + "/" + name + ".go")
	if e != nil {
		return "", "", "", false
	}
	l, e := sources.ReadFile("LICENSE")
	if e != nil {
		return "", "", "", false
	}
	return name, string(b), string(l), true
}
