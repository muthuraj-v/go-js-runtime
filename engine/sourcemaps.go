package engine

import (
	"encoding/base64"
	"net/url"
	"os"
	"runtime"
	"strings"

	"github.com/dop251/goja/parser"
)

// setupSourceMaps configures Goja to load both file-based .map files (including
// file:// URLs on Windows) and inline base64 data-URL source maps.
func setupSourceMaps(e *Engine) {
	e.vm.SetParserOptions(parser.WithSourceMapLoader(loadSourceMap))
}

// sourceMapParserOption skips source map scanning completely when a script
// does not reference sourceMappingURL.
func sourceMapParserOption(code string) parser.Option {
	if strings.Contains(code, "sourceMappingURL") {
		return parser.WithSourceMapLoader(loadSourceMap)
	}
	return parser.WithDisableSourceMaps
}

func loadSourceMap(mapPath string) ([]byte, error) {
	if strings.HasPrefix(mapPath, "data:") {
		const marker = ";base64,"
		if idx := strings.Index(mapPath, marker); idx >= 0 {
			encoded := mapPath[idx+len(marker):]
			return base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
		}
	}
	if strings.HasPrefix(mapPath, "file://") {
		if u, err := url.Parse(mapPath); err == nil {
			p := u.Path
			if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
				p = p[1:]
			}
			return os.ReadFile(p)
		}
	}
	return os.ReadFile(mapPath)
}
