h1{id=minml-01-specification}[MinML 0.1 specification]

p[a{href=https://bford.info/2022/12/28/minml/}[MinML]
is a minimalistic, directly human-readable and writable markup syntax
based on HTML, XML, and
a{href=https://bford.info/2023/01/02/matchertext/}[matchertext].
This document specifies MinML parsing
and output to HTML or XML.
The specification is preliminary and expected to evolve.]

h2{id=invoking}[Invoking the transformation]

p[>
The invoker chooses the target format, HTML or XML,
and whether to serialize a full document or a fragment.
For
a{href=https://html.spec.whatwg.org/multipage/parsing.html#parsing-html-fragments}[HTML fragments],
the invoker supplies the context element.
For
a{href=https://www.w3.org/TR/xml-names/}[namespace-aware XML fragments],
the invoker supplies in-scope namespace bindings.
Reverse transformation is experimental and can lose information.
<]

h2{id=source}[Source text]

p[Source input is UTF-8.
Ignore one initial UTF-8 byte order mark and report malformed UTF-8.
The ASCII
a{href=https://bford.info/2023/01/02/matchertext/}[matchers]
code[+[()]], code[+[[]]], and code[+[{}]]
must nest correctly throughout the source,
including in verbatim payloads:
report unmatched or mismatched delimiters.
Preserve line endings except where a space trimmer (below) consumes them.
Whitespace consists of space, tab, LF, and CR.]

h2{id=elements-and-attributes}[Elements and attributes]

p[An element has the form code[em[name][em[content]]]
or code[em[name]{em[attributes]}[em[content]]].
These parts are directly adjacent.
The em[name] is usually an HTML or XML element name;
em[content] is a sequence of markup and text and may be empty.]

p[When parsing,
scan back from an opening code[[[<]]] or code[[{<}]]
over the preceding run of characters
other than whitespace or matchers.
If the run begins with code[+[<]],
leave it in the surrounding text.
A nonempty remainder is the em[starter].
MinML handles certain special starters as described below,
otherwise treating it as an element name.
The selected target determines which element names are valid.
If an ordinary starter opens an attribute block,
a content block must immediately follow it.]

p[An attribute block contains zero or more attributes separated by whitespace.
Leading and trailing whitespace are allowed.
To MinML,
an attribute name is any nonempty run
excluding whitespace, matchers, or code[=].
Invalid attribute names may be passed to the target.
The name may stand alone or be followed immediately by code[=] and a value.
A leading code[[[<]]] after code[=] quotes a value through its matching code[[[>]]].
Otherwise the value ends at the first whitespace outside nested pairs
or at the end of the block.
Thus code[a], code[a=], and code[+[a=[]]]
all denote a present attribute with an empty value.
Parse attribute values in a text-only context
that recognizes character references but not elements.
Retain every attribute occurrence in order,
leaving duplicate checking for the target.]

h2{id=special-starters-and-references}[Special starters and references]

p[Each special starter takes a square-bracketed body.
An attribute block on a special starter is a syntax error.]

table[
  thead[tr[th[Form]th[Meaning]]]
  tbody[
    tr[td[code[+ <[em[text]]]]td[Verbatim em[text] containing no markup]]
    tr[td[code[- <[em[text]]]]td[Comment, may be empty]]
    tr[td[code[! <[em[body]]]]td[Target declaration code[<! <em[body]>]]]
    tr[td[code[? <[em[body]]]]td[Target processing instruction code[<? <em[body]?>]]]
    tr[td[code[" <[em[content]]]]td[Surround em[content] by matching double quotes]]
    tr[td[code[' <[em[content]]]]td[Surround em[content] by matching single quotes]]
  ]
]

p[The bodies of code[-], code[!], and code[?] are verbatim,
copied to the HTML/XML output unchanged.]

p[For a square bracket pair that serves
neither as a construct body nor as a quoted attribute value,
test its original body for a character reference.
A named reference body matches code[+[[A-Za-z][A-Za-z0-9]*]]
and serializes as code[+[&name;]]
whether or not the name is defined.
Other names, such as code[+[[product-name]]],
stay literal even if the XML document declares a matching entity.]

p[A numeric reference body contains code[#]
and one or more ASCII decimal digits,
or lowercase code[#x] and one or more ASCII hexadecimal digits
(code[0]+[–]code[9], code[A]+[–]code[F], or code[a]+[–]code[f]).
Emit the original body inside code[+[&]] and code[;].
A spelling with uppercase code[#X] stays literal.
Exact a{href=#symbolic-reference-table}[symbolic references],
including visual matcher escapes, each represent one Unicode character.]

p[A pair with no syntactic role keeps its delimiters as text.
Its interior is parsed in the enclosing context.
For example, code[+[([amp])]] contains a reference between literal parentheses.]

h2{id=whitespace-and-precedence}[Whitespace trimming and precedence]

p[Recognize constructs and references from the source before removing whitespace.
The removal never creates new syntax.]

ul[
  li[A code[+[<]] consumes itself and a nonempty whitespace run
	immediately to its left when it immediately precedes a bracketed construct,
	including its starter if present,
	or a closing square or curly bracket from inside the pair.]
  li[A code[+[>]] consumes itself and a nonempty whitespace run
	immediately to its right when it immediately follows
	an opening or closing square or curly bracket.]
  li[When both markers share an eligible run, consume both.
	Other whitespace and text are preserved.
	Parentheses supply no trimming boundary of their own.]
]

p[Literal square and curly pairs supply both inner and outer trimming boundaries.
Bracket-quoted attribute values supply inner trimming boundaries.
Trimming applies outside standalone references and verbatim constructs.
Their bodies stay intact.
Attribute separators and the adjacency
between an attribute block and a content block follow the element grammar.
In code[+[[> star <]]], the brackets are literal
and trimming leaves the text code[+[[star]]].]

h2{id=serialization}[Output serialization]

p[Emit the supplied markup subject to the checks in this section.
The target parser determines the resulting element tree.
An XML document has one root element.
Serialize fragments in the caller's context.
Emit declarations and processing instructions from the source
using the specified wrappers and the original body.
The target governs their placement and validity.]

p[Preserve attribute values.
a{href=https://html.spec.whatwg.org/multipage/syntax.html#syntax}[HTML]
may serialize an empty value as a bare name;
XML always uses an explicit value.
Pass attributes through in source order even if they are duplicates.]

p[Serialize text so the target parser recovers its value.
Escape text in ordinary HTML content.
In HTML code[script] and code[style],
follow the target's
a{href=https://html.spec.whatwg.org/multipage/syntax.html#restrictions-on-the-contents-of-raw-text-and-escapable-raw-text-elements}[text rules]
and reject content that would interfere with the closing tag.
XML output may use escaped text or
a{href=https://www.w3.org/TR/xml/#sec-cdata-sect}[CDATA]
where allowed,
splitting sections as needed.
Emit each comment with its body unchanged.
Report a serialization error when a name, comment,
or other construct cannot be represented in its target context.
Named and numeric references pass through for the target to interpret.
An undeclared entity or invalid numeric value
can cause the target to reject the output.
Target parsing also governs line-ending normalization.
Full vocabulary or schema validation belongs to target-format tools.]


h2{id=examples}[Examples]

p[The table shows one possible serialization.
HTML examples use a fragment with a code[body] context.
The MinML serializer reports output errors.]

table[
  thead[tr[th[MinML]th[Target]th[Resulting output]]]
  tbody[
    tr[td[code[+[bee <em[yoo]> tiful]]]td[HTML]td[code[+[bee<em>yoo</em>tiful]]]]
    tr[td[code[+[div[<p[]]]]]td[HTML]td[code[+[<div>&lt;<p></p></div>]]]]
    tr[td[code[+[[> star <]]]]td[HTML or XML fragment]td[Literal text code[+[[star]]]]]
    tr[td[code[+[x <[amp]]]]td[HTML]td[code[+[x&amp;]]]]
    tr[td[code[+[p{title=[> x <]}[]]]]td[HTML]td[code[+[<p title="x"></p>]]]]
    tr[td[code[+[p{title=[[amp]]}[]]]]td[HTML]td[code[+[<p title="&amp;"></p>]]]]
    tr[td[code[+[button{disabled}[Save]]]]td[HTML]td[code[+[<button disabled="">Save</button>]]]]
    tr[td[code[+[p[+[<b>x</b>]]]]]td[HTML]td[code[+[<p>&lt;b&gt;x&lt;/b&gt;</p>]]]]
    tr[td[code[+[script[+[if (a < b) f()]]]]]td[HTML]td[code[+[<script>if (a < b) f()</script>]]]]
    tr[td[code[+[?[xml version="1.0"]doc[]]]]td[XML document]td[code[+[<?xml version="1.0"?><doc/>]]]]
    tr[td[code[+[-[a--b]]]]td[HTML]td[code[+[<!--a--b-->]]]]
    tr[td[code[+[p[div[x]]]]]td[HTML]td[code[+[<p><div>x</div></p>]]]]
    tr[td[code[+[doc[[bogus]]]]]td[XML document]td[code[+[<doc>&bogus;</doc>]] (XML rejects an undeclared code[bogus])]]
    tr[td[code[[(<)][[<]][(>)][[>]]]]td[Either]td[Syntax error]]
  ]
]

h2{id=symbolic-reference-table}[Symbolic reference table]

p[A vertical bar in a spelling is literal, as in code[+[[|--]]].]

h3{id=matchertext-convenience-escapes}[Matchertext convenience escapes]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[(<)]]]]td[code[[(<)]]]td[code[U+0028]]]
    tr[td[code[+[[(>)]]]]td[code[[(>)]]]td[code[U+0029]]]
    tr[td[code[+[[[<]]]]]td[code[[[<]]]]td[code[U+005B]]]
    tr[td[code[+[[[>]]]]]td[code[[[>]]]]td[code[U+005D]]]
    tr[td[code[+[[{<}]]]]td[code[[{<}]]]td[code[U+007B]]]
    tr[td[code[+[[{>}]]]]td[code[[{>}]]]td[code[U+007D]]]
  ]
]

h3{id=punctuation}[Punctuation]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[--]]]]td[code[–]]td[code[U+2013]]]
    tr[td[code[+[[---]]]]td[code[—]]td[code[U+2014]]]
  ]
]

h3{id=basic-mathematical-symbols}[Basic mathematical symbols]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[+-]]]]td[code[±]]td[code[U+00B1]]]
    tr[td[code[+[[-+]]]]td[code[∓]]td[code[U+2213]]]
    tr[td[code[+[[.]]]]td[code[⋅]]td[code[U+22C5]]]
    tr[td[code[+[[2rt]]]]td[code[√]]td[code[U+221A]]]
    tr[td[code[+[[3rt]]]]td[code[∛]]td[code[U+221B]]]
    tr[td[code[+[[4rt]]]]td[code[∜]]td[code[U+221C]]]
  ]
]

