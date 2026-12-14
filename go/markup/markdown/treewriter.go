package markdown

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dedis/matchertext/go/markup/ast"
	mhtml "github.com/dedis/matchertext/go/markup/html"
)

// TreeWriter serializes a markup AST into CommonMark 0.31.2 + GFM Markdown.
type TreeWriter struct {
	w   *bufio.Writer
	gfm bool
}

// NewTreeWriter creates a TreeWriter targeting w with GFM output enabled.
func NewTreeWriter(w io.Writer) *TreeWriter {
	return &TreeWriter{w: bufio.NewWriter(w), gfm: true}
}

// WithGFM enables or disables GitHub Flavored Markdown syntax (tables,
// strikethrough, task lists, and linkify-safe escaping) when writing Markdown.
func (tw *TreeWriter) WithGFM(enabled bool) *TreeWriter {
	tw.gfm = enabled
	return tw
}

// WriteAST writes ns as CommonMark 0.31.2 (+ GFM) Markdown and flushes w.
func (tw *TreeWriter) WriteAST(ns []ast.Node) error {
	if len(ns) > 0 {
		if _, ok := ns[0].(ast.Doctype); ok {
			ns = ns[1:]
		}
	}
	out, err := tw.renderBlocks(ns, false)
	if err != nil {
		return err
	}
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	if _, err := tw.w.WriteString(out); err != nil {
		return err
	}
	return tw.w.Flush()
}

type blockItem struct {
	kind string // "ul:-", "ul:*", "ol:.", "ol:)", "raw-html-12", "raw-html-6", "other"
	text string
}

// renderBlocks renders a sequence of block-level AST nodes.
// When tight is true (inside a tight <li>), adjacent blocks are separated by a single newline.
func (tw *TreeWriter) renderBlocks(ns []ast.Node, tight bool) (string, error) {
	items, err := tw.buildBlockItems(ns, tight)
	if err != nil {
		return "", err
	}
	sep := "\n\n"
	if tight {
		sep = "\n"
	}
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteString(sep)
		}
		b.WriteString(it.text)
	}
	return b.String(), nil
}

func (tw *TreeWriter) buildBlockItems(ns []ast.Node, tight bool) ([]blockItem, error) {
	var items []blockItem
	var pendingInline []ast.Node
	prevListMarker := ""

	flushInline := func() error {
		if len(pendingInline) == 0 {
			return nil
		}
		// If bare root text immediately follows a raw HTML block (without a blank line),
		// keep it attached to that HTML block so CommonMark does not wrap it in <p>.
		if !tight && len(items) > 0 && isPureTextNodes(pendingInline) {
			rawText := nodesPlainText(pendingInline)
			trimmedRight := strings.TrimRight(rawText, "\r\n")
			if strings.TrimSpace(trimmedRight) != "" && !strings.Contains(trimmedRight, "\n\n") {
				prev := &items[len(items)-1]
				if prev.kind == "raw-html-12" && !strings.HasPrefix(trimmedRight, "\n") && !strings.ContainsRune(trimmedRight, '\n') {
					escaped, err := renderRawHTMLNodes([]ast.Node{ast.NewText(trimmedRight)})
					if err != nil {
						return err
					}
					prev.text += escaped
					pendingInline = nil
					prevListMarker = ""
					return nil
				}
				if prev.kind == "raw-html-6" {
					escaped, err := renderRawHTMLNodes([]ast.Node{ast.NewText(trimmedRight)})
					if err != nil {
						return err
					}
					prev.text += escaped
					pendingInline = nil
					prevListMarker = ""
					return nil
				}
			}
		}
		// Trim leading and trailing pure-whitespace text nodes between blocks.
		for len(pendingInline) > 0 {
			if t, ok := pendingInline[0].(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
				pendingInline = pendingInline[1:]
				continue
			}
			break
		}
		for len(pendingInline) > 0 {
			if t, ok := pendingInline[len(pendingInline)-1].(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
				pendingInline = pendingInline[:len(pendingInline)-1]
				continue
			}
			break
		}
		if len(pendingInline) == 0 {
			return nil
		}
		if !tight {
			// Trim leading/trailing inter-block newlines from boundary text nodes.
			if t, ok := pendingInline[0].(ast.Text); ok {
				if trimmed := strings.TrimLeft(t.Text(), "\r\n"); trimmed != t.Text() {
					pendingInline = append([]ast.Node(nil), pendingInline...)
					if trimmed == "" {
						pendingInline = pendingInline[1:]
					} else {
						pendingInline[0] = ast.NewText(trimmed)
					}
				}
			}
			if len(pendingInline) > 0 {
				last := len(pendingInline) - 1
				if t, ok := pendingInline[last].(ast.Text); ok {
					if trimmed := strings.TrimRight(t.Text(), "\r\n"); trimmed != t.Text() {
						pendingInline = append([]ast.Node(nil), pendingInline...)
						if trimmed == "" {
							pendingInline = pendingInline[:last]
						} else {
							pendingInline[last] = ast.NewText(trimmed)
						}
					}
				}
			}
			if len(pendingInline) == 0 {
				return nil
			}
		}
		// At block-container root (not tight <li>), bare raw HTML elements like
		// top-level <a href="...">\n...</a> came from CommonMark HTML block type 7
		// and must stay raw HTML so CommonMark does not wrap them in <p>.
		if !tight && len(pendingInline) == 1 {
			if el, ok := pendingInline[0].(ast.Element); ok {
				s, err := renderRawHTMLBlock(el)
				if err != nil {
					return err
				}
				items = append(items, blockItem{kind: "other", text: s})
				pendingInline = nil
				prevListMarker = ""
				return nil
			}
		}
		s, ok, err := tw.renderInlineNodes(pendingInline, inlineCtx{})
		if err != nil {
			return err
		}
		if !ok {
			s, err = renderRawHTMLNodes(pendingInline)
			if err != nil {
				return err
			}
		}
		items = append(items, blockItem{kind: "other", text: s})
		pendingInline = nil
		prevListMarker = ""
		return nil
	}

	for _, n := range ns {
		switch v := n.(type) {
		case ast.Doctype:
			continue
		case ast.Comment:
			if len(pendingInline) > 0 && !isAllWhitespaceNodes(pendingInline) {
				pendingInline = append(pendingInline, v)
				continue
			}
			pendingInline = nil
			s, err := renderRawHTMLNodes([]ast.Node{v})
			if err != nil {
				return nil, err
			}
			items = append(items, blockItem{kind: "raw-html-12", text: s})
			prevListMarker = ""
		case ast.Element:
			name, _, _ := v.Element()
			if !isBlockElement(name) {
				pendingInline = append(pendingInline, v)
				continue
			}
			if err := flushInline(); err != nil {
				return nil, err
			}
			it, err := tw.renderBlockElement(v, prevListMarker)
			if err != nil {
				return nil, err
			}
			items = append(items, it)
			if strings.HasPrefix(it.kind, "ul:") || strings.HasPrefix(it.kind, "ol:") {
				prevListMarker = it.kind
			} else {
				prevListMarker = ""
			}
		default:
			pendingInline = append(pendingInline, v)
		}
	}
	if err := flushInline(); err != nil {
		return nil, err
	}
	_ = tight
	return items, nil
}

