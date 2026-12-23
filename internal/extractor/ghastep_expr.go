package extractor

import (
	"regexp"
	"strings"
)

var ghaStepToken = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z_0-9-]*|'(?:[^']|'')*'|[+-]?(?:0[xX][0-9a-fA-F]+|(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?)|&&|\|\||==|!=|<=|>=|[().,\[\]*!<>])`)

// Composite step expression validation only establishes that a written
// expression has a supported syntax and context. It never computes its value.
func validGHAStepExpression(source string, condition bool) bool {
	tokens, ok := ghaStepTokens(source)
	if !ok {
		return false
	}
	parser := ghaStepExpression{tokens: tokens, condition: condition}
	return parser.expression(0) && len(parser.tokens) == 0
}

// ghaStepTokens splits an expression, false when a part of it is no token.
func ghaStepTokens(source string) ([]string, bool) {
	if len(source) > 21000 {
		return nil, false
	}
	var tokens []string
	for rest := strings.TrimSpace(source); rest != ""; {
		token := ghaStepToken.FindString(rest)
		if token == "" {
			return nil, false
		}
		tokens = append(tokens, token)
		rest = strings.TrimSpace(rest[len(token):])
	}
	return tokens, true
}

func validGHAStepInterpolations(source string, condition bool) bool {
	for {
		_, body, found := strings.Cut(source, "${{")
		if !found {
			return true
		}
		end := ghaExpressionEnd(body)
		if end < 0 || !validGHAStepExpression(body[:end], condition) {
			return false
		}
		source = body[end+2:]
	}
}

// ghaExpressionEnd is the offset of the closing braces outside a string, or -1.
func ghaExpressionEnd(body string) int {
	quoted := false
	for i := 0; i+1 < len(body); i++ {
		if body[i] == '\'' {
			quoted = !quoted
		} else if !quoted && body[i:i+2] == "}}" {
			return i
		}
	}
	return -1
}

type ghaStepExpression struct {
	tokens    []string
	condition bool
	// scan, when set, reads the grammar only: any context and any call
	// parses, and the contexts read are collected.
	scan *ghaContextScan
}

func (e *ghaStepExpression) peek() string {
	if len(e.tokens) == 0 {
		return ""
	}
	return e.tokens[0]
}

func (e *ghaStepExpression) take(token string) bool {
	if e.peek() != token {
		return false
	}
	e.tokens = e.tokens[1:]
	return true
}

// Operators need both operands. Precedence only matters to evaluation.
func (e *ghaStepExpression) expression(depth int) bool {
	for {
		if !e.operand(depth) {
			return false
		}
		switch e.peek() {
		case "&&", "||", "==", "!=", "<", "<=", ">", ">=":
			e.tokens = e.tokens[1:]
		default:
			return true
		}
	}
}

func (e *ghaStepExpression) operand(depth int) bool {
	for e.take("!") {
		depth++
	}
	if depth >= 50 || e.peek() == "" {
		return false
	}
	if e.take("(") {
		if !e.expression(depth+1) || !e.take(")") {
			return false
		}
	} else {
		token := e.peek()
		e.tokens = e.tokens[1:]
		switch {
		case token == "true", token == "false", token == "null", token == "NaN", token == "Infinity":
			return true
		case token[0] == '\'', token[0] == '+', token[0] == '-', token[0] >= '0' && token[0] <= '9', len(token) > 1 && token[0] == '.':
			return true
		case !ghaIdentifier(token):
			return false
		case e.take("("):
			if !e.call(token, depth+1) {
				return false
			}
		case e.scan != nil:
			e.scan.context(token, e.tokens)
		default:
			switch strings.ToLower(token) {
			case "github", "inputs", "strategy", "matrix", "steps", "job", "runner", "env":
			default:
				return false
			}
		}
	}
	for {
		switch {
		case e.take("."):
			if !ghaIdentifier(e.peek()) && e.peek() != "*" {
				return false
			}
			e.tokens = e.tokens[1:]
		case e.take("["):
			if !(e.take("*") || e.expression(depth+1)) || !e.take("]") {
				return false
			}
		default:
			return true
		}
	}
}

func ghaIdentifier(token string) bool {
	if token == "" {
		return false
	}
	first := token[0] | 0x20
	return token[0] == '_' || (first >= 'a' && first <= 'z')
}

func (e *ghaStepExpression) call(name string, depth int) bool {
	count := 0
	if !e.take(")") {
		for {
			if !e.expression(depth) {
				return false
			}
			count++
			if e.take(")") {
				break
			}
			if !e.take(",") {
				return false
			}
		}
	}
	if e.scan != nil {
		return true
	}
	switch strings.ToLower(name) {
	case "always", "cancelled", "failure", "success":
		return e.condition && count == 0
	case "fromjson", "tojson":
		return count == 1
	case "contains", "endswith", "startswith":
		return count == 2
	case "join":
		return count == 1 || count == 2
	case "format", "hashfiles":
		return count >= 1 && count <= 255
	case "case":
		return count >= 3 && count%2 == 1
	default:
		return false
	}
}
