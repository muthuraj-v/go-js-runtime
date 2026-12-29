package minijs

// Node is implemented by every AST statement and expression.
type Node interface {
	node()
}

// Statement represents an executable statement node.
type Statement interface {
	Node
	stmt()
}

// Expression represents an expression node that evaluates to a Value.
type Expression interface {
	Node
	expr()
}

// Program is the root AST node returned by Parser.ParseProgram.
type Program struct {
	Statements []Statement
}

func (*Program) node() {}

type LetStatement struct {
	Kind  TokenType // LET, CONST, or VAR
	Name  string
	Value Expression
}

func (*LetStatement) node() {}
func (*LetStatement) stmt() {}

type ReturnStatement struct {
	Value Expression
}

func (*ReturnStatement) node() {}
func (*ReturnStatement) stmt() {}

type ExpressionStatement struct {
	Expr Expression
}

func (*ExpressionStatement) node() {}
func (*ExpressionStatement) stmt() {}

type BlockStatement struct {
	Statements []Statement
}

func (*BlockStatement) node() {}
func (*BlockStatement) stmt() {}

type IfStatement struct {
	Condition   Expression
	Consequence Statement
	Alternative Statement
}

func (*IfStatement) node() {}
func (*IfStatement) stmt() {}

type WhileStatement struct {
	Condition Expression
	Body      Statement
}

func (*WhileStatement) node() {}
func (*WhileStatement) stmt() {}

type NumberLiteral struct {
	Value float64
}

func (*NumberLiteral) node() {}
func (*NumberLiteral) expr() {}

type StringLiteral struct {
	Value string
}

func (*StringLiteral) node() {}
func (*StringLiteral) expr() {}

type BooleanLiteral struct {
	Value bool
}

func (*BooleanLiteral) node() {}
func (*BooleanLiteral) expr() {}

type NullLiteral struct{}

func (*NullLiteral) node() {}
func (*NullLiteral) expr() {}

type UndefinedLiteral struct{}

func (*UndefinedLiteral) node() {}
func (*UndefinedLiteral) expr() {}

type Identifier struct {
	Name string
}

func (*Identifier) node() {}
func (*Identifier) expr() {}

type PrefixExpression struct {
	Operator string
	Right    Expression
}

func (*PrefixExpression) node() {}
func (*PrefixExpression) expr() {}

type InfixExpression struct {
	Left     Expression
	Operator string
	Right    Expression
}

func (*InfixExpression) node() {}
func (*InfixExpression) expr() {}

type AssignExpression struct {
	Target Expression
	Value  Expression
}

func (*AssignExpression) node() {}
func (*AssignExpression) expr() {}

type FunctionLiteral struct {
	Name   string
	Params []string
	Body   *BlockStatement
}

func (*FunctionLiteral) node() {}
func (*FunctionLiteral) expr() {}

type CallExpression struct {
	Function Expression
	Args     []Expression
}

func (*CallExpression) node() {}
func (*CallExpression) expr() {}

type ArrayLiteral struct {
	Elements []Expression
}

func (*ArrayLiteral) node() {}
func (*ArrayLiteral) expr() {}

type ObjectProperty struct {
	Key   string
	Value Expression
}

type ObjectLiteral struct {
	Properties []ObjectProperty
}

func (*ObjectLiteral) node() {}
func (*ObjectLiteral) expr() {}

type IndexExpression struct {
	Object Expression
	Index  Expression
}

func (*IndexExpression) node() {}
func (*IndexExpression) expr() {}

type MemberExpression struct {
	Object   Expression
	Property string
}

func (*MemberExpression) node() {}
func (*MemberExpression) expr() {}
