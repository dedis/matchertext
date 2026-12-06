//
// Parser.cpp
// Author: Antoine Bastide
// Date: 13/06/2025
//

#include <algorithm>
#include <array>
#include <cctype>
#include <filesystem>
#include <fstream>
#include <iomanip>
#include <iostream>
#include <map>
#include <mutex>
#include <random>
#include <sstream>
#include <system_error>

#include <clang/Basic/Diagnostic.h>
#include <clang/Basic/DiagnosticIDs.h>
#include <clang/Basic/DiagnosticOptions.h>
#include <clang/Basic/FileManager.h>
#include <clang/Basic/LangOptions.h>
#include <clang/Basic/SourceManager.h>
#include <clang/Lex/Lexer.h>

#include "../include/Parser.hpp"
#include "../include/LanguageClassifier.hpp"
#include "../include/MatcherText.hpp"
#include "../include/RawRewrite.hpp"

namespace Serde {
  class JSON;
}

namespace fs = std::filesystem;

namespace {
  constexpr size_t kMaxDebugSamplesPerLanguage = 1000;
  constexpr size_t kLanguageCount = static_cast<size_t>(LanguageEnum::COUNT);

  struct DebugLanguageSample {
    std::string sourcePath;
    float confidence = 0.0f;
    uint64_t violations = 0;
    uint64_t toothpicks = 0;
    std::string text;
  };

  struct DebugLanguageBucket {
    std::mutex mutex;
    uint64_t seen = 0;
    std::vector<DebugLanguageSample> samples;
    std::mt19937_64 rng{0};
  };

  void EnsureDirectoryPrepared(const fs::path &directory) {
    std::error_code ec;
    if (ec)
      throw std::runtime_error(
        "Failed to clear debug language directory '" + directory.string() + "': " + ec.message()
      );

    fs::create_directories(directory, ec);
    if (ec)
      throw std::runtime_error(
        "Failed to create debug language directory '" +
        directory.string() + "': " + ec.message()
      );
  }

  uint64_t SeedDebugBucket(const std::string_view, const LanguageEnum language) {
    uint64_t seed = 14695981039346656037ull;
    seed ^= static_cast<uint64_t>(language) + 0x9e3779b97f4a7c15ull;
    return seed;
  }

  std::string EscapeDebugString(const std::string_view text) {
    std::string escaped;
    escaped.reserve(text.size());

    for (const unsigned char c: text) {
      switch (c) {
        case '\\':
          escaped += "\\\\";
          break;
        case '\n':
          escaped += "\\n";
          break;
        case '\r':
          escaped += "\\r";
          break;
        case '\t':
          escaped += "\\t";
          break;
        default:
          if (c >= 32 && c <= 126) {
            escaped.push_back(static_cast<char>(c));
          } else {
            char buf[5];
            std::snprintf(buf, sizeof(buf), "\\x%02x", c);
            escaped += buf;
          }
          break;
      }
    }

    return escaped;
  }

  class DebugLanguageLogger {
    public:
      void Configure(const std::vector<std::string> &inputPaths, const std::string &outputDir) {
        std::lock_guard lock(mutex_);
        enabled_ = true;
        root_ = fs::path(outputDir) / "languages";
        EnsureDirectoryPrepared(root_);
        for (size_t idx = 0; idx < kLanguageCount; idx++)
          buckets_[idx].rng.seed(
            SeedDebugBucket("", static_cast<LanguageEnum>(idx))
          );
      }

      void Record(
        const std::string_view inputPath, const LanguageEnum language,
        const std::string_view sourcePath, const std::string_view text,
        const float confidence, const uint64_t violations,
        const uint64_t toothpicks
      ) { {
          std::lock_guard lock(mutex_);
          if (!enabled_)
            return;
        }

        auto &bucket = buckets_[static_cast<size_t>(language)];
        std::lock_guard bucketLock(bucket.mutex);

        const DebugLanguageSample sample{
          std::string(sourcePath), confidence, violations, toothpicks,
          EscapeDebugString(text),
        };

        bucket.seen++;
        if (bucket.samples.size() < kMaxDebugSamplesPerLanguage) {
          bucket.samples.push_back(sample);
          return;
        }

        std::uniform_int_distribution<uint64_t> dist(0, bucket.seen - 1);
        if (const uint64_t index = dist(bucket.rng); index < bucket.samples.size())
          bucket.samples[static_cast<size_t>(index)] = sample;
      }

