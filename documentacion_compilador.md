# Documentación del Proyecto: Analizador de Expresiones Aritméticas
### Expresión analizada: `2 * a + b - 3`
**Materia:** Compiladores  
**Tecnologías:** Go (backend), HTML + JavaScript (frontend)  
**Servidor:** `http://localhost:8080`

---

## Descripción General

El proyecto implementa las **4 etapas clásicas del front-end de un compilador** aplicadas a la expresión aritmética `2*a+b-3`. Cada etapa es un módulo independiente expuesto como endpoint REST en Go y visualizado en el navegador.

```
Expresión fuente: 2*a+b-3
        │
        ▼
  ┌─────────────┐
  │ Analizador  │  → Tokens clasificados
  │   Léxico    │
  └──────┬──────┘
         │ componentes léxicos
         ▼
  ┌─────────────┐
  │ Analizador  │  → Árbol Sintáctico (AST)
  │ Sintáctico  │
  └──────┬──────┘
         │ árbol
         ▼
  ┌─────────────┐
  │ Analizador  │  → Tabla de Símbolos + Evaluación
  │  Semántico  │
  └──────┬──────┘
         │
         ▼
  ┌─────────────┐
  │ Optimizador │  → Código de 3 Direcciones + Árbol con Temporales
  │ Cód. Interm.│
  └─────────────┘
```

---

## Estructura del Proyecto

```
proyecto interes compuesto/
├── main.go       ← Backend en Go (servidor HTTP + todos los analizadores)
└── index.html    ← Frontend (interfaz web con tabs y árboles en Canvas)
```

---

## 1. 🔤 Analizador Léxico

### ¿Qué hace?
Lee la expresión carácter por carácter e identifica cada **componente léxico (token)**: números, identificadores (variables) y operadores.

### Tabla de Tokens para `2*a+b-3`

| # | Token | Tipo              | Posición |
|---|-------|-------------------|----------|
| 1 | `2`   | NUMERO            | 0        |
| 2 | `*`   | MULTIPLICACION    | 1        |
| 3 | `a`   | IDENTIFICADOR     | 2        |
| 4 | `+`   | SUMA              | 3        |
| 5 | `b`   | IDENTIFICADOR     | 4        |
| 6 | `-`   | RESTA             | 5        |
| 7 | `3`   | NUMERO            | 6        |
| 8 | `EOF` | FIN               | 7        |

**Variables identificadas:** `a`, `b`  
**Constantes numéricas:** `2`, `3`  
**Operadores:** `*`, `+`, `-`

### Código Go — `lexAnalyze()`

```go
func lexAnalyze(expr string) LexResult {
    var tokens []Token
    i := 0
    for i < len(expr) {
        ch := rune(expr[i])

        // Ignorar espacios
        if unicode.IsSpace(ch) { i++; continue }

        // Números (incluye decimales)
        if unicode.IsDigit(ch) {
            j := i
            for j < len(expr) && (unicode.IsDigit(rune(expr[j])) || expr[j] == '.') { j++ }
            tokens = append(tokens, Token{NUMBER, expr[i:j], i})
            i = j; continue
        }

        // Identificadores / variables
        if unicode.IsLetter(ch) || ch == '_' {
            j := i
            for j < len(expr) && (unicode.IsLetter(rune(expr[j])) ||
                unicode.IsDigit(rune(expr[j])) || expr[j] == '_') { j++ }
            tokens = append(tokens, Token{IDENT, expr[i:j], i})
            i = j; continue
        }

        // Operadores
        switch ch {
        case '+': tokens = append(tokens, Token{PLUS,     "+", i})
        case '-': tokens = append(tokens, Token{MINUS,    "-", i})
        case '*': tokens = append(tokens, Token{MULTIPLY, "*", i})
        case '/': tokens = append(tokens, Token{DIVIDE,   "/", i})
        }
        i++
    }
    tokens = append(tokens, Token{EOF, "EOF", i})
    return LexResult{tokens, errors}
}
```

**Endpoint:** `GET /api/lexico?expr=2*a+b-3`

---

## 2. 🌳 Analizador Sintáctico

### ¿Qué hace?
Verifica que la secuencia de tokens cumpla con la **gramática libre de contexto** de las expresiones aritméticas y produce el **Árbol de Sintaxis Abstracta (AST)**.

### Gramática (BNF)
```
expr   →  term  { ('+' | '-')  term  }
term   →  factor { ('*' | '/')  factor }
factor →  NUMERO | IDENTIFICADOR | '(' expr ')'
```

> **Prioridad operacional:** `*` y `/` tienen mayor precedencia que `+` y `-`,  
> implementada naturalmente por los niveles de la gramática.

### Árbol Sintáctico de `2*a+b-3`

```
           +
          / \
         *   -
        / \ / \
       2  a b  3
```

- La raíz del árbol es `+` (operación de menor prioridad, última en resolverse)
- El hijo izquierdo `*` agrupa `2 * a` (mayor prioridad)
- El hijo derecho `-` agrupa `b - 3` (mayor prioridad)

