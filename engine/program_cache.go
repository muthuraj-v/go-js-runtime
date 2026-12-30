package engine

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

type cachedProgramKey struct {
	absPath string
	kind    string // "script" or "module"
}

type cachedProgramEntry struct {
	size    int64
	modTime int64
	prog    *goja.Program
	isESM   bool
	isTLA   bool
}

var (
	programCacheMu sync.RWMutex
	programCache   = make(map[cachedProgramKey]cachedProgramEntry)
)

// Compile parses and compiles JavaScript source into a reusable bytecode program
// that can be executed concurrently across multiple Engine instances.
func Compile(code, name string) (*goja.Program, error) {
	if name == "" {
		name = "<eval>"
	}
	slashName := filepath.ToSlash(name)
	astProg, err := parser.ParseFile(nil, slashName, code, 0, sourceMapParserOption(code))
	if err != nil {
		return nil, err
	}
	return goja.CompileAST(astProg, false)
}

func compileCachedFile(absPath, kind string, info os.FileInfo, build func() (*goja.Program, bool, bool, error)) (cachedProgramEntry, error) {
	key := cachedProgramKey{absPath: absPath, kind: kind}
	size := info.Size()
	modTime := info.ModTime().UnixNano()

	programCacheMu.RLock()
	if entry, ok := programCache[key]; ok && entry.size == size && entry.modTime == modTime {
		programCacheMu.RUnlock()
		return entry, nil
	}
	programCacheMu.RUnlock()

	prog, isESM, isTLA, err := build()
	if err != nil {
		return cachedProgramEntry{}, err
	}
	entry := cachedProgramEntry{
		size:    size,
		modTime: modTime,
		prog:    prog,
		isESM:   isESM,
		isTLA:   isTLA,
	}

	programCacheMu.Lock()
	programCache[key] = entry
	programCacheMu.Unlock()
	return entry, nil
}