func (tw *TreeWriter) renderBlockElement(elt ast.Element, prevListKind string) (blockItem, error) {
	name, attrs, content := elt.Element()
	switch name {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		s, err := tw.renderHeading(elt, int(name[1]-'0'))
		return blockItem{kind: "other", text: s}, err
	case "p":
		s, err := tw.renderParagraph(elt)
		return blockItem{kind: "other", text: s}, err
	case "blockquote":
		s, err := tw.renderBlockquote(elt)
		return blockItem{kind: "other", text: s}, err
	case "pre":
		s, err := tw.renderPre(elt)
		return blockItem{kind: "other", text: s}, err
	case "ul":
		marker := "-"
		if prevListKind == "ul:-" {
			marker = "*"
		}
		s, usedMD, err := tw.renderList(elt, false, marker)
		kind := "other"
		if usedMD {
			kind = "ul:" + marker
		}
		return blockItem{kind: kind, text: s}, err
	case "ol":
		delim := "."
		if prevListKind == "ol:." {
			delim = ")"
		}
		s, usedMD, err := tw.renderList(elt, true, delim)
		kind := "other"
		if usedMD {
			kind = "ol:" + delim
		}
		return blockItem{kind: kind, text: s}, err
	case "hr":
		if len(attrs) == 0 && len(content) == 0 {
			return blockItem{kind: "other", text: "---"}, nil
		}
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return blockItem{kind: "other", text: s}, err
	case "table":
		if tw.gfm {
			if s, ok, err := tw.renderGFMTable(elt); err != nil {
				return blockItem{}, err
			} else if ok {
				return blockItem{kind: "other", text: s}, nil
			}
		}
		s, err := renderRawHTMLBlock(elt)
		return blockItem{kind: "other", text: s}, err
	default:
		s, err := renderRawHTMLBlock(elt)
		kind := "raw-html-6"
		if isType1RawHTMLBlock(name) {
			kind = "raw-html-12"
		}
		return blockItem{kind: kind, text: s}, err
	}
}

func (tw *TreeWriter) renderHeading(elt ast.Element, level int) (string, error) {
	_, attrs, content := elt.Element()
	if len(attrs) > 0 {
		return renderRawHTMLBlock(elt)
	}
	if len(content) == 0 {
		return strings.Repeat("#", level), nil
	}
	s, ok, err := tw.renderInlineNodes(content, inlineCtx{inHeading: true})
	if err != nil {
		return "", err
	}
	if !ok || strings.ContainsAny(s, "\r\n") || hasLeadingOrTrailingSpaceTab(s) {
		return renderRawHTMLBlock(elt)
	}
	s = escapeTrailingATXHashes(s)
	return strings.Repeat("#", level) + " " + s, nil
}

