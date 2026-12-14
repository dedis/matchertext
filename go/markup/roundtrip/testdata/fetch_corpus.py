#!/usr/bin/env python3
"""Fetch or refresh the real-world SVG, XML, and Markdown round-trip corpus."""
import argparse
import os
import ssl
import sys
import urllib.request

TARGETS = {
    'svg': [
        ('icon_feather_activity.svg', 'https://raw.githubusercontent.com/feathericons/feather/main/icons/activity.svg'),
        ('icon_lucide_rocket.svg', 'https://raw.githubusercontent.com/lucide-icons/lucide/main/icons/rocket.svg'),
        ('icon_simpleicons_go.svg', 'https://raw.githubusercontent.com/simple-icons/simple-icons/develop/icons/go.svg'),
        ('large_tux_inkscape.svg', 'https://upload.wikimedia.org/wikipedia/commons/3/35/Tux.svg'),
        ('large_world_map_wikimedia.svg', 'https://upload.wikimedia.org/wikipedia/commons/8/80/World_map_-_low_resolution.svg'),
        ('w3c_acid.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/acid.svg'),
        ('w3c_cartman.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/cartman.svg'),
        ('w3c_caution.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/caution.svg'),
        ('w3c_debian.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/debian.svg'),
        ('w3c_ford_focus.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/compuserver_msn_Ford_Focus.svg'),
        ('w3c_svg11_anim01.svg', 'https://www.w3.org/TR/SVG11/images/animate/anim01.svg'),
        ('w3c_svg11_css_style.svg', 'https://www.w3.org/TR/SVG11/images/styling/InternalCSSStyleSheet.svg'),
        ('w3c_svg11_filters01.svg', 'https://www.w3.org/TR/SVG11/images/filters/filters01.svg'),
        ('w3c_svg11_link01.svg', 'https://www.w3.org/TR/SVG11/images/linking/link01.svg'),
        ('w3c_svg11_script01.svg', 'https://www.w3.org/TR/SVG11/images/script/script01.svg'),
        ('w3c_svg11_tspan01.svg', 'https://www.w3.org/TR/SVG11/images/text/tspan01.svg'),
        ('w3c_svg11_use01.svg', 'https://www.w3.org/TR/SVG11/images/struct/Use01.svg'),
        ('w3c_svg12t_audio.svg', 'https://www.w3.org/TR/SVGTiny12/examples/media03.svg'),
        ('w3c_svg12t_textArea.svg', 'https://www.w3.org/TR/SVGTiny12/examples/textArea01.svg'),
        ('w3c_svg2009.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/svg2009.svg'),
        ('w3c_svg2_link01.svg', 'https://www.w3.org/TR/SVG2/images/linking/link01.svg'),
        ('w3c_svg2_use01.svg', 'https://www.w3.org/TR/SVG2/images/struct/Use01.svg'),
        ('w3c_tiger.svg', 'https://dev.w3.org/SVG/tools/svgweb/samples/svg-files/tiger.svg'),
        ('wikimedia_svg_logo.svg', 'https://upload.wikimedia.org/wikipedia/commons/0/02/SVG_logo.svg'),
    ],
    'xml': [
        ('android_manifest_signal.xml', 'https://raw.githubusercontent.com/signalapp/Signal-Android/main/app/src/main/AndroidManifest.xml'),
        ('atom_golang_releases.xml', 'https://github.com/golang/go/releases.atom'),
        ('cldr_en_large.xml', 'https://raw.githubusercontent.com/unicode-org/cldr/main/common/main/en.xml'),
        ('cldr_supplemental_large.xml', 'https://raw.githubusercontent.com/unicode-org/cldr/main/common/supplemental/supplementalData.xml'),
        ('docbook_libxslt_test.xml', 'https://raw.githubusercontent.com/GNOME/libxslt/master/tests/docbook/test/book.xml'),
        ('gpx_sample.gpx', 'https://raw.githubusercontent.com/gpsbabel/gpsbabel/master/reference/track/tracks.gpx'),
        ('kml_sample.kml', 'https://raw.githubusercontent.com/gpsbabel/gpsbabel/master/reference/earth-gc.kml'),
        ('libxml2_att1.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/att1'),
        ('libxml2_att11.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/att11'),
        ('libxml2_cdata.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/cdata'),
        ('libxml2_comment.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/comment.xml'),
        ('libxml2_comment2.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/comment2.xml'),
        ('libxml2_ent1.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/ent1'),
        ('libxml2_ent2.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/ent2'),
        ('libxml2_ent7.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/ent7'),
        ('libxml2_isolat1.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/isolat1'),
        ('libxml2_pi.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/pi.xml'),
        ('libxml2_utf16bom.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/utf16bom.xml'),
        ('libxml2_xhtmlcomp.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/xhtmlcomp'),
        ('libxml2_xmlid.xml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/xmlid/id_tst1.xml'),
        ('maven_apache_pom.xml', 'https://raw.githubusercontent.com/apache/maven/master/pom.xml'),
        ('musicxml_sample.xml', 'https://raw.githubusercontent.com/w3c/musicxml/gh-pages/schema/musicxml.xsd'),
        ('plist_sample.plist', 'https://raw.githubusercontent.com/python/cpython/main/Mac/Resources/app/Info.plist.in'),
        ('rdf_foaf.rdf', 'https://raw.githubusercontent.com/w3c/rdf-tests/main/rdf/rdf11/rdf-xml/rdf-containers-syntax-vs-schema/test001.rdf'),
        ('rss_xkcd.xml', 'https://xkcd.com/rss.xml'),
        ('soap_envelope.xml', 'https://www.w3.org/2003/05/soap-envelope/'),
        ('tei_sample.xml', 'https://raw.githubusercontent.com/TEIC/TEI/dev/P5/Test/testbasic.xml'),
        ('xhtml1_strict_libxml2.xhtml', 'https://raw.githubusercontent.com/GNOME/libxml2/master/test/xhtml1'),
        ('xsd_schema_for_schemas.xsd', 'https://www.w3.org/2001/XMLSchema.xsd'),
        ('xsd_xml_namespace.xsd', 'https://www.w3.org/2001/xml.xsd'),
        ('xslt_libxml2_sample.xsl', 'https://raw.githubusercontent.com/GNOME/libxslt/master/tests/general/bug-1-.xsl'),
        ('xslt_libxslt_big.xsl', 'https://raw.githubusercontent.com/GNOME/libxslt/master/tests/docbook/xhtml/docbook.xsl'),
        ('xslt_libxslt_common.xsl', 'https://raw.githubusercontent.com/GNOME/libxslt/master/tests/docbook/common/common.xsl'),
    ],
    'md': [
        ('commonmark_0.30_spec.json', 'https://spec.commonmark.org/0.30/spec.json'),
        ('commonmark_0.31.2_spec.json', 'https://spec.commonmark.org/0.31.2/spec.json'),
        ('gfm_extensions.txt', 'https://raw.githubusercontent.com/github/cmark-gfm/master/test/extensions.txt'),
        ('gfm_spec.txt', 'https://raw.githubusercontent.com/github/cmark-gfm/master/test/spec.txt'),
        ('gruber_amps.text', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Amps%20and%20angle%20encoding.text'),
        ('gruber_amps.xhtml', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Amps%20and%20angle%20encoding.xhtml'),
        ('gruber_basics.text', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Markdown%20Documentation%20-%20Basics.text'),
        ('gruber_basics.xhtml', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Markdown%20Documentation%20-%20Basics.xhtml'),
        ('gruber_inline_html.text', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Inline%20HTML%20(Advanced).text'),
        ('gruber_inline_html.xhtml', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Inline%20HTML%20(Advanced).xhtml'),
        ('gruber_syntax.text', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Markdown%20Documentation%20-%20Syntax.text'),
        ('gruber_syntax.xhtml', 'https://raw.githubusercontent.com/michelf/mdtest/master/Markdown.mdtest/Markdown%20Documentation%20-%20Syntax.xhtml'),
        ('kramdown_abbrev.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/span/abbreviations/abbrev.html'),
        ('kramdown_abbrev.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/span/abbreviations/abbrev.text'),
        ('kramdown_blockquote.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/05_blockquote/nested.html'),
        ('kramdown_blockquote.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/05_blockquote/nested.text'),
        ('kramdown_codeblock.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/06_codeblock/normal.html'),
        ('kramdown_codeblock.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/06_codeblock/normal.text'),
        ('kramdown_deflist.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/13_definition_list/simple.html'),
        ('kramdown_deflist.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/13_definition_list/simple.text'),
        ('kramdown_footnotes.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/span/04_footnote/definitions.html'),
        ('kramdown_footnotes.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/span/04_footnote/definitions.text'),
        ('kramdown_html_block.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/09_html/simple.html'),
        ('kramdown_html_block.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/09_html/simple.text'),
        ('kramdown_ial.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/12_extension/options.html'),
        ('kramdown_ial.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/12_extension/options.text'),
        ('kramdown_math.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/15_math/normal.html'),
        ('kramdown_math.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/15_math/normal.text'),
        ('kramdown_smart_quotes.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/span/text_substitutions/entities_as_char.html'),
        ('kramdown_smart_quotes.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/span/text_substitutions/entities_as_char.text'),
        ('kramdown_tables.html', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/14_table/simple.html'),
        ('kramdown_tables.text', 'https://raw.githubusercontent.com/gettalong/kramdown/master/test/testcases/block/14_table/simple.text'),
        ('mmd6_citations.html', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Citations.html'),
        ('mmd6_citations.text', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Citations.text'),
        ('mmd6_deflists.html', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/DefinitionLists.html'),
        ('mmd6_deflists.text', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/DefinitionLists.text'),
        ('mmd6_math.html', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Math.html'),
        ('mmd6_math.text', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Math.text'),
        ('mmd6_metadata.html', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Metadata.html'),
        ('mmd6_metadata.text', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Metadata.text'),
        ('mmd6_tables.html', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Tables.html'),
        ('mmd6_tables.text', 'https://raw.githubusercontent.com/fletcher/MultiMarkdown-6/master/tests/MMD6Tests/Tables.text'),
        ('pandoc_tables.html5', 'https://raw.githubusercontent.com/jgm/pandoc/main/test/tables.html5'),
        ('pandoc_tables.txt', 'https://raw.githubusercontent.com/jgm/pandoc/main/test/tables.txt'),
        ('pandoc_testsuite.html5', 'https://raw.githubusercontent.com/jgm/pandoc/main/test/writer.html5'),
        ('pandoc_testsuite.txt', 'https://raw.githubusercontent.com/jgm/pandoc/main/test/testsuite.txt'),
    ],
}

LARGE_TARGETS = {
    "xml": [
        ("w3c_xml_entities_large.xml", "https://raw.githubusercontent.com/w3c/xml-entities/gh-pages/unicode.xml"),
    ],
}

def main() -> int:
    parser = argparse.ArgumentParser(description="Fetch round-trip test fixtures.")
    parser.add_argument(
        "--out",
        default=os.path.dirname(os.path.abspath(__file__)),
        help="Destination directory (defaults to testdata/).",
    )
    parser.add_argument(
        "--include-large",
        action="store_true",
        help="Also fetch multi-megabyte stress fixtures (e.g. w3c_xml_entities_large.xml).",
    )
    args = parser.parse_args()

    targets = {cat: list(items) for cat, items in TARGETS.items()}
    if args.include_large:
        for cat, items in LARGE_TARGETS.items():
            targets.setdefault(cat, []).extend(items)

    ctx = ssl.create_default_context()
    ok = fail = 0
    for cat, items in targets.items():
        d = os.path.join(args.out, cat)
        os.makedirs(d, exist_ok=True)
        for name, url in items:
            dst = os.path.join(d, name)
            req = urllib.request.Request(url, headers={"User-Agent": "matchertext-roundtrip-tester/1.0"})
            try:
                with urllib.request.urlopen(req, timeout=25, context=ctx) as resp:
                    data = resp.read()
                with open(dst, "wb") as f:
                    f.write(data)
                ok += 1
                print(f"OK   [{cat:3s}] {name:34s} {len(data):>9d} bytes")
            except Exception as exc:
                fail += 1
                print(f"FAIL [{cat:3s}] {name:34s} {exc}", file=sys.stderr)

    print(f"Fetched {ok} files, {fail} failed.")
    return 1 if fail else 0


if __name__ == "__main__":
    raise SystemExit(main())