h3{id=comparison-operators}[Comparison operators]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[<=]]]]td[code[≤]]td[code[U+2264]]]
    tr[td[code[+[[>=]]]]td[code[≥]]td[code[U+2265]]]
    tr[td[code[+[[<>]]]]td[code[≶]]td[code[U+2276]]]
    tr[td[code[+[[><]]]]td[code[≷]]td[code[U+2277]]]
    tr[td[code[+[[<<]]]]td[code[≪]]td[code[U+226A]]]
    tr[td[code[+[[>>]]]]td[code[≫]]td[code[U+226B]]]
    tr[td[code[+[[<<<]]]]td[code[⋘]]td[code[U+22D8]]]
    tr[td[code[+[[>>>]]]]td[code[⋙]]td[code[U+22D9]]]
    tr[td[code[+[[~~]]]]td[code[≈]]td[code[U+2248]]]
    tr[td[code[+[[~~=]]]]td[code[≊]]td[code[U+224A]]]
  ]
]

h3{id=negated-comparison-operators}[Negated comparison operators]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[/=]]]]td[code[≠]]td[code[U+2260]]]
    tr[td[code[+[[/<]]]]td[code[≮]]td[code[U+226E]]]
    tr[td[code[+[[/>]]]]td[code[≯]]td[code[U+226F]]]
    tr[td[code[+[[/<=]]]]td[code[≰]]td[code[U+2270]]]
    tr[td[code[+[[/>=]]]]td[code[≱]]td[code[U+2271]]]
    tr[td[code[+[[/<>]]]]td[code[≸]]td[code[U+2278]]]
    tr[td[code[+[[/><]]]]td[code[≹]]td[code[U+2279]]]
    tr[td[code[+[[/~~]]]]td[code[≉]]td[code[U+2249]]]
  ]
]

