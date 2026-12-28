package engine

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dop251/goja"
)

func setupConsole(e *Engine) {
	timers := make(map[string]time.Time)
	counts := make(map[string]int)

	formatArgs := func(args []goja.Value) string {
		parts := make([]string, 0, len(args))
		for _, arg := range args {
			parts = append(parts, formatValue(arg, false))
		}
		return strings.Join(parts, " ")
	}

	logWithPrefix := func(prefix string) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			line := formatArgs(call.Arguments)
			if prefix != "" {
				line = prefix + " " + line
			}
			e.writeOutput(line)
			return goja.Undefined()
		}
	}

	labelArg := func(call goja.FunctionCall) string {
		arg := call.Argument(0)
		if arg == nil || goja.IsUndefined(arg) || goja.IsNull(arg) {
			return "default"
		}
		return arg.String()
	}

	console := map[string]interface{}{
		"log":   logWithPrefix(""),
		"info":  logWithPrefix("[INFO]"),
		"warn":  logWithPrefix("[WARN]"),
		"error": logWithPrefix("[ERROR]"),
		"clear": func(call goja.FunctionCall) goja.Value {
			e.output.Reset()
			return goja.Undefined()
		},
		"dir": func(call goja.FunctionCall) goja.Value {
			arg := call.Argument(0)
			if arg != nil && !goja.IsUndefined(arg) && !goja.IsNull(arg) {
				if data, err := json.MarshalIndent(arg.Export(), "", "  "); err == nil {
					e.writeOutput(string(data))
					return goja.Undefined()
				}
			}
			e.writeOutput(formatValue(arg, false))
			return goja.Undefined()
		},
		"assert": func(call goja.FunctionCall) goja.Value {
			if call.Argument(0).ToBoolean() {
				return goja.Undefined()
			}
			msg := "Assertion failed"
			if len(call.Arguments) > 1 {
				msg += ": " + formatArgs(call.Arguments[1:])
			}
			e.writeOutput("[ASSERT] " + msg)
			return goja.Undefined()
		},
		"time": func(call goja.FunctionCall) goja.Value {
			label := labelArg(call)
			if _, exists := timers[label]; exists {
				e.writeOutput(fmt.Sprintf("[WARN] Timer '%s' already exists", label))
				return goja.Undefined()
			}
			timers[label] = time.Now()
			return goja.Undefined()
		},
		"timeEnd": func(call goja.FunctionCall) goja.Value {
			label := labelArg(call)
			start, exists := timers[label]
			if !exists {
				e.writeOutput(fmt.Sprintf("[WARN] Timer '%s' does not exist", label))
				return goja.Undefined()
			}
			delete(timers, label)
			elapsed := time.Since(start)
			e.writeOutput(fmt.Sprintf("%s: %.3fms", label, float64(elapsed)/float64(time.Millisecond)))
			return goja.Undefined()
		},
		"count": func(call goja.FunctionCall) goja.Value {
			label := labelArg(call)
			counts[label]++
			e.writeOutput(fmt.Sprintf("%s: %d", label, counts[label]))
			return goja.Undefined()
		},
		"countReset": func(call goja.FunctionCall) goja.Value {
			label := labelArg(call)
			delete(counts, label)
			return goja.Undefined()
		},
		"trace": func(call goja.FunctionCall) goja.Value {
			header := "[TRACE]"
			if len(call.Arguments) > 0 {
				header += " " + formatArgs(call.Arguments)
			}
			e.writeOutput(header)
			frames := e.vm.CaptureCallStack(0, nil)
			for _, f := range frames {
				name := f.FuncName()
				if name == "" {
					name = "<anonymous>"
				}
				pos := f.Position()
				e.writeOutput(fmt.Sprintf("    at %s (%s:%d:%d)", name, f.SrcName(), pos.Line, pos.Column))
			}
			return goja.Undefined()
		},
		"table": func(call goja.FunctionCall) goja.Value {
			e.writeOutput(formatTable(call.Argument(0)))
			return goja.Undefined()
		},
	}

	e.vm.Set("console", console)
}

func formatTable(v goja.Value) string {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return formatValue(v, false)
	}

	rows, ok := v.Export().([]interface{})
	if !ok || len(rows) == 0 {
		return formatValue(v, false)
	}

	colSet := make(map[string]struct{})
	hasObjects := false
	for _, r := range rows {
		if m, isMap := r.(map[string]interface{}); isMap {
			hasObjects = true
			for k := range m {
				colSet[k] = struct{}{}
			}
		}
	}

	if !hasObjects {
		var lines []string
		lines = append(lines, "(index) | Value")
		for i, r := range rows {
			lines = append(lines, fmt.Sprintf("%-7d | %v", i, r))
		}
		return strings.Join(lines, "\n")
	}

	cols := make([]string, 0, len(colSet))
	for k := range colSet {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = len(c)
	}
	data := make([][]string, len(rows))
	for i, r := range rows {
		m, _ := r.(map[string]interface{})
		rowCells := make([]string, len(cols))
		for j, c := range cols {
			cell := ""
			if m != nil {
				if val, exists := m[c]; exists {
					cell = fmt.Sprint(val)
				}
			}
			rowCells[j] = cell
			if len(cell) > widths[j] {
				widths[j] = len(cell)
			}
		}
		data[i] = rowCells
	}

	var b strings.Builder
	writeRow := func(index string, cells []string) {
		fmt.Fprintf(&b, "%-7s", index)
		for j, cell := range cells {
			fmt.Fprintf(&b, " | %-*s", widths[j], cell)
		}
		b.WriteByte('\n')
	}

	writeRow("(index)", cols)
	for i, cells := range data {
		writeRow(fmt.Sprint(i), cells)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func formatValue(v goja.Value, quoteStrings bool) string {
	if v == nil || goja.IsUndefined(v) {
		return "undefined"
	}
	if goja.IsNull(v) {
		return "null"
	}

	if obj, ok := v.(*goja.Object); ok {
		if _, isFn := goja.AssertFunction(v); isFn {
			return v.String()
		}
		switch obj.ClassName() {
		case "Date", "RegExp", "Error":
			return v.String()
		}

		data, err := json.Marshal(v.Export())
		if err == nil {
			return string(data)
		}
		return v.String()
	}

	if quoteStrings && v.ExportType().String() == "string" {
		if b, err := json.Marshal(v.String()); err == nil {
			return string(b)
		}
	}

	return v.String()
}
