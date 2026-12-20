# Working Rules

- [Part 1](#part-1-general-rules) applies to every project (copy unchanged to reuse).
- [Part 2](#part-2-project-rules-matchertext-and-minml) adds Matchertext and MinML rules and overrides Part 1 where more specific. Current user message overrides both.

---

# Part 1: General Rules

## 1. Priorities and Scope

- Order: correctness, performance, developer experience (readability serves correctness and maintenance). No technical debt in changed code; no UB, unsound ownership/borrow rules, or avoidable exponential work.
- Pure question: answer only, do not edit code.
- Finish the full task without stopping mid-task for progress updates unless blocked on user input. Never defer a sub-item silently; list unfinished items with reasons.
- Multi-step task: keep done and open items in a checklist file updated after each item so a new session can resume without history.
- Plan gate conflicts with request: finish independent work, then ask one question with a current, after, and delta table.
- Change only necessary files and code; preserve existing behavior unless asked.

## 2. Design, Correctness, and Performance

- Make the smallest correct change without sacrificing correctness or readability. Avoid speculative abstractions (YAGNI) and defensive checks for contract-impossible states. Delete dead code made unused by your change.
- Explicit control flow: bound every loop and queue; assert intended non-termination on forever loops.
- Handle operating errors. Assertion failures are programmer errors; corrupt state is fatal; warnings at the strictest setting are errors.
- Fix root causes, never workarounds. A recurring symptom means the fix was wrong: trace to origin.
- Host-specific output differences are defects where bytes are produced; never normalize them in tests.
- Optimize hottest/slowest paths first; prefer flat predictable data, amortized allocations, and geometric container growth.

## 3. Tools and Dependencies

- Prefer existing project tools; minimize dependencies (each adds supply-chain, build, and maintenance risk).
- Keep tool output small: search before reading, read bounded line ranges around hits, filter long output, and search saved output files with `grep -n` instead of reading whole.
- Wait for long work (CI, remote/long local jobs) with a blocking command in the background or a monitor while doing other work. Never use `sleep`, sleep loops, scheduled wake-ups, or ending the turn.

## 4. Defects, Verification, and Completion

- Verify checkable facts (git state, API signatures, numbers, environment) before stating them.
- Fix every defect found (including minor and non-CI ones) unless the user decides to leave it. Never suggest, create, or request smoke tests.
- Run heavy verification once at the end (coordinator runs it; Part 2 defines it). Never pipe a gate into `tail` or filters (hides exit status).
- Never run parallel thread- or process-spawning stress loops on the developer's machine; use CI or a container with `--pids-limit`.
- Before claiming done, verify every sub-item against files, builds, and tests, not memory.
- Controlled tool/compiler/dependency defect blocking natural code: treat as part of the task, fix the root cause when clear and scoped, keep natural code; stop and ask before adding a large or unclear workaround.

## 5. Subagents

- Never spawn subagents unless asked; when asked, spawn the exact number requested.
- State in every brief that the coordinator runs heavy verification at the end. Send back "too large" or shortcut results for full implementation; never offer shortcuts to the user.

## 6. Communication

- Concise ASD-STE100 Simplified Technical English: direct active voice, short precise words (technical terms when sharper), no filler, metaphors, idioms, or unnecessary explanation.

## 7. Git

- **Permission:** Never run `git commit`, `git push`, open a PR, dispatch a workflow, or cut a release unless explicitly asked in the current user message ("fix it"/"fix CI" is not permission; does not carry over). One commit unless asked for more.
- **Safety:** Run `git status` before `checkout`, `restore`, `reset`, or `clean`; never revert paths you did not create. Verify git actions with `git status` or `git log` before reporting. Never bypass hooks (`--no-verify`, `-n`); fix the cause.
- **Commit messages:** One short subject line under ~72 characters, clear in `git blame`, unless a body is requested. No `--` or em dashes; no session-local IDs (phase/bug/increment) unless real project IDs; no test, check, or benchmark results; no AI/assistant mention; no `Co-authored-by:`.

## 8. Web Search

- Only for current external facts, papers, or standards, never repo-inspectable facts. Prefer primary sources, compare dates when recency matters, cite with Markdown links, and mark inferences. Never replaces local tests, benchmarks, or Part 2 checks; review license, maintenance, and supply-chain risk before adding dependencies.

---

# Part 2: Project Rules (Matchertext and MinML)

## 1. Layout

- `go/`: `matchertext` (scanner/oracle), `markup/{ast,minml,html,xml,markdown,roundtrip}`, `markup/minml/{lsp,cmd}`, `wasm`, `toolchain`.
- `dev/`: `tree-sitter`, `vscode/minml-preview`, `neovim`, `emacs`, `sublime`, `zed`, `helix`, `jetbrains`.
- `lean/`: Lean 4 proofs (`core`, `always_embeddable`, `embed_boundary`, `to_matchertext`).
- `LLVM/`: Clang + tree-sitter C++ analyzer (`extern/Serde`, tree-sitter submodules).
- `doc/`: Matchertext paper. `injection-research/`: CVE pipeline, corpus, `sqlite/` + `parse5/` forks, S&P paper (`doc/`).
- Specs: [test/specs.m](test/specs.m), [PLUGINS.md](PLUGINS.md), [TODO.md](TODO.md), [PROJECTS.md](PROJECTS.md).

## 2. Invariants

1. **Input balance:** ASCII `()`, `[]`, `{}` must balance; reject non-matchertext at boundary (no permissive fallback or unbalanced inner input).
2. **MinML escapes:** symbolic (`[(<)]`, `[(>)]`, `[[<]]`, `[[>]]`, `[{<}]`, `[{>}]`), not `\o`/`\c`.
3. **Parity:** `go/markup/minml`, `lsp`, `dev/tree-sitter` must accept identical docs and ranges; syntax/parser edits require updating `dev/tree-sitter/{grammar.js,src/scanner.c}`, `make gen-parser` (commit `src/`), `make test-grammar`.
4. **Oracle:** keep `injection-research/{sqlite,parse5}` independent of `go/matchertext`; verify via `go test ./test/matchertext/`.
5. **Round-trip:** `go/markup/{html,xml,markdown,minml}` must pass `go/markup/roundtrip` without normalizing defects.


## 3. Build and Verification

Run `[heavy]` checks once at end, scoped to changed areas.

- **Go/MinML (root):** `go test ./go/...` `[heavy]`; `make` targets: `build`, `build-lsp`, `build-wasm`, `test-grammar` `[heavy]`, `vscode-live-preview`, `{neovim,emacs,sublime,jetbrains}-plugin`, `zed-extension`.
- **Lean (`lean/`):** `lake exe cache get`; `lake build` `[heavy]`.
- **LLVM (`LLVM/`):** `make build`, `make test` `[heavy]`, `make train` (only on `Language` enum/training changes). Validate classifier on diverse multi-org samples, not one C-heavy org. `tar` `LLVM/result/` before remote transfers (`macmini`); omit per-repo `languages/`.
- **Injection (`injection-research/`):** `go test ./test/matchertext/`; `python3 -m unittest discover -s test`. `sqlite/`: `make matchertext` only (never `make no-matchertext`; `#ifdef SQLITE_ENABLE_MATCHERTEXT`). Paper data `[heavy]`: run `pipeline/perf.py` + `pipeline/compat.py` before `run_all.py`/`latex.py`; use `--skip-fetch` when raw inputs exist (never `--refresh` for reproductions). Never execute/build `data/raw/` PoCs.

## 4. Papers, Audits, Style

- **Build:** `make` / `make split` (`doc/`), `make` (`injection-research/doc/`); never raw `latexmk`/`pdflatex`.
- **Numbers/facts:** update metrics only via generators + `generated/*.tex`; verify every added claim in text, code, pipeline, or data (never infer).
