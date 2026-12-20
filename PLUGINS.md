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

### 3.1 Lazy Iterative Scanner, On-Demand Pair Arena, and Parse Sinks

The core parses source bytes with a single iterative `Scanner` (`O(depth)` stack, no recursion overflow) and populates a flat `Pair` arena **lazily on demand**:

- **Streaming default (`ParseMarkup`):** Descends directly into a matcher block (`(`, `[`, or `{`) in one pass without pre-scanning to its closing delimiter. In incremental LSP reparses, it checks a `stop(offset, parent)` callback before every sibling `Sync` point and stops immediately on resync, keeping edits $O(\text{edited region})$ even inside a whole-file wrapper like `html[body[...]]`.
- **On-demand balancing (`ScanPair`):** Iteratively balances a single matcher pair into the flat `Pairs` arena (caching by start offset so no byte is scanned twice) only when needed: raw blocks (`+[...]`, `-[...]`, `?[...]`), key-value blocks (`{...}`), raw `ElementPlugin`s (`math[...]`), or multi-pair lookahead in a `FormHandler`. Raw blocks slice in $O(1)$ zero-copy.
- **Mode-gated shared sinks (`ParseContext`):** `ParseForm`, `ParseMarkup`, `ParseKeyValues`, and `ParseConstruct` append into shared slices on `ParseContext` instead of returning fresh slices per call. Compile mode sets `WantAST=true, WantMarks=false` (zero LSP mark/block allocations); LSP mode sets `WantAST=false, WantMarks=true` (zero `ast.Node` or text-string allocations on keystrokes). Reusable scratch buffers avoid per-form allocations.

```go
// Span is a half-open byte range [Start, End) in the original source.
type Span struct {
	Start, End int
}

// AttrSpan records exact byte ranges for one parsed attribute without allocating strings.
type AttrSpan struct {
	Name  Span
	Value Span // full value range (including brackets if quoted), or zero Span for flag attrs
	EqPos int  // byte offset of '=', or -1 for flag attrs
}

// Pair is one balanced (...), [...], or {...} block in the lazy flat arena.
type Pair struct {
	Open   byte // '(', '[', or '{'
	Span   Span // outer range including opener and closer
	Inner  Span // inner range excluding opener and closer
	Parent int  // index in Scanner.Pairs, or -1 at root of a ScanPair call
	First  int  // first child Pair index, or -1
	Next   int  // next sibling Pair index, or -1
}

// Scanner walks Src iteratively and populates Pairs lazily on demand.
// Its backing buffers (Pairs, stack, scratch) can be reset and reused across parses.
type Scanner struct {
	Src   []byte
	Pairs []Pair // lazily populated by ScanPair; not pre-built for the whole file
}

func (s *Scanner) Slice(sp Span) []byte              // zero-copy s.Src[sp.Start:sp.End]
func (s *Scanner) Outer(id int) []byte               // zero-copy slice of Pair.Span
func (s *Scanner) Inner(id int) []byte               // zero-copy slice of Pair.Inner
func (s *Scanner) ScanPair(openPos int) (int, bool)  // iteratively balance pair at openPos (cached)

// Form is a starter followed by directly adjacent matcher pairs, e.g. tag[a]{b}[c](d).
// It stores only spans and resolves adjacent pairs lazily using Scanner's scratch buffer,
// avoiding string copies and slice allocations (especially when consumed == 0).
type Form struct {
	StarterSpan Span
	FirstOpen   int // byte offset of the first adjacent opener ('(', '[', or '{')
	// unexported lazy cache backed by Scanner scratch storage
}

func (f *Form) OpenByte(s *Scanner, i int) byte      // opener of i-th adjacent pair, or 0 if none
func (f *Form) PairID(s *Scanner, i int) (int, bool) // lazily scans pairs 0..i and returns pair i's ID

// Construct is the syntax-neutral outer shell parsed by the main plugin before
// descending into its body (e.g. name{attrs}[body] in HTML or name[attrs]{body} in LaTeX).
// Passing Construct to embedded plugins decouples them from the host's bracket conventions.
type Construct struct {
	NameSpan  Span            // byte range of construct name (zero-copy via s.Slice)
	Attrs     []ast.Attribute // populated only when ctx.WantAST() is true
	AttrSpans []AttrSpan      // backed by reusable scratch slice; valid during ParseConstruct
	BodyOpen  int             // byte offset of body opener ('(', '[', or '{')
}

func (c *Construct) BodyPairID(s *Scanner) (int, bool) // lazily scans the body pair when raw slicing is needed

// ParseContext carries active plugin state, mode flags, and shared append sinks.
type ParseContext struct { ... }

func (ctx *ParseContext) Target() string                                  // canonical name of the main plugin
func (ctx *ParseContext) ExtensionFor(name []byte) (ElementPlugin, bool)  // zero-alloc map lookup via string(name)
func (ctx *ParseContext) WantAST() bool                                   // true in Compiler; false in LSP
func (ctx *ParseContext) WantMarks() bool                                 // true in LSP; false in Compiler
func (ctx *ParseContext) WantDiags() bool                                 // true to collect all diags; false to fail fast

// Shared sink methods (no-ops when the corresponding Want* flag is false):
func (ctx *ParseContext) BeginNodes() int              // push node frame on shared AST buffer
func (ctx *ParseContext) EndNodes(mark int) []ast.Node // pop/clone children from frame (nil if empty or !WantAST)
func (ctx *ParseContext) EmitNode(n ast.Node)
func (ctx *ParseContext) EmitMark(start, end int, tok TokenType)
func (ctx *ParseContext) EmitDiag(start, end int, sev DiagnosticSeverity, msg string)

// Core reusable helpers a plugin can apply to ANY matcher pair ((), [], or {}):
// All helpers append marks, attribute blocks, and diagnostics directly into ctx.
func ParseKeyValues(s *Scanner, pairID int, cfg SyntaxConfig, ctx *ParseContext) ([]ast.Attribute, []AttrSpan)
func ParseMarkup(s *Scanner, openPos int, ctx *ParseContext)
func RawText(s *Scanner, pairID int) []byte
```

