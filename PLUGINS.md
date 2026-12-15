# MinML Generic Compiler and Plugin System Plan

This document specifies the architecture, Go API, core syntax boundaries, and migration plan to make the MinML compiler in `go/` generic and extensible through dialect plugins (HTML, XML, SVG, Markdown, and user-defined plugins), including full LSP integration.

---

## 1. Package Layout and Dependency Graph

Currently, `go/markup/minml` directly imports `go/markup/html` and `go/markup/xml`, preventing target formats from implementing a MinML plugin API without import cycles.

The refactor inverts that dependency: `go/markup/minml` becomes the generic, target-agnostic compiler core and plugin API, and each target dialect implements and registers a plugin.

```text
go/matchertext                 Core matchertext discipline (unchanged)
       ^
go/markup/ast                  Generic AST (+ ProcInst, Group; generalized Doctype)
       ^
go/markup/minml                Generic parser, writer, compiler, Registry, Plugin & LSP APIs
       ^                       (ZERO imports of html, xml, svg, markdown, or glsp)
       +--------------+--------------+--------------+
go/markup/xml   go/markup/html  go/markup/svg  go/markup/markdown
 (XML plugin)    (HTML plugin)   (SVG plugin)   (Markdown plugin)
       +--------------+--------------+--------------+
                             ^
                 go/markup/minml/builtin       Wires all built-in plugins into a Registry
                             ^
        +--------------------+--------------------+
go/markup/minml/cmd   go/markup/minml/cmd/lsp   go/wasm
                             ^
                    go/markup/minml/lsp        Dialect-agnostic LSP driven by *minml.Registry
```

**Backward compatibility:** `go/markup/minml` exposes `DefaultRegistry()` (populated when `builtin` is imported or via explicit `Register`), while `NewCompiler(reg)` and `lsp.NewServerWithRegistry(reg, debug)` provide explicit, global-free construction.

---

## 2. Core Syntax Boundaries (Characters with Meaning)

MinML's matchertext discipline and lexical grammar remain fixed in `go/markup/minml`. A plugin cannot introduce arbitrary non-MinML syntax; it gives semantic meaning to constructs built from MinML's core characters:

| Characters       | Core Syntactic Construct                       | Plugin Control Within Boundary                                                                          |
|------------------|------------------------------------------------|---------------------------------------------------------------------------------------------------------|
| `()`, `[]`, `{}` | Matchers must match; no core semantic role.    | Plugins claim arbitrary adjacent chains (e.g. `tag{...}[...]` or `tag[...]{...}(...)`) and assign each pair's meaning. |
| `=`              | Attribute key-value separator.                 | Used by `ParseKeyValues` on whichever matcher pair a plugin chooses; optional `AllowFlagAttrs`.                        |
| `,`              | Optional separator inside key-value pairs.     | Unquoted values end at whitespace or `,`; bracket-quoted values `[a,b]` keep `,` literally.                            |
| `+`              | Raw/verbatim matchertext `+[...]`.             | Target rendering (CDATA in XML/SVG, escaped text in HTML, raw text/code in Markdown) + LSP hover/token.                |
| `-`              | Comment `-[...]`.                              | Target rendering (`<!-- ... -->`, stripped, etc.) + LSP hover/token.                                                   |
| `!`              | Dialect header `![base{opts}, ext{opts}]`.     | Selects the document `Plugin`, optional embedded element plugins, and per-plugin `{k=v}` options.                      |
| `<` `>`          | Space suckers and symbolic matcher escapes.    | Fixed core rule: `[ ]` and `{ }` space-suck; `( )` never space-sucks. Symbolic escapes (`[(<)]`, etc.) are core.      |
| `"` `'`          | Parsed as standard elements named `"` and `'`. | Opt-in via `minml.QuoteTransformer` (directed quotes) + LSP `TokenString` classification.                              |

### Syntax Rule Details

