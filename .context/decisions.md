# Decisions made

> One entry per decision. What matters is the "why" and what was rejected.
> IDs like `Audit 1.1` point at the audit fixes approved on 2026-12-29.
> IDs like `3.5` point at `QUESTIONS.md`; `C.2`, `N7`, `F.1` point at `QUESTIONS-2.md`.
> Status: `current` (settled), `proposed` (Claude's reading of an answer, waiting for the user's confirmation), `deferred`, `open`.

## Project

### 2026-11-14 · Go for the core and CLI
- **Decision:** Write ahorita in Go.
- **Why:** Fast startup and a single static binary make the CLI easy to call from shell snippets and text expanders.
- **Rejected:** TypeScript/Node + React. Slower CLI startup and a runtime dependency. Still possible for a web GUI later.
- **Status:** current

### 2026-11-14 · One engine, two front ends
- **Decision:** CLI and GUI share one expression engine and the same set of operations.
- **Why:** Avoids feature drift between the two.
- **Rejected:** [PENDING]
- **Status:** current

### 2026-11-14 · 1.1 Expression grammar approach
- **Decision:** Hand-written lexer and recursive-descent parser (Pratt-style for operators). Pipeline: lex → normalize words → parse → evaluate → format.
- **Why:** The user accepted either option and asked for the faster MVP and the easier maintenance. By hand the v1 grammar is a few hundred lines of plain Go, with no generator step, exact error positions, and "expected next" for free. Two keyword languages and loose word order fit generator grammars poorly.
- **Rejected:** goyacc, participle. If a library is ever wanted, participle (no code generation).
- **Status:** current (C.1 ★ accepted in chat 2026-11-15)

### 2026-11-14 · 1.2 v1 scope
- **Decision:** v1 = engine + CLI covering arithmetic, relative dates, ranges, timezones and display formats. Then business days + holidays, then recurrence + cron, then the GUI.
- **Why:** A usable CLI ships first; each later milestone adds one feature family.
- **Rejected:** Building the whole feature list before a first release.
- **Status:** current

### 2026-11-14 · 1.3 Audience
- **Decision:** Personal tool first, kept open to going public later.
- **Why:** Defaults follow the user's preferences (MX, Monday weeks), but nothing is hard-coded that config can't change.
- **Rejected:** Personal-only; public from day one.
- **Status:** current

### 2026-11-14 · 1.4 Input language
- **Decision:** English and Spanish input in v1.
- **Why:** User's choice, against the recommendation. It widens v1: word tables, accents and Spanish word order (see F.1–F.5).
- **Rejected:** English only in v1.
- **Status:** current

### 2026-11-14 · 1.5 Module path, license, git init
- **Decision:** Module path `github.com/primissus/ahorita`. No license yet (README stays "TBD"). OK to `git init`.
- **Why:** Matches the user's GitHub login and their other Go module; a license waits until the tool goes public (1.3). Answered in chat, not in `QUESTIONS.md`.
- **Rejected:** A bare local module name (`ahorita`); MIT or Apache-2.0 now.
- **Status:** current

## Grammar

### 2026-11-14 · 2.1 The comma is a pipe
- **Decision:** `a, b, c` is a left-to-right pipeline: each stage is applied to the previous result. `|` is the same operator (`today | end of day | start of hour | to UTC`).
- **Why:** The user's proposal. One rule covers narrowing, converting and setting a zone.
- **Rejected:** The comma as "narrow in either order" only; the comma meaning three different things.
- **Status:** current. What happens to the notebook's right-anchored forms (`end of day, today`) is proposed in C.2.

### 2026-11-14 · 2.2 Timezone operators
- **Decision:** `@` interprets (`2pm @ Tokyo`), `to` converts (`now to Tokyo`), and `in <place>` is accepted too. What follows `in` decides its meaning: a duration (`in 3 months`), a period (`in Q3`) or a place (`in Tokyo`).
- **Why:** User chose A and B together: explicit operators plus the natural-language form.
- **Rejected:** `in` as the only spelling.
- **Status:** current. Whether `in <place>` interprets or converts is proposed in C.3.

