package minijs

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

const maxCallDepth = 256

var (
	errTimeout     = errors.New("execution timed out")
	breakSignal    = errors.New("break")
	continueSignal = errors.New("continue")
)

type thrownError struct {
	val Value
}

func (e *thrownError) Error() string {
	return e.val.Format(false)
}

// Result mirrors engine.Result so Goja and minijs outputs compare directly.
type Result struct {
	Output string
	Value  string
}

type binding struct {
	val     Value
	isConst bool
}

// Environment holds lexical variable bindings and an optional enclosing scope.
type Environment struct {
	store map[string]*binding
	outer *Environment
}

func newEnvironment(outer *Environment) *Environment {
	return &Environment{
		store: make(map[string]*binding),
		outer: outer,
	}
}

func (env *Environment) define(name string, val Value, isConst bool) {
	env.store[name] = &binding{val: val, isConst: isConst}
}

func (env *Environment) get(name string) (Value, bool) {
	if b, ok := env.store[name]; ok {
		return b.val, true
	}
	if env.outer != nil {
		return env.outer.get(name)
	}
	return nil, false
}

func (env *Environment) assign(name string, val Value) error {
	if b, ok := env.store[name]; ok {
		if b.isConst {
			return fmt.Errorf("TypeError: Assignment to constant variable %q", name)
		}
		b.val = val
		return nil
	}
	if env.outer != nil {
		return env.outer.assign(name, val)
	}
	return fmt.Errorf("ReferenceError: %s is not defined", name)
}

// Engine is a standalone pure-Go tree-walking JavaScript interpreter (no Goja).
type Engine struct {
	env     *Environment
	output  strings.Builder
	timeout time.Duration
	depth   int
	ctx     context.Context
}

// New creates a fresh minijs interpreter with console.log registered.
func New() *Engine {
	e := &Engine{}
	e.Reset()
	return e
}

// Reset clears variables and output buffer back to a clean initial state.
func (e *Engine) Reset() {
	e.env = newEnvironment(nil)
	e.output.Reset()
	e.depth = 0
	e.ctx = context.Background()

	consoleObj := &Object{Props: map[string]Value{
		"log": &Builtin{
			Name: "log",
			Fn: func(args []Value) (Value, error) {
				parts := make([]string, len(args))
				for i, a := range args {
					parts[i] = a.Format(false)
				}
				e.output.WriteString(strings.Join(parts, " "))
				e.output.WriteByte('\n')
				return UndefinedVal, nil
			},
		},
	}}
	e.env.define("console", consoleObj, false)
}

// SetTimeout sets the maximum duration for a single Run call (0 disables it).
func (e *Engine) SetTimeout(d time.Duration) {
	e.timeout = d
}

// Run parses and evaluates JavaScript source using the persistent environment.
func (e *Engine) Run(code, name string) (Result, error) {
	e.output.Reset()
	e.depth = 0

	var cancel context.CancelFunc
	if e.timeout > 0 {
		e.ctx, cancel = context.WithTimeout(context.Background(), e.timeout)
		defer cancel()
	} else {
		e.ctx = context.Background()
	}

	p := NewParser(NewLexer(code))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return Result{}, errors.New(strings.Join(errs, "\n"))
	}

	val, err := e.evalProgram(prog, e.env)
	res := Result{Output: e.output.String()}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return res, fmt.Errorf("%w after %s", errTimeout, e.timeout)
		}
		return res, err
	}

	if val != nil && val != UndefinedVal {
		res.Value = val.Format(true)
	}
	return res, nil
}

// RunFile reads a JavaScript file from disk and evaluates it.
func (e *Engine) RunFile(path string) (Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	return e.Run(string(data), path)
}

func (e *Engine) checkCtx() error {
	select {
	case <-e.ctx.Done():
		return e.ctx.Err()
	default:
		return nil
	}
}

func (e *Engine) evalProgram(prog *Program, env *Environment) (Value, error) {
	var result Value = UndefinedVal
	for _, stmt := range prog.Statements {
		val, err := e.evalStatement(stmt, env)
		if err != nil {
			var ret *returnSignal
			if errors.As(err, &ret) {
				return ret.val, nil
			}
			return nil, err
		}
		result = val
	}
	return result, nil
}