      void Flush() {
        std::lock_guard lock(mutex_);
        if (!enabled_)
          return;

        // Clear stale .txt files from a previous run.
        std::error_code ec;
        for (const auto &entry: fs::directory_iterator(root_, ec)) {
          if (ec)
            break;
          if (!entry.is_regular_file(ec) || ec)
            continue;
          if (entry.path().extension() != ".txt")
            continue;
          fs::remove(entry.path(), ec);
          if (ec)
            throw std::runtime_error(
              "Failed to clear stale debug language log '" +
              entry.path().string() + "': " + ec.message()
            );
        }

        for (size_t idx = 0; idx < kLanguageCount; idx++) {
          auto &bucket = buckets_[idx];
          std::lock_guard bucketLock(bucket.mutex);
          if (bucket.seen == 0 || bucket.samples.empty())
            continue;

          const fs::path outPath =
              root_ / (std::string(LanguageName(static_cast<LanguageEnum>(idx))) + ".txt");
          std::ofstream out(outPath, std::ios::trunc);
          if (!out)
            throw std::runtime_error(
              "Failed to open debug language log '" + outPath.string() + "' for writing."
            );

          out << "# Language: " << LanguageName(static_cast<LanguageEnum>(idx)) << '\n'
              << "# TotalSeen: " << bucket.seen << '\n'
              << "# SampleCount: " << bucket.samples.size() << "\n\n";

          for (size_t i = 0; i < bucket.samples.size(); i++) {
            const auto &sample = bucket.samples[i];
            out << "=== Sample " << (i + 1) << " ===\n"
                << "# Source: " << sample.sourcePath << '\n'
                << "# Confidence: " << std::fixed << std::setprecision(3)
                << sample.confidence << '\n'
                << "# Violations: " << sample.violations << '\n'
                << "# Toothpicks: " << sample.toothpicks << '\n'
                << sample.text << "\n\n";
          }
        }
      }
    private:
      bool enabled_ = false;
      fs::path root_;
      std::mutex mutex_;
      std::array<DebugLanguageBucket, kLanguageCount> buckets_{};
  };

  DebugLanguageLogger &GetDebugLanguageLogger() {
    static DebugLanguageLogger logger;
    return logger;
  }
} // namespace

void AtomicAdd(std::atomic<double> &dst, const double delta) {
  double cur = dst.load(std::memory_order_relaxed);
  while (!dst.compare_exchange_weak(cur, cur + delta, std::memory_order_relaxed, std::memory_order_relaxed)) {}
}

bool AtomicMax(std::atomic<double> &dst, const double value) {
  double cur = dst.load(std::memory_order_relaxed);
  while (value > cur) {
    if (dst.compare_exchange_weak(cur, value, std::memory_order_relaxed, std::memory_order_relaxed))
      return true;
  }

  return false;
}

static bool IsStringToken(const clang::Token &tok) {
  return tok.is(clang::tok::string_literal) ||
         tok.is(clang::tok::wide_string_literal) ||
         tok.is(clang::tok::utf8_string_literal) ||
         tok.is(clang::tok::utf16_string_literal) ||
         tok.is(clang::tok::utf32_string_literal);
}

static bool IsCharToken(const clang::Token &tok) {
  return tok.is(clang::tok::char_constant) ||
         tok.is(clang::tok::wide_char_constant) ||
         tok.is(clang::tok::utf8_char_constant) ||
         tok.is(clang::tok::utf16_char_constant) ||
         tok.is(clang::tok::utf32_char_constant);
}

// Returns the source-form body of one string or character token, whose quote is
// `delimiter`. Normal literals keep escapes as written.
// Raw strings return verbatim raw body.
// `isRaw` is set to true iff the token is a raw string literal (R"delim(...)delim");
// this lets callers count toothpicks per-segment without re-decoding raw bodies.
static std::string ExtractLiteralBody(std::string_view spelling, bool &isRaw, const char delimiter) {
  isRaw = false;
  const size_t quote = spelling.find(delimiter);
  if (quote == std::string_view::npos)
    return {};

  if (const bool raw = delimiter == '"' && quote > 0 && spelling[quote - 1] == 'R'; !raw) {
    const size_t end = spelling.rfind(delimiter);
    if (end == std::string_view::npos || end <= quote)
      return {};
    return std::string(spelling.substr(quote + 1, end - quote - 1));
  }

  isRaw = true;
  // Raw form: prefix R"delim(body)delim"
  const size_t open = spelling.find('(', quote);
  if (open == std::string_view::npos)
    return {};

  const std::string delim(spelling.substr(quote + 1, open - quote - 1));
  const std::string suffix = ")" + delim + "\"";
  const size_t close = spelling.rfind(suffix);
  if (close == std::string_view::npos || close <= open)
    return {};

  return std::string(spelling.substr(open + 1, close - open - 1));
}

