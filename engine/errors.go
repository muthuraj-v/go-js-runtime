package engine

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/dop251/goja"
)

// FormatError renders a readable error message with a source code frame and
// caret pointer when Goja stack/position information is available.
func FormatError(err error) string {
	if err == nil {
		return ""
	}

	var ex *goja.Exception
	if !errors.As(err, &ex) {
		return err.Error()
	}

	frames := ex.Stack()
	if len(frames) == 0 {
		return ex.Error()
	}

	top := frames[0]
	for _, f := range frames {
		if f.SrcName() != "<native>" && f.Position().Line > 0 {
			top = f
			break
		}
	}

	var b strings.Builder
	b.WriteString(ex.Value().String())

	srcName := frameDisplayName(top)
	pos := top.Position()
	if srcName != "" && srcName != "<native>" && pos.Line > 0 {
		fmt.Fprintf(&b, "\n  at %s:%d:%d", srcName, pos.Line, pos.Column)
		framePath := pos.Filename
		if framePath == "" || !fileExists(framePath) {
			framePath = top.SrcName()
		}
		if frame := buildCodeFrame(framePath, pos.Line, pos.Column); frame != "" {
			b.WriteByte('\n')
			b.WriteString(frame)
		}
	}

	for _, f := range frames {
		if f.SrcName() == "<native>" {
			continue
		}
		fn := f.FuncName()
		if fn == "" {
			fn = "<anonymous>"
		}
		p := f.Position()
		fmt.Fprintf(&b, "\n    at %s (%s:%d:%d)", fn, frameDisplayName(f), p.Line, p.Column)
	}

	return b.String()
}

func frameDisplayName(f goja.StackFrame) string {
	if fn := f.Position().Filename; fn != "" {
		return fn
	}
	return f.SrcName()
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func buildCodeFrame(srcName string, line, col int) string {
	data, err := os.ReadFile(srcName)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}

	start := line - 1
	if start < 1 {
		start = 1
	}
	end := line + 1
	if end > len(lines) {
		end = len(lines)
	}

	width := len(strconv.Itoa(end))
	var b strings.Builder
	for i := start; i <= end; i++ {
		prefix := "  "
		if i == line {
			prefix = "> "
		}
		fmt.Fprintf(&b, "%s%*d | %s\n", prefix, width, i, lines[i-1])
		if i == line && col > 0 {
			pad := strings.Repeat(" ", col-1)
			fmt.Fprintf(&b, "  %*s | %s^", width, "", pad)
			if i < end {
				b.WriteByte('\n')
			}
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}
