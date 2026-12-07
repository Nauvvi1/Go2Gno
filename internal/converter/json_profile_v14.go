package converter

import (
	"encoding/json"
	"go/types"
	"strings"
)

// Probe the stdlib linked into the analyzer, not the go.mod language version.
// Go 1.27's v1 facade and older encoding/json implementations differ in a
// few observable cases. The converter emits a fixed profile for the host that
// analyzed the input; the migrated code does not perform runtime probing.
var jsonLiteralReplacement = func() bool {
	b, err := json.Marshal(string([]byte{0xff}))
	return err == nil && string(b) == "\"\ufffd\""
}()
var jsonOverflowAllocates = func() bool {
	var v any
	err := json.Unmarshal([]byte("1e999"), &v)
	return err != nil && v != nil
}()

func jsonNamedKind(t *types.Named) string {
	o := t.Obj()
	if o.Pkg() == nil {
		return ""
	}
	if o.Pkg().Path() == "encoding/json" && (o.Name() == "RawMessage" || o.Name() == "Number") {
		return o.Name()
	}
	// Starting with Go 1.27, RawMessage is an alias of jsontext.Value.
	if o.Pkg().Path() == "encoding/json/jsontext" && o.Name() == "Value" {
		return "RawMessage"
	}
	return ""
}

func jsonProfileWire(src string, literalReplacement bool) string {
	if literalReplacement {
		src = strings.ReplaceAll(src, `out=append(out,'\\','u','f','f','f','d');i++;continue`, `out=append(out,[]byte(string(rune(0xfffd)))...);i++;continue`)
	}
	return src
}