// End of the C/C++ escape sequence that starts with the backslash at `i`.
static size_t EscapeEnd(const std::string_view body, const size_t i) {
  const size_t n = body.size();
  size_t j = i + 1;
  if (j >= n)
    return n; // dangling backslash
  const char e = body[j++];
  const auto isHex = [](const char c) { return std::isxdigit(static_cast<unsigned char>(c)) != 0; };

  // C++23 delimited forms \x{...}, \o{...}, \u{...}, \N{...}.
  if ((e == 'x' || e == 'o' || e == 'u' || e == 'N') && j < n && body[j] == '{') {
    const size_t close = body.find('}', j);
    return close == std::string_view::npos ? j : close + 1;
  }
  if (e == 'x') {
    while (j < n && isHex(body[j]))
      ++j;
    return j;
  }
  if (e == 'u' || e == 'U') {
    const size_t digits = e == 'u' ? 4 : 8;
    size_t k = j;
    while (k < n && k - j < digits && isHex(body[k]))
      ++k;
    return k - j == digits ? k : j;
  }
  if (e >= '0' && e <= '7') {
    while (j < n && j - i < 4 && body[j] >= '0' && body[j] <= '7')
      ++j;
    return j;
  }
  return j;
}

// True for a wide C/C++ literal (L"", u"", U"", and their raw forms), not u8"".
static bool IsWidePrefix(const std::string_view spelling) {
  return spelling.starts_with('L') || spelling.starts_with('U') ||
         (spelling.starts_with('u') && !spelling.starts_with("u8"));
}

// Counts the toothpicks left if a C/C++ string literal body were rewritten verbatim
// inside a raw string literal R"(...)" (see RawRewrite.hpp). In a wide literal
// (L, u, U) a \x or octal escape is a code unit, else a byte. `body` is expected to
// already have line splices removed (clang::Lexer::getSpelling does this); bodies
// taken from raw literals are treated as if normal and may be over-collapsed, which
// is an accepted approximation here.
uint64_t Parser::CountRawStringToothpicks(const std::string_view body, RawLiteral *literal, const bool wide) {
  constexpr RawRewrite::Dialect dialect{.controls = "abefnrtv", .byteEscapes = true};
  constexpr RawRewrite::Dialect wideDialect{.controls = "abefnrtv"};
  thread_local RawRewrite::Counter counter;
  counter.Reset(wide ? wideDialect : dialect);

  size_t literalStart = 0;
  for (size_t i = 0; i < body.size();) {
    if (body[i] != '\\') {
      ++i;
      continue;
    }
    counter.Literal(body.substr(literalStart, i - literalStart));
    const size_t end = EscapeEnd(body, i);
    counter.Escape(body.substr(i, end - i));
    i = literalStart = end;
  }
  counter.Literal(body.substr(literalStart));
  const uint64_t count = counter.Count();
  if (literal) {
    literal->content.append(counter.Content());
    literal->holdable = literal->holdable && counter.Holdable();
    literal->kept += counter.KeptToothpicks();
    literal->escapeReadable += counter.EscapeRunCount(false);
    literal->escapeStrict += counter.EscapeRunCount(true);
  }
  return count;
}

void Parser::ParseFile(const std::string &filePath, const std::string &inputPath) {
  if (Serde::JSON result; ParseC_CPP(filePath, LanguageEnum::CPP, result) && result.IsArray())
    GatherStatistics(std::move(result), filePath, inputPath);
}

void Parser::ConfigureDebugLanguages(
  const std::vector<std::string> &inputPaths, const std::string &outputDir
) {
  GetDebugLanguageLogger().Configure(inputPaths, outputDir);
}

void Parser::FlushDebugLanguageLogs() {
  GetDebugLanguageLogger().Flush();
}