1. **Matcher-neutral core (`()` / `[]` / `{}`):**
   - The core parser enforces balanced matchers only and gives `( )`, `[ ]`, and `{ }` no hardcoded meaning (HTML's `tag{attrs}[content]` is a dialect convention, not a core limit).
   - A starter (`name`) may be followed by any directly adjacent chain of matcher pairs (`tag[...]{...}[...](...)`). The active plugin claims how many pairs belong to the construct (`consumed`), leaving any trailing pairs as literal text (so `em[foo](bar)` in HTML keeps `(bar)` literal).
   - **Space-sucking is fixed in the core:** `[ ]` and `{ }` are space-sucking matchers; `( )` never space-sucks because parentheses are common in prose.
2. **Generalized header `![base{opts}, ext1{opts}, ...]`**:
   - Appears at byte 0. Contains a comma-separated list of plugin entries; each entry has a dialect identifier (`[a-z][a-z0-9_-]*`) and an optional `{key=value ...}` option block using MinML's normal attribute syntax (including `[...]` quoting for values with spaces).
   - Examples: `![html]`, `![xml{version=1.0 encoding=UTF-8}]`, `![markdown{gfm=false}]`, `![html, math{notation=infix}, svg]`.
   - The first entry is the **document plugin** (top-level compilation, output extension, MIME type); subsequent entries are **embedded element plugins** scoped to specific tags.
   - `Parser` checks header syntax only; `Compiler` and `LSP` validate plugin names and option values against `Registry`.
3. **Comma separators in key-value blocks**: `p{a=1 b=2}[]`, `p{a=1, b=2}[]`, and `p{a=1,b=2}[]` parse identically. Leading `,` (`{,a=1}`) and consecutive `,,` (`{a=1,,b=2}`) report syntax errors.
4. **First-class `?[...]`**: Single-character starter `?` before `[` parses raw matchertext into `ast.ProcInst` (and emits `HandlerProcInst.ProcInst([]byte)` in the streaming parser). `TreeWriter` writes `ast.ProcInst` as `?[...]` with matcher-escape safety.

---

## 3. Generic Compiler and Plugin API (`go/markup/minml`)

### 3.1 Matcher-Neutral Block Representation and Core Helpers

The core balances all matchers iteratively in one $O(n)$ pass into a flat arena (`Tree`) with exact byte offsets and zero-copy access to the source buffer. Deeply nested matcher blocks never risk stack overflow, raw blocks (`+[...]`, `-[...]`, raw embedded blocks) slice in $O(1)$, and the LSP gets exact source ranges for every construct.

```go
// Span is a half-open byte range [Start, End) in the original source.
type Span struct {
	Start, End int
}

// Pair is one balanced (...), [...], or {...} block in the flat arena.
type Pair struct {
	Open   byte // '(', '[', or '{'
	Span   Span // outer range including opener and closer
	Inner  Span // inner range excluding opener and closer
	Parent int  // index in Tree.Pairs, or -1 at top level
	First  int  // first child Pair index, or -1
	Next   int  // next sibling Pair index, or -1
}

// Tree holds the source bytes and the flat arena of balanced matcher pairs.
type Tree struct {
	Src   []byte
	Pairs []Pair
}

func (t *Tree) Outer(id int) []byte // zero-copy slice t.Src[p.Span.Start:p.Span.End]
func (t *Tree) Inner(id int) []byte // zero-copy slice t.Src[p.Inner.Start:p.Inner.End]

// Form is a starter followed by directly adjacent matcher pairs, e.g. tag[a]{b}[c](d).
type Form struct {
	Starter     string
	StarterSpan Span
	PairIDs     []int // indices into Tree.Pairs for each directly adjacent matcher pair
}

// Core reusable helpers a plugin can apply to ANY matcher pair ((), [], or {}):
func ParseKeyValues(t *Tree, pairID int, cfg SyntaxConfig) ([]ast.Attribute, []Mark, []Diagnostic)
func ParseMarkup(t *Tree, pairID int, ctx *ParseContext) ([]ast.Node, []Mark, []Diagnostic)
func RawText(t *Tree, pairID int) []byte
```

### 3.2 Bounded Syntax Configuration

```go
type SyntaxConfig struct {
	AllowCommaAttrSep bool                    // default true: allow ',' in ParseKeyValues
	AllowFlagAttrs    bool                    // default false: allow valueless attributes in ParseKeyValues
	DisableProcInst   bool                    // default false: treat ?[...] as a normal form
	ValidateAttrName  func(name []byte) bool  // nil = default XML-style name rule
	ValidateTagName   func(name []byte) bool  // nil = any non-space, non-matcher MinML name
}

func DefaultSyntaxConfig() SyntaxConfig
```

### 3.3 Core Plugin Interface and Optional Capabilities

A minimal compile-only plugin implements only `Plugin` (inheriting the standard `tag{attrs}[content]` form rule by default). Richer plugins implement whichever optional capability interfaces they need:

```go
// Required core interface:
type Plugin interface {
	Name() string                              // canonical ![name], e.g. "html", "xml", "svg", "markdown"
	Compile(ns []ast.Node, w io.Writer) error  // render transformed AST to target bytes
}

// Optional capability interfaces:

// FormHandler lets a plugin define how arbitrary starter + matcher chains
// (e.g. tag[...]{...}[...](...)) are interpreted instead of the default tag{...}[...] rule.
// Return consumed = number of pairs in form.PairIDs claimed by this construct (0 = leave as literal text).
type FormHandler interface {
	ParseForm(t *Tree, form Form, ctx *ParseContext) (nodes []ast.Node, consumed int, marks []Mark, diags []Diagnostic)
}
type Aliased interface {
	Aliases() []string                         // e.g. ["md"] for "markdown"
}

type OutputMeta interface {
	FileExtension() string                     // e.g. "html", "xml", "svg", "md"
	MIMEType() string                          // e.g. "text/html; charset=utf-8"
	SupportsLiveReload() bool                  // true for HTML, false for XML/SVG/Markdown
}

type SyntaxConfigurer interface {
	Syntax() SyntaxConfig
}

type ReferenceResolver interface {
	LookupReference(name string) (string, bool)
}

type TransformerProvider interface {
	Transformers() []ast.Transformer           // applied in order during ParseAST
}

type Validator interface {
	Validate(ns []ast.Node) []Diagnostic       // semantic diagnostics (used by Compiler + LSP)
}

type Decompiler interface {
	Decompile(r io.Reader) ([]ast.Node, error) // target format -> AST (for `minml from <dialect>`)
}

// Configurable lets a plugin accept per-document or CLI/API options (e.g. ![xml{version=1.0}]).
// Configure returns a configured immutable Plugin instance so concurrent LSP/server parses stay safe.
type Options map[string]string

type OptionSpec struct {
	Name        string
	Description string
	Default     string
	Values      []string // optional allowed enum values (e.g. ["1.0"], ["true", "false"])
}

type Configurable interface {
	OptionSpecs() []OptionSpec
	Configure(opts Options) (Plugin, error)
}

// ElementPlugin allows a plugin to be embedded inside another document via
// ![base, ext] (e.g. ![html, math] or ![html, svg]), scoped to specific tags.
type ElementPlugin interface {
	// Tags returns the element names owned by this plugin when embedded (e.g. ["math"], ["svg"]).
	Tags() []string

	// RawBody reports whether the body of a matched tag[...] is read as raw matchertext
	// (balanced () [] {} only, no MinML element/ref parsing) instead of normal MinML markup.
	// Use false for MinML-structured embedded dialects (svg) and true for custom notations (infix math).
	RawBody() bool

	// TransformElement rewrites a matched element into AST nodes consumed by the base plugin.
	TransformElement(elt ast.Element) ([]ast.Node, error)

	// ScanElement optionally emits LSP semantic marks and diagnostics for the content of a
	// matched element (bodySrc starts at byte offset bodyOffset in the document).
	ScanElement(tag, bodySrc string, bodyOffset int) ([]Mark, []Diagnostic)
}
```

### 3.4 Protocol-Independent LSP Rendering Interface

`go/markup/minml` defines protocol-independent types so plugins never import `glsp`, and `go/markup/minml/lsp` maps them onto LSP JSON-RPC messages:

```go
type ConstructKind uint8

const (
	ConstructTag ConstructKind = iota
	ConstructAttrName
	ConstructReference
	ConstructComment
	ConstructRaw
	ConstructDoctype
	ConstructProcInst
	ConstructGroup
)

type TokenType string

const (
	TokenTag       TokenType = "type"
	TokenAttrName  TokenType = "property"
	TokenReference TokenType = "enumMember"
	TokenString    TokenType = "string"
	TokenComment   TokenType = "comment"
	TokenKeyword   TokenType = "keyword"
	TokenMacro     TokenType = "macro"
)

type CompletionKind uint8

const (
	CompletionElement CompletionKind = iota
	CompletionAttribute
	CompletionReference
	CompletionDialect
	CompletionOption
	CompletionOptionValue
)

type Mark struct {
	Start, End int
	Token      TokenType
}

type CompletionItem struct {
	Label  string
	Detail string
	Kind   CompletionKind
}

type DiagnosticSeverity uint8

const (
	SeverityError DiagnosticSeverity = iota
	SeverityWarning
	SeverityHint
)

type Diagnostic struct {
	Start, End int
	Severity   DiagnosticSeverity
	Message    string
}

type ElementSpec struct {
	Description string
	Attributes  []string
}

type LSPProvider interface {
	TokenType(kind ConstructKind, src string) TokenType
	Hover(kind ConstructKind, src string) string
	CompleteElements() []CompletionItem
	CompleteAttributes(tag string) []CompletionItem
}
```

A declarative helper (`SchemaLSP`) in `minml` implements `LSPProvider` from `map[string]ElementSpec`, `GlobalAttrs`, construct descriptions (`CommentDoc`, `RawDoc`, `DoctypeDoc`, `ProcInstDoc`), and `QuoteTags` (`"`, `'`) to eliminate boilerplate in dialect plugins.

### 3.5 `Registry` and `Compiler`

```go
type Registry struct { ... }

func NewRegistry() *Registry
func (r *Registry) Register(p Plugin) error
func (r *Registry) MustRegister(p Plugin) *Registry
func (r *Registry) SetDefault(name string) error
func (r *Registry) Lookup(name string) (Plugin, bool)
func (r *Registry) Resolve(dialect string) (Plugin, error) // "" -> default plugin
func (r *Registry) Default() Plugin
func (r *Registry) Names() []string

type HeaderEntry struct {
	Name    string
	Options Options
}

type Header struct {
	Base       HeaderEntry   // first entry, or empty if no ![...] header
	Extensions []HeaderEntry // subsequent comma-separated entries
	Present    bool
}

type CompileOption func(*compileConfig)

func WithOptions(plugin string, opts Options) CompileOption

type Compiler struct {
	Registry *Registry
}

func NewCompiler(reg *Registry) *Compiler
func PeekHeader(src []byte) (Header, error)

func (c *Compiler) Parse(r io.Reader, opts ...CompileOption) (Plugin, []ast.Node, error)
func (c *Compiler) Compile(r io.Reader, w io.Writer, opts ...CompileOption) (Plugin, error)
func (c *Compiler) CompileString(src string, opts ...CompileOption) (string, Plugin, error)
func (c *Compiler) Decompile(dialect string, r io.Reader, w io.Writer, opts ...CompileOption) error
```

**Header-first resolution and option precedence:** `Compiler.Parse` and `Compiler.Compile` peek the leading bytes to parse `![base{opts}, ext{opts}, ...]`, resolve and `Configure` the base plugin and any embedded `ElementPlugin`s (precedence: plugin defaults < Go/registry defaults < document header `![...]` < explicit `WithOptions` / CLI `--opt`), configure `minml.Parser` with the base plugin's `SyntaxConfig` and raw-body tag set from active `ElementPlugin`s, run base transformers and embedded `TransformElement` passes, and invoke `base.Compile(ns, w)`.

---

## 4. AST Changes (`go/markup/ast`)

- Add `ProcInst` interface (`ProcInst() string`) and `NewProcInst(s string)`.
- Add `Group` interface (`Group() (open byte, content []Node)`) and `NewGroup(open byte, content ...Node)` for `FormHandler` plugins that emit matcher-delimited group nodes (e.g. `(...)`).
- Generalize `Doctype` documentation and handling from `"html" | "xml"` to any dialect identifier.
- Keep all existing AST interfaces (`Node`, `Text`, `RawText`, `Reference`, `Element`, `Attribute`, `Comment`, `Doctype`, `Transformer`, `MatcherTransformer`) backward-compatible.

---

## 5. Built-in Plugins Migration

1. **`go/markup/html`**:
   - Move `HTMLElements` and `GlobalAttrs` from `go/markup/minml/lsp/html_data.go` into `go/markup/html/`.
   - Expose `html.NewTreeParser(r)` (moving `ParseHTMLFragment` out of `go/markup/markdown/treeparser.go` so both `html` and `markdown` share it).
   - Implement `html.Plugin()` (`Name: "html"`, `FileExtension: "html"`, `SupportsLiveReload: true`, HTML5 + MinML `ReferenceResolver`, `EntityTransformer` + `QuoteTransformer`, `TreeWriter`, `TreeParser`, `SchemaLSP`).
   - Handle `ast.ProcInst` in `html.TreeWriter`.
2. **`go/markup/xml`**:
   - Implement `xml.Plugin()` (`Name: "xml"`, `FileExtension: "xml"`, `xml.IsName` attribute validation, `TreeWriter`, `TreeParser`, XML LSP hover/tokens, no HTML tag completions).
   - Implement `Configurable` for XML declaration options (`version`, `encoding`, `standalone`).
   - Emit `ast.ProcInst` as `<?...?>` in `xml.TreeWriter`.
3. **`go/markup/svg`** (new package):
   - Implement `svg.Plugin()` (`Name: "svg"`, `FileExtension: "svg"`, `MIMEType: "image/svg+xml"`, XML-based serialization handling `ast.Doctype("svg")`, `xml.NewTreeParser` decompiler, curated SVG element and attribute catalog for LSP completions and hover).
   - Implement `ElementPlugin` (`Tags: ["svg"]`, `RawBody: false`) so `![html, svg]` enables SVG completions, hover, and validation inside `svg[...]` within HTML documents.
4. **`go/markup/markdown`**:
   - Implement `markdown.Plugin()` (`Name: "markdown"`, `Aliases: ["md"]`, `FileExtension: "md"`, `MIMEType: "text/markdown; charset=utf-8"`, `TreeWriter`, `TreeParser`, Markdown element catalog and hover docs for LSP).
   - Implement `Configurable` for Markdown options (`gfm`, `tagfilter`).
   - Reuse `html.ParseHTMLFragment`.
5. **`go/markup/minml/builtin`** (new package):
   - `NewRegistry() *minml.Registry` registers `html`, `xml`, `svg`, and `markdown`, and sets default dialect to `"html"`.
   - `RegisterAll(reg *minml.Registry)` registers all built-ins onto an existing registry.

---

## 6. LSP Refactor (`go/markup/minml/lsp`)

- Remove `go/markup/minml/lsp/html_data.go` (moved to `go/markup/html`).
- Inject `*minml.Registry` into `Server` and `Store` (`NewServerWithRegistry(reg, debug)`; `NewServer(debug)` uses `minml.DefaultRegistry()`).
- Resolve the active base `minml.Plugin` and embedded `ElementPlugin`s per `Document` via `minml.PeekHeader` + `Registry` + `Configurable.Configure`:
  - **Parsing & Incremental Reparse (`syntax.go`, `reparse.go`)**: Build the flat matcher `Tree` only for the reparsed region between `Sync` points, delegate constructs through the active plugin's `FormHandler` (or default `tag{...}[...]`) and `SyntaxConfig`, record `KindProcInst` (and `KindGroup`), track scoped element-plugin ranges (e.g. `math[...]`, `svg[...]`) and merge marks/diagnostics from `ElementPlugin.ScanElement`, emit error diagnostics for unregistered dialects or invalid options returned by `Configure`, and check unknown references via the active scope's `ReferenceResolver`. Edits touching `![...]` restart at offset 0 and re-resolve active plugins and options automatically.
  - **Semantic Tokens (`semantic_tokens.go`)**: Add `"macro"` to `tokenTypes`; delegate `tokenType(kind, src)` to the active scope's `LSPProvider.TokenType` (or direct `Mark.Token` from `ScanElement`) with defaults.
  - **Hover (`hover.go`)**: Delegate to the active scope's `LSPProvider.Hover(kind, src)` (and `OptionSpecs()` for header options inside `![name{...}]`) with generic fallbacks and `ReferenceResolver` lookup for `[ref]`.
  - **Completions (`completion.go`)**:
    - Inside `![...` (at start or after `,`): complete registered dialect names from `reg.Names()`.
    - Inside `![name{...}`: complete option names from `OptionSpecs()`, and after `opt=` complete `OptionSpec.Values`.
    - Inside `{...}` outside values: delegate to the active scope's `LSPProvider.CompleteAttributes(tag)`.
    - In markup content: delegate to the active scope's `LSPProvider.CompleteElements()`.
  - **Diagnostics (`diagnostics.go`)**: Combine parser syntax errors, unknown-dialect and `Configure` option errors, unknown-reference hints, `ElementPlugin.ScanElement` diagnostics, and optional `Validator.Validate` diagnostics.

---

## 7. CLI, Dev Server, and WASM

- **`go/markup/minml/cmd/minml.go`**:
  - Use `minml.NewCompiler(builtin.NewRegistry())`.
  - Support all registered dialects and `--opt plugin.key=value` overrides in `convert`.
  - Add `from <dialect> <file|-> [--output ...]` while keeping `from-xml` as a backward-compatible alias.
- **`go/markup/minml/cmd/server.go`**:
  - Use `Compiler.Compile` and the resolved `Plugin`'s `OutputMeta` (`FileExtension()`, `SupportsLiveReload()`) instead of hardcoding `IsXMLDocument` and `.html`/`.xml`.
- **`go/markup/minml/cmd/lsp/main.go`** and **`go/wasm/main.go`**:
  - Initialize with `builtin.NewRegistry()`.

---

## 8. Open Decisions

- [ ] **`dev/tree-sitter` parity**: Update `dev/tree-sitter/grammar.js` and `src/scanner.c` in the same effort or as a separate follow-up?
- [ ] **Trailing commas in `{...}`**: Allow `{a=1,}` or reject as a syntax error?
- [ ] **`ast.ProcInst` in HTML**: Omit, emit `<!--?...-->`, or emit `<?...?>` in `html.TreeWriter`?

---

## 9. Implementation Checklist

- [ ] Extend `go/markup/ast` with `ProcInst`, `Group`, and generalized `Doctype`.
- [ ] Decouple `go/markup/minml` from `html` and `xml`; add iterative flat-arena `Tree`/`Pair`/`Span` + `Form`/`FormHandler` + reusable `ParseKeyValues`/`ParseMarkup`/`RawText` helpers, fixed `[ ]`/`{ }` space-sucking, `SyntaxConfig`, generalized `![base{opts}, ext{opts}]` headers, `,` separators, `?[...]`, `Plugin`/`Configurable`/`ElementPlugin`/`Registry`/`Compiler`, and protocol-independent LSP types + `SchemaLSP`.
- [ ] Implement `html.Plugin()` (including `TreeParser` and moved HTML5 LSP metadata).
- [ ] Implement `xml.Plugin()` (including `Configurable` XML declaration options and `ProcInst` output).
- [ ] Create `go/markup/svg` and implement `svg.Plugin()` (whole-file + `ElementPlugin` for `![html, svg]`) with SVG LSP metadata.
- [ ] Implement `markdown.Plugin()` (including `Configurable` GFM/tagfilter options) with Markdown LSP metadata and shared HTML fragment parser.
- [ ] Create `go/markup/minml/builtin` registry package.
- [ ] Refactor `go/markup/minml/lsp` to be fully registry-, option-, and element-scope-driven.
- [ ] Update `go/markup/minml/cmd` (including `--opt` and `from <dialect>`), `go/markup/minml/cmd/lsp`, and `go/wasm`.
- [ ] Add unit, custom-plugin (including embedded element plugin + options), LSP, CLI, and round-trip tests; run full `go test ./go/...` and `make build build-lsp`.
