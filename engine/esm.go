package engine

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reImportSideEffect  = regexp.MustCompile(`^import\s+(['"][^'"]+['"])\s*;?\s*$`)
	reImportNamespace   = regexp.MustCompile(`^import\s+\*\s+as\s+(\w+)\s+from\s+(['"][^'"]+['"])\s*;?\s*$`)
	reImportDefAndNamed = regexp.MustCompile(`^import\s+(\w+)\s*,\s*\{([^}]+)\}\s+from\s+(['"][^'"]+['"])\s*;?\s*$`)
	reImportNamed       = regexp.MustCompile(`^import\s+\{([^}]+)\}\s+from\s+(['"][^'"]+['"])\s*;?\s*$`)
	reImportDefault     = regexp.MustCompile(`^import\s+(\w+)\s+from\s+(['"][^'"]+['"])\s*;?\s*$`)

	reExportAll        = regexp.MustCompile(`^export\s+\*\s+from\s+(['"][^'"]+['"])\s*;?\s*$`)
	reExportNamedFrom  = regexp.MustCompile(`^export\s+\{([^}]+)\}\s+from\s+(['"][^'"]+['"])\s*;?\s*$`)
	reExportNamedLocal = regexp.MustCompile(`^export\s+\{([^}]+)\}\s*;?\s*$`)
	reExportDefault    = regexp.MustCompile(`^export\s+default\s+(.+)$`)
	reExportVar        = regexp.MustCompile(`^export\s+(const|let|var)\s+(\w+)(\b.*)$`)
	reExportFunc       = regexp.MustCompile(`^export\s+(async\s+)?function\s+(\w+)(\b.*)$`)
	reExportClass      = regexp.MustCompile(`^export\s+class\s+(\w+)(\b.*)$`)
)

// transformESMIfNeeded converts common ES module import/export syntax into
// CommonJS require()/module.exports so pure Goja (whose AST lacks Import/Export
// nodes) can run .mjs files and ESM-style .js files with zero external transpilers.
func transformESMIfNeeded(filename, code string) (string, bool) {
	isMJS := strings.EqualFold(filepath.Ext(filename), ".mjs")
	lines := strings.Split(code, "\n")

	if !isMJS && !looksLikeESM(lines) {
		return code, false
	}

	var (
		out         []string
		trailing    []string
		usesESM     bool
		helperAdded bool
		modCounter  int
	)

	addHelper := func() {
		if helperAdded {
			return
		}
		helperAdded = true
		out = append([]string{
			`const __esmDefault = (m) => (m && m.__esModule && "default" in m ? m.default : m);`,
		}, out...)
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)

		// import "./side-effect.js"
		if m := reImportSideEffect.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`require(%s);`, m[1]))
			continue
		}
		// import * as ns from "./mod.js"
		if m := reImportNamespace.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`const %s = require(%s);`, m[1], m[2]))
			continue
		}
		// import def, { a, b as c } from "./mod.js"
		if m := reImportDefAndNamed.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			addHelper()
			modCounter++
			tmp := fmt.Sprintf("__esmMod%d", modCounter)
			out = append(out, fmt.Sprintf(`const %s = require(%s); const %s = __esmDefault(%s); const { %s } = %s;`,
				tmp, m[3], m[1], tmp, convertNamedImports(m[2]), tmp))
			continue
		}
		// import { a, b as c } from "./mod.js"
		if m := reImportNamed.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`const { %s } = require(%s);`, convertNamedImports(m[1]), m[2]))
			continue
		}
		// import def from "./mod.js"
		if m := reImportDefault.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			addHelper()
			out = append(out, fmt.Sprintf(`const %s = __esmDefault(require(%s));`, m[1], m[2]))
			continue
		}

		// export * from "./other.js"
		if m := reExportAll.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`Object.assign(exports, require(%s));`, m[1]))
			continue
		}
		// export { a, b as c } from "./other.js"
		if m := reExportNamedFrom.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			modCounter++
			tmp := fmt.Sprintf("__esmRe%d", modCounter)
			out = append(out, fmt.Sprintf(`const %s = require(%s);`, tmp, m[2]))
			for _, pair := range parseExportPairs(m[1]) {
				out = append(out, fmt.Sprintf(`exports.%s = %s.%s;`, pair[1], tmp, pair[0]))
			}
			continue
		}
		// export { a, b as c }
		if m := reExportNamedLocal.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			for _, pair := range parseExportPairs(m[1]) {
				trailing = append(trailing, fmt.Sprintf(`exports.%s = %s;`, pair[1], pair[0]))
			}
			continue
		}
		// export default <expr>
		if m := reExportDefault.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`module.exports.default = %s`, m[1]))
			continue
		}
		// export const/let/var name = ...
		if m := reExportVar.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`%s %s%s`, m[1], m[2], m[3]))
			trailing = append(trailing, fmt.Sprintf(`exports.%s = %s;`, m[2], m[2]))
			continue
		}
		// export (async) function name(...) {
		if m := reExportFunc.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`%sfunction %s%s`, m[1], m[2], m[3]))
			trailing = append(trailing, fmt.Sprintf(`exports.%s = %s;`, m[2], m[2]))
			continue
		}
		// export class Name {
		if m := reExportClass.FindStringSubmatch(trimmed); m != nil {
			usesESM = true
			out = append(out, fmt.Sprintf(`class %s%s`, m[1], m[2]))
			trailing = append(trailing, fmt.Sprintf(`exports.%s = %s;`, m[1], m[1]))
			continue
		}

		out = append(out, rawLine)
	}

	if !usesESM && !isMJS {
		return code, false
	}

	header := `Object.defineProperty(module.exports, "__esModule", { value: true });`
	result := header + "\n" + strings.Join(out, "\n")
	if len(trailing) > 0 {
		result += "\n" + strings.Join(trailing, "\n")
	}
	return result, true
}

func looksLikeESM(lines []string) bool {
	for _, raw := range lines {
		t := strings.TrimSpace(raw)
		if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") {
			continue
		}
		if reImportSideEffect.MatchString(t) ||
			reImportNamespace.MatchString(t) ||
			reImportDefAndNamed.MatchString(t) ||
			reImportNamed.MatchString(t) ||
			reImportDefault.MatchString(t) ||
			reExportAll.MatchString(t) ||
			reExportNamedFrom.MatchString(t) ||
			reExportNamedLocal.MatchString(t) ||
			reExportDefault.MatchString(t) ||
			reExportVar.MatchString(t) ||
			reExportFunc.MatchString(t) ||
			reExportClass.MatchString(t) {
			return true
		}
	}
	return false
}

func convertNamedImports(spec string) string {
	parts := strings.Split(spec, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if fields := strings.Fields(p); len(fields) == 3 && fields[1] == "as" {
			out = append(out, fields[0]+": "+fields[2])
		} else {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

func parseExportPairs(spec string) [][2]string {
	parts := strings.Split(spec, ",")
	out := make([][2]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if fields := strings.Fields(p); len(fields) == 3 && fields[1] == "as" {
			out = append(out, [2]string{fields[0], fields[2]})
		} else {
			out = append(out, [2]string{p, p})
		}
	}
	return out
}
