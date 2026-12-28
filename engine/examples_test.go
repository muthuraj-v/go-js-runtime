package engine

import (
	"path/filepath"
	"testing"
	"time"
)

func TestExampleScripts(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "examples", "*.js"))
	if err != nil {
		t.Fatalf("glob examples failed: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("expected at least one example script in examples/")
	}

	for _, file := range files {
		file := file
		t.Run(filepath.Base(file), func(t *testing.T) {
			js := New()
			js.SetTimeout(2 * time.Second)

			res, err := js.RunFile(file)
			if err != nil {
				t.Fatalf("%s failed: %v\noutput:\n%s", file, err, res.Output)
			}
			if res.Output == "" {
				t.Logf("%s produced no console output", file)
			}
		})
	}
}