bool Parser::ParseC_CPP(const std::string &path, const LanguageEnum language, Serde::JSON &result) {
  /// Read-only after construction — safe to share across threads.
  static clang::DiagnosticOptions diagOpts;
  static auto diagIDs = llvm::makeIntrusiveRefCnt<clang::DiagnosticIDs>();
  static clang::IgnoringDiagConsumer diagConsumer;
  static clang::LangOptions langOpts = [] {
    clang::LangOptions opts;
    opts.CPlusPlus = true;
    opts.CPlusPlus20 = true;
    return opts;
  }();
  static clang::FileSystemOptions fsOpts;

  /// Mutable — must be thread-local to avoid data races under OpenMP.
  thread_local clang::DiagnosticsEngine diags(diagIDs, diagOpts, &diagConsumer, false);
  thread_local clang::FileManager fileMgr(fsOpts);

  /// Source manager bound to this file.
  clang::SourceManager srcMgr(diags, fileMgr);

  /// Load file contents into a memory buffer.
  auto buffer = fileMgr.getBufferForFile(path);
  if (!buffer) {
    std::cerr << "Failed to open file: " << path << std::endl;
    return false;
  }

  const llvm::MemoryBuffer *memBuf = buffer->get();

  /// Register the file inside the source manager.
  clang::FileID fileID = srcMgr.createFileID(std::move(*buffer));
  srcMgr.setMainFileID(fileID);

  /// Construct a raw lexer over the memory buffer.
  const char *bufStart = memBuf->getBufferStart();
  const char *bufEnd = memBuf->getBufferEnd();
  clang::Lexer lexer(srcMgr.getLocForStartOfFile(fileID), langOpts, bufStart, bufStart, bufEnd);
  lexer.SetCommentRetentionState(true);

  if (!result.IsArray())
    result = Serde::JSON::Array();

  /// Tokenize the file until EOF. After a string literal the lexer has already
  /// read the next token, which the following iteration must process, not skip.
  clang::Token tok{};
  bool pending = false;
  while (true) {
    if (!pending)
      lexer.LexFromRawLexer(tok);
    pending = false;
    if (tok.is(clang::tok::eof))
      break;

    /// Handle string and character literal tokens. A character literal is a sample
    /// like a string literal, but is never concatenated with its neighbours.
    if (IsStringToken(tok) || IsCharToken(tok)) {
      const bool character = IsCharToken(tok);
      std::string value;
      uint64_t convertedToothpicks = 0;
      RawLiteral literal; // the raw rewrite of the concatenated segments
      clang::Token current = tok;
      /// Byte range of the literal in the file, to blank out out-of-scope literals
      /// of the whole-file check.
      const unsigned begin = srcMgr.getFileOffset(tok.getLocation());
      unsigned end = begin;

      /// Concatenate adjacent string literals ("a" "b").
      do {
        const std::string spelling = clang::Lexer::getSpelling(current, srcMgr, langOpts);
        bool isRaw = false;
        std::string body = ExtractLiteralBody(spelling, isRaw, character ? '\'' : '"');

        /// Toothpicks that survive rewriting this segment as a raw string literal,
        /// counted per-segment so adjacent normal+raw literals are each handled in
        /// their own mode. A raw literal is already raw, so its backslashes are
        /// literal and kept verbatim; a normal literal's escapes decode down to the
        /// backslashes their content actually holds.
        if (isRaw) {
          const auto backslashes = static_cast<uint64_t>(std::ranges::count(body, '\\'));
          convertedToothpicks += backslashes;
          literal.kept.raw += backslashes;
          literal.escapeReadable += backslashes; // no escapes to rewrite
          literal.escapeStrict += backslashes;
          literal.content += body;
        } else
          convertedToothpicks += CountRawStringToothpicks(body, &literal, IsWidePrefix(spelling));
        end = srcMgr.getFileOffset(current.getLocation()) + current.getLength();

        value += body;
        lexer.LexFromRawLexer(current);
      } while (!character && IsStringToken(current));

      tok = current;
      pending = true;
      /// Decoding can create matchers (\x5B is '['). A literal whose decoded content
      /// is not matchertext cannot be rewritten and keeps all its toothpicks.
      const bool notMatchertext = !RawRewrite::MatchertextHolds(literal.content);
      if (notMatchertext)
        convertedToothpicks = static_cast<uint64_t>(std::ranges::count(value, '\\'));
      const uint64_t violations = RawRewrite::AllRawFormViolations(literal.content);
      const uint64_t holding = RawRewrite::AllRawFormsHolding(violations, literal.holdable);
      result.PushBack(Serde::JSON::Object({
        {"kind", Serde::JSON("string")},
        {"value", Serde::JSON(value)},
        {"convertedToothpicks", Serde::JSON(static_cast<double>(convertedToothpicks))},
        {"rawHolds", Serde::JSON(literal.holdable && RawRewrite::DefaultRawHolds(language, literal.content, {}) ? 1.0 : 0.0)},
        {"mHolds", Serde::JSON(literal.holdable && RawRewrite::MatchertextHolds(literal.content) ? 1.0 : 0.0)},
        {"rawFormViolations", Serde::JSON(static_cast<double>(violations))},
        {"rawFormsHolding", Serde::JSON(static_cast<double>(holding))},
        {"ownRawForm", Serde::JSON((holding & RawRewrite::OwnRawForms(language)) != 0 ? 1.0 : 0.0)},
        {"control", Serde::JSON(RawRewrite::HasControl(literal.content) ? 1.0 : 0.0)},
        {"keptRaw", Serde::JSON(static_cast<double>(literal.kept.raw))},
        {"keptUnknownEscape", Serde::JSON(static_cast<double>(literal.kept.unknownEscape))},
        {"keptInterpolation", Serde::JSON(static_cast<double>(literal.kept.interpolation))},
        {"keptBackslash", Serde::JSON(static_cast<double>(literal.kept.backslash))},
        {"keptUnwritable", Serde::JSON(static_cast<double>(literal.kept.unwritable))},
        {"keptControl", Serde::JSON(static_cast<double>(literal.kept.control))},
        {"notMatchertext", Serde::JSON(notMatchertext ? 1.0 : 0.0)},
        {"escapeReadable", Serde::JSON(static_cast<double>(literal.escapeReadable))},
        {"escapeStrict", Serde::JSON(static_cast<double>(literal.escapeStrict))},
        {"begin", Serde::JSON(static_cast<double>(begin))},
        {"end", Serde::JSON(static_cast<double>(end))}
      }));
      continue;
    }

    /// Capture comment tokens.
    if (tok.is(clang::tok::comment)) {
      std::string comment = clang::Lexer::getSpelling(tok, srcMgr, langOpts);
      result.PushBack(Serde::JSON::Object({{"kind", Serde::JSON("comment")}, {"value", Serde::JSON(comment)}}));
    }
  }

  return true;
}

