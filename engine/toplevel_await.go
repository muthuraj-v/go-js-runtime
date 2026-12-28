package engine

import (
	"strings"

	"github.com/dop251/goja"
)

// prepareTopLevelAwait uses Goja's own parser to detect scripts that only parse
// inside an async function (i.e. top-level await). Normal scripts and REPL
// declarations are left untouched so persistent state and return values stay exact.
func prepareTopLevelAwait(name, code string) (string, bool) {
	if !strings.Contains(code, "await") {
		return code, false
	}
	if _, err := goja.Parse(name, code); err == nil {
		return code, false
	}

	wrapped := "(async () => {\n" + code + "\n})()"
	if _, err := goja.Parse(name, wrapped); err != nil {
		return code, false
	}
	return wrapped, true
}
