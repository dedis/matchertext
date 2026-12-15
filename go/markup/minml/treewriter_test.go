package minml

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/dedis/matchertext/go/markup/ast"
)

type encTest struct {
	ast []ast.Node
	out string
}

func et(out string, ns ...ast.Node) encTest {
	return encTest{ast: ns, out: out}
}

var encTests = []encTest{

	// Document types
	et("![html]", ast.NewDoctype("html")),
	et("![xml]p[]", ast.NewDoctype("xml"), aElem("p")),

	// Simple text
	et(""),
	et("abc", aText("abc")),
	et("abcxyz", aText("abc"), aText("xyz")),
	et("x'\"\r\n\ty", aText("x'\"\r\n\ty")),

	// Simple non-problematic matchertext pairs
	et("()", aText("()")),
	et("[]", aText("[]")),
	et("{}", aText("{}")),
	et("(a)", aText("(a)")),
	et("(x y)", aText("(x y)")),
	et("[x y]", aText("[x y]")),
	et("{a}", aText("{a}")),
	et("{x y}", aText("{x y}")),

	// Raw text
	et("+[abc]", aRawText("abc")),
	et("+[[foo]]", aRawText("[foo]")),
	et("+[mark[up]]", aRawText("mark[up]")),
	et("+[+[nested]]", aRawText("+[nested]")),
	et("+[+[double +[nested]]]", aRawText("+[double +[nested]]")),

	// References
	et("[hello]", aRef("hello")),
	et("[#123]", aRef("#123")),
	et("[#xabcd]", aRef("#xabcd")),

	// Elements
	et("p[]", aElem("p")),
	et("br[]", aElem("br")),
	et("em[emphasis]", aElem("em", aText("emphasis"))),
	et("i[b[nested]]", aElem("i", aElem("b", aText("nested")))),
	et("a{href=[foo]}[link]", aElem("a", aAttr("href", aText("foo")),
		aText("link"))),
	et("img{src=[foo] alt=[bar]}[]", aElem("img",
		aAttr("src", aText("foo")),
		aAttr("alt", aText("bar")))),
	et("x{y=[&<>\"']}[]", aElem("x",
		aAttr("y", aText("&<>\"'")))),

	// False references and elements
	et("[x <]", aText("[x]")),
	et("[x <][y <]", aText("[x][y]")),
	et("a <[]", aText("a[]")),
	et("a <[x y]", aText("a[x y]")),
	et("a <[b <]c", aText("a[b]c")),
	et("a <[b <]c <[d <]", aText("a[b]c[d]")),
	et("a <{}", aText("a{}")),
	et("a <{x y}", aText("a{x y}")),
	et("a <{b}c", aText("a{b}c")),
	et("a <{b}c <{d}", aText("a{b}c{d}")),
	et("a <[lt]", aText("a"), aRef("lt")),
	et("x{y=[a[lt]]}[]", aElem("x", aAttr("y", aText("a"), aRef("lt")))),

	// Unmatched matchers and symbolic matcher escapes
	et(`[(<)]`, aRef(`(<)`)),
	et(`[(<)]`, aText("(")),
	et(`f <[(<)]x`, aText("f(x")),
	et(`a <[[>]]b <[{<}]`, aText("a]b{")),
	et(`[(<)][[>]][(>)]`, aText("(]"), aText(")")),
	et(`p[[(<)]]`, aElem("p", aText("("))),
	et(`x{y=[[(>)]]}[]`, aElem("x", aAttr("y", aText(")")))),
	et(`\o()`, aText(`\o()`)),
	et(`\o()`, aText(`\o`), aText("()")),
	et(`a\c <[x <]`, aText(`a\c[x]`)),
	et(`x{y=[a\c{}]}[]`, aElem("x", aAttr("y", aText(`a\c{}`)))),
	et(`\o <[(<)]`, aText(`\o(`)),
	et(`\o <[lt]`, aText(`\o`), aRef("lt")),
	et(`[([lt])]`, aText(`[(<)]`)),
	et(`[[[gt]]]`, aText(`[[>]]`)),

	// Space-sucker escaping ('> ' after sensitive matcher, ' <' before one, '[>]')
	et(`p[[gt] foo]`, aElem("p", aText("> foo"))),
	et(`p[foo [lt]]`, aElem("p", aText("foo <"))),
	et(`p{a=[[gt] foo] b=[foo [lt]]}[]`, aElem("p", aAttr("a", aText("> foo")), aAttr("b", aText("foo <")))),
	et(`[[gt]]`, aText("[>]")),
	et(`[< <]`, aText("[<]")),

	// Comments (empty and unmatched matchers)
	et(`-[]`, aComment("")),
	et(`-[ok (1)]`, aComment("ok (1)")),
	et(`-[Build 43363[(>)]]`, aComment("Build 43363)")),
	et(`-[open [(<)] and [[<]]]`, aComment("open ( and [")),
}

func TestTreeWriter(t *testing.T) {
	for i, et := range encTests {
		sb := &strings.Builder{}
		e := NewTreeWriter(sb)
		if err := e.WriteAST(et.ast); err != nil {
			t.Error(err.Error())
		}
		s := sb.String()
		if s != et.out {
			t.Errorf("%v: expected %v output %v", i, et.out, s)
		}
	}
}

