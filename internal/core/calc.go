package core

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// EvalMath evaluates a basic arithmetic expression (used for "=expr" quick mode).
// Supports +, -, *, /, %, ^ (right-associative power), unary +/-, parentheses,
// constants (pi, e), and functions (sqrt, abs, sin, cos, tan, log, ln, round, floor, ceil).
func EvalMath(expr string) (float64, string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return 0, "", errors.New("empty expression")
	}
	p := &mathParser{src: expr}
	val, err := p.parseExpr()
	if err != nil {
		return 0, "", err
	}
	p.skipSpace()
	if p.pos < len(p.src) {
		return 0, "", fmt.Errorf("unexpected token %q", p.src[p.pos:])
	}
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, "", errors.New("undefined result")
	}
	return val, formatNumber(val), nil
}

func formatNumber(v float64) string {
	// Avoid "-0" display.
	if v == 0 {
		return "0"
	}
	// Clean near-integers produced by floating-point arithmetic (e.g. 0.1+0.2 -> 0.3, 2^3 -> 8).
	if math.Abs(v-math.Round(v)) < 1e-12 && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'g', 12, 64)
}

type mathParser struct {
	src string
	pos int
}

func (p *mathParser) skipSpace() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *mathParser) peek() byte {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

// expr := term (('+' | '-') term)*
func (p *mathParser) parseExpr() (float64, error) {
	left, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		op := p.peek()
		if op != '+' && op != '-' {
			return left, nil
		}
		p.pos++
		right, err := p.parseTerm()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			left += right
		} else {
			left -= right
		}
	}
}

// term := power (('*' | '/' | '%') power)*
func (p *mathParser) parseTerm() (float64, error) {
	left, err := p.parsePower()
	if err != nil {
		return 0, err
	}
	for {
		op := p.peek()
		if op != '*' && op != '/' && op != '%' {
			return left, nil
		}
		p.pos++
		right, err := p.parsePower()
		if err != nil {
			return 0, err
		}
		switch op {
		case '*':
			left *= right
		case '/':
			if right == 0 {
				return 0, errors.New("division by zero")
			}
			left /= right
		case '%':
			if right == 0 {
				return 0, errors.New("modulo by zero")
			}
			left = math.Mod(left, right)
		}
	}
}

// power := unary ('^' power)?
func (p *mathParser) parsePower() (float64, error) {
	base, err := p.parseUnary()
	if err != nil {
		return 0, err
	}
	if p.peek() == '^' {
		p.pos++
		exp, err := p.parsePower()
		if err != nil {
			return 0, err
		}
		return math.Pow(base, exp), nil
	}
	return base, nil
}

// unary := ('+' | '-') unary | primary
func (p *mathParser) parseUnary() (float64, error) {
	switch p.peek() {
	case '+':
		p.pos++
		return p.parseUnary()
	case '-':
		p.pos++
		v, err := p.parseUnary()
		return -v, err
	}
	return p.parsePrimary()
}

// primary := number | '(' expr ')' | ident ('(' expr ')')?
func (p *mathParser) parsePrimary() (float64, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0, errors.New("unexpected end of expression")
	}
	ch := p.src[p.pos]
	if ch == '(' {
		p.pos++
		val, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("missing closing parenthesis")
		}
		p.pos++
		return val, nil
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		return p.parseNumber()
	}
	if unicode.IsLetter(rune(ch)) {
		return p.parseIdent()
	}
	return 0, fmt.Errorf("unexpected character %q", ch)
}

func (p *mathParser) parseNumber() (float64, error) {
	start := p.pos
	hasDot := false
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch >= '0' && ch <= '9' {
			p.pos++
			continue
		}
		if ch == '.' && !hasDot {
			hasDot = true
			p.pos++
			continue
		}
		break
	}
	// Optional scientific notation (e.g. 1e5, 2.5e-3).
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		save := p.pos
		p.pos++
		if p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}
		expStart := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
		if p.pos == expStart {
			p.pos = save
		}
	}
	return strconv.ParseFloat(p.src[start:p.pos], 64)
}

func (p *mathParser) parseIdent() (float64, error) {
	start := p.pos
	for p.pos < len(p.src) && (unicode.IsLetter(rune(p.src[p.pos])) || unicode.IsDigit(rune(p.src[p.pos]))) {
		p.pos++
	}
	name := strings.ToLower(p.src[start:p.pos])

	if p.peek() == '(' {
		p.pos++
		arg, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("missing closing parenthesis")
		}
		p.pos++
		switch name {
		case "sqrt":
			return math.Sqrt(arg), nil
		case "abs":
			return math.Abs(arg), nil
		case "sin":
			return math.Sin(arg), nil
		case "cos":
			return math.Cos(arg), nil
		case "tan":
			return math.Tan(arg), nil
		case "log", "log10":
			return math.Log10(arg), nil
		case "ln":
			return math.Log(arg), nil
		case "round":
			return math.Round(arg), nil
		case "floor":
			return math.Floor(arg), nil
		case "ceil":
			return math.Ceil(arg), nil
		default:
			return 0, fmt.Errorf("unknown function %q", name)
		}
	}

	switch name {
	case "pi":
		return math.Pi, nil
	case "e":
		return math.E, nil
	default:
		return 0, fmt.Errorf("unknown identifier %q", name)
	}
}
