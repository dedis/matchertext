package markdown_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dedis/matchertext/go/markup/markdown"
	"github.com/dedis/matchertext/go/markup/minml"
)

func roundTripMD(t *testing.T, src string, gfm bool) (minmlOut, mdOut string) {
	t.Helper()
	ast1, err := markdown.NewTreeParser(strings.NewReader(src)).WithGFM(gfm).ParseAST()
	if err != nil {
		t.Fatalf("markdown.ParseAST: %v", err)
	}
	var mb bytes.Buffer
	if err := minml.NewTreeWriter(&mb).WriteAST(ast1); err != nil {
		t.Fatalf("minml.WriteAST: %v", err)
	}
	ast2, err := minml.NewTreeParser(bytes.NewReader(mb.Bytes())).
		WithTransformer(minml.EntityTransformer).
		WithTransformer(minml.QuoteTransformer).
		ParseAST()
	if err != nil {
		t.Fatalf("minml.ParseAST: %v (minml=%q)", err, mb.String())
	}
	var mdb bytes.Buffer
	if err := markdown.NewTreeWriter(&mdb).WithGFM(gfm).WriteAST(ast2); err != nil {
		t.Fatalf("markdown.WriteAST: %v", err)
	}
	return mb.String(), mdb.String()
}

func TestMarkdownMinMLRoundTripConstructs(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		gfm       bool
		wantSubMD []string
	}{
		{
			name:      "headings-and-paragraphs",
			input:     "# Title\n\nHello *world* and **bold** and `code`.\n\n## Sub\n\nSecond paragraph.\n",
			gfm:       true,
			wantSubMD: []string{"# Title", "*world*", "**bold**", "`code`", "## Sub"},
		},
		{
			name:      "gfm-table-and-alignments",
			input:     "| Left | Center | Right | Plain |\n| :--- | :---: | ---: | --- |\n| a | `x\\|y` | 1 | plain |\n",
			gfm:       true,
			wantSubMD: []string{"| Left | Center | Right | Plain |", "| :--- | :---: | ---: | --- |", "`x\\|y`"},
		},
		{
			name:      "gfm-task-list-and-strikethrough",
			input:     "- [x] ~~Done~~ task\n- [ ] Open task\n",
			gfm:       true,
			wantSubMD: []string{"- [x] ~~Done~~ task", "- [ ] Open task"},
		},
		{
			name:      "fenced-code-with-backticks-and-lang",
			input:     "````go\nfunc f() { _ = ```raw``` }\n````\n",
			gfm:       true,
			wantSubMD: []string{"````go\n", "func f() { _ = ```raw``` }\n", "````"},
		},
		{
			name:      "ordered-list-with-start-and-nested-blockquote",
			input:     "3. First\n\n   > Quoted line\n\n4. Second\n",
			gfm:       true,
			wantSubMD: []string{"3. First", "> Quoted line", "4. Second"},
		},
		{
			name:      "links-images-and-titles",
			input:     "See [docs](https://example.com/a(b) \"My Title\") and ![logo](img.png \"Alt\").\n",
			gfm:       true,
			wantSubMD: []string{"[docs](https://example.com/a(b) \"My Title\")", "![logo](img.png \"Alt\")"},
		},
		{
			name:      "literal-markdown-syntax-stays-escaped",
			input:     "Literal \\# not heading, \\*not em\\*, \\~~not del\\~~, and https\\://example.com.\n",
			gfm:       true,
			wantSubMD: []string{`\*not em\*`, `https\://example.com`},
		},
		{
			name:      "matcher-heavy-code-and-comments",
			input:     "<!-- note (unclosed -->\n\n```text\n> repl prompt <\n[(unmatched]\n```\n",
			gfm:       true,
			wantSubMD: []string{"<!-- note (unclosed -->", "> repl prompt <", "[(unmatched]"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			origHTML, err := markdown.NewTreeParser(strings.NewReader(tc.input)).WithGFM(tc.gfm).ParseHTML()
			if err != nil {
				t.Fatalf("orig ParseHTML: %v", err)
			}

			_, md1 := roundTripMD(t, tc.input, tc.gfm)
			for _, sub := range tc.wantSubMD {
				if !strings.Contains(md1, sub) {
					t.Errorf("expected %q in round-tripped Markdown:\n%s", sub, md1)
				}
			}

			rtHTML, err := markdown.NewTreeParser(strings.NewReader(md1)).WithGFM(tc.gfm).ParseHTML()
			if err != nil {
				t.Fatalf("rt ParseHTML: %v", err)
			}
			if string(origHTML) != string(rtHTML) {
				t.Errorf("HTML mismatch after round trip:\n  orig HTML: %q\n  rt   HTML: %q\n  rt   MD:   %q",
					string(origHTML), string(rtHTML), md1)
			}

			// Pass-2 byte-for-byte idempotency
			_, md2 := roundTripMD(t, md1, tc.gfm)
			if md1 != md2 {
				t.Errorf("not idempotent on pass 2:\n  pass1: %q\n  pass2: %q", md1, md2)
			}
		})
	}
}

func TestGFMTagFilter(t *testing.T) {
	src := "Allowed <strong>ok</strong>, filtered <xmp> and <script>alert(1)</script>.\n"
	htmlOut, err := markdown.NewTreeParser(strings.NewReader(src)).WithTagFilter(true).ParseHTML()
	if err != nil {
		t.Fatalf("ParseHTML: %v", err)
	}
	got := string(htmlOut)
	for _, want := range []string{"<strong>ok</strong>", "&lt;xmp>", "&lt;script>", "&lt;/script>"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected %q in filtered HTML %q", want, got)
		}
	}
}
