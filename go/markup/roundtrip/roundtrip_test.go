package roundtrip_test

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/dedis/matchertext/go/markup/ast"
	mhtml "github.com/dedis/matchertext/go/markup/html"
	"github.com/dedis/matchertext/go/markup/minml"
	mxml "github.com/dedis/matchertext/go/markup/xml"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var corpusDir = flag.String("corpus", "testdata", "directory containing svg/, xml/, and md/ round-trip fixtures")

var (
	xmllintOnce sync.Once
	xmllintPath string
)

func lookupXmllint() string {
	xmllintOnce.Do(func() {
		xmllintPath, _ = exec.LookPath("xmllint")
	})
	return xmllintPath
}

func runXmllint(data []byte) (bool, string) {
	bin := lookupXmllint()
	if bin == "" {
		return true, ""
	}
	cmd := exec.Command(bin, "--noout", "-")
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil || s != "" {
		lines := strings.Split(s, "\n")
		if len(lines) > 3 {
			lines = lines[:3]
		}
		if s == "" && err != nil {
			return false, err.Error()
		}
		return false, strings.Join(lines, " | ")
	}
	return true, ""
}

func checkStrictGoXML(data []byte) (bool, string) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	for {
		_, err := dec.Token()
		if err == io.EOF {
			return true, ""
		}
		if err != nil {
			return false, err.Error()
		}
	}
}

func listFixtureFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read fixture dir %s: %v", dir, err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		t.Fatalf("no fixture files found in %s", dir)
	}
	return out
}

func TestSVGRoundTrip(t *testing.T) {
	files := listFixtureFiles(t, filepath.Join(*corpusDir, "svg"))
	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			verifyXMLRoundTrip(t, path, true)
		})
	}
}

func TestXMLRoundTrip(t *testing.T) {
	files := listFixtureFiles(t, filepath.Join(*corpusDir, "xml"))
	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			verifyXMLRoundTrip(t, path, false)
		})
	}
}

func verifyXMLRoundTrip(t *testing.T, path string, checkHTML5SVG bool) {
	t.Helper()
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	origStrictOK, _ := checkStrictGoXML(orig)
	origXmllintOK, _ := runXmllint(orig)

	// Step 1: XML -> AST
	origAST, err := mxml.NewTreeParser(bytes.NewReader(orig)).ParseAST()
	if err != nil {
		t.Fatalf("xml.ParseAST: %v", err)
	}

	// Step 2: AST -> MinML (with ![xml])
	minmlNodes := append([]ast.Node{ast.NewDoctype("xml")}, origAST...)
	var minmlBuf bytes.Buffer
	if err := minml.NewTreeWriter(&minmlBuf).WriteAST(minmlNodes); err != nil {
		t.Fatalf("minml.WriteAST: %v", err)
	}

	// Step 3A: MinML -> AST with EntityTransformer + QuoteTransformer (CLI path)
	rtAST, err := minml.NewTreeParser(bytes.NewReader(minmlBuf.Bytes())).
		WithTransformer(minml.EntityTransformer).
		WithTransformer(minml.QuoteTransformer).
		ParseAST()
	if err != nil {
		t.Fatalf("minml.ParseAST(xform): %v", err)
	}

	// Step 3B: MinML -> AST without transformers must also parse cleanly
	if _, err := minml.NewTreeParser(bytes.NewReader(minmlBuf.Bytes())).ParseAST(); err != nil {
		t.Errorf("minml.ParseAST(raw): %v", err)
	}

	// Step 4: AST -> XML
	var rtXMLBuf bytes.Buffer
	if err := mxml.NewTreeWriter(&rtXMLBuf).WriteAST(rtAST); err != nil {
		t.Fatalf("xml.WriteAST: %v", err)
	}

	// Validate round-tripped XML against Go strict XML and xmllint (when installed)
	if origStrictOK {
		if ok, msg := checkStrictGoXML(rtXMLBuf.Bytes()); !ok {
			t.Errorf("go strict XML regression: %s", msg)
		}
	}
	if lookupXmllint() != "" && origXmllintOK {
		if ok, msg := runXmllint(rtXMLBuf.Bytes()); !ok {
			t.Errorf("xmllint regression: %s", msg)
		}
	}

	// Semantic AST equality (strip leading Doctype added for MinML output)
	if diffs := diffASTSlices(origAST, stripDoctype(rtAST), "", 10); len(diffs) > 0 {
		t.Errorf("AST diffs (%d):\n%s", len(diffs), strings.Join(diffs, "\n"))
	}

	// Pass-2 byte-for-byte idempotency: XML2 -> MinML2 -> XML3
	ast2, err := mxml.NewTreeParser(bytes.NewReader(rtXMLBuf.Bytes())).ParseAST()
	if err != nil {
		t.Fatalf("pass2 xml.ParseAST: %v", err)
	}
	var m2 bytes.Buffer
	if err := minml.NewTreeWriter(&m2).WriteAST(append([]ast.Node{ast.NewDoctype("xml")}, ast2...)); err != nil {
		t.Fatalf("pass2 minml.WriteAST: %v", err)
	}
	ast3, err := minml.NewTreeParser(bytes.NewReader(m2.Bytes())).
		WithTransformer(minml.EntityTransformer).
		WithTransformer(minml.QuoteTransformer).
		ParseAST()
	if err != nil {
		t.Fatalf("pass2 minml.ParseAST: %v", err)
	}
	var x3 bytes.Buffer
	if err := mxml.NewTreeWriter(&x3).WriteAST(ast3); err != nil {
		t.Fatalf("pass2 xml.WriteAST: %v", err)
	}
	if !bytes.Equal(rtXMLBuf.Bytes(), x3.Bytes()) {
		t.Errorf("round trip not idempotent on pass 2 (pass1=%d bytes, pass2=%d bytes)", rtXMLBuf.Len(), x3.Len())
	}

	// For SVG, also verify embedding in HTML5 via html.TreeWriter
	if checkHTML5SVG {
		var htmlBuf bytes.Buffer
		htmlNodes := append([]ast.Node{ast.NewDoctype("html")}, stripDoctype(rtAST)...)
		if err := mhtml.NewTreeWriter(&htmlBuf).WriteAST(htmlNodes); err != nil {
			t.Errorf("html.WriteAST: %v", err)
		} else {
			doc, err := xhtml.Parse(bytes.NewReader(htmlBuf.Bytes()))
			if err != nil {
				t.Errorf("x/net/html.Parse: %v", err)
			} else if !hasSVGNode(doc) {
				t.Errorf("no <svg> element found in HTML5 DOM")
			}
		}
	}
}

