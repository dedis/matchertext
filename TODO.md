# Current TODOs

- [ ] Test round trips for spec issues based on semantics/standard version
  - [ ] SVG ↔ MinML
  - [ ] XML ↔ MinML
  - [ ] Multiple Markdown Versions ↔ MinML
- [ ] MinML has no spec or principles
  - [ ] raison d'être: stable markdown + smaller (~20%)
  - [ ] stay close to xml/html or diverge from those standards
  - [ ] Small core(transpiler+LSP) + open plugin system VS
        Large core(small+everything else) + harder to open up

- [ ] CLI Rich Text for matchertext
- [ ] MathML in MinML
  - [ ] Embedded in the minml transpiler directly?
  - [ ] As an extension to the transpiler?
    - [ ] Needs an extension system added into the transpiler

# Human Computer Interface studies

Since MinML is smaller than html, study the usability of:
- [ ] MinML vs HTML
- [ ] MSX vs JSX (web framework)
- [ ] Static Websites with MinML vs HTML
- [ ] MinML LaTeX vs plain LaTeX

Matchertext escape literals:
  Instead of a greedy algorithm that englobes most of the string in a \[m], how can we localize it to make it easier to
  read and not forget that the current string is in an escape literal

Allows us to make minml and matchertext easier to use and how to make it easier to use