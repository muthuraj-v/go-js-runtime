package minijs

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Value represents any runtime value inside minijs.
type Value interface {
	TypeOf() string
	Format(quoteStrings bool) string
	IsTruthy() bool
}

var (
	UndefinedVal = &Undefined{}
	NullVal      = &Null{}
	TrueVal      = &Boolean{Val: true}
	FalseVal     = &Boolean{Val: false}
)

type Undefined struct{}

func (*Undefined) TypeOf() string     { return "undefined" }
func (*Undefined) Format(bool) string { return "undefined" }
func (*Undefined) IsTruthy() bool     { return false }

type Null struct{}

func (*Null) TypeOf() string     { return "object" }
func (*Null) Format(bool) string { return "null" }
func (*Null) IsTruthy() bool     { return false }

type Boolean struct{ Val bool }

func (*Boolean) TypeOf() string { return "boolean" }
func (b *Boolean) Format(bool) string {
	if b.Val {
		return "true"
	}
	return "false"
}
func (b *Boolean) IsTruthy() bool { return b.Val }

type Number struct{ Val float64 }

func (*Number) TypeOf() string { return "number" }
func (n *Number) Format(bool) string {
	return formatNumber(n.Val)
}
func (n *Number) IsTruthy() bool {
	return n.Val != 0 && !math.IsNaN(n.Val)
}

type String struct{ Val string }

func (*String) TypeOf() string { return "string" }
func (s *String) Format(quote bool) string {
	if quote {
		if b, err := json.Marshal(s.Val); err == nil {
			return string(b)
		}
	}
	return s.Val
}
func (s *String) IsTruthy() bool { return s.Val != "" }

type Array struct{ Elements []Value }

func (*Array) TypeOf() string { return "object" }
func (a *Array) Format(bool) string {
	parts := make([]string, len(a.Elements))
	for i, el := range a.Elements {
		if el == nil || el == UndefinedVal {
			parts[i] = "null"
		} else {
			parts[i] = el.Format(true)
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}
func (*Array) IsTruthy() bool { return true }

type Object struct{ Props map[string]Value }

func (*Object) TypeOf() string { return "object" }
func (o *Object) Format(bool) string {
	keys := make([]string, 0, len(o.Props))
	for k, v := range o.Props {
		if v == nil || v == UndefinedVal {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		kb, _ := json.Marshal(k)
		parts = append(parts, string(kb)+":"+o.Props[k].Format(true))
	}
	return "{" + strings.Join(parts, ",") + "}"
}
func (*Object) IsTruthy() bool { return true }

type Function struct {
	Name   string
	Params []string
	Body   *BlockStatement
	Env    *Environment
}

func (*Function) TypeOf() string { return "function" }
func (f *Function) Format(bool) string {
	name := f.Name
	if name == "" {
		name = "anonymous"
	}
	return "function " + name + "(" + strings.Join(f.Params, ", ") + ") { ... }"
}
func (*Function) IsTruthy() bool { return true }

type Builtin struct {
	Name string
	Fn   func(args []Value) (Value, error)
}

func (*Builtin) TypeOf() string       { return "function" }
func (b *Builtin) Format(bool) string { return "function " + b.Name + "() { [native code] }" }
func (*Builtin) IsTruthy() bool       { return true }

type returnSignal struct {
	val Value
}

func formatNumber(n float64) string {
	if math.IsNaN(n) {
		return "NaN"
	}
	if math.IsInf(n, 1) {
		return "Infinity"
	}
	if math.IsInf(n, -1) {
		return "-Infinity"
	}
	if n == 0 {
		return "0"
	}
	if n == math.Trunc(n) && math.Abs(n) < 1e15 {
		return strconv.FormatInt(int64(n), 10)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func boolVal(b bool) Value {
	if b {
		return TrueVal
	}
	return FalseVal
}

func toNumber(v Value) float64 {
	switch x := v.(type) {
	case *Number:
		return x.Val
	case *Boolean:
		if x.Val {
			return 1
		}
		return 0
	case *Null:
		return 0
	case *Undefined:
		return math.NaN()
	case *String:
		s := strings.TrimSpace(x.Val)
		if s == "" {
			return 0
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return n
	default:
		return math.NaN()
	}
}

func strictEqual(a, b Value) bool {
	if a.TypeOf() != b.TypeOf() {
		return false
	}
	switch x := a.(type) {
	case *Undefined, *Null:
		return b == a
	case *Boolean:
		return x.Val == b.(*Boolean).Val
	case *Number:
		y := b.(*Number)
		return x.Val == y.Val
	case *String:
		return x.Val == b.(*String).Val
	default:
		return a == b
	}
}

func looseEqual(a, b Value) bool {
	if a.TypeOf() == b.TypeOf() {
		return strictEqual(a, b)
	}
	if (a == NullVal && b == UndefinedVal) || (a == UndefinedVal && b == NullVal) {
		return true
	}
	if _, ok := a.(*Boolean); ok {
		return looseEqual(&Number{Val: toNumber(a)}, b)
	}
	if _, ok := b.(*Boolean); ok {
		return looseEqual(a, &Number{Val: toNumber(b)})
	}
	if _, ok := a.(*Number); ok {
		if _, ok2 := b.(*String); ok2 {
			return a.(*Number).Val == toNumber(b)
		}
	}
	if _, ok := a.(*String); ok {
		if _, ok2 := b.(*Number); ok2 {
			return toNumber(a) == b.(*Number).Val
		}
	}
	return false
}