func hasSVGNode(n *xhtml.Node) bool {
	if n.Type == xhtml.ElementNode && n.Data == "svg" && n.Namespace == "svg" {
		return true
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if hasSVGNode(c) {
			return true
		}
	}
	return false
}

func stripDoctype(ns []ast.Node) []ast.Node {
	if len(ns) > 0 {
		if _, ok := ns[0].(ast.Doctype); ok {
			return ns[1:]
		}
	}
	return ns
}

// normalizeAST merges adjacent Text and RawText nodes for semantic comparison.
func normalizeAST(ns []ast.Node) []ast.Node {
	var out []ast.Node
	var pendingText strings.Builder
	hasText := false
	flush := func() {
		if hasText {
			if s := pendingText.String(); s != "" {
				out = append(out, ast.NewText(s))
			}
			pendingText.Reset()
			hasText = false
		}
	}
	for _, n := range ns {
		switch v := n.(type) {
		case ast.RawText:
			pendingText.WriteString(v.Text())
			hasText = true
		case ast.Text:
			pendingText.WriteString(v.Text())
			hasText = true
		case ast.Reference:
			flush()
			out = append(out, v)
		case ast.Element:
			flush()
			name, attrs, content := v.Element()
			var normAttrs []ast.Node
			for _, a := range attrs {
				aname, aval := a.Attribute()
				normAttrs = append(normAttrs, ast.NewAttribute(aname, normalizeAST(aval)...))
			}
			normContent := normalizeAST(content)
			out = append(out, ast.NewElement(name, append(normAttrs, normContent...)...))
		case ast.Comment:
			flush()
			out = append(out, v)
		default:
			flush()
			out = append(out, v)
		}
	}
	flush()
	return out
}