namespace {
  /// 64-bit FNV-1a hash of a file's content, to find exact duplicates across the corpus.
  uint64_t ContentHash(const std::string_view text) {
    uint64_t hash = 0xcbf29ce484222325;
    for (const unsigned char c: text)
      hash = (hash ^ c) * 0x100000001b3;
    return hash;
  }
}

void Parser::GatherStatistics(
  Serde::JSON &&json, const std::string &path, const std::string_view inputPath, PerLanguageStats *perLang
) {
  uint64_t fileViolations = 0;
  uint64_t fileViolationsRelaxed = 0;
  /// The file's stats, kept per distinct content for the deduplicated tables.
  ContentAggregate file;
  /// Byte ranges of the out-of-scope string literals, blanked out of the whole-file check.
  std::vector<std::pair<size_t, size_t>> outOfScope;

  for (auto e: json.GetArray()) {
    std::string value = e["value"].GetString();
    if (e["kind"].GetString() == "string") {
      const auto number = [&](const char *key) {
        return e.Contains(key) ? static_cast<uint64_t>(e[key].GetNumber()) : uint64_t{0};
      };
      StringHints hints;
      hints.converted = number("convertedToothpicks");
      hints.rawHolds = number("rawHolds") != 0;
      hints.mHolds = number("mHolds") != 0;
      hints.rawFormViolations = number("rawFormViolations");
      hints.rawFormsHolding = number("rawFormsHolding");
      hints.ownRawForm = number("ownRawForm") != 0;
      hints.control = number("control") != 0;
      hints.kept = {number("keptRaw"), number("keptUnknownEscape"), number("keptInterpolation"),
                    number("keptBackslash"), number("keptUnwritable"), number("keptControl")};
      hints.notMatchertext = number("notMatchertext") != 0;
      hints.escapeReadable = number("escapeReadable");
      hints.escapeStrict = number("escapeStrict");
      const SampleOutcome outcome = process(
        std::move(value), STRING_STATS, STRING_NESTED_STATS, &STRING_LANG_STATS, false, path,
        inputPath.empty() ? std::string_view(path) : inputPath,
        perLang ? &perLang->stringStats : nullptr,
        perLang ? &perLang->stringNestedStats : nullptr,
        perLang ? &perLang->langStats : nullptr,
        &hints, perLang ? &perLang->rawForms : nullptr
      );
      fileViolations += outcome.violations;
      fileViolationsRelaxed += outcome.violations;

      ++file.strings;
      file.toothpicks += outcome.toothpicks;
      if (outcome.inScope) {
        ++file.scopeStrings;
        file.compliantStrings += outcome.violations == 0;
        file.scopeToothpicks += outcome.toothpicks;
        file.converted += outcome.converted;
        for (size_t cause = 0; cause < KeptCauseCount; ++cause)
          file.kept[cause] += outcome.kept[cause];
        file.rawHoldable += outcome.rawHoldable;
        file.matchertextOnly += outcome.matchertextOnly;
        if (outcome.toothpicks > 0) {
          ++file.scopeWithToothpicks;
          file.compliantWithToothpicks += outcome.violations == 0;
          file.clearedWithToothpicks += outcome.converted == 0;
          file.rawHoldableWithToothpicks += outcome.rawHoldable;
          file.matchertextOnlyWithToothpicks += outcome.matchertextOnly;
          file.reductionSumWith += 100.0 * static_cast<double>(outcome.toothpicks - outcome.converted) /
                                   static_cast<double>(outcome.toothpicks);
        }
      } else if (e.Contains("end") && number("end") > number("begin")) {
        outOfScope.emplace_back(number("begin"), number("end"));
      }
      auto category = std::ranges::find(file.categories, outcome.language, &CategoryCount::language);
      if (category == file.categories.end())
        category = file.categories.insert(file.categories.end(), CategoryCount{outcome.language});
      category->count++;
      category->violations += outcome.violations;
      category->toothpicks += outcome.toothpicks;
      category->converted += outcome.inScope ? outcome.converted : outcome.toothpicks;
    } else {
      const uint64_t violations = process(
        std::string(value), DOCS_STATS, DOCS_NESTED_STATS, nullptr, false, {}, {},
        perLang ? &perLang->docsStats : nullptr,
        perLang ? &perLang->docsNestedStats : nullptr
      ).violations;
      const uint64_t violationsRelaxed = process(
        std::move(value), DOCS_RELAXED_STATS, DOCS_RELAXED_NESTED_STATS, nullptr, true, {}, {},
        perLang ? &perLang->docsRelaxedStats : nullptr,
        perLang ? &perLang->docsRelaxedNestedStats : nullptr
      ).violations;
      fileViolations += violations;
      fileViolationsRelaxed += violationsRelaxed;
      ++file.docs;
      file.docsCompliant += violations == 0;
      file.docsCompliantRelaxed += violationsRelaxed == 0;
    }
  }

  auto updateFileStats = [](FileStats &fs, const uint64_t fv, const uint64_t fvr) {
    AtomicAdd(fs.count, 1.0);
    if (fv > 0)
      AtomicAdd(fs.withViolation, 1.0);
    AtomicAdd(fs.violationCount, static_cast<double>(fv));
    AtomicMax(fs.violationMax, static_cast<double>(fv));
    if (fvr > 0)
      AtomicAdd(fs.withViolationRelaxed, 1.0);
    AtomicAdd(fs.violationCountRelaxed, static_cast<double>(fvr));
    AtomicMax(fs.violationMaxRelaxed, static_cast<double>(fvr));
  };

  updateFileStats(FILE_STATS, fileViolations, fileViolationsRelaxed);
  if (perLang)
    updateFileStats(perLang->fileStats, fileViolations, fileViolationsRelaxed);

  /// The whole source text: is it matchertext as a whole, and is it an exact
  /// duplicate of another file in the corpus? Out-of-scope binary literals are
  /// blanked out, as they are out of the fragments.
  std::ifstream in(path, std::ios::binary);
  if (!in)
    return;
  const std::string text{std::istreambuf_iterator(in), std::istreambuf_iterator<char>()};
  std::string masked;
  if (!outOfScope.empty()) {
    masked = text;
    for (const auto [begin, end]: outOfScope)
      if (end <= masked.size())
        std::fill(masked.begin() + static_cast<std::ptrdiff_t>(begin), masked.begin() + static_cast<std::ptrdiff_t>(end), ' ');
  }
  const std::string_view checked = outOfScope.empty() ? std::string_view(text) : std::string_view(masked);
  const bool whole = AnalyzeMatcherText(checked, false).unmatched == 0;
  const bool wholeRelaxed = AnalyzeMatcherText(checked, true).unmatched == 0;
  const bool fragments = fileViolations == 0;
  const bool fragmentsRelaxed = fileViolationsRelaxed == 0;
  const bool fragmentFree = file.strings == 0 && file.docs == 0;
  file.fragments = fragments;
  file.fragmentsRelaxed = fragmentsRelaxed;
  file.whole = whole;
  file.wholeRelaxed = wholeRelaxed;
  const auto updateWholeFile = [&](FileStats &fs) {
    if (whole)
      AtomicAdd(fs.wholeCompliant, 1.0);
    if (wholeRelaxed)
      AtomicAdd(fs.wholeCompliantRelaxed, 1.0);
    AtomicAdd(fragments ? (whole ? fs.bothCompliant : fs.fragmentsOnlyCompliant)
                        : (whole ? fs.wholeOnlyCompliant : fs.neitherCompliant), 1.0);
    AtomicAdd(fragmentsRelaxed ? (wholeRelaxed ? fs.bothCompliantRelaxed : fs.fragmentsOnlyCompliantRelaxed)
                               : (wholeRelaxed ? fs.wholeOnlyCompliantRelaxed : fs.neitherCompliantRelaxed), 1.0);
    if (fragmentFree) {
      AtomicAdd(fs.fragmentFree, 1.0);
      if (whole)
        AtomicAdd(fs.fragmentFreeWholeCompliant, 1.0);
      if (wholeRelaxed)
        AtomicAdd(fs.fragmentFreeWholeCompliantRelaxed, 1.0);
    }
  };
  updateWholeFile(FILE_STATS);
  if (perLang) {
    updateWholeFile(perLang->fileStats);
    if (fragments != whole) {
      std::string relative = path;
      if (!inputPath.empty() && relative.starts_with(inputPath))
        relative.erase(0, inputPath.size() + (relative.size() > inputPath.size() && relative[inputPath.size()] == '/'));
      std::lock_guard lock(perLang->examplesMutex);
      if (auto &examples = fragments ? perLang->fragmentsOnlyExamples : perLang->wholeOnlyExamples;
          examples.size() < PerLanguageStats::kMaxExamples)
        examples.push_back(std::move(relative));
    }
  }

  const uint64_t hash = ContentHash(text);
  const uint64_t strings = file.strings;
  std::lock_guard lock(FILE_CONTENTS_MUTEX);
  auto &content = FILE_CONTENTS[hash];
  if (content.files++ == 0)
    content.first = std::move(file);
  content.strings += strings;
}

