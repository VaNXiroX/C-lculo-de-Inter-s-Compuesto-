package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode"
)

// ─────────────────────────────────────────────
//  TOKEN types
// ─────────────────────────────────────────────

type TokenType string

const (
	NUMBER   TokenType = "NUMERO"
	IDENT    TokenType = "IDENTIFICADOR"
	PLUS     TokenType = "SUMA"
	MINUS    TokenType = "RESTA"
	MULTIPLY TokenType = "MULTIPLICACION"
	DIVIDE   TokenType = "DIVISION"
	LPAREN   TokenType = "PAREN_IZQ"
	RPAREN   TokenType = "PAREN_DER"
	EOF      TokenType = "FIN"
)

type Token struct {
	Type    TokenType `json:"tipo"`
	Value   string    `json:"valor"`
	Pos     int       `json:"posicion"`
}

// ─────────────────────────────────────────────
//  LEXICAL ANALYZER
// ─────────────────────────────────────────────

type LexResult struct {
	Tokens []Token  `json:"tokens"`
	Errors []string `json:"errores"`
}

func lexAnalyze(expr string) LexResult {
	var tokens []Token
	var errors []string
	i := 0

	for i < len(expr) {
		ch := rune(expr[i])

		if unicode.IsSpace(ch) {
			i++
			continue
		}

		if unicode.IsDigit(ch) {
			j := i
			for j < len(expr) && (unicode.IsDigit(rune(expr[j])) || expr[j] == '.') {
				j++
			}
			tokens = append(tokens, Token{NUMBER, expr[i:j], i})
			i = j
			continue
		}

		if unicode.IsLetter(ch) || ch == '_' {
			j := i
			for j < len(expr) && (unicode.IsLetter(rune(expr[j])) || unicode.IsDigit(rune(expr[j])) || expr[j] == '_') {
				j++
			}
			tokens = append(tokens, Token{IDENT, expr[i:j], i})
			i = j
			continue
		}

		switch ch {
		case '+':
			tokens = append(tokens, Token{PLUS, "+", i})
		case '-':
			tokens = append(tokens, Token{MINUS, "-", i})
		case '*':
			tokens = append(tokens, Token{MULTIPLY, "*", i})
		case '/':
			tokens = append(tokens, Token{DIVIDE, "/", i})
		case '(':
			tokens = append(tokens, Token{LPAREN, "(", i})
		case ')':
			tokens = append(tokens, Token{RPAREN, ")", i})
		default:
			errors = append(errors, fmt.Sprintf("Carácter no reconocido '%c' en posición %d", ch, i))
		}
		i++
	}

	tokens = append(tokens, Token{EOF, "EOF", i})
	return LexResult{tokens, errors}
}

// ─────────────────────────────────────────────
//  SYNTAX TREE
// ─────────────────────────────────────────────

type ASTNode struct {
	Value string   `json:"valor"`
	Left  *ASTNode `json:"izquierda,omitempty"`
	Right *ASTNode `json:"derecha,omitempty"`
}

type Parser struct {
	tokens []Token
	pos    int
	errors []string
}

func (p *Parser) peek() Token {
	if p.pos < len(p.tokens) {
		return p.tokens[p.pos]
	}
	return Token{EOF, "EOF", -1}
}

func (p *Parser) consume() Token {
	t := p.peek()
	p.pos++
	return t
}

func (p *Parser) expect(tt TokenType) Token {
	t := p.peek()
	if t.Type != tt {
		p.errors = append(p.errors, fmt.Sprintf("Error sintáctico: se esperaba %s pero se encontró '%s'", tt, t.Value))
	}
	return p.consume()
}

// Grammar:
//   expr   → term   (('+' | '-') term)*
//   term   → factor  (('*' | '/') factor)*
//   factor → NUMBER | IDENT | '(' expr ')'

