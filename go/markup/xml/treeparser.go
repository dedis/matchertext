package xml

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/dedis/matchertext/go/markup/ast"
)

const (
	maxEntityDepth = 16
	maxEntityBytes = 1 << 20 // 1 MiB cap against entity-expansion DoS
)

// TreeParser parses an XML stream into an abstract syntax tree (AST).
// It uses raw XML tokenization to preserve original element and attribute
// names including namespace prefixes and declarations.
type TreeParser struct {
	dec *xml.Decoder
}

// NewTreeParser creates a TreeParser to parse XML from r.
// UTF-8 BOM, UTF-16 LE/BE (with BOM), ISO-8859-1, Windows-1252, and US-ASCII
// inputs are decoded to UTF-8.
func NewTreeParser(r io.Reader) *TreeParser {
	src, alreadyUTF8 := wrapBOMReader(r)
	dec := xml.NewDecoder(src)
	dec.Strict = false
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		return charsetReader(charset, input, alreadyUTF8)
	}
	return &TreeParser{dec: dec}
}

// ParseAST parses the XML input and returns the top-level AST nodes.
func (p *TreeParser) ParseAST() ([]ast.Node, error) {
	return p.parseContent(false, "")
}

// parseContent reads AST nodes from the XML stream.
// When insideElement is true it stops at the next EndElement, which it consumes.
func (p *TreeParser) parseContent(insideElement bool, elemName string) ([]ast.Node, error) {
	var nodes []ast.Node
	for {
		tok, err := p.dec.RawToken()
		if err == io.EOF {
			if insideElement {
				return nil, fmt.Errorf("unexpected EOF inside element <%s>", elemName)
			}
			return nodes, nil
		}
		if err != nil {
			return nil, err
		}

		switch t := tok.(type) {
		case xml.CharData:
			if s := string(t); s != "" {
				nodes = append(nodes, ast.NewText(s))
			}

		case xml.Comment:
			nodes = append(nodes, ast.NewComment(string(t)))

		case xml.StartElement:
			elt, err := p.parseElement(t)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, elt)

		case xml.EndElement:
			if !insideElement {
				return nil, fmt.Errorf("unexpected end element </%s>", rawXMLName(t.Name))
			}
			return nodes, nil

		case xml.Directive:
			// Extract internal DTD general entity declarations (without loading external entities).
			if ents := parseInternalEntities(t); len(ents) > 0 {
				if p.dec.Entity == nil {
					p.dec.Entity = make(map[string]string, len(ents))
				}
				for k, v := range ents {
					if _, exists := p.dec.Entity[k]; !exists {
						p.dec.Entity[k] = v
					}
				}
			}

		case xml.ProcInst:
			// skip processing instructions
		}
	}
}

func (p *TreeParser) parseElement(start xml.StartElement) (ast.Node, error) {
	name := rawXMLName(start.Name)

	var ns []ast.Node
	for _, a := range start.Attr {
		attrName := rawXMLName(a.Name)
		ns = append(ns, ast.NewAttribute(attrName, ast.NewText(a.Value)))
	}

	content, err := p.parseContent(true, name)
	if err != nil {
		return nil, err
	}

	return ast.NewElement(name, append(ns, content...)...), nil
}

// rawXMLName formats an xml.Name as it appeared in the source.
// With RawToken(), Name.Space holds the namespace prefix (not the URI).
func rawXMLName(name xml.Name) string {
	if name.Space != "" {
		return name.Space + ":" + name.Local
	}
	return name.Local
}

// wrapBOMReader inspects the leading bytes of r to strip a UTF-8 BOM or
// transcode UTF-16 LE/BE with BOM into UTF-8 before xml.Decoder reads the prolog.
func wrapBOMReader(r io.Reader) (io.Reader, bool) {
	br := bufio.NewReader(r)
	head, _ := br.Peek(3)
	if len(head) >= 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF {
		_, _ = br.Discard(3)
		return br, true
	}
	if len(head) >= 2 {
		if head[0] == 0xFF && head[1] == 0xFE {
			_, _ = br.Discard(2)
			return newUTF16Reader(br, binary.LittleEndian), true
		}
		if head[0] == 0xFE && head[1] == 0xFF {
			_, _ = br.Discard(2)
			return newUTF16Reader(br, binary.BigEndian), true
		}
	}
	return br, false
}