func (e *Engine) evalStatement(stmt Statement, env *Environment) (Value, error) {
	if err := e.checkCtx(); err != nil {
		return nil, err
	}

	switch s := stmt.(type) {
	case *LetStatement:
		var val Value = UndefinedVal
		if s.Value != nil {
			var err error
			val, err = e.evalExpr(s.Value, env)
			if err != nil {
				return nil, err
			}
		}
		env.define(s.Name, val, s.Kind == CONST)
		return UndefinedVal, nil

	case *ReturnStatement:
		var val Value = UndefinedVal
		if s.Value != nil {
			var err error
			val, err = e.evalExpr(s.Value, env)
			if err != nil {
				return nil, err
			}
		}
		return nil, &returnSignal{val: val}

	case *ExpressionStatement:
		return e.evalExpr(s.Expr, env)

	case *BlockStatement:
		blockEnv := newEnvironment(env)
		var result Value = UndefinedVal
		for _, inner := range s.Statements {
			val, err := e.evalStatement(inner, blockEnv)
			if err != nil {
				return nil, err
			}
			result = val
		}
		return result, nil

	case *IfStatement:
		cond, err := e.evalExpr(s.Condition, env)
		if err != nil {
			return nil, err
		}
		if cond.IsTruthy() {
			return e.evalStatement(s.Consequence, env)
		}
		if s.Alternative != nil {
			return e.evalStatement(s.Alternative, env)
		}
		return UndefinedVal, nil

	case *WhileStatement:
		var last Value = UndefinedVal
		for {
			if err := e.checkCtx(); err != nil {
				return nil, err
			}
			cond, err := e.evalExpr(s.Condition, env)
			if err != nil {
				return nil, err
			}
			if !cond.IsTruthy() {
				break
			}
			val, err := e.evalStatement(s.Body, env)
			if err != nil {
				if errors.Is(err, breakSignal) {
					break
				}
				if errors.Is(err, continueSignal) {
					continue
				}
				return nil, err
			}
			last = val
		}
		return last, nil

	case *ForStatement:
		loopEnv := newEnvironment(env)
		if s.Init != nil {
			if _, err := e.evalStatement(s.Init, loopEnv); err != nil {
				return nil, err
			}
		}
		var last Value = UndefinedVal
		for {
			if err := e.checkCtx(); err != nil {
				return nil, err
			}
			if s.Condition != nil {
				cond, err := e.evalExpr(s.Condition, loopEnv)
				if err != nil {
					return nil, err
				}
				if !cond.IsTruthy() {
					break
				}
			}
			val, err := e.evalStatement(s.Body, loopEnv)
			if err != nil {
				if errors.Is(err, breakSignal) {
					break
				}
				if !errors.Is(err, continueSignal) {
					return nil, err
				}
			} else {
				last = val
			}
			if s.Update != nil {
				if _, err := e.evalExpr(s.Update, loopEnv); err != nil {
					return nil, err
				}
			}
		}
		return last, nil

	case *BreakStatement:
		return nil, breakSignal

	case *ContinueStatement:
		return nil, continueSignal

	case *ThrowStatement:
		val, err := e.evalExpr(s.Value, env)
		if err != nil {
			return nil, err
		}
		return nil, &thrownError{val: val}

	case *TryStatement:
		val, err := e.evalStatement(s.Block, env)
		if err != nil && s.CatchBlock != nil {
			// Never swallow control-flow signals or timeouts.
			if !errors.Is(err, breakSignal) && !errors.Is(err, continueSignal) && !errors.Is(err, context.DeadlineExceeded) {
				var ret *returnSignal
				if !errors.As(err, &ret) {
					catchEnv := newEnvironment(env)
					if s.CatchParam != "" {
						var thrown Value = &String{Val: err.Error()}
						var te *thrownError
						if errors.As(err, &te) {
							thrown = te.val
						}
						catchEnv.define(s.CatchParam, thrown, false)
					}
					val, err = e.evalStatement(s.CatchBlock, catchEnv)
				}
			}
		}
		if s.FinalBlock != nil {
			if _, fErr := e.evalStatement(s.FinalBlock, env); fErr != nil {
				return nil, fErr
			}
		}
		return val, err

	default:
		return nil, fmt.Errorf("unknown statement %T", stmt)
	}
}

