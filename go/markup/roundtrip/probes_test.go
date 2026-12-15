package roundtrip_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dedis/matchertext/go/markup/ast"
	mhtml "github.com/dedis/matchertext/go/markup/html"
	"github.com/dedis/matchertext/go/markup/minml"
	mxml "github.com/dedis/matchertext/go/markup/xml"
	xhtml "golang.org/x/net/html"
)

func TestXMLSpecProbes(t *testing.T) {
	probes := []struct {
		name  string
		input string
	}{
		{"comment-trailing-dash", "<r><!-- foo- --></r>"},
		{"comment-double-dash-via-minml", "<r><!-- a - - b --></r>"},
		{"comment-unmatched-paren", "<r><!-- note (unclosed --></r>"},
		{"text-leading-gt-space", "<r>&gt; foo</r>"},
		{"text-trailing-space-lt", "<r>foo &lt;</r>"},
		{"attr-leading-gt-space", `<r a="&gt; foo"/>`},
		{"attr-trailing-space-lt", `<r a="foo &lt;"/>`},
		{"attr-cr-lf-tab", `<r a="a&#xD;b&#xA;c&#x9;d"/>`},
		{"text-literal-entity-brackets", "<r>[copy] [amp] [--] [#65] [lt]</r>"},
		{"attr-literal-entity-brackets", `<r a="[copy] [amp] [--] [#65]"/>`},
		{"text-literal-quotes-brackets", `<r>"[hello]" '[world]'</r>`},
		{"attr-literal-quotes-brackets", `<r a="&quot;[hello]&quot; '[world]'"/>`},
		{"text-literal-matcher-escape", `<r>[(&lt;)] [[&gt;]] [{&lt;}] \o() \c[]</r>`},
		{"text-literal-space-sucker-mid", `<r>a &lt;b&gt; c</r>`},
		{"text-literal-plus-minus-bang", `<r>+[raw] -[cmt] ![xml]</r>`},
		{"text-before-elem-space-lt", `<r>a &lt;<b/> &gt; c</r>`},
		{"cdata-with-close-seq", `<r><![CDATA[a]]]]><![CDATA[>b]]></r>`},
		{"non-ascii-tag-and-attr", `<données état="été">日本語</données>`},
		{"empty-comment", `<r><!----></r>`},
		{"xml-pi-stylesheet", `<?xml version="1.0"?><?xml-stylesheet type="text/xsl" href="a.xsl"?><r/>`},
		{"text-unmatched-in-raw-attr", `<r a="a)b [c"/>`},
		{"text-quote-before-bracket-elem", `<r>"<b/>"</r>`},
		{"text-single-bracket-lt-gt", `<r>[&lt;] [&gt;]</r>`},
	}

	for _, p := range probes {
		t.Run(p.name, func(t *testing.T) {
			origAST, err := mxml.NewTreeParser(strings.NewReader(p.input)).ParseAST()
			if err != nil {
				t.Fatalf("xml.ParseAST: %v", err)
			}

			var mb bytes.Buffer
			if err := minml.NewTreeWriter(&mb).WriteAST(append([]ast.Node{ast.NewDoctype("xml")}, origAST...)); err != nil {
				t.Fatalf("minml.WriteAST: %v", err)
			}

			rtAST, err := minml.NewTreeParser(bytes.NewReader(mb.Bytes())).
				WithTransformer(minml.EntityTransformer).
				WithTransformer(minml.QuoteTransformer).
				ParseAST()
			if err != nil {
				t.Fatalf("minml.ParseAST: %v (minml=%q)", err, mb.String())
			}

			var xb bytes.Buffer
			if err := mxml.NewTreeWriter(&xb).WriteAST(rtAST); err != nil {
				t.Fatalf("xml.WriteAST: %v", err)
			}

			if diffs := diffASTSlices(origAST, stripDoctype(rtAST), "", 5); len(diffs) > 0 {
				t.Errorf("AST diffs: %s\n  orig:  %q\n  minml: %q\n  rt:    %q",
					strings.Join(diffs, "; "), p.input, mb.String(), xb.String())
			}
			if ok, msg := checkStrictGoXML(xb.Bytes()); !ok {
				t.Errorf("round-tripped XML invalid: %s (%q)", msg, xb.String())
			}
			if lookupXmllint() != "" {
				if origOK, _ := runXmllint([]byte(p.input)); origOK {
					if ok, msg := runXmllint(xb.Bytes()); !ok {
						t.Errorf("xmllint failed on round-tripped XML: %s (%q)", msg, xb.String())
					}
				}
			}

			// Pass-2 idempotency
			ast2, err := mxml.NewTreeParser(bytes.NewReader(xb.Bytes())).ParseAST()
			if err != nil {
				t.Fatalf("pass2 xml.ParseAST: %v", err)
			}
			var mb2, xb2 bytes.Buffer
			if err := minml.NewTreeWriter(&mb2).WriteAST(append([]ast.Node{ast.NewDoctype("xml")}, ast2...)); err != nil {
				t.Fatalf("pass2 minml.WriteAST: %v", err)
			}
			ast3, err := minml.NewTreeParser(bytes.NewReader(mb2.Bytes())).
				WithTransformer(minml.EntityTransformer).
				WithTransformer(minml.QuoteTransformer).
				ParseAST()
			if err != nil {
				t.Fatalf("pass2 minml.ParseAST: %v", err)
			}
			if err := mxml.NewTreeWriter(&xb2).WriteAST(ast3); err != nil {
				t.Fatalf("pass2 xml.WriteAST: %v", err)
			}
			if !bytes.Equal(xb.Bytes(), xb2.Bytes()) {
				t.Errorf("not idempotent on pass 2: pass1=%q pass2=%q", xb.String(), xb2.String())
			}
		})
	}
}

