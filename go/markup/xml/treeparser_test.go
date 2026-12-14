package xml

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/dedis/matchertext/go/markup/ast"
)

type parseTest struct {
	xml string
	ast []ast.Node
}

func pt(xmlStr string, ns ...ast.Node) parseTest {
	return parseTest{xml: xmlStr, ast: ns}
}

var parseTests = []parseTest{

	// Empty input
	pt(""),
	pt("   ", aText("   ")),
	pt("<?xml version=\"1.0\"?>"),

	// Plain text
	pt("hello", aText("hello")),

	// Comments
	pt("<!-- hi -->", aComment(" hi ")),
	pt("<!-- a --><!-- b -->", aComment(" a "), aComment(" b ")),

	// Simple elements
	pt("<p/>", aElem("p")),
	pt("<br/>", aElem("br")),
	pt("<em>emphasis</em>", aElem("em", aText("emphasis"))),
	pt("<i><b>nested</b></i>", aElem("i", aElem("b", aText("nested")))),

	// Self-closing with whitespace-only text around it
	pt(" <p/> ", aText(" "), aElem("p"), aText(" ")),

	// Elements with attributes
	pt(`<a href="foo">link</a>`,
		aElem("a", aAttr("href", aText("foo")), aText("link"))),
	pt(`<img src="foo" alt="bar"/>`,
		aElem("img", aAttr("src", aText("foo")), aAttr("alt", aText("bar")))),

	// Namespace prefix on element and attribute
	pt(`<tei:p xml:lang="en">text</tei:p>`,
		aElem("tei:p", aAttr("xml:lang", aText("en")), aText("text"))),

	// xmlns declarations are preserved
	pt(`<TEI xmlns="http://www.tei-c.org/ns/1.0"><body/></TEI>`,
		aElem("TEI", aAttr("xmlns", aText("http://www.tei-c.org/ns/1.0")), aElem("body"))),
	pt(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="#a"/></svg>`,
		aElem("svg",
			aAttr("xmlns", aText("http://www.w3.org/2000/svg")),
			aAttr("xmlns:xlink", aText("http://www.w3.org/1999/xlink")),
			aElem("use", aAttr("xlink:href", aText("#a"))),
		)),

	// Internal DTD general entities are expanded (recursively), while commented and external ones are ignored
	pt(`<!DOCTYPE r [<!ENTITY a "hi &b;"><!ENTITY b "there"><!-- <!ENTITY a "bad"> --><!ENTITY ext SYSTEM "x.xml">]><r x="&a;">&a;</r>`,
		aElem("r", aAttr("x", aText("hi there")), aText("hi there"))),

	// Mixed content — representative TEI fragment
	pt(`<p>I met <persName ref="#JohnSmith">John</persName>.</p>`,
		aElem("p",
			aText("I met "),
			aElem("persName", aAttr("ref", aText("#JohnSmith")), aText("John")),
			aText("."),
		)),

	// Self-closing element with attributes (lb, gap)
	pt(`<lb n="4"/>`, aElem("lb", aAttr("n", aText("4")))),
	pt(`<gap reason="damage" extent="2" unit="chars"/>`,
		aElem("gap",
			aAttr("reason", aText("damage")),
			aAttr("extent", aText("2")),
			aAttr("unit", aText("chars")),
		)),

	// DOCTYPE and processing instructions are skipped
	pt("<!DOCTYPE foo []><p/>", aElem("p")),
	pt("<?xml version=\"1.0\"?><p/>", aElem("p")),
}

func TestTreeParser(t *testing.T) {
	for i, pt := range parseTests {
		d := NewTreeParser(strings.NewReader(pt.xml))
		got, err := d.ParseAST()
		if err != nil {
			t.Errorf("%v %q: unexpected error: %v", i, pt.xml, err)
			continue
		}
		want := pt.ast
		if want == nil {
			want = []ast.Node{}
		}
		if !ast.Equal(got, want) {
			t.Errorf("%v %q:\n  got  %v\n  want %v", i, pt.xml, got, want)
		}
	}
}

func TestTreeParserCharsets(t *testing.T) {
	// ISO-8859-1: <très>là</très>
	iso := append([]byte(`<?xml version="1.0" encoding="ISO-8859-1"?><tr`), 0xe8, 's', '>', 'l', 0xe0, '<', '/', 't', 'r', 0xe8, 's', '>')
	got, err := NewTreeParser(bytes.NewReader(iso)).ParseAST()
	if err != nil {
		t.Fatalf("ISO-8859-1 parse failed: %v", err)
	}
	want := []ast.Node{aElem("très", aText("là"))}
	if !ast.Equal(got, want) {
		t.Fatalf("ISO-8859-1 got %v, want %v", got, want)
	}

	// UTF-8 with BOM
	utf8BOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`<p>ok</p>`)...)
	got, err = NewTreeParser(bytes.NewReader(utf8BOM)).ParseAST()
	if err != nil || !ast.Equal(got, []ast.Node{aElem("p", aText("ok"))}) {
		t.Fatalf("UTF-8 BOM got (%v, %v)", got, err)
	}

	// UTF-16 LE and UTF-16 BE with BOM (including astral rune)
	xmlStr := `<?xml version="1.0" encoding="UTF-16"?><p>hé😀</p>`
	u16 := utf16.Encode([]rune(xmlStr))
	for _, tc := range []struct {
		name  string
		bom   []byte
		order binary.ByteOrder
	}{
		{"UTF-16LE", []byte{0xFF, 0xFE}, binary.LittleEndian},
		{"UTF-16BE", []byte{0xFE, 0xFF}, binary.BigEndian},
	} {
		var buf bytes.Buffer
		buf.Write(tc.bom)
		for _, c := range u16 {
			var b [2]byte
			tc.order.PutUint16(b[:], c)
			buf.Write(b[:])
		}
		got, err := NewTreeParser(&buf).ParseAST()
		if err != nil {
			t.Fatalf("%s parse failed: %v", tc.name, err)
		}
		want := []ast.Node{aElem("p", aText("hé😀"))}
		if !ast.Equal(got, want) {
			t.Fatalf("%s got %v, want %v", tc.name, got, want)
		}
	}
}

func TestTreeParserEntityExpansionBounded(t *testing.T) {
	// Cyclic / deeply nested internal entities must not hang or blow up memory.
	cyclic := `<!DOCTYPE r [<!ENTITY a "&b;"><!ENTITY b "&a;">]><r>&a;</r>`
	if _, err := NewTreeParser(strings.NewReader(cyclic)).ParseAST(); err != nil {
		t.Fatalf("cyclic entity caused error: %v", err)
	}
}
