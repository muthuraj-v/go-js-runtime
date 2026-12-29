package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/muthuraj-v/go-js-runtime/engine"
)

type fileStamp struct {
	modTime time.Time
	size    int64
}

func watchAndRun(js *engine.Engine, entry string, args []string) {
	absEntry, err := filepath.Abs(entry)
	if err != nil {
		absEntry = entry
	}

	runOnce := func() map[string]fileStamp {
		js.Reset()
		js.SetArgs(append([]string{"go-js-runtime"}, args...))
		fmt.Printf("[watch] running %s\n", entry)
		_, runErr := js.RunFile(entry)
		if runErr != nil {
			fmt.Fprintln(os.Stderr, "Error:", engine.FormatError(runErr))
		}

		watched := append([]string{absEntry}, js.LoadedFiles()...)
		return snapshotFiles(watched)
	}

	stamps := runOnce()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		if changed := filesChanged(stamps); changed {
			fmt.Println("\n[watch] change detected, rerunning...")
			stamps = runOnce()
		}
	}
}

func snapshotFiles(paths []string) map[string]fileStamp {
	stamps := make(map[string]fileStamp, len(paths))
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil {
			stamps[p] = fileStamp{modTime: info.ModTime(), size: info.Size()}
		}
	}
	return stamps
}

func filesChanged(stamps map[string]fileStamp) bool {
	for p, prev := range stamps {
		info, err := os.Stat(p)
		if err != nil {
			return true
		}
		if !info.ModTime().Equal(prev.modTime) || info.Size() != prev.size {
			return true
		}
	}
	return false
}
