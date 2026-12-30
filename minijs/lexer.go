package minijs

import "strings"

// Lexer converts JavaScript source text into a stream of Tokens.
type Lexer struct {
	input   string
	pos     int
	readPos int
	ch      byte
	line    int
	col     int
}

// NewLexer creates a Lexer positioned at the start of input.
func NewLexer(input string) *Lexer {
	l := &Lexer{
		input: input,
		line:  1,
		col:   0,
	}
	l.readChar()
	return l
}

func (l *Lexer) readChar() {
	if l.readPos >= len(l.input) {
		l.ch = 0
		l.pos = l.readPos
		return
	}
	l.ch = l.input[l.readPos]
	l.pos = l.readPos
	l.readPos++
	if l.ch == '\n' {
		l.line++
		l.col = 0
	} else {
		l.col++
	}
}

func (l *Lexer) peekChar() byte {
	if l.readPos >= len(l.input) {
		return 0
	}
	return l.input[l.readPos]
}

// NextToken returns the next Token from the input, skipping whitespace and comments.
func (l *Lexer) NextToken() Token {
	l.skipWhitespaceAndComments()

	tok := Token{Line: l.line, Column: l.col}

	switch l.ch {
	case '=':
		if l.peekChar() == '=' {
			l.readChar()
			if l.peekChar() == '=' {
				l.readChar()
				tok.Type = STRICT_EQ
				tok.Literal = "==="
			} else {
				tok.Type = EQ
				tok.Literal = "=="
			}
		} else if l.peekChar() == '>' {
			l.readChar()
			tok.Type = ARROW
			tok.Literal = "=>"
		} else {
			tok.Type = ASSIGN
			tok.Literal = "="
		}
	case '!':
		if l.peekChar() == '=' {
			l.readChar()
			if l.peekChar() == '=' {
				l.readChar()
				tok.Type = STRICT_NE
				tok.Literal = "!=="
			} else {
				tok.Type = NOT_EQ
				tok.Literal = "!="
			}
		} else {
			tok.Type = BANG
			tok.Literal = "!"
		}
	case '<':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = LTE
			tok.Literal = "<="
		} else {
			tok.Type = LT
			tok.Literal = "<"
		}
	case '>':
		if l.peekChar() == '=' {
			l.readChar()
			tok.Type = GTE
			tok.Literal = ">="
		} else {
			tok.Type = GT
			tok.Literal = ">"
		}
	case '&':
		if l.peekChar() == '&' {
			l.readChar()
			tok.Type = AND
			tok.Literal = "&&"
		} else {
			tok.Type = ILLEGAL
			tok.Literal = string(l.ch)
		}
	case '|':
		if l.peekChar() == '|' {
			l.readChar()
			tok.Type = OR
			tok.Literal = "||"
		} else {
			tok.Type = ILLEGAL
			tok.Literal = string(l.ch)
		}
	case '+':
		tok.Type = PLUS
		tok.Literal = "+"
	case '-':
		tok.Type = MINUS
		tok.Literal = "-"
	case '*':
		tok.Type = ASTERISK
		tok.Literal = "*"
	case '/':
		tok.Type = SLASH
		tok.Literal = "/"
	case '%':
		tok.Type = PERCENT
		tok.Literal = "%"
	case ',':
		tok.Type = COMMA
		tok.Literal = ","
	case ';':
		tok.Type = SEMICOLON
		tok.Literal = ";"
	case ':':
		tok.Type = COLON
		tok.Literal = ":"
	case '.':
		tok.Type = DOT
		tok.Literal = "."
	case '(':
		tok.Type = LPAREN
		tok.Literal = "("
	case ')':
		tok.Type = RPAREN
		tok.Literal = ")"
	case '{':
		tok.Type = LBRACE
		tok.Literal = "{"
	case '}':
		tok.Type = RBRACE
		tok.Literal = "}"
	case '[':
		tok.Type = LBRACKET
		tok.Literal = "["
	case ']':
		tok.Type = RBRACKET
		tok.Literal = "]"
	case '"', '\'':
		lit, ok := l.readString(l.ch)
		if !ok {
			return Token{Type: ILLEGAL, Literal: lit, Line: tok.Line, Column: tok.Column}
		}
		return Token{Type: STRING, Literal: lit, Line: tok.Line, Column: tok.Column}
	case '`':
		lit, ok := l.readTemplate()
		if !ok {
			return Token{Type: ILLEGAL, Literal: lit, Line: tok.Line, Column: tok.Column}
		}
		return Token{Type: TEMPLATE, Literal: lit, Line: tok.Line, Column: tok.Column}
	case 0:
		tok.Type = EOF
		tok.Literal = ""
		return tok
	default:
		if isIdentStart(l.ch) {
			lit := l.readIdentifier()
			return Token{Type: lookupIdent(lit), Literal: lit, Line: tok.Line, Column: tok.Column}
		}
		if isDigit(l.ch) {
			lit := l.readNumber()
			return Token{Type: NUMBER, Literal: lit, Line: tok.Line, Column: tok.Column}
		}
		tok.Type = ILLEGAL
		tok.Literal = string(l.ch)
	}

	l.readChar()
	return tok
}