h3{id=common-mathematical-arrows}[Common mathematical arrows]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[<--]]]]td[code[←]]td[code[U+2190]]]
    tr[td[code[+[[-->]]]]td[code[→]]td[code[U+2192]]]
    tr[td[code[+[[<->]]]]td[code[↔]]td[code[U+2194]]]
    tr[td[code[+[[<==]]]]td[code[⇐]]td[code[U+21D0]]]
    tr[td[code[+[[==>]]]]td[code[⇒]]td[code[U+21D2]]]
    tr[td[code[+[[<=>]]]]td[code[⇔]]td[code[U+21D4]]]
    tr[td[code[+[[<---]]]]td[code[⟵]]td[code[U+27F5]]]
    tr[td[code[+[[--->]]]]td[code[⟶]]td[code[U+27F6]]]
    tr[td[code[+[[<-->]]]]td[code[⟷]]td[code[U+27F7]]]
    tr[td[code[+[[<===]]]]td[code[⟸]]td[code[U+27F8]]]
    tr[td[code[+[[===>]]]]td[code[⟹]]td[code[U+27F9]]]
    tr[td[code[+[[<==>]]]]td[code[⟺]]td[code[U+27FA]]]
  ]
]

h3{id=arrows-with-stroke}[Arrows with stroke]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[/<--]]]]td[code[↚]]td[code[U+219A]]]
    tr[td[code[+[[/-->]]]]td[code[↛]]td[code[U+219B]]]
    tr[td[code[+[[/<->]]]]td[code[↮]]td[code[U+21AE]]]
    tr[td[code[+[[/<==]]]]td[code[⇍]]td[code[U+21CD]]]
    tr[td[code[+[[/==>]]]]td[code[⇏]]td[code[U+21CF]]]
    tr[td[code[+[[/<=>]]]]td[code[⇎]]td[code[U+21CE]]]
  ]
]

