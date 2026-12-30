package minijs

import (
	"fmt"
	"strconv"
)

const (
	_ int = iota
	precLowest
	precAssign      // =
	precOr          // ||
	precAnd         // &&
	precEquals      // == != === !==
	precLessGreater // < <= > >=
	precSum         // + -
	precProduct     // * / %
	precPrefix      // -x !x typeof x
	precCall        // fn(x) obj.prop arr[i]
)

var precedences = map[TokenType]int{
	ASSIGN:    precAssign,
	OR:        precOr,
	AND:       precAnd,
	EQ:        precEquals,
	NOT_EQ:    precEquals,
	STRICT_EQ: precEquals,
	STRICT_NE: precEquals,
	LT:        precLessGreater,
	LTE:       precLessGreater,
	GT:        precLessGreater,
	GTE:       precLessGreater,
	PLUS:      precSum,
	MINUS:     precSum,
	ASTERISK:  precProduct,
	SLASH:     precProduct,
	PERCENT:   precProduct,
	LPAREN:    precCall,
	LBRACKET:  precCall,
	DOT:       precCall,
}

// Parser is a hand-written Pratt (top-down operator precedence) parser for minijs.
type Parser struct {
	l      *Lexer
	cur    Token
	peek   Token
	errors []string
}

// NewParser initializes a Parser reading tokens from l.
func NewParser(l *Lexer) *Parser {
	p := &Parser{l: l}
	p.nextToken()
	p.nextToken()
	return p
}

// Errors returns syntax errors collected during parsing.
func (p *Parser) Errors() []string {
	return p.errors
}

func (p *Parser) nextToken() {
	p.cur = p.peek
	p.peek = p.l.NextToken()
}

func (p *Parser) addError(msg string) {
	p.errors = append(p.errors, fmt.Sprintf("SyntaxError at line %d:%d: %s", p.cur.Line, p.cur.Column, msg))
}

func (p *Parser) expectPeek(t TokenType) bool {
	if p.peek.Type == t {
		p.nextToken()
		return true
	}
	p.errors = append(p.errors, fmt.Sprintf("SyntaxError at line %d:%d: expected %s, got %s (%q)",
		p.peek.Line, p.peek.Column, t, p.peek.Type, p.peek.Literal))
	return false
}

func (p *Parser) curPrecedence() int {
	if prec, ok := precedences[p.cur.Type]; ok {
		return prec
	}
	return precLowest
}

func (p *Parser) peekPrecedence() int {
	if prec, ok := precedences[p.peek.Type]; ok {
		return prec
	}
	return precLowest
}

// ParseProgram parses all top-level statements until EOF.
func (p *Parser) ParseProgram() *Program {
	prog := &Program{}
	for p.cur.Type != EOF {
		if p.cur.Type == SEMICOLON {
			p.nextToken()
			continue
		}
		stmt := p.parseStatement()
		if stmt != nil {
			prog.Statements = append(prog.Statements, stmt)
		}
		p.nextToken()
	}
	return prog
}

func (p *Parser) parseStatement() Statement {
	switch p.cur.Type {
	case LET, CONST, VAR:
		return p.parseLetStatement()
	case RETURN:
		return p.parseReturnStatement()
	case IF:
		return p.parseIfStatement()
	case WHILE:
		return p.parseWhileStatement()
	case FOR:
		return p.parseForStatement()
	case BREAK:
		if p.peek.Type == SEMICOLON {
			p.nextToken()
		}
		return &BreakStatement{}
	case CONTINUE:
		if p.peek.Type == SEMICOLON {
			p.nextToken()
		}
		return &ContinueStatement{}
	case THROW:
		return p.parseThrowStatement()
	case TRY:
		return p.parseTryStatement()
	case LBRACE:
		return p.parseBlockStatement()
	default:
		return p.parseExpressionStatement()
	}
}

