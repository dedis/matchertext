// Package markdown converts between CommonMark 0.31.2 + GFM Markdown
// and the matchertext markup AST.
package markdown

import (
	"bytes"
	"io"
	"strings"

	"github.com/dedis/matchertext/go/markup/ast"
	"github.com/yuin/goldmark"
	gmast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// TreeParser parses CommonMark 0.31.2 + GFM Markdown into an HTML-shaped markup AST.
type TreeParser struct {
	r         io.Reader
	gfm       bool
	tagFilter bool
}

// NewTreeParser creates a TreeParser for CommonMark 0.31.2 with GFM extensions enabled.
func NewTreeParser(r io.Reader) *TreeParser {
	return &TreeParser{r: r, gfm: true}
}

// WithGFM enables or disables GitHub Flavored Markdown extensions
// (tables, strikethrough, autolinks, task lists).
func (p *TreeParser) WithGFM(enabled bool) *TreeParser {
	p.gfm = enabled
	return p
}

// WithTagFilter enables or disables GFM 0.29 §6.11 Disallowed Raw HTML tag
// filtering (escaping <title>, <textarea>, <style>, <xmp>, <iframe>, <noembed>,
// <noframes>, <script>, and <plaintext> in raw HTML).
func (p *TreeParser) WithTagFilter(enabled bool) *TreeParser {
	p.tagFilter = enabled
	return p
}

// ParseHTML renders the Markdown input to an HTML5 fragment using goldmark.
func (p *TreeParser) ParseHTML() ([]byte, error) {
	src, err := io.ReadAll(p.r)
	if err != nil {
		return nil, err
	}
	opts := []goldmark.Option{
		goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
	}
	if p.gfm {
		opts = append(opts, goldmark.WithExtensions(extension.GFM))
	}
	if p.tagFilter {
		opts = append(opts, goldmark.WithRendererOptions(
			renderer.WithNodeRenderers(util.Prioritized(&gfmTagFilterRenderer{}, 500)),
		))
	}
	md := goldmark.New(opts...)
	var buf bytes.Buffer
	if err := md.Convert(src, &buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// gfmTagFilterRenderer implements GFM 0.29 §6.11 Disallowed Raw HTML tag filtering
// for raw HTML blocks and inline raw HTML.
type gfmTagFilterRenderer struct{}

func (r *gfmTagFilterRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(gmast.KindHTMLBlock, r.renderHTMLBlock)
	reg.Register(gmast.KindRawHTML, r.renderRawHTML)
}

func (r *gfmTagFilterRenderer) renderHTMLBlock(w util.BufWriter, source []byte, node gmast.Node, entering bool) (gmast.WalkStatus, error) {
	n := node.(*gmast.HTMLBlock)
	if entering {
		for i := range n.Lines().Len() {
			line := n.Lines().At(i)
			writeFilteredRawHTML(w, line.Value(source))
		}
	} else if n.HasClosure() {
		writeFilteredRawHTML(w, n.ClosureLine.Value(source))
	}
	return gmast.WalkContinue, nil
}

func (r *gfmTagFilterRenderer) renderRawHTML(w util.BufWriter, source []byte, node gmast.Node, entering bool) (gmast.WalkStatus, error) {
	if !entering {
		return gmast.WalkSkipChildren, nil
	}
	n := node.(*gmast.RawHTML)
	for i := range n.Segments.Len() {
		seg := n.Segments.At(i)
		writeFilteredRawHTML(w, seg.Value(source))
	}
	return gmast.WalkSkipChildren, nil
}

var disallowedRawHTMLTags = [...]string{
	"title", "textarea", "style", "xmp", "iframe",
	"noembed", "noframes", "script", "plaintext",
}

func writeFilteredRawHTML(w util.BufWriter, b []byte) {
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '<' && isDisallowedRawHTMLTagAt(b[i+1:]) {
			_, _ = w.Write(b[start:i])
			_, _ = w.WriteString("&lt;")
			start = i + 1
		}
	}
	_, _ = w.Write(b[start:])
}

func isDisallowedRawHTMLTagAt(rest []byte) bool {
	if len(rest) > 0 && rest[0] == '/' {
		rest = rest[1:]
	}
	for _, tag := range disallowedRawHTMLTags {
		if len(rest) < len(tag) {
			continue
		}
		if !asciiEqualFold(rest[:len(tag)], tag) {
			continue
		}
		if len(rest) == len(tag) {
			return true
		}
		c := rest[len(tag)]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '>' || (c == '/' && len(rest) > len(tag)+1 && rest[len(tag)+1] == '>') {
			return true
		}
	}
	return false
}

func asciiEqualFold(b []byte, lower string) bool {
	if len(b) != len(lower) {
		return false
	}
	for i := range len(b) {
		c := b[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

// ParseAST parses the Markdown input into a slice of markup AST nodes.
func (p *TreeParser) ParseAST() ([]ast.Node, error) {
	htmlBytes, err := p.ParseHTML()
	if err != nil {
		return nil, err
	}
	return ParseHTMLFragment(bytes.NewReader(htmlBytes))
}

// ParseHTMLFragment parses an HTML5 fragment (in a <body> context) into markup AST nodes.
func ParseHTMLFragment(r io.Reader) ([]ast.Node, error) {
	ctx := &xhtml.Node{
		Type:     xhtml.ElementNode,
		DataAtom: atom.Body,
		Data:     "body",
	}
	nodes, err := xhtml.ParseFragment(r, ctx)
	if err != nil {
		return nil, err
	}
	return htmlNodesToAST(nodes), nil
}

func htmlNodesToAST(ns []*xhtml.Node) []ast.Node {
	var out []ast.Node
	for _, n := range ns {
		switch n.Type {
		case xhtml.TextNode:
			if n.Data != "" {
				out = append(out, ast.NewText(n.Data))
			}
		case xhtml.CommentNode:
			out = append(out, ast.NewComment(n.Data))
		case xhtml.ElementNode:
			var children []ast.Node
			for _, a := range n.Attr {
				name := a.Key
				if a.Namespace != "" {
					name = a.Namespace + ":" + a.Key
				}
				children = append(children, ast.NewAttribute(name, ast.NewText(a.Val)))
			}
			var kids []*xhtml.Node
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				kids = append(kids, c)
			}
			children = append(children, htmlNodesToAST(kids)...)
			out = append(out, ast.NewElement(n.Data, children...))
		}
	}
	return out
}

// ParseHTMLString is a convenience wrapper around ParseHTMLFragment for strings.
func ParseHTMLString(s string) ([]ast.Node, error) {
	return ParseHTMLFragment(strings.NewReader(s))
}