### Código Go — Parser recursivo descendente

```go
// Nivel bajo: suma y resta
func (p *Parser) parseExpr() *ASTNode {
    left := p.parseTerm()
    for p.peek().Type == PLUS || p.peek().Type == MINUS {
        op := p.consume()
        right := p.parseTerm()
        left = &ASTNode{Value: op.Value, Left: left, Right: right}
    }
    return left
}

// Nivel medio: multiplicación y división (mayor prioridad)
func (p *Parser) parseTerm() *ASTNode {
    left := p.parseFactor()
    for p.peek().Type == MULTIPLY || p.peek().Type == DIVIDE {
        op := p.consume()
        right := p.parseFactor()
        left = &ASTNode{Value: op.Value, Left: left, Right: right}
    }
    return left
}

// Nivel hoja: número, variable o sub-expresión entre paréntesis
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
    }
    // error
    return &ASTNode{Value: "?"}
}
```

**Endpoint:** `GET /api/sintactico?expr=2*a+b-3`

---

## 3. 🔍 Analizador Semántico

### ¿Qué hace?
1. **Construye la Tabla de Símbolos** con variables y constantes de la expresión
2. **Valida** que cada variable tenga un valor asignado (tipo compatible)
3. **Evalúa** la expresión con los valores proporcionados recorriendo el AST

### Tabla de Símbolos (ejemplo con `a = 5`, `b = 7`)

| Símbolo | Tipo        | Valor | Estado   |
|---------|-------------|-------|----------|
| `2`     | constante   | 2     | ✔ válido |
| `a`     | variable    | 5     | ✔ válido |
| `b`     | variable    | 7     | ✔ válido |
| `3`     | constante   | 3     | ✔ válido |

**Resultado:** `2*5 + 7-3 = 10 + 4 = 14`

### Validaciones del semántico
- ✔ Variables con valor → expresión evaluable
- ✘ Variable sin valor → error: *"Variable 'x' no definida en la tabla de símbolos"*
- ⚠ Resultado = 0 → advertencia para verificar valores

### Código Go — Evaluación del AST

```go
func evalAST(node *ASTNode, env map[string]float64) (float64, error) {
    switch node.Value {
    case "+":
        l, _ := evalAST(node.Left,  env)
        r, _ := evalAST(node.Right, env)
        return l + r, nil
    case "-":
        l, _ := evalAST(node.Left,  env)
        r, _ := evalAST(node.Right, env)
        return l - r, nil
    case "*":
        l, _ := evalAST(node.Left,  env)
        r, _ := evalAST(node.Right, env)
        return l * r, nil
    case "/":
        l, _ := evalAST(node.Left,  env)
        r, _ := evalAST(node.Right, env)
        if r == 0 { return 0, fmt.Errorf("división por cero") }
        return l / r, nil
    default:
        if v, ok := env[node.Value]; ok { return v, nil }  // variable
        f, _ := strconv.ParseFloat(node.Value, 64)          // constante
        return f, nil
    }
}
```

**Endpoint:** `POST /api/semantico`  
**Body JSON:**
```json
{
  "expresion": "2*a+b-3",
  "simbolos": { "a": 5, "b": 7 }
}
```

---

## 4. ⚡ Optimización — Código Intermedio de 3 Direcciones

### ¿Qué hace?
Genera el **Código de 3 Direcciones (C3D)** recorriendo el AST en orden **izquierda → derecha** (post-orden). Cada instrucción tiene la forma:

```
x = y  op  z
```

donde `x` es un temporal nuevo, `y` y `z` son operandos (variables, constantes u otros temporales).

### Código de 3 Direcciones para `2*a+b-3`

```
t1 = 2  *  a       ← sub-expresión izquierda del árbol
t2 = b  -  3       ← sub-expresión derecha del árbol
t3 = t1 +  t2      ← raíz (combina resultados)
```

> **3 variables temporales** generadas: `t1`, `t2`, `t3`

**Orden de generación:** siempre se resuelve el **hijo izquierdo primero**, luego el **hijo derecho**, y finalmente el nodo padre (post-orden).

### Árbol Anotado con Temporales

```
         t3
          +
         / \
       t1   t2
        *    -
       / \ / \
      2  a b  3
```

Este árbol muestra:
- **Nivel 0 (raíz):** `t3 = t1 + t2`
- **Nivel 1 izquierdo:** `t1 = 2 * a`
- **Nivel 1 derecho:** `t2 = b - 3`
- **Nivel 2 (hojas):** valores literales `2`, `a`, `b`, `3`

### Código Go — Generador de C3D (post-orden)