func (l *Lexer) skipWhitespaceAndComments() {
	for {
		for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
			l.readChar()
		}
		if l.ch == '/' && l.peekChar() == '/' {
			for l.ch != '\n' && l.ch != 0 {
				l.readChar()
			}
			continue
		}
		if l.ch == '/' && l.peekChar() == '*' {
			l.readChar()
			l.readChar()
			for l.ch != 0 && !(l.ch == '*' && l.peekChar() == '/') {
				l.readChar()
			}
			if l.ch != 0 {
				l.readChar()
				l.readChar()
			}
			continue
		}
		break
	}
}

func (l *Lexer) readIdentifier() string {
	start := l.pos
	for isIdentPart(l.ch) {
		l.readChar()
	}
	return l.input[start:l.pos]
}

func (l *Lexer) readNumber() string {
	start := l.pos
	for isDigit(l.ch) {
		l.readChar()
	}
	if l.ch == '.' && isDigit(l.peekChar()) {
		l.readChar()
		for isDigit(l.ch) {
			l.readChar()
		}
	}
	return l.input[start:l.pos]
}

func (l *Lexer) readString(quote byte) (string, bool) {
	var b strings.Builder
	l.readChar() // skip opening quote
	for l.ch != quote && l.ch != 0 {
		if l.ch == '\\' {
			l.readChar()
			switch l.ch {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '\\':
				b.WriteByte('\\')
			case '"':
				b.WriteByte('"')
			case '\'':
				b.WriteByte('\'')
			default:
				b.WriteByte(l.ch)
			}
		} else {
			b.WriteByte(l.ch)
		}
		l.readChar()
	}
	if l.ch != quote {
		return b.String(), false
	}
	l.readChar() // skip closing quote
	return b.String(), true
}

func (l *Lexer) readTemplate() (string, bool) {
	var b strings.Builder
	l.readChar() // skip opening backtick
	braceDepth := 0
	for l.ch != 0 {
		if l.ch == '\\' {
			b.WriteByte(l.ch)
			l.readChar()
			if l.ch == 0 {
				return b.String(), false
			}
			b.WriteByte(l.ch)
			l.readChar()
			continue
		}
		if l.ch == '$' && l.peekChar() == '{' {
			b.WriteByte('$')
			b.WriteByte('{')
			l.readChar()
			l.readChar()
			braceDepth++
			continue
		}
		if braceDepth > 0 {
			if l.ch == '{' {
				braceDepth++
			} else if l.ch == '}' {
				braceDepth--
			}
			b.WriteByte(l.ch)
			l.readChar()
			continue
		}
		if l.ch == '`' {
			l.readChar() // skip closing backtick
			return b.String(), true
		}
		b.WriteByte(l.ch)
		l.readChar()
	}
	return b.String(), false
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || ch == '$'
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || isDigit(ch)
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}