func charsetReader(charset string, input io.Reader, alreadyUTF8 bool) (io.Reader, error) {
	norm := strings.ToLower(strings.TrimSpace(charset))
	switch norm {
	case "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	case "utf-16", "utf16":
		if alreadyUTF8 {
			return input, nil
		}
		return newUTF16Reader(input, binary.LittleEndian), nil
	case "utf-16le", "utf16le":
		if alreadyUTF8 {
			return input, nil
		}
		return newUTF16Reader(input, binary.LittleEndian), nil
	case "utf-16be", "utf16be":
		if alreadyUTF8 {
			return input, nil
		}
		return newUTF16Reader(input, binary.BigEndian), nil
	case "iso-8859-1", "iso_8859-1", "latin1", "latin-1", "l1":
		return &singleByteReader{r: input, cp1252: false}, nil
	case "windows-1252", "cp1252":
		return &singleByteReader{r: input, cp1252: true}, nil
	default:
		return nil, fmt.Errorf("unsupported XML charset %q", charset)
	}
}

// singleByteReader transcodes ISO-8859-1 or Windows-1252 bytes to UTF-8.
type singleByteReader struct {
	r      io.Reader
	cp1252 bool
	raw    [4096]byte
	out    []byte
}

var cp1252Table = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

func (s *singleByteReader) Read(p []byte) (int, error) {
	if len(s.out) > 0 {
		n := copy(p, s.out)
		s.out = s.out[n:]
		return n, nil
	}
	n, err := s.r.Read(s.raw[:])
	if n > 0 {
		buf := make([]byte, 0, n*2)
		for _, b := range s.raw[:n] {
			r := rune(b)
			if s.cp1252 && b >= 0x80 && b <= 0x9F {
				r = cp1252Table[b-0x80]
			}
			buf = utf8.AppendRune(buf, r)
		}
		copied := copy(p, buf)
		s.out = buf[copied:]
		if copied > 0 {
			return copied, nil
		}
	}
	return 0, err
}

// utf16Reader transcodes a UTF-16 byte stream to UTF-8.
type utf16Reader struct {
	r       io.Reader
	order   binary.ByteOrder
	raw     [4096]byte
	pending byte
	hasPend bool
	highSur uint16
	hasHigh bool
	out     []byte
}

func newUTF16Reader(r io.Reader, order binary.ByteOrder) *utf16Reader {
	return &utf16Reader{r: r, order: order}
}

func (u *utf16Reader) Read(p []byte) (int, error) {
	for len(u.out) == 0 {
		start := 0
		if u.hasPend {
			u.raw[0] = u.pending
			start = 1
			u.hasPend = false
		}
		n, err := u.r.Read(u.raw[start:])
		total := start + n
		if total < 2 {
			if total == 1 && err == nil {
				u.pending = u.raw[0]
				u.hasPend = true
				continue
			}
			if u.hasHigh {
				u.out = utf8.AppendRune(u.out, utf8.RuneError)
				u.hasHigh = false
				break
			}
			if err != nil {
				return 0, err
			}
			return 0, io.EOF
		}
		even := total &^ 1
		if total%2 == 1 {
			u.pending = u.raw[total-1]
			u.hasPend = true
		}
		buf := make([]byte, 0, even*2)
		for i := 0; i < even; i += 2 {
			code := u.order.Uint16(u.raw[i : i+2])
			if u.hasHigh {
				if code >= 0xDC00 && code <= 0xDFFF {
					buf = utf8.AppendRune(buf, utf16.DecodeRune(rune(u.highSur), rune(code)))
					u.hasHigh = false
					continue
				}
				buf = utf8.AppendRune(buf, utf8.RuneError)
				u.hasHigh = false
			}
			if code >= 0xD800 && code <= 0xDBFF {
				u.highSur = code
				u.hasHigh = true
			} else if code >= 0xDC00 && code <= 0xDFFF {
				buf = utf8.AppendRune(buf, utf8.RuneError)
			} else {
				buf = utf8.AppendRune(buf, rune(code))
			}
		}
		u.out = buf
		if len(u.out) == 0 && err != nil {
			return 0, err
		}
	}
	n := copy(p, u.out)
	u.out = u.out[n:]
	return n, nil
}