```go
type codeGen struct {
    counter int
    instrs  []ThreeAddrInstr
}

func (g *codeGen) newTemp() string {
    g.counter++
    return fmt.Sprintf("t%d", g.counter)
}

// Recorre en post-orden: izquierda → derecha → raíz
func (g *codeGen) gen(node *ASTNode) (string, *ASTNode) {
    // Hoja: devuelve el valor directamente
    if node.Left == nil && node.Right == nil {
        return node.Value, &ASTNode{Value: node.Value}
    }
    // Primero resuelve hijo izquierdo
    lName, lNode := g.gen(node.Left)
    // Luego resuelve hijo derecho
    rName, rNode := g.gen(node.Right)
    // Genera temporal para este nodo
    tmp := g.newTemp()
    g.instrs = append(g.instrs, ThreeAddrInstr{tmp, lName, node.Value, rName})
    return tmp, &ASTNode{
        Value: tmp + "\n" + node.Value,
        Left:  lNode,
        Right: rNode,
    }
}
```

**Endpoint:** `GET /api/optimizacion?expr=2*a+b-3`

**Respuesta JSON:**
```json
{
  "instrucciones": [
    { "etiqueta": "t1", "izquierda": "2",  "operador": "*", "derecha": "a"  },
    { "etiqueta": "t2", "izquierda": "b",  "operador": "-", "derecha": "3"  },
    { "etiqueta": "t3", "izquierda": "t1", "operador": "+", "derecha": "t2" }
  ]
}
```

---

## 5. Arquitectura del Backend (main.go)

### Tipos de Datos

```go
// Token léxico
type Token struct {
    Type  TokenType  // NUMERO, IDENTIFICADOR, SUMA, RESTA, MULTIPLICACION, DIVISION, FIN
    Value string     // valor literal: "2", "a", "+", etc.
    Pos   int        // posición en la cadena original
}

// Nodo del árbol sintáctico
type ASTNode struct {
    Value string   // operador o valor hoja
    Left  *ASTNode // hijo izquierdo
    Right *ASTNode // hijo derecho
}

// Instrucción de código de 3 direcciones
type ThreeAddrInstr struct {
    Label string  // temporal destino:  t1
    Left  string  // operando izquierdo: 2
    Op    string  // operador:           *
    Right string  // operando derecho:   a
}
```

### Endpoints REST

| Método | Ruta               | Descripción                           |
|--------|--------------------|---------------------------------------|
| GET    | `/api/lexico`      | Tokeniza la expresión                 |
| GET    | `/api/sintactico`  | Genera el AST                         |
| POST   | `/api/semantico`   | Valida símbolos y evalúa la expresión |
| GET    | `/api/optimizacion`| Produce el C3D y el árbol anotado     |
| GET    | `/`                | Sirve el `index.html`                 |

---

## 6. Frontend (index.html)

### Componentes Visuales

| Componente | Descripción |
|---|---|
| **Barra de expresión** | Campo editable donde se escribe cualquier expresión aritmética |
| **Tab Léxico** | Tabla de tokens con badge de colores por categoría + resumen estadístico |
| **Tab Sintáctico** | Lista de tokens + árbol dibujado en `<canvas>` con nodos circulares de colores |
| **Tab Semántico** | Formulario para ingresar valores a variables + tabla de símbolos + resultado |
| **Tab Optimización** | Lista animada de instrucciones C3D + árbol anotado con temporales en canvas |

### Dibujo del Árbol (Canvas API)

```javascript
// Recorre el árbol en post-orden: dibuja hijos antes que el padre
function renderLayout(ctx, layout, depth) {
    if (!layout) return;
    // Dibuja aristas primero (izquierda, luego derecha)
    if (layout.left)  { drawEdge(...); renderLayout(ctx, layout.left,  depth+1); }
    if (layout.right) { drawEdge(...); renderLayout(ctx, layout.right, depth+1); }
    // Dibuja el nodo encima de las aristas
    drawNode(ctx, layout.x, layout.y, layout.node.valor, depth);
}
```

Los nodos se colorean según su profundidad:
- **Profundidad 0** (raíz): `#6c63ff` — violeta
- **Profundidad 1**: `#48d0b0` — verde agua
- **Profundidad 2** (hojas): `#ff6b8a` — rosa

---

## 7. Cómo Ejecutar el Proyecto

```powershell
# 1. Entrar a la carpeta del proyecto
cd "C:\Users\ivan\Desktop\proyecto interes compuesto"

# 2. Inicializar módulo Go (solo la primera vez)
go mod init compilador

# 3. Ejecutar el servidor
go run main.go

# 4. Abrir en el navegador
# http://localhost:8080
```

---

## 8. Resumen del Ejercicio

| Fase | Entrada | Salida |
|------|---------|--------|
| **Léxico** | `2*a+b-3` | 7 tokens clasificados |
| **Sintáctico** | Lista de tokens | Árbol AST con jerarquía por precedencia |
| **Semántico** | AST + valores `{a, b}` | Tabla de símbolos + resultado numérico |
| **Optimización** | AST | `t1=2*a`, `t2=b-3`, `t3=t1+t2` + árbol anotado |

> El código de 3 direcciones es una **secuencia de proposiciones de la forma general `x = y op z`**, donde `x`, `y`, `z` son variables o temporales y `op` es un operador binario.