func escapeTrailingATXHashes(s string) string {
	// CommonMark §4.2 treats a trailing sequence of '#' preceded by space/tab
	// (or covering the whole heading) as an optional closing sequence.
	trimmed := strings.TrimRight(s, "#")
	if len(trimmed) == len(s) {
		return s
	}
	if trimmed == "" || trimmed[len(trimmed)-1] == ' ' || trimmed[len(trimmed)-1] == '\t' {
		return trimmed + `\` + s[len(trimmed):]
	}
	return s
}

func (tw *TreeWriter) renderParagraph(elt ast.Element) (string, error) {
	_, attrs, content := elt.Element()
	if len(attrs) > 0 || len(content) == 0 {
		return renderRawHTMLBlock(elt)
	}
	// If the paragraph starts with a block-triggering HTML tag or empty whitespace, keep safe.
	s, ok, err := tw.renderInlineNodes(content, inlineCtx{})
	if err != nil {
		return "", err
	}
	if !ok || s == "" {
		return renderRawHTMLBlock(elt)
	}
	if !canRoundTripParagraphText(s) {
		return renderRawHTMLBlock(elt)
	}
	// Avoid turning a paragraph into a CommonMark HTML block type 1-7.
	if looksLikeHTMLBlockStart(s) {
		return renderRawHTMLBlock(elt)
	}
	return s, nil
}

func canRoundTripParagraphText(s string) bool {
	// CommonMark §4.8 strips leading/trailing spaces and tabs on every line of a paragraph,
	// and blank lines split paragraphs.
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if i > 0 && strings.Trim(line, " \t") == "" {
			return false
		}
		if hasLeadingOrTrailingSpaceTab(line) {
			return false
		}
	}
	return true
}

func looksLikeHTMLBlockStart(s string) bool {
	return strings.HasPrefix(s, "<")
}

func (tw *TreeWriter) renderBlockquote(elt ast.Element) (string, error) {
	_, attrs, content := elt.Element()
	if len(attrs) > 0 {
		return renderRawHTMLBlock(elt)
	}
	inner, err := tw.renderBlocks(content, false)
	if err != nil {
		return "", err
	}
	if inner == "" {
		return ">", nil
	}
	lines := strings.Split(inner, "\n")
	for i, l := range lines {
		if l == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + l
		}
	}
	return strings.Join(lines, "\n"), nil
}

func (tw *TreeWriter) renderPre(elt ast.Element) (string, error) {
	_, attrs, content := elt.Element()
	if len(attrs) > 0 || len(content) != 1 {
		return renderRawHTMLBlock(elt)
	}
	codeElt, ok := content[0].(ast.Element)
	if !ok {
		return renderRawHTMLBlock(elt)
	}
	cname, cattrs, ccontent := codeElt.Element()
	if cname != "code" {
		return renderRawHTMLBlock(elt)
	}
	lang := ""
	if len(cattrs) > 1 {
		return renderRawHTMLBlock(elt)
	}
	if len(cattrs) == 1 {
		aname, aval := cattrs[0].Attribute()
		val := nodesPlainText(aval)
		if aname != "class" || !strings.HasPrefix(val, "language-") {
			return renderRawHTMLBlock(elt)
		}
		lang = strings.TrimPrefix(val, "language-")
		if lang == "" || strings.ContainsAny(lang, " \t\r\n") {
			return renderRawHTMLBlock(elt)
		}
	}
	codeText, ok := pureTextContent(ccontent)
	if !ok {
		return renderRawHTMLBlock(elt)
	}
	// CommonMark fenced code blocks always produce trailing '\n' when non-empty.
	if codeText != "" && !strings.HasSuffix(codeText, "\n") {
		return renderRawHTMLBlock(elt)
	}
	// Fenced code blocks cannot preserve '\r' without normalization.
	if strings.ContainsRune(codeText, '\r') {
		return renderRawHTMLBlock(elt)
	}
	fenceChar := byte('`')
	if strings.ContainsRune(lang, '`') {
		fenceChar = '~'
	}
	fenceLen := max(3, longestRun(codeText, fenceChar)+1)
	fence := strings.Repeat(string(fenceChar), fenceLen)
	return fence + escapeFenceInfo(lang) + "\n" + codeText + fence, nil
}

func escapeFenceInfo(lang string) string {
	// CommonMark decodes backslash escapes and entities in fenced info strings.
	var b strings.Builder
	for i := 0; i < len(lang); i++ {
		c := lang[i]
		if c == '\\' || c == '&' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (tw *TreeWriter) renderList(elt ast.Element, ordered bool, markerOrDelim string) (string, bool, error) {
	_, attrs, content := elt.Element()
	startNum := 1
	if !ordered && len(attrs) > 0 {
		s, err := renderRawHTMLBlock(elt)
		return s, false, err
	}
	if ordered {
		if len(attrs) > 1 {
			s, err := renderRawHTMLBlock(elt)
			return s, false, err
		}
		if len(attrs) == 1 {
			aname, aval := attrs[0].Attribute()
			if aname != "start" {
				s, err := renderRawHTMLBlock(elt)
				return s, false, err
			}
			n, err := strconv.Atoi(nodesPlainText(aval))
			if err != nil || n < 0 || n > 999999999 {
				s, err := renderRawHTMLBlock(elt)
				return s, false, err
			}
			startNum = n
		}
	}

	var lis []ast.Element
	for _, n := range content {
		if t, ok := n.(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
			continue
		}
		li, ok := n.(ast.Element)
		if !ok {
			s, err := renderRawHTMLBlock(elt)
			return s, false, err
		}
		ln, lattrs, _ := li.Element()
		if ln != "li" || len(lattrs) > 0 {
			s, err := renderRawHTMLBlock(elt)
			return s, false, err
		}
		lis = append(lis, li)
	}
	if len(lis) == 0 {
		s, err := renderRawHTMLBlock(elt)
		return s, false, err
	}

	// Determine tight vs loose list.
	hasLooseP := false
	hasTightInline := false
	for _, li := range lis {
		_, _, lc := li.Element()
		if liHasDirectP(lc) {
			hasLooseP = true
		} else if liHasDirectInline(lc) {
			hasTightInline = true
		}
	}
	// Mixed loose+tight items or a single-item loose list with one block cannot
	// be represented purely in CommonMark syntax without changing tightness.
	if hasLooseP && hasTightInline {
		s, err := renderRawHTMLBlock(elt)
		return s, false, err
	}
	loose := hasLooseP
	if loose && len(lis) == 1 {
		_, _, lc := lis[0].Element()
		if countSignificantChildren(lc) <= 1 {
			s, err := renderRawHTMLBlock(elt)
			return s, false, err
		}
	}

	var renderedItems []string
	for i, li := range lis {
		marker := markerOrDelim
		if ordered {
			marker = strconv.Itoa(startNum+i) + markerOrDelim
		}
		itemText, ok, err := tw.renderListItem(li, marker, !loose)
		if err != nil {
			return "", false, err
		}
		if !ok {
			s, err := renderRawHTMLBlock(elt)
			return s, false, err
		}
		renderedItems = append(renderedItems, itemText)
	}

	sep := "\n"
	if loose {
		sep = "\n\n"
	}
	return strings.Join(renderedItems, sep), true, nil
}

func liHasDirectP(nodes []ast.Node) bool {
	for _, n := range nodes {
		if el, ok := n.(ast.Element); ok {
			name, _, _ := el.Element()
			if name == "p" {
				return true
			}
		}
	}
	return false
}

func liHasDirectInline(nodes []ast.Node) bool {
	for _, n := range nodes {
		switch v := n.(type) {
		case ast.Text:
			if strings.TrimSpace(v.Text()) != "" {
				return true
			}
		case ast.Element:
			name, _, _ := v.Element()
			if !isBlockElement(name) {
				return true
			}
		}
	}
	return false
}

func countSignificantChildren(nodes []ast.Node) int {
	n := 0
	for _, c := range nodes {
		if t, ok := c.(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
			continue
		}
		n++
	}
	return n
}

func (tw *TreeWriter) renderListItem(li ast.Element, marker string, tight bool) (string, bool, error) {
	_, _, content := li.Element()

	// Detect optional GFM task list checkbox at the start of the list item.
	taskPrefix := ""
	if tw.gfm {
		var stripped []ast.Node
		var checked, found bool
		stripped, checked, found = stripTaskCheckbox(content)
		if found {
			if checked {
				taskPrefix = "[x]"
			} else {
				taskPrefix = "[ ]"
			}
			content = stripped
		}
	}

	// Render children of <li>.
	// In tight mode, blocks must not have blank lines between them, or CommonMark
	// will promote the enclosing list to loose!
	inner, err := tw.renderBlocks(content, tight)
	if err != nil {
		return "", false, err
	}
	if tight && strings.Contains(inner, "\n\n") {
		// Blank lines inside a tight item would make the list loose.
		return "", false, nil
	}
	if taskPrefix != "" {
		if inner == "" {
			inner = taskPrefix + " "
		} else {
			inner = taskPrefix + " " + inner
		}
	}
	if inner == "" {
		return marker, true, nil
	}
	// Avoid "- ---" or "* ***" being parsed as a thematic break instead of a list item with <hr>.
	if marker == "-" && inner == "---" {
		inner = "***"
	} else if marker == "*" && inner == "***" {
		inner = "---"
	}

	indent := strings.Repeat(" ", len(marker)+1)
	lines := strings.Split(inner, "\n")
	var b strings.Builder
	b.WriteString(marker)
	b.WriteByte(' ')
	b.WriteString(lines[0])
	for _, l := range lines[1:] {
		b.WriteByte('\n')
		if l != "" {
			b.WriteString(indent)
			b.WriteString(l)
		}
	}
	return b.String(), true, nil
}

// stripTaskCheckbox recognizes GFM task list HTML emitted by goldmark/cmark-gfm:
//   <li><input checked="" disabled="" type="checkbox"> text</li>
// or inside a loose <p>:
//   <li><p><input checked="" disabled="" type="checkbox"> text</p></li>
func stripTaskCheckbox(nodes []ast.Node) ([]ast.Node, bool, bool) {
	// Trim leading whitespace text nodes.
	idx := 0
	for idx < len(nodes) {
		if t, ok := nodes[idx].(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
			idx++
			continue
		}
		break
	}
	if idx >= len(nodes) {
		return nodes, false, false
	}
	if el, ok := nodes[idx].(ast.Element); ok {
		name, attrs, c := el.Element()
		if name == "input" {
			if checked, ok := isTaskCheckboxInput(attrs); ok && len(c) == 0 {
				rest := trimLeadingSingleSpace(nodes[idx+1:])
				return rest, checked, true
			}
		}
		if name == "p" && len(attrs) == 0 && len(c) > 0 {
			if inp, ok := c[0].(ast.Element); ok {
				iname, iattrs, ic := inp.Element()
				if iname == "input" && len(ic) == 0 {
					if checked, ok := isTaskCheckboxInput(iattrs); ok {
						newPContent := trimLeadingSingleSpace(c[1:])
						out := make([]ast.Node, 0, len(nodes))
						out = append(out, nodes[:idx]...)
						out = append(out, ast.NewElement("p", newPContent...))
						out = append(out, nodes[idx+1:]...)
						return out, checked, true
					}
				}
			}
		}
	}
	return nodes, false, false
}

func isTaskCheckboxInput(attrs []ast.Attribute) (checked bool, ok bool) {
	hasType := false
	hasDisabled := false
	for _, a := range attrs {
		k, v := a.Attribute()
		val := nodesPlainText(v)
		switch k {
		case "type":
			if val != "checkbox" {
				return false, false
			}
			hasType = true
		case "disabled":
			hasDisabled = true
		case "checked":
			checked = true
		default:
			return false, false
		}
	}
	return checked, hasType && hasDisabled
}

func trimLeadingSingleSpace(nodes []ast.Node) []ast.Node {
	if len(nodes) == 0 {
		return nodes
	}
	if t, ok := nodes[0].(ast.Text); ok {
		s := t.Text()
		if strings.HasPrefix(s, " ") {
			out := make([]ast.Node, 0, len(nodes))
			if len(s) > 1 {
				out = append(out, ast.NewText(s[1:]))
			}
			out = append(out, nodes[1:]...)
			return out
		}
	}
	return nodes
}

func (tw *TreeWriter) renderGFMTable(elt ast.Element) (string, bool, error) {
	_, attrs, content := elt.Element()
	if len(attrs) > 0 {
		return "", false, nil
	}
	var thead, tbody ast.Element
	for _, n := range content {
		if t, ok := n.(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
			continue
		}
		el, ok := n.(ast.Element)
		if !ok {
			return "", false, nil
		}
		name, eattrs, _ := el.Element()
		if len(eattrs) > 0 {
			return "", false, nil
		}
		switch name {
		case "thead":
			if thead != nil {
				return "", false, nil
			}
			thead = el
		case "tbody":
			if tbody != nil {
				return "", false, nil
			}
			tbody = el
		default:
			return "", false, nil
		}
	}
	if thead == nil {
		return "", false, nil
	}

	headRows, ok := extractTableRows(thead, "th")
	if !ok || len(headRows) != 1 || len(headRows[0]) == 0 {
		return "", false, nil
	}
	numCols := len(headRows[0])
	aligns := make([]string, numCols)
	headerCells := make([]string, numCols)
	for i, cell := range headRows[0] {
		align, ok := extractCellAlign(cell)
		if !ok {
			return "", false, nil
		}
		aligns[i] = align
		rendered, ok, err := tw.renderTableCell(cell)
		if err != nil {
			return "", false, err
		}
		if !ok {
			return "", false, nil
		}
		headerCells[i] = rendered
	}

	var bodyRows [][]string
	if tbody != nil {
		rawBody, ok := extractTableRows(tbody, "td")
		if !ok {
			return "", false, nil
		}
		for _, row := range rawBody {
			if len(row) != numCols {
				return "", false, nil
			}
			cells := make([]string, numCols)
			for i, cell := range row {
				align, ok := extractCellAlign(cell)
				if !ok || align != aligns[i] {
					return "", false, nil
				}
				rendered, ok, err := tw.renderTableCell(cell)
				if err != nil {
					return "", false, err
				}
				if !ok {
					return "", false, nil
				}
				cells[i] = rendered
			}
			bodyRows = append(bodyRows, cells)
		}
	}

	var b strings.Builder
	writeTableRow(&b, headerCells)
	b.WriteByte('\n')
	delims := make([]string, numCols)
	for i, a := range aligns {
		switch a {
		case "left":
			delims[i] = ":---"
		case "center":
			delims[i] = ":---:"
		case "right":
			delims[i] = "---:"
		default:
			delims[i] = "---"
		}
	}
	writeTableRow(&b, delims)
	for _, row := range bodyRows {
		b.WriteByte('\n')
		writeTableRow(&b, row)
	}
	return b.String(), true, nil
}

func extractTableRows(section ast.Element, cellTag string) ([][]ast.Element, bool) {
	_, _, content := section.Element()
	var rows [][]ast.Element
	for _, n := range content {
		if t, ok := n.(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
			continue
		}
		tr, ok := n.(ast.Element)
		if !ok {
			return nil, false
		}
		name, attrs, trContent := tr.Element()
		if name != "tr" || len(attrs) > 0 {
			return nil, false
		}
		var cells []ast.Element
		for _, cn := range trContent {
			if t, ok := cn.(ast.Text); ok && strings.TrimSpace(t.Text()) == "" {
				continue
			}
			cell, ok := cn.(ast.Element)
			if !ok {
				return nil, false
			}
			cname, _, _ := cell.Element()
			if cname != cellTag {
				return nil, false
			}
			cells = append(cells, cell)
		}
		rows = append(rows, cells)
	}
	return rows, true
}

func extractCellAlign(cell ast.Element) (string, bool) {
	_, attrs, _ := cell.Element()
	if len(attrs) == 0 {
		return "", true
	}
	if len(attrs) > 1 {
		return "", false
	}
	k, v := attrs[0].Attribute()
	val := strings.TrimSpace(nodesPlainText(v))
	switch k {
	case "align":
		switch val {
		case "left", "center", "right":
			return val, true
		}
	case "style":
		switch val {
		case "text-align:left", "text-align: left", "text-align:left;", "text-align: left;":
			return "left", true
		case "text-align:center", "text-align: center", "text-align:center;", "text-align: center;":
			return "center", true
		case "text-align:right", "text-align: right", "text-align:right;", "text-align: right;":
			return "right", true
		}
	}
	return "", false
}

func (tw *TreeWriter) renderTableCell(cell ast.Element) (string, bool, error) {
	_, _, content := cell.Element()
	s, ok, err := tw.renderInlineNodes(content, inlineCtx{inTableCell: true})
	if err != nil || !ok {
		return "", false, err
	}
	if strings.ContainsAny(s, "\r\n") || hasLeadingOrTrailingSpaceTab(s) {
		return "", false, nil
	}
	return s, true, nil
}

func writeTableRow(b *strings.Builder, cells []string) {
	b.WriteString("|")
	for _, c := range cells {
		b.WriteByte(' ')
		b.WriteString(c)
		b.WriteString(" |")
	}
}

// =========================================================================
// Inline rendering
// =========================================================================

type inlineCtx struct {
	inLink      bool
	inHeading   bool
	inTableCell bool
}

func (tw *TreeWriter) renderInlineNodes(ns []ast.Node, ctx inlineCtx) (string, bool, error) {
	// Pre-collect plain-text boundaries for CommonMark delimiter flanking checks.
	var b strings.Builder
	for i, n := range ns {
		// Compute immediate neighboring runes for flanking validation.
		var prevRune, nextRune rune
		if cur := b.String(); len(cur) > 0 {
			prevRune, _ = utf8.DecodeLastRuneInString(cur)
		}
		if i+1 < len(ns) {
			nextRune = firstRuneOfNode(ns[i+1])
		}

		switch v := n.(type) {
		case ast.Text:
			atLineStart := b.Len() == 0 || strings.HasSuffix(b.String(), "\n")
			isContinuationLine := strings.Contains(b.String(), "\n")
			nextIsBracket := false
			if i+1 < len(ns) {
				if el, ok := ns[i+1].(ast.Element); ok {
					ename, _, _ := el.Element()
					if ename == "a" {
						nextIsBracket = true
					}
				} else if nt, ok := ns[i+1].(ast.Text); ok && strings.HasPrefix(nt.Text(), "[") {
					nextIsBracket = true
				}
			}
			b.WriteString(tw.escapeInlineText(v.Text(), ctx, atLineStart, isContinuationLine, nextIsBracket))
		case ast.Reference:
			b.WriteByte('&')
			b.WriteString(v.Reference())
			b.WriteByte(';')
		case ast.Comment:
			s, err := renderRawHTMLNodes([]ast.Node{v})
			if err != nil {
				return "", false, err
			}
			b.WriteString(s)
		case ast.Element:
			name, _, _ := v.Element()
			if isBlockElement(name) {
				return "", false, nil
			}
			s, ok, err := tw.renderInlineElement(v, ctx, prevRune, nextRune)
			if err != nil {
				return "", false, err
			}
			if !ok {
				return "", false, nil
			}
			b.WriteString(s)
		default:
			return "", false, nil
		}
	}
	return b.String(), true, nil
}

func (tw *TreeWriter) renderInlineElement(elt ast.Element, ctx inlineCtx, prevRune, nextRune rune) (string, bool, error) {
	name, attrs, content := elt.Element()
	switch name {
	case "em":
		return tw.renderDelimitedInline(elt, "*", ctx, prevRune, nextRune)
	case "strong":
		return tw.renderDelimitedInline(elt, "**", ctx, prevRune, nextRune)
	case "del":
		if tw.gfm {
			return tw.renderDelimitedInline(elt, "~~", ctx, prevRune, nextRune)
		}
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	case "code":
		if len(attrs) == 0 {
			if codeText, ok := pureTextContent(content); ok && !strings.ContainsAny(codeText, "\r\n") {
				return formatInlineCode(codeText, ctx.inTableCell), true, nil
			}
		}
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	case "br":
		if len(attrs) == 0 && len(content) == 0 {
			// Use <br> inside headings, table cells, or at end of paragraph (nextRune == 0)
			// where backslash hard breaks do not apply in CommonMark.
			if ctx.inHeading || ctx.inTableCell || nextRune == 0 {
				return "<br>", true, nil
			}
			return "\\\n", true, nil
		}
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	case "a":
		if s, ok, err := tw.renderLink(elt, ctx); err != nil {
			return "", false, err
		} else if ok {
			return s, true, nil
		}
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	case "img":
		if s, ok, err := tw.renderImage(elt, ctx); err != nil {
			return "", false, err
		} else if ok {
			return s, true, nil
		}
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	default:
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	}
}

func (tw *TreeWriter) renderDelimitedInline(elt ast.Element, delim string, ctx inlineCtx, prevRune, nextRune rune) (string, bool, error) {
	_, attrs, content := elt.Element()
	if len(attrs) > 0 || len(content) == 0 {
		s, err := renderRawHTMLNodes([]ast.Node{elt})
		return s, true, err
	}
	inner, ok, err := tw.renderInlineNodes(content, ctx)
	if err != nil || !ok {
		return "", false, err
	}
	if canWrapWithDelim(inner, delim, prevRune, nextRune) {
		return delim + inner + delim, true, nil
	}
	// If '*' / '**' collides with nested emphasis delimiters, try '_' / '__'.
	alt := ""
	switch delim {
	case "*":
		alt = "_"
	case "**":
		alt = "__"
	}
	if alt != "" && canWrapWithDelim(inner, alt, prevRune, nextRune) {
		return alt + inner + alt, true, nil
	}
	s, err := renderRawHTMLNodes([]ast.Node{elt})
	return s, true, err
}

// canWrapWithDelim verifies CommonMark §6.2 left-flanking and right-flanking
// delimiter run rules so emitted *...*, **...**, _..._, __...__, or ~~...~~
// always parses back identically.
func canWrapWithDelim(inner, delim string, prevRune, nextRune rune) bool {
	if inner == "" {
		return false
	}
	d := rune(delim[0])
	first, _ := utf8.DecodeRuneInString(inner)
	last, _ := utf8.DecodeLastRuneInString(inner)

	// Avoid merging with adjacent delimiter characters (e.g. *** or ~~~~).
	if first == d || last == d || prevRune == d || nextRune == d {
		return false
	}
	// Underscore emphasis cannot open/close intraword (CommonMark §6.2).
	if d == '_' {
		if prevRune != 0 && !isUnicodeWhitespace(prevRune) && !isUnicodePunct(prevRune) {
			return false
		}
		if nextRune != 0 && !isUnicodeWhitespace(nextRune) && !isUnicodePunct(nextRune) {
			return false
		}
	}
	// Left-flanking opening delimiter:
	// (1) not followed by Unicode whitespace, and
	// (2a) not followed by a punctuation character, OR
	// (2b) followed by a punctuation character and preceded by whitespace or punctuation.
	if isUnicodeWhitespace(first) {
		return false
	}
	if isUnicodePunct(first) && prevRune != 0 && !isUnicodeWhitespace(prevRune) && !isUnicodePunct(prevRune) {
		return false
	}
	// Right-flanking closing delimiter:
	// (1) not preceded by Unicode whitespace, and
	// (2a) not preceded by a punctuation character, OR
	// (2b) preceded by a punctuation character and followed by whitespace or punctuation.
	if isUnicodeWhitespace(last) {
		return false
	}
	if isUnicodePunct(last) && nextRune != 0 && !isUnicodeWhitespace(nextRune) && !isUnicodePunct(nextRune) {
		return false
	}
	return true
}

func formatInlineCode(s string, inTableCell bool) string {
	if inTableCell {
		s = strings.ReplaceAll(s, "|", `\|`)
	}
	ticks := strings.Repeat("`", longestRun(s, '`')+1)
	needsPad := false
	if len(s) > 0 {
		if s[0] == '`' || s[len(s)-1] == '`' {
			needsPad = true
		} else if s[0] == ' ' && s[len(s)-1] == ' ' && strings.Trim(s, " ") != "" {
			needsPad = true
		}
	}
	if needsPad {
		return ticks + " " + s + " " + ticks
	}
	return ticks + s + ticks
}

func (tw *TreeWriter) renderLink(elt ast.Element, ctx inlineCtx) (string, bool, error) {
	if ctx.inLink {
		return "", false, nil
	}
	_, attrs, content := elt.Element()
	href, hasHref := "", false
	title, hasTitle := "", false
	for _, a := range attrs {
		k, v := a.Attribute()
		switch k {
		case "href":
			href = nodesPlainText(v)
			hasHref = true
		case "title":
			title = nodesPlainText(v)
			hasTitle = true
		default:
			return "", false, nil
		}
	}
	if !hasHref {
		return "", false, nil
	}
	dest, ok := formatLinkDestination(href, ctx.inTableCell)
	if !ok {
		return "", false, nil
	}
	titlePart := ""
	if hasTitle {
		tp, ok := formatLinkTitle(title, ctx.inTableCell)
		if !ok {
			return "", false, nil
		}
		titlePart = " " + tp
	}
	innerCtx := ctx
	innerCtx.inLink = true
	label, ok, err := tw.renderInlineNodes(content, innerCtx)
	if err != nil || !ok {
		return "", false, err
	}
	return "[" + label + "](" + dest + titlePart + ")", true, nil
}

func (tw *TreeWriter) renderImage(elt ast.Element, ctx inlineCtx) (string, bool, error) {
	_, attrs, content := elt.Element()
	if len(content) > 0 {
		return "", false, nil
	}
	src, hasSrc := "", false
	alt, hasAlt := "", false
	title, hasTitle := "", false
	for _, a := range attrs {
		k, v := a.Attribute()
		switch k {
		case "src":
			src = nodesPlainText(v)
			hasSrc = true
		case "alt":
			alt = nodesPlainText(v)
			hasAlt = true
		case "title":
			title = nodesPlainText(v)
			hasTitle = true
		default:
			return "", false, nil
		}
	}
	if !hasSrc || !hasAlt || strings.ContainsAny(alt, "\r\n") {
		return "", false, nil
	}
	dest, ok := formatLinkDestination(src, ctx.inTableCell)
	if !ok {
		return "", false, nil
	}
	titlePart := ""
	if hasTitle {
		tp, ok := formatLinkTitle(title, ctx.inTableCell)
		if !ok {
			return "", false, nil
		}
		titlePart = " " + tp
	}
	escapedAlt := tw.escapeInlineText(alt, ctx, false, false, false)
	return "![" + escapedAlt + "](" + dest + titlePart + ")", true, nil
}

func formatLinkDestination(dest string, inTableCell bool) (string, bool) {
	if strings.ContainsAny(dest, "\r\n") {
		return "", false
	}
	// Markdown link destinations are percent-encoded by CommonMark renderers
	// for non-ASCII and certain unsafe ASCII bytes, whereas raw HTML preserves
	// them verbatim. Fall back to raw HTML when those characters appear.
	needsAngle := dest == ""
	depth := 0
	for i := 0; i < len(dest); i++ {
		c := dest[i]
		if c >= 0x80 || c < 0x20 || c == 0x7f || c == '`' || c == '\\' || c == '"' || c == '<' || c == '>' || c == '{' || c == '}' || c == '|' || c == '^' || c == ' ' {
			return "", false
		}
		if c == '(' {
			depth++
		} else if c == ')' {
			depth--
			if depth < 0 {
				needsAngle = true
			}
		}
	}
	if depth != 0 {
		needsAngle = true
	}

	var b strings.Builder
	if needsAngle {
		b.WriteByte('<')
		for i := 0; i < len(dest); i++ {
			c := dest[i]
			if c == '&' || (inTableCell && c == '|') {
				b.WriteByte('\\')
			}
			b.WriteByte(c)
		}
		b.WriteByte('>')
		return b.String(), true
	}
	for i := 0; i < len(dest); i++ {
		c := dest[i]
		if c == '&' || (inTableCell && c == '|') {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String(), true
}

func formatLinkTitle(title string, inTableCell bool) (string, bool) {
	if strings.Contains(title, "\n\n") || strings.ContainsRune(title, '\r') {
		return "", false
	}
	if inTableCell && strings.ContainsRune(title, '\n') {
		return "", false
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(title); i++ {
		c := title[i]
		if c == '\\' || c == '"' || c == '&' || (inTableCell && c == '|') {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	b.WriteByte('"')
	return b.String(), true
}

func (tw *TreeWriter) escapeInlineText(s string, ctx inlineCtx, atLineStart, isContinuation, nextIsBracket bool) string {
	var b strings.Builder
	b.Grow(len(s))
	lineStart := atLineStart
	contLine := isContinuation
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if lineStart {
			lineStart = false
			if r == '#' || r == '>' || r == '+' || r == '-' || r == '|' || (r == '=' && contLine) {
				b.WriteByte('\\')
				b.WriteRune(r)
				i += size
				continue
			}
			// Ordered list marker at line start: 1-9 digits followed by '.' or ')' and space/tab/EOL.
			if r >= '0' && r <= '9' {
				j := i
				for j < len(s) && j-i < 9 && s[j] >= '0' && s[j] <= '9' {
					j++
				}
				if j < len(s) && (s[j] == '.' || s[j] == ')') {
					if j+1 == len(s) || s[j+1] == ' ' || s[j+1] == '\t' || s[j+1] == '\n' {
						b.WriteString(s[i:j])
						b.WriteByte('\\')
						b.WriteByte(s[j])
						i = j + 1
						continue
					}
				}
			}
		}
		if r == '\n' {
			b.WriteByte('\n')
			lineStart = true
			contLine = true
			i += size
			continue
		}
		switch r {
		case '\\', '`', '*', '[', ']', '<':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '~':
			if tw.gfm {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '_':
			// CommonMark §6.2: intraword '_' between alphanumerics does not open/close emphasis.
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			next, _ := utf8.DecodeRuneInString(s[i+size:])
			if !(i > 0 && i+size < len(s) && isAlnum(prev) && isAlnum(next)) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '&':
			if looksLikeEntityStart(s[i:]) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '!':
			if (i+size < len(s) && s[i+size] == '[') || (i+size == len(s) && nextIsBracket) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '|':
			if ctx.inTableCell {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case ':':
			// Prevent GFM Linkify from auto-linking literal http://, https://, ftp://, mailto:
			if tw.gfm && looksLikeAutolinkColon(s, i) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '.':
			// Prevent GFM Linkify from auto-linking literal www.example.com
			if tw.gfm && looksLikeWWWDot(s, i) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		case '@':
			// Prevent GFM Linkify from auto-linking literal user@example.com
			if tw.gfm && i > 0 && i+size < len(s) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

func looksLikeEntityStart(s string) bool {
	if len(s) < 3 || s[0] != '&' {
		return false
	}
	if s[1] == '#' {
		return true
	}
	for i := 1; i < len(s) && i <= 32; i++ {
		c := s[i]
		if c == ';' {
			return i > 1
		}
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return false
}

func looksLikeAutolinkColon(s string, idx int) bool {
	rest := s[idx:]
	if strings.HasPrefix(rest, "://") {
		return true
	}
	if idx >= 6 && strings.EqualFold(s[idx-6:idx], "mailto") {
		return true
	}
	return false
}

func looksLikeWWWDot(s string, idx int) bool {
	return idx >= 3 && strings.EqualFold(s[idx-3:idx], "www")
}

// =========================================================================
// Raw HTML fallback helpers
// =========================================================================

func renderRawHTMLNodes(ns []ast.Node) (string, error) {
	var buf bytes.Buffer
	if err := mhtml.NewTreeWriter(&buf).WriteAST(ns); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func renderRawHTMLBlock(elt ast.Element) (string, error) {
	s, err := renderRawHTMLNodes([]ast.Node{elt})
	if err != nil {
		return "", err
	}
	// Encode newlines inside the opening start tag as &#10;/&#13; so CommonMark
	// HTML block type 7 sees a single-line opening tag.
	if gt := strings.IndexByte(s, '>'); gt > 0 && strings.ContainsAny(s[:gt], "\r\n") {
		openTag := strings.ReplaceAll(s[:gt], "\r", "&#13;")
		openTag = strings.ReplaceAll(openTag, "\n", "&#10;")
		s = openTag + s[gt:]
	}
	// CommonMark §4.6 HTML block types 6/7 terminate on blank lines (\n\n).
	// Type 1 elements (pre, script, style, textarea) may legally contain blank lines.
	name, _, _ := elt.Element()
	if !isType1RawHTMLBlock(name) && strings.Contains(s, "\n\n") {
		// Encode blank-line newlines inside non-type-1 HTML blocks using &#10;
		// to prevent CommonMark from splitting the HTML block at blank lines.
		for strings.Contains(s, "\n\n") {
			s = strings.ReplaceAll(s, "\n\n", "\n&#10;")
		}
	}
	return s, nil
}

func isType1RawHTMLBlock(name string) bool {
	switch name {
	case "pre", "script", "style", "textarea":
		return true
	}
	return false
}

// =========================================================================
// Utility helpers
// =========================================================================

func isBlockElement(name string) bool {
	switch name {
	case "address", "article", "aside", "base", "basefont", "blockquote", "body",
		"caption", "center", "col", "colgroup", "dd", "details", "dialog", "dir",
		"div", "dl", "dt", "fieldset", "figcaption", "figure", "footer", "form",
		"frame", "frameset", "h1", "h2", "h3", "h4", "h5", "h6", "head", "header",
		"hr", "html", "iframe", "legend", "li", "link", "main", "menu", "menuitem",
		"nav", "noframes", "ol", "optgroup", "option", "p", "param", "pre",
		"script", "search", "section", "style", "summary", "table", "tbody", "td",
		"textarea", "tfoot", "th", "thead", "title", "tr", "track", "ul":
		return true
	}
	return false
}

func isPureTextNodes(ns []ast.Node) bool {
	for _, n := range ns {
		if _, ok := n.(ast.Text); !ok {
			return false
		}
	}
	return len(ns) > 0
}

func isAllWhitespaceNodes(ns []ast.Node) bool {
	for _, n := range ns {
		t, ok := n.(ast.Text)
		if !ok || strings.TrimSpace(t.Text()) != "" {
			return false
		}
	}
	return true
}

func hasLeadingOrTrailingSpaceTab(s string) bool {
	if s == "" {
		return false
	}
	first := s[0]
	last := s[len(s)-1]
	return first == ' ' || first == '\t' || last == ' ' || last == '\t'
}

func pureTextContent(ns []ast.Node) (string, bool) {
	var b strings.Builder
	for _, n := range ns {
		t, ok := n.(ast.Text)
		if !ok {
			return "", false
		}
		b.WriteString(t.Text())
	}
	return b.String(), true
}

func nodesPlainText(ns []ast.Node) string {
	var b strings.Builder
	for _, n := range ns {
		switch v := n.(type) {
		case ast.Text:
			b.WriteString(v.Text())
		case ast.Reference:
			b.WriteByte('&')
			b.WriteString(v.Reference())
			b.WriteByte(';')
		default:
			b.WriteString(fmt.Sprint(v))
		}
	}
	return b.String()
}

func longestRun(s string, ch byte) int {
	best, cur := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == ch {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}

func firstRuneOfNode(n ast.Node) rune {
	switch v := n.(type) {
	case ast.Text:
		if v.Text() == "" {
			return 0
		}
		r, _ := utf8.DecodeRuneInString(v.Text())
		return r
	case ast.Element:
		name, _, content := v.Element()
		if name == "br" {
			return '\n'
		}
		for _, c := range content {
			if r := firstRuneOfNode(c); r != 0 {
				return r
			}
		}
		return '<'
	case ast.Reference:
		return '&'
	case ast.Comment:
		return '<'
	}
	return 0
}

func isUnicodeWhitespace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || unicode.Is(unicode.Zs, r)
}

func isUnicodePunct(r rune) bool {
	return unicode.IsPunct(r) || unicode.IsSymbol(r)
}

func isAlnum(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