### 2026-11-14 · 2.3 Periods are spans
- **Decision:** `last week`, `next month`, `in Q3`, `on sept`, `2nd week, h2` give a span. `-t date` shows its start, `-t range` the whole span, `end of …` its end. `today - 1w` stays a single date.
- **Why:** A period has two ends; picking one silently loses the other.
- **Rejected:** `next month` = today + 1 month.
- **Amendment (2026-11-20):** `A to B` is a span like `from A to B` when B is a value (`9am to 5pm`, `monday to friday`). When B is a unit, keyword or zone (`now to Tokyo`, `3 days to hours`), `to` stays the convert stage. A zone typed on the end of a span applies to a clock-only start too (`sat 12:30 to sat 3 pm pst` is PST on both ends); an explicit zone on the start wins.
- **Amendment (2026-12-29):** `last`/`next` + a counted duration is a rolling window, not a calendar period (Audit 3.4), and a range of two bare clocks can cross midnight (Audit 3.1).
- **Status:** current

### 2026-11-14 · 2.4 Unit letters are case-sensitive
- **Decision:** `m` = minute, `M` = month. Full words always work (`min`, `month`, `months`). Combined forms work (`1h30m`).
- **Why:** User's choice.
- **Rejected:** `mo` as the only month letter.
- **Status:** current. The full letter table and ISO 8601 durations are proposed in C.4.

### 2026-11-14 · 2.5 Accepted input formats
- **Decision:** ISO date, ISO/RFC 3339 date-time, `14:30`, `2pm`/`2:30pm`, Unix seconds (`@1700000000`), Unix milliseconds, month names (`aug 20`, `20 aug`, `aug 20th`), slash dates. The active language decides which words are accepted.
- **Why:** All ticked by the user.
- **Rejected:** none
- **Status:** current. Slash-date order and how milliseconds are told from seconds are proposed in C.5.

## Meaning

### 2026-11-14 · 3.1 Which weekday
- **Decision:** `last X` = the most recent X strictly before today. `next X` = the first X strictly after today. `this X` = the X in the current week. `closest X` = the nearest X in either direction, today if today is X.
- **Why:** "Strictly before/after" never returns today, which is the least surprising reading.
- **Rejected:** `next X` = the X in next week.
- **Status:** current

### 2026-11-14 · 3.2 Dates without a year
- **Decision:** `on aug 20th` is this year even if it has passed. `next aug 20` gives the next one.
- **Why:** Matches the notebook.
- **Rejected:** Always the next occurrence.
- **Status:** current

### 2026-11-14 · 3.3 Week numbers
- **Decision:** `2nd week` / `week 2` follow ISO week numbering. Week rules (first day of the week and the like) are configurable.
- **Why:** User's choice.
- **Rejected:** Days 8–14 of the period; the second full week.
- **Status:** current. How ISO numbering applies inside a period that isn't a year (`2nd week, h2`) is proposed in C.6.

### 2026-11-14 · 3.4 Week start
- **Decision:** Weeks start on Monday by default; configurable. `end of week` = end of the week's last day (Sunday by default). `end of work week` = end of Friday.
- **Why:** ISO convention and the user's locale.
- **Rejected:** Sunday start as the default.
- **Status:** current

### 2026-11-14 · 3.5 Month-end arithmetic
- **Decision:** `2026-01-31 + 1M` clamps to the last day of the month (`2026-02-28`). Configurable back to Go's overflow.
- **Why:** "One month after Jan 31" landing in March surprises people.
- **Rejected:** Go's `AddDate` overflow (`2026-03-03`) as the default.
- **Status:** current

### 2026-11-14 · 3.6 Mixing types
- **Decision:** (a) Date ± hours becomes a date-time starting at 00:00 (`2026-06-02 - 1h` → `2026-06-01T23:00`). (b) `date1 - date2` keeps its sign (`-40d`). (c) Only duration × number is allowed; any other multiplication is an error.
- **Why:** Each is the reading that loses no information.
- **Rejected:** Erroring on date ± hours; always-positive differences.
- **Status:** current

### 2026-11-14 · 3.7 Counting between two dates
- **Decision:** End dates are not counted by default (Monday → Friday = 4). The `inclusive` keyword counts them. The default is configurable.
- **Why:** Matches plain date subtraction.
- **Rejected:** Always inclusive; inclusive only for business days.
- **Amendment (2026-12-29):** `<unit> from A to B` counts both ends, so it equals `from A to B, in <unit>` (see Audit 1.5). `between A and B`, `B - A`, `<unit> to X` and `<unit> since X` stay distances; `inclusive` and `count_inclusive` apply only to those.
- **Status:** current