func (e *Engine) evalExpr(expr Expression, env *Environment) (Value, error) {
	if err := e.checkCtx(); err != nil {
		return nil, err
	}

	switch x := expr.(type) {
	case *NumberLiteral:
		return &Number{Val: x.Value}, nil
	case *StringLiteral:
		return &String{Val: x.Value}, nil
	case *TemplateLiteral:
		var b strings.Builder
		for i, part := range x.Parts {
			b.WriteString(part)
			if i < len(x.Exprs) {
				v, err := e.evalExpr(x.Exprs[i], env)
				if err != nil {
					return nil, err
				}
				b.WriteString(v.Format(false))
			}
		}
		return &String{Val: b.String()}, nil
	case *BooleanLiteral:
		return boolVal(x.Value), nil
	case *NullLiteral:
		return NullVal, nil
	case *UndefinedLiteral:
		return UndefinedVal, nil
	case *Identifier:
		val, ok := env.get(x.Name)
		if !ok {
			return nil, fmt.Errorf("ReferenceError: %s is not defined", x.Name)
		}
		return val, nil

	case *PrefixExpression:
		right, err := e.evalExpr(x.Right, env)
		if err != nil {
			return nil, err
		}
		switch x.Operator {
		case "!":
			return boolVal(!right.IsTruthy()), nil
		case "-":
			return &Number{Val: -toNumber(right)}, nil
		case "+":
			return &Number{Val: toNumber(right)}, nil
		case "typeof":
			return &String{Val: right.TypeOf()}, nil
		default:
			return nil, fmt.Errorf("unknown prefix operator %q", x.Operator)
		}

	case *InfixExpression:
		return e.evalInfix(x, env)

	case *AssignExpression:
		return e.evalAssign(x, env)

	case *FunctionLiteral:
		fn := &Function{
			Name:   x.Name,
			Params: x.Params,
			Body:   x.Body,
			Env:    env,
		}
		if x.Name != "" {
			env.define(x.Name, fn, false)
		}
		return fn, nil

	case *CallExpression:
		fnVal, err := e.evalExpr(x.Function, env)
		if err != nil {
			return nil, err
		}
		args := make([]Value, len(x.Args))
		for i, a := range x.Args {
			v, err := e.evalExpr(a, env)
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
		return e.applyFunction(fnVal, args)

	case *ArrayLiteral:
		elems := make([]Value, len(x.Elements))
		for i, el := range x.Elements {
			v, err := e.evalExpr(el, env)
			if err != nil {
				return nil, err
			}
			elems[i] = v
		}
		return &Array{Elements: elems}, nil

	case *ObjectLiteral:
		props := make(map[string]Value, len(x.Properties))
		for _, prop := range x.Properties {
			v, err := e.evalExpr(prop.Value, env)
			if err != nil {
				return nil, err
			}
			props[prop.Key] = v
		}
		return &Object{Props: props}, nil

	case *IndexExpression:
		obj, err := e.evalExpr(x.Object, env)
		if err != nil {
			return nil, err
		}
		idx, err := e.evalExpr(x.Index, env)
		if err != nil {
			return nil, err
		}
		return evalIndex(obj, idx)

	case *MemberExpression:
		obj, err := e.evalExpr(x.Object, env)
		if err != nil {
			return nil, err
		}
		return evalMember(obj, x.Property)

	default:
		return nil, fmt.Errorf("unknown expression %T", expr)
	}
}

func (e *Engine) evalInfix(x *InfixExpression, env *Environment) (Value, error) {
	left, err := e.evalExpr(x.Left, env)
	if err != nil {
		return nil, err
	}

	// Short-circuit && and ||.
	if x.Operator == "&&" {
		if !left.IsTruthy() {
			return left, nil
		}
		return e.evalExpr(x.Right, env)
	}
	if x.Operator == "||" {
		if left.IsTruthy() {
			return left, nil
		}
		return e.evalExpr(x.Right, env)
	}

	right, err := e.evalExpr(x.Right, env)
	if err != nil {
		return nil, err
	}

	switch x.Operator {
	case "+":
		if _, ok := left.(*String); ok {
			return &String{Val: left.Format(false) + right.Format(false)}, nil
		}
		if _, ok := right.(*String); ok {
			return &String{Val: left.Format(false) + right.Format(false)}, nil
		}
		return &Number{Val: toNumber(left) + toNumber(right)}, nil
	case "-":
		return &Number{Val: toNumber(left) - toNumber(right)}, nil
	case "*":
		return &Number{Val: toNumber(left) * toNumber(right)}, nil
	case "/":
		return &Number{Val: toNumber(left) / toNumber(right)}, nil
	case "%":
		return &Number{Val: math.Mod(toNumber(left), toNumber(right))}, nil
	case "<":
		return boolVal(toNumber(left) < toNumber(right)), nil
	case "<=":
		return boolVal(toNumber(left) <= toNumber(right)), nil
	case ">":
		return boolVal(toNumber(left) > toNumber(right)), nil
	case ">=":
		return boolVal(toNumber(left) >= toNumber(right)), nil
	case "===":
		return boolVal(strictEqual(left, right)), nil
	case "!==":
		return boolVal(!strictEqual(left, right)), nil
	case "==":
		return boolVal(looseEqual(left, right)), nil
	case "!=":
		return boolVal(!looseEqual(left, right)), nil
	default:
		return nil, fmt.Errorf("unknown infix operator %q", x.Operator)
	}
}

func (e *Engine) evalAssign(x *AssignExpression, env *Environment) (Value, error) {
	val, err := e.evalExpr(x.Value, env)
	if err != nil {
		return nil, err
	}

	switch t := x.Target.(type) {
	case *Identifier:
		if err := env.assign(t.Name, val); err != nil {
			return nil, err
		}
		return val, nil
	case *MemberExpression:
		obj, err := e.evalExpr(t.Object, env)
		if err != nil {
			return nil, err
		}
		o, ok := obj.(*Object)
		if !ok {
			return nil, fmt.Errorf("TypeError: cannot set property %q on %s", t.Property, obj.TypeOf())
		}
		o.Props[t.Property] = val
		return val, nil
	case *IndexExpression:
		obj, err := e.evalExpr(t.Object, env)
		if err != nil {
			return nil, err
		}
		idx, err := e.evalExpr(t.Index, env)
		if err != nil {
			return nil, err
		}
		switch target := obj.(type) {
		case *Array:
			i := int(toNumber(idx))
			if i < 0 {
				return nil, fmt.Errorf("RangeError: negative array index %d", i)
			}
			for len(target.Elements) <= i {
				target.Elements = append(target.Elements, UndefinedVal)
			}
			target.Elements[i] = val
			return val, nil
		case *Object:
			target.Props[idx.Format(false)] = val
			return val, nil
		default:
			return nil, fmt.Errorf("TypeError: cannot index-assign on %s", obj.TypeOf())
		}
	default:
		return nil, errors.New("invalid assignment target")
	}
}

func (e *Engine) applyFunction(fnVal Value, args []Value) (Value, error) {
	switch fn := fnVal.(type) {
	case *Builtin:
		return fn.Fn(args)
	case *Function:
		if e.depth >= maxCallDepth {
			return nil, errors.New("RangeError: Maximum call stack size exceeded")
		}
		e.depth++
		defer func() { e.depth-- }()

		callEnv := newEnvironment(fn.Env)
		for i, param := range fn.Params {
			var arg Value = UndefinedVal
			if i < len(args) {
				arg = args[i]
			}
			callEnv.define(param, arg, false)
		}

		for _, stmt := range fn.Body.Statements {
			_, err := e.evalStatement(stmt, callEnv)
			if err != nil {
				var ret *returnSignal
				if errors.As(err, &ret) {
					return ret.val, nil
				}
				return nil, err
			}
		}
		return UndefinedVal, nil
	default:
		return nil, fmt.Errorf("TypeError: %s is not a function", fnVal.Format(false))
	}
}

func evalIndex(obj, idx Value) (Value, error) {
	switch target := obj.(type) {
	case *Array:
		i, err := strconv.Atoi(idx.Format(false))
		if err != nil || i < 0 || i >= len(target.Elements) {
			return UndefinedVal, nil
		}
		return target.Elements[i], nil
	case *String:
		runes := []rune(target.Val)
		i, err := strconv.Atoi(idx.Format(false))
		if err != nil || i < 0 || i >= len(runes) {
			return UndefinedVal, nil
		}
		return &String{Val: string(runes[i])}, nil
	case *Object:
		if val, ok := target.Props[idx.Format(false)]; ok {
			return val, nil
		}
		return UndefinedVal, nil
	case *Null, *Undefined:
		return nil, fmt.Errorf("TypeError: Cannot read properties of %s", obj.Format(false))
	default:
		return UndefinedVal, nil
	}
}

func evalMember(obj Value, prop string) (Value, error) {
	switch target := obj.(type) {
	case *Object:
		if val, ok := target.Props[prop]; ok {
			return val, nil
		}
		return UndefinedVal, nil
	case *Array:
		if prop == "length" {
			return &Number{Val: float64(len(target.Elements))}, nil
		}
		return UndefinedVal, nil
	case *String:
		if prop == "length" {
			return &Number{Val: float64(len([]rune(target.Val)))}, nil
		}
		return UndefinedVal, nil
	case *Null, *Undefined:
		return nil, fmt.Errorf("TypeError: Cannot read properties of %s (reading %q)", obj.Format(false), prop)
	default:
		return UndefinedVal, nil
	}
}

func (e *returnSignal) Error() string {
	return "return"
}