func (p *Parser) parseLetStatement() *LetStatement {
	stmt := &LetStatement{Kind: p.cur.Type}
	if !p.expectPeek(IDENT) {
		return nil
	}
	stmt.Name = p.cur.Literal

	if p.peek.Type == ASSIGN {
		p.nextToken()
		p.nextToken()
		stmt.Value = p.parseExpression(precLowest)
	}
	if p.peek.Type == SEMICOLON {
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseReturnStatement() *ReturnStatement {
	stmt := &ReturnStatement{}
	if p.peek.Type == SEMICOLON || p.peek.Type == RBRACE || p.peek.Type == EOF {
		if p.peek.Type == SEMICOLON {
			p.nextToken()
		}
		return stmt
	}
	p.nextToken()
	stmt.Value = p.parseExpression(precLowest)
	if p.peek.Type == SEMICOLON {
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseBlockStatement() *BlockStatement {
	block := &BlockStatement{}
	p.nextToken() // move past '{'
	for p.cur.Type != RBRACE && p.cur.Type != EOF {
		if p.cur.Type == SEMICOLON {
			p.nextToken()
			continue
		}
		if s := p.parseStatement(); s != nil {
			block.Statements = append(block.Statements, s)
		}
		p.nextToken()
	}
	if p.cur.Type != RBRACE {
		p.addError("unterminated block, expected '}'")
	}
	return block
}

func (p *Parser) parseIfStatement() *IfStatement {
	stmt := &IfStatement{}
	if !p.expectPeek(LPAREN) {
		return nil
	}
	p.nextToken()
	stmt.Condition = p.parseExpression(precLowest)
	if !p.expectPeek(RPAREN) {
		return nil
	}
	p.nextToken()
	stmt.Consequence = p.parseStatement()

	if p.peek.Type == ELSE {
		p.nextToken()
		p.nextToken()
		stmt.Alternative = p.parseStatement()
	}
	return stmt
}

func (p *Parser) parseWhileStatement() *WhileStatement {
	stmt := &WhileStatement{}
	if !p.expectPeek(LPAREN) {
		return nil
	}
	p.nextToken()
	stmt.Condition = p.parseExpression(precLowest)
	if !p.expectPeek(RPAREN) {
		return nil
	}
	p.nextToken()
	stmt.Body = p.parseStatement()
	return stmt
}

func (p *Parser) parseForStatement() *ForStatement {
	stmt := &ForStatement{}
	if !p.expectPeek(LPAREN) {
		return nil
	}
	p.nextToken()
	if p.cur.Type != SEMICOLON {
		if p.cur.Type == LET || p.cur.Type == CONST || p.cur.Type == VAR {
			stmt.Init = p.parseLetStatement()
		} else {
			stmt.Init = p.parseExpressionStatement()
		}
	}
	p.nextToken()
	if p.cur.Type != SEMICOLON {
		stmt.Condition = p.parseExpression(precLowest)
		if !p.expectPeek(SEMICOLON) {
			return nil
		}
	}
	p.nextToken()
	if p.cur.Type != RPAREN {
		stmt.Update = p.parseExpression(precLowest)
		if !p.expectPeek(RPAREN) {
			return nil
		}
	}
	p.nextToken()
	stmt.Body = p.parseStatement()
	return stmt
}

func (p *Parser) parseThrowStatement() *ThrowStatement {
	p.nextToken()
	stmt := &ThrowStatement{Value: p.parseExpression(precLowest)}
	if p.peek.Type == SEMICOLON {
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseTryStatement() *TryStatement {
	stmt := &TryStatement{}
	if !p.expectPeek(LBRACE) {
		return nil
	}
	stmt.Block = p.parseBlockStatement()

	if p.peek.Type == CATCH {
		p.nextToken()
		if p.peek.Type == LPAREN {
			p.nextToken()
			if !p.expectPeek(IDENT) {
				return nil
			}
			stmt.CatchParam = p.cur.Literal
			if !p.expectPeek(RPAREN) {
				return nil
			}
		}
		if !p.expectPeek(LBRACE) {
			return nil
		}
		stmt.CatchBlock = p.parseBlockStatement()
	}

	if p.peek.Type == FINALLY {
		p.nextToken()
		if !p.expectPeek(LBRACE) {
			return nil
		}
		stmt.FinalBlock = p.parseBlockStatement()
	}

	if stmt.CatchBlock == nil && stmt.FinalBlock == nil {
		p.addError("try statement requires catch or finally block")
		return nil
	}
	return stmt
}

func (p *Parser) parseExpressionStatement() *ExpressionStatement {
	expr := p.parseExpression(precLowest)
	if p.peek.Type == SEMICOLON {
		p.nextToken()
	}
	return &ExpressionStatement{Expr: expr}
}

func (p *Parser) parseExpression(precedence int) Expression {
	left := p.parsePrefix()
	if left == nil {
		return nil
	}

	for p.peek.Type != SEMICOLON && p.peek.Type != EOF && precedence < p.peekPrecedence() {
		switch p.peek.Type {
		case PLUS, MINUS, ASTERISK, SLASH, PERCENT, LT, LTE, GT, GTE, EQ, NOT_EQ, STRICT_EQ, STRICT_NE, AND, OR:
			p.nextToken()
			left = p.parseInfix(left)
		case ASSIGN:
			p.nextToken()
			left = p.parseAssign(left)
		case LPAREN:
			p.nextToken()
			left = p.parseCall(left)
		case LBRACKET:
			p.nextToken()
			left = p.parseIndex(left)
		case DOT:
			p.nextToken()
			left = p.parseMember(left)
		default:
			return left
		}
	}

	return left
}

func (p *Parser) parsePrefix() Expression {
	switch p.cur.Type {
	case IDENT:
		if p.peek.Type == ARROW {
			param := p.cur.Literal
			p.nextToken() // now on '=>'
			return p.parseArrowBody([]string{param})
		}
		return &Identifier{Name: p.cur.Literal}
	case NUMBER:
		val, err := strconv.ParseFloat(p.cur.Literal, 64)
		if err != nil {
			p.addError(fmt.Sprintf("invalid number %q", p.cur.Literal))
			return nil
		}
		return &NumberLiteral{Value: val}
	case STRING:
		return &StringLiteral{Value: p.cur.Literal}
	case TEMPLATE:
		return p.parseTemplateLiteral(p.cur.Literal)
	case TRUE:
		return &BooleanLiteral{Value: true}
	case FALSE:
		return &BooleanLiteral{Value: false}
	case NULL:
		return &NullLiteral{}
	case UNDEFINED:
		return &UndefinedLiteral{}
	case BANG, MINUS, PLUS, TYPEOF:
		op := p.cur.Literal
		p.nextToken()
		return &PrefixExpression{Operator: op, Right: p.parseExpression(precPrefix)}
	case LPAREN:
		if params, ok := p.tryParseArrowParams(); ok {
			return p.parseArrowBody(params)
		}
		p.nextToken()
		expr := p.parseExpression(precLowest)
		if !p.expectPeek(RPAREN) {
			return nil
		}
		return expr
	case LBRACKET:
		return p.parseArrayLiteral()
	case LBRACE:
		return p.parseObjectLiteral()
	case FUNCTION:
		return p.parseFunctionLiteral()
	default:
		p.addError(fmt.Sprintf("unexpected token %s (%q)", p.cur.Type, p.cur.Literal))
		return nil
	}
}

func (p *Parser) parseInfix(left Expression) Expression {
	op := p.cur.Literal
	prec := p.curPrecedence()
	p.nextToken()
	return &InfixExpression{
		Left:     left,
		Operator: op,
		Right:    p.parseExpression(prec),
	}
}

func (p *Parser) parseAssign(left Expression) Expression {
	switch left.(type) {
	case *Identifier, *MemberExpression, *IndexExpression:
	default:
		p.addError("invalid assignment target")
		return nil
	}
	p.nextToken()
	// Right-associative: pass precAssign - 1.
	return &AssignExpression{Target: left, Value: p.parseExpression(precAssign - 1)}
}

func (p *Parser) parseFunctionLiteral() Expression {
	fn := &FunctionLiteral{}
	if p.peek.Type == IDENT {
		p.nextToken()
		fn.Name = p.cur.Literal
	}
	if !p.expectPeek(LPAREN) {
		return nil
	}
	fn.Params = p.parseParamList()
	if !p.expectPeek(LBRACE) {
		return nil
	}
	fn.Body = p.parseBlockStatement()
	return fn
}

func (p *Parser) parseParamList() []string {
	var params []string
	if p.peek.Type == RPAREN {
		p.nextToken()
		return params
	}
	if !p.expectPeek(IDENT) {
		return nil
	}
	params = append(params, p.cur.Literal)
	for p.peek.Type == COMMA {
		p.nextToken()
		if p.peek.Type == RPAREN {
			break
		}
		if !p.expectPeek(IDENT) {
			return nil
		}
		params = append(params, p.cur.Literal)
	}
	if !p.expectPeek(RPAREN) {
		return nil
	}
	return params
}

func (p *Parser) parseCall(fn Expression) Expression {
	return &CallExpression{Function: fn, Args: p.parseExprList(RPAREN)}
}

func (p *Parser) parseArrayLiteral() Expression {
	return &ArrayLiteral{Elements: p.parseExprList(RBRACKET)}
}

func (p *Parser) parseExprList(end TokenType) []Expression {
	var list []Expression
	if p.peek.Type == end {
		p.nextToken()
		return list
	}
	p.nextToken()
	list = append(list, p.parseExpression(precLowest))
	for p.peek.Type == COMMA {
		p.nextToken()
		if p.peek.Type == end {
			break
		}
		p.nextToken()
		list = append(list, p.parseExpression(precLowest))
	}
	if !p.expectPeek(end) {
		return nil
	}
	return list
}

func (p *Parser) parseObjectLiteral() Expression {
	obj := &ObjectLiteral{}
	if p.peek.Type == RBRACE {
		p.nextToken()
		return obj
	}
	for {
		p.nextToken()
		var key string
		switch p.cur.Type {
		case IDENT, STRING, NUMBER:
			key = p.cur.Literal
		default:
			p.addError(fmt.Sprintf("expected object key, got %s (%q)", p.cur.Type, p.cur.Literal))
			return nil
		}
		if !p.expectPeek(COLON) {
			return nil
		}
		p.nextToken()
		val := p.parseExpression(precLowest)
		obj.Properties = append(obj.Properties, ObjectProperty{Key: key, Value: val})
		if p.peek.Type == COMMA {
			p.nextToken()
			if p.peek.Type == RBRACE {
				break
			}
			continue
		}
		break
	}
	if !p.expectPeek(RBRACE) {
		return nil
	}
	return obj
}

func (p *Parser) parseIndex(obj Expression) Expression {
	p.nextToken()
	idx := p.parseExpression(precLowest)
	if !p.expectPeek(RBRACKET) {
		return nil
	}
	return &IndexExpression{Object: obj, Index: idx}
}

func (p *Parser) tryParseArrowParams() ([]string, bool) {
	savedLexer := *p.l
	savedCur := p.cur
	savedPeek := p.peek
	savedErrs := len(p.errors)

	restore := func() {
		*p.l = savedLexer
		p.cur = savedCur
		p.peek = savedPeek
		p.errors = p.errors[:savedErrs]
	}

	var params []string
	if p.peek.Type == RPAREN {
		p.nextToken()
	} else {
		for {
			if p.peek.Type != IDENT {
				restore()
				return nil, false
			}
			p.nextToken()
			params = append(params, p.cur.Literal)
			if p.peek.Type == COMMA {
				p.nextToken()
				continue
			}
			break
		}
		if p.peek.Type != RPAREN {
			restore()
			return nil, false
		}
		p.nextToken()
	}

	if p.peek.Type != ARROW {
		restore()
		return nil, false
	}
	p.nextToken() // move onto '=>'
	return params, true
}

func (p *Parser) parseArrowBody(params []string) Expression {
	p.nextToken() // move past '=>'
	var body *BlockStatement
	if p.cur.Type == LBRACE {
		body = p.parseBlockStatement()
	} else {
		expr := p.parseExpression(precLowest)
		body = &BlockStatement{Statements: []Statement{&ReturnStatement{Value: expr}}}
	}
	return &FunctionLiteral{Params: params, Body: body}
}

func (p *Parser) parseTemplateLiteral(raw string) Expression {
	tl := &TemplateLiteral{}
	var litBuf []byte

	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) {
			i++
			switch raw[i] {
			case 'n':
				litBuf = append(litBuf, '\n')
			case 't':
				litBuf = append(litBuf, '\t')
			case 'r':
				litBuf = append(litBuf, '\r')
			default:
				litBuf = append(litBuf, raw[i])
			}
			continue
		}
		if raw[i] == '$' && i+1 < len(raw) && raw[i+1] == '{' {
			tl.Parts = append(tl.Parts, string(litBuf))
			litBuf = litBuf[:0]
			i += 2
			start := i
			depth := 1
			for i < len(raw) && depth > 0 {
				if raw[i] == '{' {
					depth++
				} else if raw[i] == '}' {
					depth--
				}
				if depth > 0 {
					i++
				}
			}
			exprSrc := raw[start:i]
			subParser := NewParser(NewLexer(exprSrc))
			subProg := subParser.ParseProgram()
			if len(subParser.Errors()) > 0 {
				p.errors = append(p.errors, subParser.Errors()...)
				return nil
			}
			if len(subProg.Statements) == 1 {
				if es, ok := subProg.Statements[0].(*ExpressionStatement); ok {
					tl.Exprs = append(tl.Exprs, es.Expr)
				} else {
					p.addError("template interpolation must be an expression")
					return nil
				}
			} else {
				p.addError("template interpolation must be a single expression")
				return nil
			}
			continue
		}
		litBuf = append(litBuf, raw[i])
	}
	tl.Parts = append(tl.Parts, string(litBuf))
	return tl
}

func (p *Parser) parseMember(obj Expression) Expression {
	p.nextToken()
	// Allow identifiers and keyword names (e.g. obj.return) as property names.
	if p.cur.Type == EOF || p.cur.Type == ILLEGAL {
		p.addError("expected property name after '.'")
		return nil
	}
	return &MemberExpression{Object: obj, Property: p.cur.Literal}
}