func (p *Parser) parseExpr() *ASTNode {
	left := p.parseTerm()
	for p.peek().Type == PLUS || p.peek().Type == MINUS {
		op := p.consume()
		right := p.parseTerm()
		left = &ASTNode{Value: op.Value, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseTerm() *ASTNode {
	left := p.parseFactor()
	for p.peek().Type == MULTIPLY || p.peek().Type == DIVIDE {
		op := p.consume()
		right := p.parseFactor()
		left = &ASTNode{Value: op.Value, Left: left, Right: right}
	}
	return left
}

func (p *Parser) parseFactor() *ASTNode {
	t := p.peek()
	switch t.Type {
	case NUMBER, IDENT:
		p.consume()
		return &ASTNode{Value: t.Value}
	case LPAREN:
		p.consume()
		node := p.parseExpr()
		p.expect(RPAREN)
		return node
	default:
		p.errors = append(p.errors, fmt.Sprintf("Error sintáctico: token inesperado '%s'", t.Value))
		p.consume()
		return &ASTNode{Value: "?"}
	}
}

type SynResult struct {
	Tree   *ASTNode `json:"arbol"`
	Errors []string `json:"errores"`
}

func synAnalyze(tokens []Token) SynResult {
	p := &Parser{tokens: tokens, pos: 0}
	tree := p.parseExpr()
	return SynResult{tree, p.errors}
}

// ─────────────────────────────────────────────
//  SEMANTIC ANALYZER (symbol table + type check)
// ─────────────────────────────────────────────

type SymbolEntry struct {
	Name  string  `json:"nombre"`
	Kind  string  `json:"tipo"`   // "variable" | "constante"
	Value float64 `json:"valor"`
}

type SemRequest struct {
	Expr    string             `json:"expresion"`
	Symbols map[string]float64 `json:"simbolos"`
}

type SemResult struct {
	SymbolTable []SymbolEntry `json:"tabla_simbolos"`
	Result      *float64      `json:"resultado,omitempty"`
	Errors      []string      `json:"errores"`
	Warnings    []string      `json:"advertencias"`
}

func semAnalyze(req SemRequest) SemResult {
	lexRes := lexAnalyze(req.Expr)
	if len(lexRes.Errors) > 0 {
		return SemResult{Errors: lexRes.Errors}
	}

	var table []SymbolEntry
	var errs []string
	var warns []string
	seen := map[string]bool{}

	for _, tok := range lexRes.Tokens {
		if tok.Type == EOF {
			continue
		}
		if tok.Type == IDENT {
			if !seen[tok.Value] {
				seen[tok.Value] = true
				if v, ok := req.Symbols[tok.Value]; ok {
					table = append(table, SymbolEntry{tok.Value, "variable", v})
				} else {
					errs = append(errs, fmt.Sprintf("Variable '%s' no definida en la tabla de símbolos", tok.Value))
					table = append(table, SymbolEntry{tok.Value, "variable", 0})
				}
			}
		} else if tok.Type == NUMBER {
			if !seen[tok.Value] {
				seen[tok.Value] = true
				f, _ := strconv.ParseFloat(tok.Value, 64)
				table = append(table, SymbolEntry{tok.Value, "constante", f})
			}
		}
	}

	// Evaluate if no errors
	if len(errs) == 0 {
		val, err := evalAST(synAnalyze(lexRes.Tokens).Tree, req.Symbols)
		if err != nil {
			errs = append(errs, err.Error())
		} else {
			if val == 0 {
				warns = append(warns, "El resultado es 0; verifique los valores ingresados.")
			}
			return SemResult{table, &val, errs, warns}
		}
	}

	return SemResult{table, nil, errs, warns}
}

func evalAST(node *ASTNode, env map[string]float64) (float64, error) {
	if node == nil {
		return 0, fmt.Errorf("nodo vacío")
	}
	switch node.Value {
	case "+":
		l, err := evalAST(node.Left, env)
		if err != nil { return 0, err }
		r, err := evalAST(node.Right, env)
		if err != nil { return 0, err }
		return l + r, nil
	case "-":
		l, err := evalAST(node.Left, env)
		if err != nil { return 0, err }
		r, err := evalAST(node.Right, env)
		if err != nil { return 0, err }
		return l - r, nil
	case "*":
		l, err := evalAST(node.Left, env)
		if err != nil { return 0, err }
		r, err := evalAST(node.Right, env)
		if err != nil { return 0, err }
		return l * r, nil
	case "/":
		l, err := evalAST(node.Left, env)
		if err != nil { return 0, err }
		r, err := evalAST(node.Right, env)
		if err != nil { return 0, err }
		if r == 0 {
			return 0, fmt.Errorf("división por cero")
		}
		return l / r, nil
	default:
		if v, ok := env[node.Value]; ok {
			return v, nil
		}
		f, err := strconv.ParseFloat(node.Value, 64)
		if err != nil {
			return 0, fmt.Errorf("símbolo desconocido: %s", node.Value)
		}
		return f, nil
	}
}

// ─────────────────────────────────────────────
//  3-ADDRESS CODE + TREE (Code Optimization)
// ─────────────────────────────────────────────

type ThreeAddrInstr struct {
	Label string `json:"etiqueta"`
	Left  string `json:"izquierda"`
	Op    string `json:"operador"`
	Right string `json:"derecha"`
}

type OptResult struct {
	Instructions []ThreeAddrInstr `json:"instrucciones"`
	Tree         *ASTNode         `json:"arbol"`   // annotated with temps
	Errors       []string         `json:"errores"`
}

type codeGen struct {
	counter int
	instrs  []ThreeAddrInstr
}

func (g *codeGen) newTemp() string {
	g.counter++
	return fmt.Sprintf("t%d", g.counter)
}

// Returns the "name" representing the sub-expression result,
// and an annotated ASTNode that shows temps.
func (g *codeGen) gen(node *ASTNode) (string, *ASTNode) {
	if node == nil {
		return "?", nil
	}
	// Leaf
	if node.Left == nil && node.Right == nil {
		return node.Value, &ASTNode{Value: node.Value}
	}
	lName, lNode := g.gen(node.Left)
	rName, rNode := g.gen(node.Right)
	tmp := g.newTemp()
	g.instrs = append(g.instrs, ThreeAddrInstr{tmp, lName, node.Value, rName})
	return tmp, &ASTNode{Value: tmp + "\n" + node.Value, Left: lNode, Right: rNode}
}

func optAnalyze(expr string) OptResult {
	lexRes := lexAnalyze(expr)
	if len(lexRes.Errors) > 0 {
		return OptResult{Errors: lexRes.Errors}
	}
	synRes := synAnalyze(lexRes.Tokens)
	if len(synRes.Errors) > 0 {
		return OptResult{Errors: synRes.Errors}
	}

	g := &codeGen{}
	_, annotated := g.gen(synRes.Tree)
	return OptResult{g.instrs, annotated, nil}
}

// ─────────────────────────────────────────────
//  HTTP HANDLERS
// ─────────────────────────────────────────────

func jsonResponse(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(data)
}

func handleLex(w http.ResponseWriter, r *http.Request) {
	expr := strings.TrimSpace(r.URL.Query().Get("expr"))
	if expr == "" {
		expr = "2*a+(b-3)"
	}
	jsonResponse(w, lexAnalyze(expr))
}

func handleSyn(w http.ResponseWriter, r *http.Request) {
	expr := strings.TrimSpace(r.URL.Query().Get("expr"))
	if expr == "" {
		expr = "2*a+(b-3)"
	}
	lexRes := lexAnalyze(expr)
	if len(lexRes.Errors) > 0 {
		jsonResponse(w, SynResult{nil, lexRes.Errors})
		return
	}
	jsonResponse(w, synAnalyze(lexRes.Tokens))
}

func handleSem(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusOK)
		return
	}
	var req SemRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "JSON inválido", http.StatusBadRequest)
		return
	}
	if req.Expr == "" {
		req.Expr = "2*a+(b-3)"
	}
	jsonResponse(w, semAnalyze(req))
}

func handleOpt(w http.ResponseWriter, r *http.Request) {
	expr := strings.TrimSpace(r.URL.Query().Get("expr"))
	if expr == "" {
		expr = "2*a+(b-3)"
	}
	jsonResponse(w, optAnalyze(expr))
}

// Serve index.html for all other routes
func handleIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "index.html")
}

// ─────────────────────────────────────────────
//  MAIN
// ─────────────────────────────────────────────

func main() {
	http.HandleFunc("/api/lexico", handleLex)
	http.HandleFunc("/api/sintactico", handleSyn)
	http.HandleFunc("/api/semantico", handleSem)
	http.HandleFunc("/api/optimizacion", handleOpt)
	http.HandleFunc("/", handleIndex)

	port := "8080"
	fmt.Printf("🚀 Servidor iniciado en http://localhost:%s\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}