// Text, elements, attributes, and comments written by TreeWriter parse back identically.
func TestTreeWriterRoundTrip(t *testing.T) {
	alphabet := []string{"a", " ", "\t", "\n", "<", ">", "\\", "o", "c", "(", ")", "[", "]", "{", "}"}
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 30000; n++ {
		var b strings.Builder
		for k := rng.Intn(14); k > 0; k-- {
			b.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		in := b.String()

		// 1. Top-level text
		checkRoundTripText(t, []ast.Node{aText(in)}, in)
		// 2. Inside element content (exercises [> ... <] boundaries)
		checkRoundTripElemText(t, in)
		// 3. Inside attribute value (exercises a=[> ... <] boundaries)
		checkRoundTripAttrText(t, in)
		// 4. Inside comment (exercises unmatched matchers in -[...] when no literal symbolic matcher escape)
		if !containsSymbolicMatcherEscape(in) {
			checkRoundTripComment(t, in)
		}
	}
}

func checkRoundTripText(t *testing.T, nodes []ast.Node, want string) {
	t.Helper()
	sb := &strings.Builder{}
	if err := NewTreeWriter(sb).WriteAST(nodes); err != nil {
		t.Fatalf("%q: %v", want, err)
	}
	ns, err := NewTreeParser(strings.NewReader(sb.String())).WithTransformer(EntityTransformer).ParseAST()
	if err != nil {
		t.Fatalf("%q written as %q: %v", want, sb.String(), err)
	}
	var out strings.Builder
	for _, n := range ns {
		out.WriteString(n.(ast.Text).Text())
	}
	if out.String() != want {
		t.Fatalf("text %q written as %q reads back as %q", want, sb.String(), out.String())
	}
}

func checkRoundTripElemText(t *testing.T, want string) {
	t.Helper()
	sb := &strings.Builder{}
	if err := NewTreeWriter(sb).WriteAST([]ast.Node{aElem("p", aText(want))}); err != nil {
		t.Fatalf("elem %q: %v", want, err)
	}
	ns, err := NewTreeParser(strings.NewReader(sb.String())).WithTransformer(EntityTransformer).ParseAST()
	if err != nil {
		t.Fatalf("elem %q written as %q: %v", want, sb.String(), err)
	}
	if len(ns) != 1 {
		t.Fatalf("elem %q written as %q parsed %d nodes", want, sb.String(), len(ns))
	}
	_, _, content := ns[0].(ast.Element).Element()
	var out strings.Builder
	for _, n := range content {
		out.WriteString(n.(ast.Text).Text())
	}
	if out.String() != want {
		t.Fatalf("elem %q written as %q reads back as %q", want, sb.String(), out.String())
	}
}

func checkRoundTripAttrText(t *testing.T, want string) {
	t.Helper()
	sb := &strings.Builder{}
	if err := NewTreeWriter(sb).WriteAST([]ast.Node{aElem("p", aAttr("a", aText(want)))}); err != nil {
		t.Fatalf("attr %q: %v", want, err)
	}
	ns, err := NewTreeParser(strings.NewReader(sb.String())).WithTransformer(EntityTransformer).ParseAST()
	if err != nil {
		t.Fatalf("attr %q written as %q: %v", want, sb.String(), err)
	}
	_, attrs, _ := ns[0].(ast.Element).Element()
	_, val := attrs[0].Attribute()
	var out strings.Builder
	for _, n := range val {
		out.WriteString(n.(ast.Text).Text())
	}
	if out.String() != want {
		t.Fatalf("attr %q written as %q reads back as %q", want, sb.String(), out.String())
	}
}

func containsSymbolicMatcherEscape(s string) bool {
	for i := 0; i+5 <= len(s); i++ {
		if s[i] == '[' && isSymbolicMatcherEscape(s[i:i+5]) {
			return true
		}
	}
	return false
}

func checkRoundTripComment(t *testing.T, want string) {
	t.Helper()
	sb := &strings.Builder{}
	if err := NewTreeWriter(sb).WriteAST([]ast.Node{aComment(want)}); err != nil {
		t.Fatalf("comment %q: %v", want, err)
	}
	ns, err := NewTreeParser(strings.NewReader(sb.String())).WithTransformer(EntityTransformer).ParseAST()
	if err != nil {
		t.Fatalf("comment %q written as %q: %v", want, sb.String(), err)
	}
	if len(ns) != 1 || ns[0].(ast.Comment).Comment() != want {
		t.Fatalf("comment %q written as %q reads back as %v", want, sb.String(), ns)
	}
}

func TestInvalidDoctype(t *testing.T) {
	for _, ns := range [][]ast.Node{
		{ast.NewDoctype("svg")},
		{aText("x"), ast.NewDoctype("html")},
		{aElem("p", ast.NewDoctype("html"))},
	} {
		sb := &strings.Builder{}
		if err := NewTreeWriter(sb).WriteAST(ns); err == nil {
			t.Errorf("%v: expected error, got output %q", ns, sb.String())
		}
	}
}