func TestXML11RejectedByStdlib(t *testing.T) {
	// Go's encoding/xml only supports XML 1.0 and rejects version="1.1".
	cases := []struct {
		name  string
		input string
	}{
		{"xml11-c0-char-ref", "<?xml version=\"1.1\"?><r>&#x1;</r>"},
		{"xml11-nel", "<?xml version=\"1.1\"?><r>a\u0085b</r>"},
		{"xml11-ns-undeclare", "<?xml version=\"1.1\"?><a xmlns:p=\"http://x\"><b xmlns:p=\"\"/></a>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := mxml.NewTreeParser(strings.NewReader(tc.input)).ParseAST(); err == nil {
				t.Errorf("expected error for XML 1.1 input %q", tc.input)
			}
		})
	}
}

func TestMinMLCommentEdgeProbes(t *testing.T) {
	cases := []struct {
		minml       string
		wantXML     string
		wantHTMLCmt string
	}{
		{"-[a -- b]", "<?xml version=\"1.0\" encoding=\"UTF-8\"?><r><!--a - - b--></r>", "a -- b"},
		{"-[foo-]", "<?xml version=\"1.0\" encoding=\"UTF-8\"?><r><!--foo- --></r>", "foo-"},
		{"-[]", "<?xml version=\"1.0\" encoding=\"UTF-8\"?><r><!----></r>", ""},
		{"-[a [(<)] b]", "<?xml version=\"1.0\" encoding=\"UTF-8\"?><r><!--a ( b--></r>", "a ( b"},
	}
	for _, tc := range cases {
		t.Run(tc.minml, func(t *testing.T) {
			ns, err := minml.NewTreeParser(strings.NewReader("![xml]r[" + tc.minml + "]")).
				WithTransformer(minml.EntityTransformer).
				WithTransformer(minml.QuoteTransformer).
				ParseAST()
			if err != nil {
				t.Fatalf("minml.ParseAST: %v", err)
			}

			var xb bytes.Buffer
			if err := mxml.NewTreeWriter(&xb).WriteAST(ns); err != nil {
				t.Fatalf("xml.WriteAST: %v", err)
			}
			if xb.String() != tc.wantXML {
				t.Errorf("xml mismatch:\n  got:  %q\n  want: %q", xb.String(), tc.wantXML)
			}
			if ok, msg := checkStrictGoXML(xb.Bytes()); !ok {
				t.Errorf("xml invalid: %s", msg)
			}

			var hb bytes.Buffer
			if err := mhtml.NewTreeWriter(&hb).WriteAST(ns[1:]); err != nil {
				t.Fatalf("html.WriteAST: %v", err)
			}
			nodes, err := parseHTMLFragment(hb.String())
			if err != nil {
				t.Fatalf("parseHTMLFragment: %v", err)
			}
			if len(nodes) != 1 || nodes[0].FirstChild == nil || nodes[0].FirstChild.Type != xhtml.CommentNode {
				t.Fatalf("expected <r><!--...--></r>, got %q", hb.String())
			}
			if got := nodes[0].FirstChild.Data; got != tc.wantHTMLCmt {
				t.Errorf("html comment mismatch: got %q, want %q", got, tc.wantHTMLCmt)
			}
		})
	}
}

func TestSVGEmbeddedInHTML5(t *testing.T) {
	svgInHTML := `![html]html[body[svg{viewBox=[0 0 100 100]}[defs[linearGradient{id=[g1]}[stop{offset=[0%]}[]]] style[rect > path { fill: red; }] script[if (a < b && c > d) { alert("hi"); }] foreignObject[p[Hello]] path{d=[M0 0 L10 10]}[]]]]`
	ns, err := minml.NewTreeParser(strings.NewReader(svgInHTML)).
		WithTransformer(minml.EntityTransformer).
		WithTransformer(minml.QuoteTransformer).
		ParseAST()
	if err != nil {
		t.Fatalf("minml.ParseAST: %v", err)
	}
	var hb bytes.Buffer
	if err := mhtml.NewTreeWriter(&hb).WriteAST(ns); err != nil {
		t.Fatalf("html.WriteAST: %v", err)
	}
	doc, err := xhtml.Parse(strings.NewReader(hb.String()))
	if err != nil {
		t.Fatalf("x/net/html.Parse: %v", err)
	}
	if !hasSVGNode(doc) {
		t.Fatalf("expected <svg> element in svg namespace, got %q", hb.String())
	}

	// Verify expected SVG child elements and foreignObject HTML child are present.
	found := map[string]bool{}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			found[n.Namespace+":"+n.Data] = true
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	for _, want := range []string{"svg:svg", "svg:defs", "svg:linearGradient", "svg:stop", "svg:style", "svg:script", "svg:foreignObject", ":p", "svg:path"} {
		if !found[want] {
			t.Errorf("missing expected DOM element %q in HTML5 output %q", want, hb.String())
		}
	}
}
