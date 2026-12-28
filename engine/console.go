package engine

import (
	"encoding/json"
	"strings"

	"github.com/dop251/goja"
)

func setupConsole(e *Engine) {
	logWithPrefix := func(prefix string) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			parts := make([]string, 0, len(call.Arguments))
			for _, arg := range call.Arguments {
				parts = append(parts, formatValue(arg, false))
			}

			line := strings.Join(parts, " ")
			if prefix != "" {
				line = prefix + " " + line
			}
			e.writeOutput(line)

			return goja.Undefined()
		}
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
	}

	e.vm.Set("console", console)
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