func diffASTSlices(a, b []ast.Node, path string, maxDiffs int) []string {
	na := normalizeAST(a)
	nb := normalizeAST(b)
	var diffs []string
	add := func(msg string) {
		if len(diffs) < maxDiffs {
			diffs = append(diffs, msg)
		}
	}

	minLen := len(na)
	if len(nb) < minLen {
		minLen = len(nb)
	}
	if len(na) != len(nb) {
		add(fmt.Sprintf("%s: node count %d != %d", path, len(na), len(nb)))
	}
	for i := 0; i < minLen && len(diffs) < maxDiffs; i++ {
		sub := fmt.Sprintf("%s[%d]", path, i)
		switch va := na[i].(type) {
		case ast.Text:
			vb, ok := nb[i].(ast.Text)
			if !ok {
				add(fmt.Sprintf("%s: Text(%q) vs %T", sub, clip(va.Text()), nb[i]))
				continue
			}
			if va.Text() != vb.Text() {
				add(fmt.Sprintf("%s: text mismatch orig=%q rt=%q", sub, firstDiffSnippet(va.Text(), vb.Text()), firstDiffSnippet(vb.Text(), va.Text())))
			}
		case ast.Comment:
			vb, ok := nb[i].(ast.Comment)
			if !ok {
				add(fmt.Sprintf("%s: Comment vs %T", sub, nb[i]))
				continue
			}
			if va.Comment() != vb.Comment() {
				add(fmt.Sprintf("%s: comment mismatch orig=%q rt=%q", sub, clip(va.Comment()), clip(vb.Comment())))
			}
		case ast.Element:
			vb, ok := nb[i].(ast.Element)
			if !ok {
				add(fmt.Sprintf("%s: Element vs %T", sub, nb[i]))
				continue
			}
			aname, aattrs, acontent := va.Element()
			bname, battrs, bcontent := vb.Element()
			epath := path + "/" + aname
			if aname != bname {
				add(fmt.Sprintf("%s: elem name %q != %q", sub, aname, bname))
				continue
			}
			if len(aattrs) != len(battrs) {
				add(fmt.Sprintf("%s: attr count %d != %d", epath, len(aattrs), len(battrs)))
			}
			am := len(aattrs)
			if len(battrs) < am {
				am = len(battrs)
			}
			for j := 0; j < am && len(diffs) < maxDiffs; j++ {
				ak, av := aattrs[j].Attribute()
				bk, bv := battrs[j].Attribute()
				if ak != bk {
					add(fmt.Sprintf("%s@%d: attr name %q != %q", epath, j, ak, bk))
					continue
				}
				as := nodesToDebugStr(av)
				bs := nodesToDebugStr(bv)
				if as != bs {
					add(fmt.Sprintf("%s@%s: attr val orig=%q rt=%q", epath, ak, firstDiffSnippet(as, bs), firstDiffSnippet(bs, as)))
				}
			}
			for _, d := range diffASTSlices(acontent, bcontent, epath, maxDiffs-len(diffs)) {
				add(d)
			}
		default:
			if fmt.Sprint(na[i]) != fmt.Sprint(nb[i]) {
				add(fmt.Sprintf("%s: %T(%v) != %T(%v)", sub, na[i], na[i], nb[i], nb[i]))
			}
		}
	}
	return diffs
}

func nodesToDebugStr(ns []ast.Node) string {
	var b strings.Builder
	for _, n := range ns {
		switch v := n.(type) {
		case ast.Text:
			b.WriteString(v.Text())
		case ast.Reference:
			b.WriteString("&" + v.Reference() + ";")
		default:
			b.WriteString(fmt.Sprint(v))
		}
	}
	return b.String()
}

func clip(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}

func firstDiffSnippet(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	start := max(i-15, 0)
	end := min(i+45, len(a))
	return a[start:end]
}

// =========================================================================
// Markdown multi-spec HTML5 <-> MinML round trips
// =========================================================================

type mdCase struct {
	id      string
	section string
	html    string
}