// parseInternalEntities parses internal general entity declarations
// (<!ENTITY name "value">) from a DOCTYPE directive's internal subset.
// Parameter entities (% ...) and external entities (SYSTEM / PUBLIC) are ignored.
func parseInternalEntities(directive []byte) map[string]string {
	lb := bytes.IndexByte(directive, '[')
	rb := bytes.LastIndexByte(directive, ']')
	if lb < 0 || rb <= lb {
		return nil
	}
	sub := directive[lb+1 : rb]
	raw := make(map[string]string)

	for i := 0; i < len(sub); {
		if bytes.HasPrefix(sub[i:], []byte("<!--")) {
			end := bytes.Index(sub[i+4:], []byte("-->"))
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		if !bytes.HasPrefix(sub[i:], []byte("<!ENTITY")) {
			i++
			continue
		}
		pos := i + len("<!ENTITY")
		if pos >= len(sub) || !IsSpace(sub[pos]) {
			i = pos
			continue
		}
		for pos < len(sub) && IsSpace(sub[pos]) {
			pos++
		}
		// Skip parameter entities (<!ENTITY % ...>)
		if pos >= len(sub) || sub[pos] == '%' {
			i = pos
			continue
		}
		nameStart := pos
		for pos < len(sub) && !IsSpace(sub[pos]) && sub[pos] != '>' {
			pos++
		}
		name := string(sub[nameStart:pos])
		for pos < len(sub) && IsSpace(sub[pos]) {
			pos++
		}
		if pos >= len(sub) || (sub[pos] != '"' && sub[pos] != '\'') {
			// External entity (SYSTEM / PUBLIC) or malformed; skip
			i = pos
			continue
		}
		quote := sub[pos]
		pos++
		valStart := pos
		for pos < len(sub) && sub[pos] != quote {
			pos++
		}
		if pos >= len(sub) {
			break
		}
		val := string(sub[valStart:pos])
		if name != "" {
			if _, exists := raw[name]; !exists {
				raw[name] = val
			}
		}
		i = pos + 1
	}

	if len(raw) == 0 {
		return nil
	}

	resolved := make(map[string]string, len(raw))
	for name, val := range raw {
		if exp, ok := expandEntityValue(val, raw, 0); ok {
			resolved[name] = exp
		}
	}
	return resolved
}

func expandEntityValue(val string, defs map[string]string, depth int) (string, bool) {
	if depth > maxEntityDepth {
		return "", false
	}
	var out strings.Builder
	for i := 0; i < len(val); {
		amp := strings.IndexByte(val[i:], '&')
		if amp < 0 {
			out.WriteString(val[i:])
			break
		}
		out.WriteString(val[i : i+amp])
		refStart := i + amp + 1
		semi := strings.IndexByte(val[refStart:], ';')
		if semi < 0 {
			out.WriteString(val[i+amp:])
			break
		}
		ref := val[refStart : refStart+semi]
		i = refStart + semi + 1

		var repl string
		switch {
		case ref == "lt":
			repl = "<"
		case ref == "gt":
			repl = ">"
		case ref == "amp":
			repl = "&"
		case ref == "quot":
			repl = `"`
		case ref == "apos":
			repl = "'"
		case strings.HasPrefix(ref, "#"):
			r, ok := parseCharRef(ref)
			if !ok {
				repl = "&" + ref + ";"
			} else {
				repl = string(r)
			}
		default:
			if subVal, ok := defs[ref]; ok {
				exp, ok := expandEntityValue(subVal, defs, depth+1)
				if !ok {
					return "", false
				}
				repl = exp
			} else {
				repl = "&" + ref + ";"
			}
		}
		if out.Len()+len(repl) > maxEntityBytes {
			return "", false
		}
		out.WriteString(repl)
	}
	return out.String(), true
}

func parseCharRef(ref string) (rune, bool) {
	if len(ref) < 2 || ref[0] != '#' {
		return 0, false
	}
	digits, base := ref[1:], 10
	if digits[0] == 'x' || digits[0] == 'X' {
		digits, base = digits[1:], 16
	}
	n, err := strconv.ParseUint(digits, base, 32)
	if err != nil || !IsChar(rune(n)) {
		return 0, false
	}
	return rune(n), true
}