Parser::SampleOutcome Parser::process(
  std::string &&string, EmbeddedStats &stats, NestedStats &nestedStats,
  LanguageStats *langStats, const bool relaxed,
  const std::string_view sourcePath, const std::string_view inputPath,
  EmbeddedStats *extraEmbedded, NestedStats *extraNested, LanguageStats *extraLangStats,
  const StringHints *hints, RawFormStats *rawForms
) {
  static constexpr StringHints kNoHints{};
  const StringHints &hint = hints ? *hints : kNoHints;
  SampleOutcome outcome;
  uint64_t toothpicks = 0;
  for (const unsigned char c: string) {
    if (c == '\\')
      ++toothpicks;
  }
  outcome.toothpicks = toothpicks;

  const auto [unmatched, maxDepth, maxValidDepth, rawChars] = AnalyzeMatcherText(string, relaxed);

  /// Toothpick count after rewriting this sample under the matchertext rule: a
  /// matchertext-compliant string literal is replaced by an equivalent C++ raw
  /// string literal (langStats is non-null only for string literals); everything
  /// else (non-compliant strings, comments) is counted unchanged. The converted
  /// count for compliant literals is computed per-segment at extraction time
  /// (hint.converted) so raw and adjacent normal+raw literals are each counted in
  /// their own mode rather than re-decoding the concatenated body.
  const bool compliantStringLiteral = langStats != nullptr && unmatched == 0;
  const uint64_t convertedToothpicks = compliantStringLiteral ? hint.converted : toothpicks;
  /// Toothpicks left if every string literal, compliant or not, stays conventional
  /// and its greedy runs of escapes become \[m] matchertext escapes (hint.escape*,
  /// computed at extraction time); comments are counted unchanged.
  const uint64_t escapeReadable = langStats != nullptr ? hint.escapeReadable : toothpicks;
  const uint64_t escapeStrict = langStats != nullptr ? hint.escapeStrict : toothpicks;

  /// Binary data is out of matchertext's scope (see InMatchertextScope): it counts
  /// toward the sample, character, toothpick and language stats only.
  bool inScope = true;
  if (langStats != nullptr) {
    /// Classify the embedded language and record per-language stats only for
    /// strings; unclassified strings are recorded as Unknown.
    const auto [lang, confidence] = ClassifyString(string);
    inScope = InMatchertextScope(lang);
    outcome.language = lang;
    /// Out-of-scope binary data is not rewritten.
    const uint64_t categoryConverted = inScope ? convertedToothpicks : toothpicks;
    langStats->Record(lang, unmatched, toothpicks, categoryConverted);
    if (extraLangStats)
      extraLangStats->Record(lang, unmatched, toothpicks, categoryConverted);
    GetDebugLanguageLogger().Record(
      inputPath, lang, sourcePath, string,
      confidence, unmatched, toothpicks
    );

    /// Why the toothpicks of an in-scope string literal survive its rewrite. The
    /// causes add up to its converted toothpicks.
    if (inScope) {
      if (unmatched > 0)
        outcome.kept[KeptNonCompliant] = toothpicks;
      else if (hint.notMatchertext)
        outcome.kept[KeptNotMatchertext] = toothpicks;
      else {
        outcome.kept[KeptRaw] = hint.kept.raw;
        outcome.kept[KeptUnknownEscape] = hint.kept.unknownEscape;
        outcome.kept[KeptInterpolation] = hint.kept.interpolation;
        outcome.kept[KeptBackslash] = hint.kept.backslash;
        outcome.kept[KeptUnwritable] = hint.kept.unwritable;
        outcome.kept[KeptControl] = hint.kept.control;
      }
    }
  }
  outcome.inScope = inScope;
  outcome.violations = inScope ? unmatched : 0;
  outcome.converted = inScope && langStats != nullptr ? convertedToothpicks : 0;
  outcome.rawHoldable = inScope && compliantStringLiteral && hint.rawHolds;
  outcome.matchertextOnly = inScope && compliantStringLiteral && hint.mHolds && !hint.rawHolds;

  if (rawForms)
    rawForms->Record(inScope, hint.mHolds, hint.rawFormViolations, hint.rawFormsHolding, hint.ownRawForm, hint.control);

  if (inScope) {
    nestedStats.Record(maxDepth, maxValidDepth);
    if (extraNested)
      extraNested->Record(maxDepth, maxValidDepth);
  }

  auto applyEmbedded = [&](EmbeddedStats &s) {
    AtomicAdd(s.count, 1.0);
    AtomicAdd(s.rawChars, static_cast<double>(rawChars));

    if (toothpicks > 0)
      AtomicAdd(s.withToothpicks, 1.0);
    AtomicAdd(s.toothpicks, static_cast<double>(toothpicks));
    if (AtomicMax(s.toothpicksMax, static_cast<double>(toothpicks)))
      s.stringMaxToothpicks.set(string);

    if (!inScope)
      return;
    AtomicAdd(s.scopeCount, 1.0);
    AtomicAdd(s.scopeToothpicks, static_cast<double>(toothpicks));
    AtomicMax(s.scopeToothpicksMax, static_cast<double>(toothpicks));

    if (convertedToothpicks > 0)
      AtomicAdd(s.withToothpicksConverted, 1.0);
    AtomicAdd(s.toothpicksConverted, static_cast<double>(convertedToothpicks));
    AtomicMax(s.toothpicksConvertedMax, static_cast<double>(convertedToothpicks));
    AtomicAdd(s.toothpicksEscapeReadable, static_cast<double>(escapeReadable));
    AtomicAdd(s.toothpicksEscapeStrict, static_cast<double>(escapeStrict));

    /// Per-sample reduction (%), accumulated so DeriveStats can report the mean
    /// of per-sample reductions rather than a value algebraically identical to
    /// the aggregate total. Samples with no toothpicks contribute 0%.
    if (toothpicks > 0)
      AtomicAdd(
        s.toothpicksReductionSum,
        100.0 * static_cast<double>(toothpicks - convertedToothpicks) / static_cast<double>(toothpicks)
      );

    std::atomic<double> *keptFields[KeptCauseCount] = {
      &s.keptNonCompliant, &s.keptNotMatchertext, &s.keptRaw, &s.keptUnknownEscape,
      &s.keptInterpolation, &s.keptBackslash, &s.keptUnwritable, &s.keptControl,
    };
    for (size_t cause = 0; cause < KeptCauseCount; ++cause)
      if (outcome.kept[cause] > 0)
        AtomicAdd(*keptFields[cause], static_cast<double>(outcome.kept[cause]));

    /// Which literal form holds the rewritten content verbatim (compliant literals only).
    if (compliantStringLiteral && hint.rawHolds)
      AtomicAdd(s.rawHoldable, 1.0);
    if (compliantStringLiteral && hint.mHolds && !hint.rawHolds)
      AtomicAdd(s.matchertextOnly, 1.0);

    /// The same over the samples with at least one toothpick.
    if (toothpicks > 0) {
      AtomicAdd(s.scopeWithToothpicks, 1.0);
      if (unmatched == 0)
        AtomicAdd(s.compliantWithToothpicks, 1.0);
      if (convertedToothpicks == 0)
        AtomicAdd(s.clearedWithToothpicks, 1.0);
      if (outcome.rawHoldable)
        AtomicAdd(s.rawHoldableWithToothpicks, 1.0);
      if (outcome.matchertextOnly)
        AtomicAdd(s.matchertextOnlyWithToothpicks, 1.0);
    }

    if (unmatched > 0)
      AtomicAdd(s.withNonCompliance, 1.0);
    AtomicAdd(s.nonComplianceCount, static_cast<double>(unmatched));
    if (AtomicMax(s.nonComplianceMax, static_cast<double>(unmatched)))
      s.stringMaxNonCompliance.set(string);

    if (maxDepth > 1)
      AtomicAdd(s.withNesting, 1.0);
    AtomicAdd(s.nestingDepthTotal, static_cast<double>(maxDepth));
    if (AtomicMax(s.nestingDepthMax, static_cast<double>(maxDepth)))
      s.stringMaxNested.set(string);

    if (maxValidDepth > 1)
      AtomicAdd(s.withValidNesting, 1.0);
    AtomicAdd(s.validNestingDepthTotal, static_cast<double>(maxValidDepth));
    if (AtomicMax(s.validNestingDepthMax, static_cast<double>(maxValidDepth)))
      s.stringMaxValidNested.set(string);
  };

  applyEmbedded(stats);
  if (extraEmbedded)
    applyEmbedded(*extraEmbedded);

  return outcome;
}