func TestMarkdownHTMLRoundTrip(t *testing.T) {
	mdDir := filepath.Join(*corpusDir, "md")

	var gfmCases []mdCase
	gfmCases = append(gfmCases, loadSpecTxt(t, filepath.Join(mdDir, "gfm_spec.txt"))...)
	gfmCases = append(gfmCases, loadSpecTxt(t, filepath.Join(mdDir, "gfm_extensions.txt"))...)

	suites := []struct {
		name  string
		cases []mdCase
	}{
		{"CommonMark-0.30", loadCommonMarkJSON(t, filepath.Join(mdDir, "commonmark_0.30_spec.json"))},
		{"CommonMark-0.31.2", loadCommonMarkJSON(t, filepath.Join(mdDir, "commonmark_0.31.2_spec.json"))},
		{"GFM-0.29", gfmCases},
		{"Gruber-1.0.3", loadPairedHTML(t, mdDir, "gruber_", ".xhtml")},
		{"Pandoc-Markdown", loadPairedHTML(t, mdDir, "pandoc_", ".html5")},
		{"MultiMarkdown-6", loadPairedHTML(t, mdDir, "mmd6_", ".html")},
		{"Kramdown", loadPairedHTML(t, mdDir, "kramdown_", ".html")},
	}

	for _, suite := range suites {
		t.Run(suite.name, func(t *testing.T) {
			if len(suite.cases) == 0 {
				t.Fatalf("no test cases loaded for %s", suite.name)
			}
			for _, c := range suite.cases {
				origNodes, err := parseHTMLFragment(c.html)
				if err != nil {
					t.Errorf("%s (%s): parse original HTML: %v", c.id, c.section, err)
					continue
				}
				astNodes := htmlNodesToAST(origNodes)

				var minmlBuf bytes.Buffer
				if err := minml.NewTreeWriter(&minmlBuf).WriteAST(astNodes); err != nil {
					t.Errorf("%s (%s): minml.WriteAST: %v", c.id, c.section, err)
					continue
				}

				rtAST, err := minml.NewTreeParser(bytes.NewReader(minmlBuf.Bytes())).
					WithTransformer(minml.EntityTransformer).
					WithTransformer(minml.QuoteTransformer).
					ParseAST()
				if err != nil {
					t.Errorf("%s (%s): minml.ParseAST: %v (minml=%q)", c.id, c.section, err, clip(minmlBuf.String()))
					continue
				}

				var rtHTMLBuf bytes.Buffer
				if err := mhtml.NewTreeWriter(&rtHTMLBuf).WriteAST(rtAST); err != nil {
					t.Errorf("%s (%s): html.WriteAST: %v", c.id, c.section, err)
					continue
				}

				rtNodes, err := parseHTMLFragment(rtHTMLBuf.String())
				if err != nil {
					t.Errorf("%s (%s): parse round-tripped HTML: %v", c.id, c.section, err)
					continue
				}
				if diffs := diffHTMLNodes(origNodes, rtNodes, "", 5); len(diffs) > 0 {
					t.Errorf("%s (%s): DOM diffs: %s\n  orig:  %q\n  minml: %q\n  rt:    %q",
						c.id, c.section, strings.Join(diffs, "; "), clip(c.html), clip(minmlBuf.String()), clip(rtHTMLBuf.String()))
					continue
				}

				// Pass-2 idempotency on HTML5 output
				var m2, h2 bytes.Buffer
				if err := minml.NewTreeWriter(&m2).WriteAST(htmlNodesToAST(rtNodes)); err != nil {
					t.Errorf("%s (%s): pass2 minml.WriteAST: %v", c.id, c.section, err)
					continue
				}
				ast2, err := minml.NewTreeParser(bytes.NewReader(m2.Bytes())).
					WithTransformer(minml.EntityTransformer).
					WithTransformer(minml.QuoteTransformer).
					ParseAST()
				if err != nil {
					t.Errorf("%s (%s): pass2 minml.ParseAST: %v", c.id, c.section, err)
					continue
				}
				if err := mhtml.NewTreeWriter(&h2).WriteAST(ast2); err != nil {
					t.Errorf("%s (%s): pass2 html.WriteAST: %v", c.id, c.section, err)
					continue
				}
				if !bytes.Equal(rtHTMLBuf.Bytes(), h2.Bytes()) {
					t.Errorf("%s (%s): HTML round trip not idempotent on pass 2\n  pass1: %q\n  pass2: %q",
						c.id, c.section, clip(rtHTMLBuf.String()), clip(h2.String()))
				}
			}
		})
	}
}

