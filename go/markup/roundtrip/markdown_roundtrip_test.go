package roundtrip_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/dedis/matchertext/go/markup/markdown"
	"github.com/dedis/matchertext/go/markup/minml"
	xhtml "golang.org/x/net/html"
)

type mdSpecCase struct {
	id       string
	section  string
	markdown string
	html     string
}

func loadCommonMarkSpecWithMD(t *testing.T, path string) []mdSpecCase {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var raw []struct {
		Markdown string `json:"markdown"`
		HTML     string `json:"html"`
		Example  int    `json:"example"`
		Section  string `json:"section"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal %s: %v", path, err)
	}
	out := make([]mdSpecCase, 0, len(raw))
	for _, r := range raw {
		out = append(out, mdSpecCase{
			id:       fmt.Sprintf("ex-%d", r.Example),
			section:  r.Section,
			markdown: r.Markdown,
			html:     r.HTML,
		})
	}
	return out
}

func loadGFMSpecWithMD(t *testing.T, path, prefix string) []mdSpecCase {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(data), "\n")
	var out []mdSpecCase
	section := ""
	exNum := 0
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "#") {
			section = strings.TrimSpace(strings.TrimLeft(lines[i], "#"))
		}
		if strings.HasPrefix(lines[i], "```````````````````````````````` example") {
			exNum++
			var mdLines, htmlLines []string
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
				} else {
					mdLines = append(mdLines, lines[i])
				}
			}
			out = append(out, mdSpecCase{
				id:       fmt.Sprintf("%s-%d", prefix, exNum),
				section:  section,
				markdown: strings.ReplaceAll(strings.Join(mdLines, "\n"), "→", "\t") + "\n",
				html:     strings.ReplaceAll(strings.Join(htmlLines, "\n"), "→", "\t"),
			})
		}
	}
	return out
}

// normalizeMarkdownDOM trims inter-block whitespace text nodes so semantically
// equivalent CommonMark/GFM documents compare equal even when HTML block indentation
// or trailing newlines differ.
func normalizeMarkdownDOM(ns []*xhtml.Node) []*xhtml.Node {
	var out []*xhtml.Node
	for _, n := range normalizeHTMLNodes(ns) {
		if n.Type == xhtml.TextNode && strings.TrimSpace(n.Data) == "" {
			continue
		}
		out = append(out, n)
	}
	return out
}

func diffMarkdownDOM(a, b []*xhtml.Node, path string, maxDiffs int) []string {
	var diffs []string
	add := func(msg string) {
		if len(diffs) < maxDiffs {
			diffs = append(diffs, msg)
		}
	}
	na := normalizeMarkdownDOM(a)
	nb := normalizeMarkdownDOM(b)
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
			var childDiffs []string
			if isBlockContainerTag(na[i].Data) {
				childDiffs = diffMarkdownDOM(ak, bk, epath, maxDiffs-len(diffs))
			} else {
				childDiffs = diffHTMLNodes(ak, bk, epath, maxDiffs-len(diffs))
			}
			for _, d := range childDiffs {
				add(d)
			}
		}
	}
	return diffs
}

func isBlockContainerTag(tag string) bool {
	switch tag {
	case "blockquote", "ul", "ol", "li", "table", "thead", "tbody", "tfoot", "tr", "div", "section", "article", "details":
		return true
	}
	return false
}

func verifyMarkdownRoundTrip(t *testing.T, id, section, mdSrc string, gfm, tagFilter, allowPass1RawHTMLNormalization bool) {
	t.Helper()

	// Original Markdown -> HTML5 DOM (baseline semantics)
	origHTML, err := markdown.NewTreeParser(strings.NewReader(mdSrc)).WithGFM(gfm).WithTagFilter(tagFilter).ParseHTML()
	if err != nil {
		t.Errorf("%s (%s): orig ParseHTML: %v", id, section, err)
		return
	}
	origDOM, err := parseHTMLFragment(string(origHTML))
	if err != nil {
		t.Errorf("%s (%s): parse orig HTML: %v", id, section, err)
		return
	}

	// Pass 1: Markdown -> AST -> MinML -> AST -> Markdown
	ast1, err := markdown.NewTreeParser(strings.NewReader(mdSrc)).WithGFM(gfm).WithTagFilter(tagFilter).ParseAST()
	if err != nil {
		t.Errorf("%s (%s): markdown.ParseAST: %v", id, section, err)
		return
	}
	var minml1 bytes.Buffer
	if err := minml.NewTreeWriter(&minml1).WriteAST(ast1); err != nil {
		t.Errorf("%s (%s): minml.WriteAST: %v", id, section, err)
		return
	}
	rtAST1, err := minml.NewTreeParser(bytes.NewReader(minml1.Bytes())).
		WithTransformer(minml.EntityTransformer).
		WithTransformer(minml.QuoteTransformer).
		ParseAST()
	if err != nil {
		t.Errorf("%s (%s): minml.ParseAST: %v (minml=%q)", id, section, err, clip(minml1.String()))
		return
	}
	var md1 bytes.Buffer
	if err := markdown.NewTreeWriter(&md1).WithGFM(gfm).WriteAST(rtAST1); err != nil {
		t.Errorf("%s (%s): markdown.WriteAST: %v", id, section, err)
		return
	}

	// Re-parse round-tripped Markdown -> HTML5 DOM and compare semantically
	rtHTML, err := markdown.NewTreeParser(bytes.NewReader(md1.Bytes())).WithGFM(gfm).WithTagFilter(tagFilter).ParseHTML()
	if err != nil {
		t.Errorf("%s (%s): rt ParseHTML: %v", id, section, err)
		return
	}
	rtDOM, err := parseHTMLFragment(string(rtHTML))
	if err != nil {
		t.Errorf("%s (%s): parse rt HTML: %v", id, section, err)
		return
	}
	if !allowPass1RawHTMLNormalization {
		if diffs := diffMarkdownDOM(origDOM, rtDOM, "", 5); len(diffs) > 0 {
			t.Errorf("%s (%s): DOM diffs: %s\n  origMD:   %q\n  origHTML: %q\n  minml:    %q\n  rtMD:     %q\n  rtHTML:   %q",
				id, section, strings.Join(diffs, "; "),
				clip(mdSrc), clip(string(origHTML)), clip(minml1.String()), clip(md1.String()), clip(string(rtHTML)))
			return
		}
	}

	// Pass 2 idempotency: rtMD -> MinML2 -> rtMD2 must be byte-for-byte identical
	ast2, err := markdown.NewTreeParser(bytes.NewReader(md1.Bytes())).WithGFM(gfm).WithTagFilter(tagFilter).ParseAST()
	if err != nil {
		t.Errorf("%s (%s): pass2 markdown.ParseAST: %v", id, section, err)
		return
	}
	var minml2 bytes.Buffer
	if err := minml.NewTreeWriter(&minml2).WriteAST(ast2); err != nil {
		t.Errorf("%s (%s): pass2 minml.WriteAST: %v", id, section, err)
		return
	}
	rtAST2, err := minml.NewTreeParser(bytes.NewReader(minml2.Bytes())).
		WithTransformer(minml.EntityTransformer).
		WithTransformer(minml.QuoteTransformer).
		ParseAST()
	if err != nil {
		t.Errorf("%s (%s): pass2 minml.ParseAST: %v", id, section, err)
		return
	}
	var md2 bytes.Buffer
	if err := markdown.NewTreeWriter(&md2).WithGFM(gfm).WriteAST(rtAST2); err != nil {
		t.Errorf("%s (%s): pass2 markdown.WriteAST: %v", id, section, err)
		return
	}
	if !bytes.Equal(md1.Bytes(), md2.Bytes()) {
		t.Errorf("%s (%s): Markdown round trip not idempotent on pass 2\n  pass1: %q\n  pass2: %q",
			id, section, clip(md1.String()), clip(md2.String()))
	}
}

// CommonMark 0.31.2 spec examples whose input contains malformed HTML dropped or
// split by the WHATWG HTML5 parser itself (stray closing tags </div>, </ins>, or
// PHP processing instruction <?php ... ?>). On pass 1, CommonMark normalizes the
// orphaned bare root text into <p>, after which pass 2 is strictly idempotent.
var cm0312RawHTMLNormalizations = map[string]bool{
	"ex-151": true, // stray </div> dropped by HTML5 parser, leaving bare root text
	"ex-165": true, // stray </ins> dropped by HTML5 parser, leaving bare root text
	"ex-180": true, // PHP <?php ... ?> split into HTML5 bogus comment + bare text
}

// Corresponding malformed HTML examples in the GFM 0.29 spec and extensions.
var gfm029RawHTMLNormalizations = map[string]bool{
	"spec-121": true, // stray </div>
	"spec-135": true, // stray </ins>
	"spec-149": true, // PHP <?php ... ?>
}

func TestCommonMark0312DirectRoundTrip(t *testing.T) {
	path := filepath.Join(*corpusDir, "md", "commonmark_0.31.2_spec.json")
	cases := loadCommonMarkSpecWithMD(t, path)
	if len(cases) == 0 {
		t.Fatal("no CommonMark 0.31.2 cases loaded")
	}
	for _, c := range cases {
		verifyMarkdownRoundTrip(t, c.id, c.section, c.markdown, false, false, cm0312RawHTMLNormalizations[c.id])
	}
}

func TestGFMDirectRoundTrip(t *testing.T) {
	mdDir := filepath.Join(*corpusDir, "md")
	var cases []mdSpecCase
	cases = append(cases, loadGFMSpecWithMD(t, filepath.Join(mdDir, "gfm_spec.txt"), "spec")...)
	cases = append(cases, loadGFMSpecWithMD(t, filepath.Join(mdDir, "gfm_extensions.txt"), "ext")...)
	if len(cases) == 0 {
		t.Fatal("no GFM cases loaded")
	}
	for _, c := range cases {
		tagFilter := c.id == "ext-22"
		verifyMarkdownRoundTrip(t, c.id, c.section, c.markdown, true, tagFilter, gfm029RawHTMLNormalizations[c.id])
	}
}

func TestRealWorldMarkdownDirectRoundTrip(t *testing.T) {
	mdDir := filepath.Join(*corpusDir, "md")
	entries, err := os.ReadDir(mdDir)
	if err != nil {
		t.Fatalf("read md dir: %v", err)
	}
	var files []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if strings.HasSuffix(name, ".text") || name == "pandoc_testsuite.txt" || name == "pandoc_tables.txt" {
			files = append(files, filepath.Join(mdDir, name))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		t.Fatal("no real-world Markdown fixtures found")
	}
	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			verifyMarkdownRoundTrip(t, name, "real-world", string(data), true, false, false)
		})
	}
}