h3{id=tacks}[Tacks]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[|--]]]]td[code[⊢]]td[code[U+22A2]]]
    tr[td[code[+[[--|]]]]td[code[⊣]]td[code[U+22A3]]]
    tr[td[code[+[[|-]]]]td[code[⊦]]td[code[U+22A6]]]
    tr[td[code[+[[|=]]]]td[code[⊧]]td[code[U+22A7]]]
    tr[td[code[+[[|==]]]]td[code[⊨]]td[code[U+22A8]]]
    tr[td[code[+[[||-]]]]td[code[⊩]]td[code[U+22A9]]]
    tr[td[code[+[[||=]]]]td[code[⊫]]td[code[U+22AB]]]
  ]
]

h3{id=tacks-with-stroke}[Tacks with stroke]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[/|--]]]]td[code[⊬]]td[code[U+22AC]]]
    tr[td[code[+[[/|==]]]]td[code[⊭]]td[code[U+22AD]]]
    tr[td[code[+[[/||-]]]]td[code[⊮]]td[code[U+22AE]]]
    tr[td[code[+[[/||=]]]]td[code[⊯]]td[code[U+22AF]]]
  ]
]

h3{id=vulgar-fractions}[Vulgar fractions]

table[
  thead[tr[th[MinML]th[Character]th[Code point]]]
  tbody[
    tr[td[code[+[[1/4]]]]td[code[¼]]td[code[U+00BC]]]
    tr[td[code[+[[1/2]]]]td[code[½]]td[code[U+00BD]]]
    tr[td[code[+[[3/4]]]]td[code[¾]]td[code[U+00BE]]]
    tr[td[code[+[[1/7]]]]td[code[⅐]]td[code[U+2150]]]
    tr[td[code[+[[1/9]]]]td[code[⅑]]td[code[U+2151]]]
    tr[td[code[+[[1/10]]]]td[code[⅒]]td[code[U+2152]]]
    tr[td[code[+[[1/3]]]]td[code[⅓]]td[code[U+2153]]]
    tr[td[code[+[[2/3]]]]td[code[⅔]]td[code[U+2154]]]
    tr[td[code[+[[1/5]]]]td[code[⅕]]td[code[U+2155]]]
    tr[td[code[+[[2/5]]]]td[code[⅖]]td[code[U+2156]]]
    tr[td[code[+[[3/5]]]]td[code[⅗]]td[code[U+2157]]]
    tr[td[code[+[[4/5]]]]td[code[⅘]]td[code[U+2158]]]
    tr[td[code[+[[1/6]]]]td[code[⅙]]td[code[U+2159]]]
    tr[td[code[+[[5/6]]]]td[code[⅚]]td[code[U+215A]]]
    tr[td[code[+[[1/8]]]]td[code[⅛]]td[code[U+215B]]]
    tr[td[code[+[[3/8]]]]td[code[⅜]]td[code[U+215C]]]
    tr[td[code[+[[5/8]]]]td[code[⅝]]td[code[U+215D]]]
    tr[td[code[+[[7/8]]]]td[code[⅞]]td[code[U+215E]]]
  ]
]