func loadCommonMarkJSON(t *testing.T, path string) []mdCase {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var raw []struct {
		HTML    string `json:"html"`
		Example int    `json:"example"`
		Section string `json:"section"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	out := make([]mdCase, 0, len(raw))
	for _, r := range raw {
		out = append(out, mdCase{
			id:      fmt.Sprintf("ex-%d", r.Example),
			section: r.Section,
			html:    r.HTML,
		})
	}
	return out
}

func loadSpecTxt(t *testing.T, path string) []mdCase {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(data), "\n")
	var out []mdCase
	section := ""
	exNum := 0
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "#") {
			section = strings.TrimSpace(strings.TrimLeft(lines[i], "#"))
		}
		if strings.HasPrefix(lines[i], "```````````````````````````````` example") {
			exNum++
			var htmlLines []string
			inHTML := false
			for i++; i < len(lines); i++ {
				if lines[i] == "````````````````````````````````" {
					break
				}
				if lines[i] == "." && !inHTML {
					inHTML = true
					continue
				}
				if inHTML {
					htmlLines = append(htmlLines, lines[i])
				}
			}
			out = append(out, mdCase{
				id:      fmt.Sprintf("ex-%d", exNum),
				section: section,
				html:    strings.ReplaceAll(strings.Join(htmlLines, "\n"), "→", "\t"),
			})
		}
	}
	return out
}

func loadPairedHTML(t *testing.T, dir, prefix, htmlExt string) []mdCase {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	var out []mdCase
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, htmlExt) {
			continue
		}
		htmlBytes, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		base := strings.TrimSuffix(name, htmlExt)
		out = append(out, mdCase{
			id:      base,
			section: base,
			html:    string(htmlBytes),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

func parseHTMLFragment(s string) ([]*xhtml.Node, error) {
	ctx := &xhtml.Node{
		Type:     xhtml.ElementNode,
		DataAtom: atom.Body,
		Data:     "body",
	}
	return xhtml.ParseFragment(strings.NewReader(s), ctx)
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
			var kidNodes []*xhtml.Node
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				kidNodes = append(kidNodes, c)
			}
			children = append(children, htmlNodesToAST(kidNodes)...)
			out = append(out, ast.NewElement(n.Data, children...))
		}
	}
	return out
}

func diffHTMLNodes(a, b []*xhtml.Node, path string, maxDiffs int) []string {
	var diffs []string
	add := func(msg string) {
		if len(diffs) < maxDiffs {
			diffs = append(diffs, msg)
		}
	}
	na := normalizeHTMLNodes(a)
	nb := normalizeHTMLNodes(b)
	if len(na) != len(nb) {
		add(fmt.Sprintf("%s: node count %d != %d", path, len(na), len(nb)))
	}
	m := min(len(na), len(nb))
	for i := 0; i < m && len(diffs) < maxDiffs; i++ {
		sub := fmt.Sprintf("%s[%d]", path, i)
		if na[i].Type != nb[i].Type {
			add(fmt.Sprintf("%s: type %v != %v", sub, na[i].Type, nb[i].Type))
			continue
		}
		switch na[i].Type {
		case xhtml.TextNode:
			if na[i].Data != nb[i].Data {
				add(fmt.Sprintf("%s: text orig=%q rt=%q", sub, firstDiffSnippet(na[i].Data, nb[i].Data), firstDiffSnippet(nb[i].Data, na[i].Data)))
			}
		case xhtml.CommentNode:
			if na[i].Data != nb[i].Data {
				add(fmt.Sprintf("%s: comment orig=%q rt=%q", sub, clip(na[i].Data), clip(nb[i].Data)))
			}
		case xhtml.ElementNode:
			if na[i].Data != nb[i].Data {
				add(fmt.Sprintf("%s: elem %q != %q", sub, na[i].Data, nb[i].Data))
				continue
			}
			epath := path + "/" + na[i].Data
			if len(na[i].Attr) != len(nb[i].Attr) {
				add(fmt.Sprintf("%s: attr count %d != %d", epath, len(na[i].Attr), len(nb[i].Attr)))
			} else {
				for j := range na[i].Attr {
					if na[i].Attr[j].Key != nb[i].Attr[j].Key || na[i].Attr[j].Val != nb[i].Attr[j].Val {
						add(fmt.Sprintf("%s@%s: attr orig=%q rt=%q", epath, na[i].Attr[j].Key, clip(na[i].Attr[j].Val), clip(nb[i].Attr[j].Val)))
					}
				}
			}
			var ak, bk []*xhtml.Node
			for c := na[i].FirstChild; c != nil; c = c.NextSibling {
				ak = append(ak, c)
			}
			for c := nb[i].FirstChild; c != nil; c = c.NextSibling {
				bk = append(bk, c)
			}
			for _, d := range diffHTMLNodes(ak, bk, epath, maxDiffs-len(diffs)) {
				add(d)
			}
		}
	}
	return diffs
}

func normalizeHTMLNodes(ns []*xhtml.Node) []*xhtml.Node {
	var out []*xhtml.Node
	for _, n := range ns {
		if n.Type == xhtml.TextNode && len(out) > 0 && out[len(out)-1].Type == xhtml.TextNode {
			prev := *out[len(out)-1]
			prev.Data += n.Data
			out[len(out)-1] = &prev
			continue
		}
		out = append(out, n)
	}
	return out
}