### 2026-11-14 · 3.8 Day words vs "ago"
- **Decision:** `yesterday`, `tomorrow` are dates (`today ± 1d`). `2d ago` keeps the time of day (`now - 2d`).
- **Why:** A day word names a day; "ago" measures back from this moment.
- **Rejected:** `yesterday` = `now - 1d` (the notebook's reading).
- **Status:** current. The user also asked to "consider the format"; the reading is proposed in C.7.

### 2026-11-14 · 3.9 Default output type
- **Decision:** With no `-t`, the output follows the result: `today` → date, `now` → date-time, `a - b` → range.
- **Why:** No flag needed for the common case.
- **Rejected:** Always date-time.
- **Status:** current

### 2026-11-14 · 3.10 Ambiguous input and `--strict`
- **Decision:** Make the best guess quietly; `--explain` shows how the input was read. `--strict` turns every ambiguity into an error.
- **Why:** Quiet by default suits snippets; strict suits scripts.
- **Rejected:** Warnings on stderr by default.
- **Status:** current

### 2026-11-14 · 3.11 Converting calendar units
- **Decision:** `3 months to days` is an error unless there's a start date.
- **Why:** The answer is 89–92 depending on the start.
- **Rejected:** Counting from today silently; average month length.
- **Status:** current. The exact anchored syntax is proposed in N7.

### 2026-12-29 · Audit 1.1 `today` arithmetic
- **Decision:** `today` ± days, weeks, months, years or business days is a date. Clock units on `today` still count from the current time (`today + 24h` = this time tomorrow), also after calendar units (`today + 1d + 2h`).
- **Why:** `today` is a date, so `(today + 3d) - today` must be `3d` and `today + 1d == tomorrow` must hold.
- **Rejected:** Promoting every `today` arithmetic to `now`.
- **Status:** current

### 2026-12-29 · Audit 1.5 Counting `from … to`
- **Decision:** `<unit> from A to B` is evaluated as the span `from A to B` and then converted, so both ends count: `days from tuesday to friday` = 4 days, `mondays from` one Monday `to` the next = 2. It ignores `inclusive` and `count_inclusive`, so nothing is counted twice.
- **Why:** The same words gave 4 or 5 days depending on where the unit was typed.
- **Rejected:** Making every count inclusive.
- **Status:** current

### 2026-12-29 · Audit 2.1 Supported years
- **Decision:** A date, date-time or span outside years 1–9999 is an error. Standalone durations aren't limited by this; they only fail when the number itself doesn't fit.
- **Why:** Past those years ISO dates stop being readable and Go's `time.Time` overflows into garbage (`now + 1000000000000y` printed year -169108096481).
- **Rejected:** Printing five-digit years.
- **Status:** current

### 2026-12-29 · Audit 2.3 Difference between date-times
- **Decision:** `B - A` starts at A and walks whole calendar days on A's local clock toward B, then adds the real time left over. A negative result walks backwards from A the same way. Conversions (`in hours`) still use the real elapsed time. `-t range` measures from now the same way.
- **Why:** 9:00 to 9:00 two days later is two days, even when DST makes it 47 hours; and `A + (B - A)` gives back B.
- **Rejected:** Dividing the elapsed time by 24 hours (`1d 23h`).
- **Status:** current

### 2026-12-29 · Audit 3.1 Overnight ranges
- **Decision:** In a range of two times of day without dates, an end earlier than the start is on the next day: `10pm to 6am` is 8 hours. Reversed ranges with a date on either end are still an error, and `22:00 - 6:00` is still `16h`.
- **Why:** A night shift is the only useful reading of those words.
- **Rejected:** An error; applying the rule to subtraction.
- **Status:** current

### 2026-12-29 · Audit 3.4 Rolling windows
- **Decision:** `last N` / `next N` of a calendar unit includes today: `last 7 days` ends today, `next 2 weeks` starts today. `past N` = `last N`. Clock units run up to, or from, this moment (`last 24 hours`). After another stage the window is anchored on that stage, at the end of a span for `last` and at its start for `next`.
- **Why:** That is how reports and dashboards count, and `last week` already names the calendar week.
- **Rejected:** Windows that leave today out.
- **Status:** current

### 2026-12-29 · Audit 3.7 Spoken words
- **Decision:** `noon` is 12:00 and `midnight` is 00:00 of the day it goes with. `this weekend` is the weekend that contains today or comes next; `next` and `last` move it a week. Bare `fin de semana` keeps meaning "end of week" with its strict-mode tie. Number words (one to twelve, `a`, `una`) count only before a unit. Spoken clocks (`quarter to 1pm`, `1 y media pm`) need a whole hour with am or pm. With 1 to 12 minutes, `10 to 1pm` can also be a range, so `--strict` rejects it.
- **Why:** Each word gets one meaning that doesn't depend on the time of day; without am or pm a spoken clock is a guess between two times.
- **Rejected:** Guessing am or pm; `midnight` as the end of the day.
- **Status:** current

### 2026-12-29 · Audit 3.9 Fractional days, rounding and ISO input
- **Decision:** A fraction of a day or week is whole calendar days plus a fixed remainder (`1.5 days` = `1d 12h`, `1d / 2` = `12h`). Months and business days must stay whole. `round|floor|ceil to <step>` moves a time to a multiple of the step, counted from local midnight, up to one day; half rounds up. ISO 8601 durations (`P1DT2H`) and weeks (`2026-W46`, `2026-W46-6`) are accepted; an ISO week is always Monday to Sunday, whatever `week_start` says.
- **Why:** Half a day has one useful reading, half a month doesn't. ISO forms come from other tools and must keep their ISO meaning.
- **Rejected:** Average month lengths; rounding months or spans.
- **Status:** current

## Timezones

### 2026-11-15 · 4.1 Turning a place name into a timezone
- **Decision:** Match the city part of standard IANA zone names (`Tokyo` → `Asia/Tokyo`), plus a small alias list (`CDMX`, `NYC`, `SF`, etc.).
- **Why:** Fast, offline, zero heavy dependencies; covers major cities and common shorthand. Answered in chat (★ accepted).
- **Rejected:** Embedding GeoNames; online geocoding.
- **Status:** current

### 2026-11-15 · 4.2 Timezone abbreviations
- **Decision:** Accept a fixed list of unambiguous abbreviations (`JST`, `EST`, `PST`, etc.) as fixed offsets. Ambiguous abbreviations (`CST`, `CDT`, `IST`, `BST`, `AST`) return an error listing candidates.
- **Why:** Prevents silent misinterpretation of `CST` or `IST` across regions. Answered in chat (★ accepted).
- **Amendment (2026-11-20):** an ambiguous abbreviation resolves to the local zone when the local zone currently uses that abbreviation (`CST` in America/Mexico_City); otherwise, and under `--strict`, it still errors. A bare abbreviation may follow a clock: `sat 12:30 pm pst`.
- **Rejected:** Config mapping per abbreviation; rejecting all abbreviations.
- **Status:** current

### 2026-11-15 · 4.3 Default zone
- **Decision:** Use the system's local timezone by default, overridable with `TZ`, `AHORITA_TZ`, config `tz`, or `--tz`.
- **Why:** Matches standard CLI expectations while remaining deterministic when overridden or injected. Answered in chat (★ accepted).
- **Rejected:** Always defaulting to UTC.
- **Status:** current

### 2026-11-15 · 4.4 Timezone data
- **Decision:** Embed Go's timezone database (`_ "time/tzdata"`).
- **Why:** Ensures consistent timezone resolution across OSes and WebAssembly (about 450 KB binary cost). Answered in chat (★ accepted).
- **Rejected:** Relying solely on OS zoneinfo files.
- **Status:** current

### 2026-11-17 · 4.5 Fuzzy timezone dictionary, unquoted article preservation, and parentheses grouping (Plan 12)
- **Decision:**
  1. Export `LookupZone(name string, strict bool)` with an expanded place dictionary (US/MX/CA states and regions, countries, and non-IANA major cities/exonyms) and deterministic tiered fuzzy matching for non-slashed queries of length ≥ 4 (Tier 1 word-prefix → Tier 2 substring → Tier 3 Optimal String Alignment Damerau-Levenshtein with `maxDist = 1`, or `2` only when both query and candidate have length ≥ 9 and share/transpose the first character). Unambiguous matches auto-resolve when `strict == false` and return `did you mean: ...` under `--strict` or when multiple distinct zones match. `--tz` falls back to `LookupZone(value, false)` when `time.LoadLocation` fails (while still rejecting `"Local"`).
  2. Preserve unquoted place names starting with Spanish articles (`Los Angeles`, `LA`, `La Paz`, `El Salvador`, `Las Vegas`) and following Spanish `a` (`ahora a LA`) in `Normalize` by only dropping `"a la"`/`"a las"` before `Clock`/`Number`/`Quantity` and only dropping single-word `"el"`/`"la"`/`"los"`/`"las"` when followed by a Spanish-vocab/special-phrase/number/quantity token.
  3. Support `"(" span-expr ")"` grouping in the parser (`parsePrimary`), allow `(today - 1d) 2pm` via `canTakeClock`, and parenthesize lower-precedence sub-expressions in `Expr.String()` for clean AST round-tripping.
- **Why:** Allows natural unquoted place names, common states/countries/cities, mild typos, and grouped sub-expressions like `(now - 1 business day) to los_angeles` and `2 * (1h + 30m)` while preserving offline determinism, `--strict` guarantees, and all Spanish grammar.
- **Rejected:** Dropping Spanish articles unconditionally (breaks `Los Angeles`/`LA`); allowing edit distance 2 on short words (causes false positives like `Atlantis` → `Atlanta`).
- **Status:** current

## CLI

### 2026-11-14 · 5.1 Unquoted input
- **Decision:** `ahorita now + 2d` works: arguments are joined with spaces. Flags go before the expression.
- **Why:** Less quoting in snippets. (`*` and `|` still need quotes in a shell.)
- **Rejected:** Requiring one quoted argument.
- **Status:** current

### 2026-11-14 · 5.2 Display format syntax
- **Decision:** Java-style tokens (`dd-MM-yyyy HH:mm`) plus named presets (`iso`, `rfc3339`, `unix`, `human`). English order is month-first (`MM-dd-yyyy`); Spanish order is day-first.
- **Why:** `mm` must mean minutes; Java-style tokens are the most widely known.
- **Rejected:** strftime, Go layouts, the lowercase `dd-mm-yyyy` style.
- **Status:** current. Where the language-dependent order applies is proposed in C.8.

### 2026-11-14 · 5.3 Default display
- **Decision:** ISO (`2026-11-16`, `2026-11-16T14:30:00-06:00`).
- **Why:** Suits scripts and sorts correctly.
- **Rejected:** Human-readable by default.
- **Amendment (2026-11-20):** a date-time or time result in a zone whose offset differs from the local zone gets the zone name appended (`2026-11-21T12:30:00-08:00 PST`). Not for UTC, bare offsets, or an explicit `-f` pattern. `--show-timezone` forces it always.
- **Status:** current

### 2026-11-14 · 5.4 Flags
- **Decision:** `-n` (no trailing newline), `-c` (copy to clipboard), `--json`, `--explain`, `--strict`, `--config-file`, `-f/--format`, `--calendar`, `--day-week-start`, `-o/--output <file>`, plus `-t/--type`.
- **Why:** User's list.
- **Rejected:** none
- **Status:** current. What `--calendar` takes is proposed in C.10.

### 2026-11-14 · 5.5 Listings are expressions
- **Decision:** Holiday lists, cron explanations and calendars are expressions (`holidays MX 2026`), not subcommands.
- **Why:** The GUI gets them for free.
- **Rejected:** Subcommands.
- **Status:** current

### 2026-11-14 · 5.6 Bare `ahorita`
- **Decision:** Prints `now`.
- **Rejected:** Interactive prompt; help.
- **Status:** current

### 2026-11-14 · 5.7 Interactive mode with variables
- **Decision:** Later.
- **Status:** deferred

### 2026-11-14 · 5.8 Settings
- **Decision:** Env vars and flags (`AHORITA_TZ`, `AHORITA_FORMAT`, …). Precedence: flag > env > default.
- **Why:** User chose A (no config file in v1).
- **Rejected:** A config file in v1.
- **Status:** current, but it conflicts with 3.3, 5.4 (`--config-file`) and 6.2, which all ask for a config file. Resolution proposed in C.9.

### 2026-11-14 · 5.9 Distribution
- **Decision:** `go install` only, for now.
- **Rejected:** Homebrew tap, goreleaser.
- **Status:** current

### 2026-11-14 · CLI flag parsing
- **Decision:** stdlib `flag`.
- **Why:** The stdlib-first rule in CLAUDE.md. Each flag is registered under its short and long name.
- **Rejected:** cobra, kong (no subcommands to justify them, see 5.5).
- **Status:** current

## Business days & holidays

### 2026-11-14 · 6.1 Holiday source
- **Decision:** Offline rules from `github.com/rickar/cal/v2` (v2.1.33 has an `mx` package). No network.
- **Why:** Instant and works offline. Dependency reason: holiday rules for ~40 countries are data we shouldn't maintain by hand.
- **Rejected:** Online API with a cache; offline-then-online. Revisit after v1.
- **Status:** current

### 2026-11-14 · 6.2 Default region
- **Decision:** MX. Settable by env var (and config file, see C.9). Official public holidays only. State-level holidays later.
- **Status:** current (state-level: deferred)

### 2026-11-14 · 6.3 Weekend
- **Decision:** Saturday and Sunday; configurable.
- **Rejected:** Per-country weekends.
- **Status:** current

### 2026-11-14 · 6.4 Own days off
- **Decision:** In v1 of the business-days milestone: passed as a parameter that points at a calendar.
- **Why:** User's choice.
- **Rejected:** Later.
- **Status:** current. The file format is proposed in C.10.

### 2026-11-14 · 6.5 Starting on a non-business day
- **Decision:** `saturday + 1 business day` = Monday. The start day isn't counted, as in spreadsheets' WORKDAY.
- **Rejected:** Roll to Monday first, then add.
- **Status:** current

### 2026-11-14 · 6.6 `next business day`
- **Decision:** Strictly after: the following business day even when today is one. `on or after` keeps a business day as it is.
- **Rejected:** Same day if it's a business day.
- **Status:** current

## Recurrence, calendars, cron

### 2026-11-14 · 7.1 `every day 2nd`
- **Decision:** The 2nd of every month. Every other day is `every 2 days`.
- **Status:** current. The user's other forms (`every weekday 2nd`, `every day-year 2nd`) are proposed in C.11.

### 2026-11-14 · 7.2 Calendar outputs
- **Decision:** A list of the next N dates, an `.ics` file, and a month grid in the terminal.
- **Why:** iCalendar (`.ics`, RFC 5545) is the one globally used calendar format; the others (jCal, xCal, CSV imports) are re-encodings of it and aren't needed.
- **Status:** current

### 2026-11-14 · 7.3 Recurrence format
- **Decision:** RFC 5545 RRULE via `github.com/teambition/rrule-go` (v1.8.2).
- **Why:** The format calendars use; converts to a date list, `.ics` and cron. Dependency reason: correct RRULE expansion is more than a few lines.
- **Rejected:** A format of our own (the user is fine with one if RRULE proves heavy).
- **Status:** current

### 2026-11-14 · 7.4 Cron operations
- **Decision:** Text → cron, cron → next run times, cron → plain-language explanation.
- **Status:** current

### 2026-11-14 · 7.5 Cron format
- **Decision:** Standard 5-field.
- **Rejected:** Optional seconds; Quartz/AWS/GitHub variants.
- **Status:** current

### 2026-11-14 · 7.6 Schedules cron can't express
- **Decision:** Several cron lines when that works, otherwise an error. Under `--strict`, always an error.
- **Rejected:** Approximations with a warning.
- **Status:** current

### 2026-11-15 · 7.7 Cron and timezones
- **Decision:** Output cron in the given (or local) zone. When converting a recurrence to another zone (`to <zone>`) and then `to cron`, shift the time/weekday into that zone and attach a warning note if the weekday shifts or DST differs between the zones.
- **Why:** Keeps local schedules accurate by default while making UTC/cross-zone drift explicit. Answered in chat (★ accepted).
- **Rejected:** Silent UTC conversion; rejecting zone conversions on recurrences.
- **Status:** current

### 2026-11-15 · 7.8 Cron parsing and evaluation
- **Decision:** Parse and evaluate 5-field cron expressions via `github.com/robfig/cron/v3` (`v3.0.1`).
- **Why:** Provides standard 5-field cron parsing (`ParseStandard`), range/step/list/month/weekday validation, and timezone-aware `Schedule.Next` stepping in a small focused dependency. Dependency reason: complete cron bitmask/calendar field evaluation is error-prone to duplicate.
- **Rejected:** A hand-written cron matcher.
- **Status:** current

## GUI

### 2026-11-14 · 8.1 Kind of GUI
- **Decision:** A button calculator with date pickers.
- **Rejected:** Notepad sheet, launcher popup, terminal UI (for now).
- **Status:** current

### 2026-11-14 · 8.2 Platforms
- **Decision:** Web first.
- **Status:** current

### 2026-11-15 · 8.3 GUI framework
- **Decision:** React + TypeScript, with the Go engine compiled to WebAssembly (`GOOS=js GOARCH=wasm`).
- **Why:** Calls the exact same `expr.Run` engine in the browser, preserving the one-engine rule with no duplicate date logic (C.12 ★ accepted in chat).
- **Rejected:** Kotlin Multiplatform (cannot call Go directly without WebAssembly or duplicating the engine).
- **Status:** current