**Streaming `io.Reader` note:** The existing $O(\text{depth})$ streaming `minml.Parser` remains supported (updated with `,` attribute separators, `?[...]`, and generalized `![...]` headers) for streaming consumers that do not build an AST. AST-based compilation (`Plugin.Compile(ns []ast.Node, w io.Writer)`) already holds $O(n)$ memory in `[]ast.Node`; `Compiler` reads `io.Reader` into a pooled buffer and reuses `Scanner` arenas so it adds no extra upfront whole-file `[]Pair` allocation. Dialects that can render without a full-tree AST may additionally implement optional `StreamCompiler`.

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
// Emit AST nodes, marks, and diagnostics through ctx; return consumed = number of adjacent
// pairs claimed by this construct (0 = leave starter and pairs as literal text).
type FormHandler interface {
	ParseForm(s *Scanner, form *Form, ctx *ParseContext) (consumed int)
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

// ElementValidator runs in-walk semantic validation during scanning, where exact source
// spans are already available without adding Span fields to ast.Node or building an AST in LSP.
// Emit diagnostics via ctx.EmitDiag.
type ElementValidator interface {
	ValidateElement(s *Scanner, tag Span, attrs []AttrSpan, ctx *ParseContext)
}

// DocumentValidator runs optional whole-document semantic checks (e.g. duplicate IDs)
// after a full scan finishes. Emit diagnostics via ctx.EmitDiag.
type DocumentValidator interface {
	EndDocument(s *Scanner, ctx *ParseContext)
}

// StreamCompiler is an optional fast path for plugins that can compile directly from
// an io.Reader in O(depth) memory when no full-tree AST or embedded plugin requires buffering.
type StreamCompiler interface {
	CompileStream(r io.Reader, w io.Writer) error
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
// ![base, ext] (e.g. ![html, math] or ![html, svg]), mapped by construct name.
// The main plugin parses the outer shell into a syntax-neutral Construct and
// intercepts ctx.ExtensionFor(s.Slice(c.NameSpan)) before descending into c.BodyOpen.
type ElementPlugin interface {
	// Tags returns the default construct names owned by this plugin when embedded
	// (e.g. ["math"], ["svg"]). A header option such as ![html, math{tag=m}] can
	// override the bound name; conflicting bindings in one header are errors.
	Tags() []string

	// ParseConstruct interprets the body of a matched Construct—either streaming via
	// minml.ParseMarkup(s, c.BodyOpen, ctx) for MinML-structured dialects like SVG, or
	// slicing raw bytes via c.BodyPairID(s) + minml.RawText for raw notations like math.
	// Emit AST nodes (when ctx.WantAST()), marks (when ctx.WantMarks()), and diagnostics
	// through ctx. ctx.Target() identifies the host dialect so output can adapt if needed.
	ParseConstruct(s *Scanner, c *Construct, ctx *ParseContext)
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

type TokenType uint8

const (
	TokenTag TokenType = iota // LSP "type"
	TokenAttrName             // LSP "property"
	TokenReference            // LSP "enumMember"
	TokenString               // LSP "string"
	TokenComment              // LSP "comment"
	TokenKeyword              // LSP "keyword"
	TokenMacro                // LSP "macro"
)

func (t TokenType) LSPName() string // maps enum index to standard LSP semantic token name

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

A declarative helper (`SchemaLSP`) in `minml` implements `LSPProvider` from `map[string]ElementSpec`, `GlobalAttrs`, construct descriptions (`CommentDoc`, `RawDoc`, `DoctypeDoc`, `ProcInstDoc`), and `QuoteTags` (`"`, `'`) to eliminate boilerplate in dialect plugins. `SchemaLSP` pre-builds its `[]CompletionItem` slices at initialization so `CompleteElements` and `CompleteAttributes` are $O(1)$ zero-allocation lookups, and `Mark` stays compact (24 bytes with `uint8` `TokenType`) for direct `uint32` indexing in `semantic_tokens.go`. `TokenType` and `Hover` receive zero-copy slices of `Document.Text`.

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

**Header-first resolution, construct dispatch, and option precedence:** `Compiler.Parse` and `Compiler.Compile` peek the leading bytes to parse `![base{opts}, ext{opts}, ...]`, resolve and `Configure` the base plugin and any embedded `ElementPlugin`s (precedence: plugin defaults < Go/registry defaults < document header `![...]` < explicit `WithOptions` / CLI `--opt`), build the tag-to-extension map (honoring optional `tag=<alias>` overrides and rejecting tag collisions), run `Scanner` with `WantAST=true, WantMarks=false` (reusing pooled read/arena buffers, or taking the `StreamCompiler` fast path when supported and no extensions are active), dispatch forms through the base plugin's `FormHandler` (intercepting `ctx.ExtensionFor(s.Slice(c.NameSpan))` before descending into `c.BodyOpen`), run in-walk `ElementValidator`/`DocumentValidator` checks when implemented, run base transformers, and invoke `base.Compile(ns, w)`.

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
   - Implement `ElementPlugin` (`Tags: ["svg"]`, `ParseConstruct` delegating to `minml.ParseMarkup(s, c.BodyOpen, ctx)`) so `![html, svg]` enables SVG completions, hover, and validation inside `svg[...]` within HTML documents without pre-scanning the SVG body or allocating AST nodes during LSP edits.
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
  - **Parsing & Incremental Reparse (`syntax.go`, `reparse.go`)**: Run `Scanner` with `WantAST=false, WantMarks=true, WantDiags=true` (zero `ast.Node` or text-string allocations) and a pre-sized `Marks` sink. During incremental reparse, `ParseMarkup` streams from the last `Sync` point before the edit and checks `stop(offset, parent)` before every sibling `Sync` point without pre-scanning to the enclosing block's closer or EOF—preserving $O(\text{edited region})$ cost even for edits inside a whole-file `html[body[...]]`. Delegate constructs through the active plugin's `FormHandler` (or default `tag{...}[...]`) and `SyntaxConfig`, record `KindProcInst` (and `KindGroup`), intercept `ctx.ExtensionFor(s.Slice(c.NameSpan))` to record scoped plugin ranges `[bodyInnerStart, bodyInnerEnd) -> ext` and stream marks/diagnostics from `ElementPlugin.ParseConstruct` directly into `ctx`, run in-walk `ElementValidator` checks with exact spans, emit error diagnostics for unregistered dialects, tag collisions, or invalid options returned by `Configure`, and check unknown references via the active scope's `ReferenceResolver`. Edits touching `![...]` restart at offset 0 and re-resolve active plugins and options automatically.
  - **Semantic Tokens (`semantic_tokens.go`)**: Add `"macro"` to `tokenTypes`; map `TokenType` (`uint8`) directly to LSP token indices and delegate `tokenType(kind, src)` to the active scope's `LSPProvider.TokenType` (or direct `Mark.Token` from `ParseConstruct`) with defaults.
  - **Hover (`hover.go`)**: Delegate to the active scope's `LSPProvider.Hover(kind, src)` (and `OptionSpecs()` for header options inside `![name{...}]`) with generic fallbacks and `ReferenceResolver` lookup for `[ref]`.
  - **Completions (`completion.go`)**:
    - Inside `![...` (at start or after `,`): complete registered dialect names from `reg.Names()`.
    - Inside `![name{...}`: complete option names from `OptionSpecs()`, and after `opt=` complete `OptionSpec.Values`.
    - Inside `{...}` outside values: delegate to the active scope's `LSPProvider.CompleteAttributes(tag)`.
    - In markup content: delegate to the active scope's `LSPProvider.CompleteElements()`.
  - **Diagnostics (`diagnostics.go`)**: Combine parser syntax errors, unknown-dialect, tag-collision, and `Configure` option errors, unknown-reference hints, `ElementPlugin.ParseConstruct` diagnostics, in-walk `ElementValidator` diagnostics, and optional `DocumentValidator.EndDocument` diagnostics.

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
- [ ] Decouple `go/markup/minml` from `html` and `xml`; add lazy iterative `Scanner` + on-demand `Pair` arena + `Span`/`AttrSpan` + span-based lazy `Form`/`Construct` + mode-gated sink `ParseContext` (`WantAST`/`WantMarks`/`WantDiags`, `BeginNodes`/`EndNodes`, `Emit*`) + `FormHandler` + reusable `ParseKeyValues`/`ParseMarkup`/`RawText` helpers, fixed `[ ]`/`{ }` space-sucking, `SyntaxConfig`, generalized `![base{opts}, ext{opts}]` headers with tag mapping/collision checks, `,` separators, `?[...]`, `Plugin`/`Configurable`/`ElementPlugin`/`ElementValidator`/`DocumentValidator`/`StreamCompiler`/`Registry`/`Compiler`, and compact `uint8` `TokenType` protocol-independent LSP types + pre-built `SchemaLSP`.
- [ ] Implement `html.Plugin()` (including `TreeParser` and moved HTML5 LSP metadata).
- [ ] Implement `xml.Plugin()` (including `Configurable` XML declaration options and `ProcInst` output).
- [ ] Create `go/markup/svg` and implement `svg.Plugin()` (whole-file + `ElementPlugin` for `![html, svg]`) with SVG LSP metadata.
- [ ] Implement `markdown.Plugin()` (including `Configurable` GFM/tagfilter options) with Markdown LSP metadata and shared HTML fragment parser.
- [ ] Create `go/markup/minml/builtin` registry package.
- [ ] Refactor `go/markup/minml/lsp` to be fully registry-, option-, and element-scope-driven.
- [ ] Update `go/markup/minml/cmd` (including `--opt` and `from <dialect>`), `go/markup/minml/cmd/lsp`, and `go/wasm`.
- [ ] Add unit, custom-plugin (including embedded element plugin + options), LSP, CLI, and round-trip tests; run full `go test ./go/...` and `make build build-lsp`.
