# ahorita

A date & time calculator. Type an expression in English or Spanish, get a date back.

```sh
ahorita now + 2d
ahorita "2026-06-02 - 1h"
ahorita -t date next month
ahorita "2026-12-24 - today"          # → 40d
ahorita now, to UTC
ahorita hace 2 días
```

Two front ends, one engine:

- **CLI**: fast, scriptable, pipe-friendly. Meant to be dropped into shell snippets and text expanders. This is v1.
- **GUI**: a web calculator with buttons and date pickers for the same operations (React + TypeScript calling the Go engine compiled to WebAssembly).

> Status: complete across the Go engine, CLI (`cmd/ahorita`), and Web GUI (`cmd/wasm` + `web/`). Supports arithmetic, relative dates, ranges, timezones, business days and holidays, recurrence, cron, `.ics` calendars, month grids, display formats, English and Spanish. The build plan is in [`plans/`](plans/README.md).

## Install

### Homebrew

```sh
brew install --cask primissus/tap/ahorita
```

Or tap first:

```sh
brew tap primissus/tap
brew install --cask ahorita
```

## Usage

```sh
ahorita                       # prints now
ahorita now + 2d              # unquoted expression arguments are joined with spaces
ahorita -t date next month    # flags go before the expression
ahorita -- -06:00             # use -- before expressions starting with -
ahorita "today | end of day"  # quote | and * in a shell; commas don't need quotes
printf "today\ntomorrow\n" | ahorita  # evaluates non-empty lines from stdin
ahorita -o standup.ics 'every monday 9am, to ics'
```

- **Flags before the expression:** flag parsing stops at the first non-flag argument, so `ahorita now + 2d -t date` treats `-t date` as part of the expression. Put flags first (`ahorita -t date now + 2d`).
- **Expressions starting with `-`:** pass `--` to end flag parsing (`ahorita -- -06:00`).
- **Shell quoting:** `|` and `*` are interpreted by shells (`ahorita "today | end of day"`, `ahorita "2h * 3"`). Use `,` as a shell-safe pipe (`ahorita today, end of day`).
- **Stdin:** when no expression arguments are passed and stdin is not a terminal, every non-empty line on stdin is evaluated and printed on its own line. In a terminal with no arguments, `ahorita` evaluates `now`.

### Flags

| Flag | Config key | Values | Effect |
|---|---|---|---|
| `-t`, `--type` | `type` | `date`, `datetime`, `time`, `range`, `relative` | Output value type |
| `-f`, `--format` | `format` | pattern or preset (`iso`, `rfc3339`, `unix`, `human`, `short`, `json`, `yaml`) | Display format |
| `--tz` | `tz` | IANA zone, place, alias, or fuzzy name (e.g. `America/Mexico_City`, `los_angeles`, `CDMX`, `UTC`) | Default timezone (defaults to system zone) |
| `-z`, `--show-tz`, `--show-timezone` | `show_timezone` | `true`, `false` (flag alone sets `true`) | Always append the timezone to formatted output (it is added automatically when the result is in a zone other than your local one, unless you give `-f`) |
| `--units` | `units` | `long`, `short`, `none` | Unit display style on numeric results (default `long`) |
| `--lang` | `lang` | `en`, `es` | Default language (defaults from `LC_ALL` / `LANG`, else `en`) |
| `--strict` | `strict` | `true`, `false` (flag alone sets `true`) | Error on ambiguous input or out-of-order stages |
| `--day-week-start` | `week_start` | weekday name in English or Spanish | First day of the week (default `monday`) |
| `--week-one` | `week_one` | `iso`, `first-day`, `full`, `days` | First week of period rule (default `iso`) |
| `--month-overflow` | `month_overflow` | `clamp`, `overflow` | Month arithmetic end-of-month rule (default `clamp`) |
| `--count-inclusive` | `count_inclusive` | `true`, `false` (flag alone sets `true`) | Include both end dates when counting |
| `--country` | `country` | two-letter country code, or `none` | Holiday calendar (default `MX`; `none` disables holidays) |
| `--weekend` | `weekend` | weekday names (EN or ES, comma-separated), or `none` | Non-working weekend days (default `saturday,sunday`) |
| `--calendar` | `calendar` | path *(repeatable flag; comma-separated in env/config)* | Days-off file(s) (`#` comments, one date or whole-day span per line) |
| `-n` | — | — | Omit trailing newline |
| `-c` | — | — | Copy output (without trailing newline) to clipboard |
| `--json` | — | — | Print JSON (`Result` object, one per line) |
| `--yaml` | — | — | Print YAML (`Result` document) |
| `--explain` | — | — | Print evaluation stages to stderr (or inside JSON with `--json`) |
| `--is-valid` | — | — | Print `true` or `false` whether the expression is valid |
| `--config` | — | `get`/`set`/`unset`/`list` | Inspect or update persistent config settings (`--config set format=human`) |
| `--config-file` | — | path | Config file path (errors if missing) |
| `-o`, `--output` | — | path | Write output to file instead of stdout |

### Environment variables & config file

Precedence is **flag > environment variable > config file > default**.

Manage persistent settings directly with `--config` (Git-style, accepting canonical keys, `AHORITA_*` names, or flag names):

```sh
ahorita --config set format=human          # persist a setting (or: set format human)
ahorita --config set lang=es strict=true   # set multiple keys at once
ahorita --config set alias.standup="next monday 9am"  # define an expression alias
ahorita --config get format                # read the configured value
ahorita --config unset format              # remove a setting from config.toml
ahorita --config list                      # list all settings (also: ahorita --config)
```

- Every setting in the table has an environment variable named `AHORITA_` + the config key in upper case: `AHORITA_TYPE`, `AHORITA_FORMAT`, `AHORITA_TZ`, `AHORITA_SHOW_TIMEZONE`, `AHORITA_UNITS`, `AHORITA_LANG`, `AHORITA_STRICT`, `AHORITA_WEEK_START`, `AHORITA_WEEK_ONE`, `AHORITA_MONTH_OVERFLOW`, `AHORITA_COUNT_INCLUSIVE`, `AHORITA_COUNTRY`, `AHORITA_WEEKEND`, `AHORITA_CALENDAR`.
- `AHORITA_CONFIG` overrides the config file path (errors if missing). Standard `TZ`, `LC_ALL`, and `LANG` (values starting with `es` default to Spanish) are also honored.
- Default config file path: `$XDG_CONFIG_HOME/ahorita/config.toml`, or `~/.config/ahorita/config.toml`. Missing default files are ignored.
- **Days-off files (`--calendar`):** plain text with one ahorita expression per line evaluating to a date (`2026-11-02`, `next friday`) or a whole-day span (`2026-12-24 .. 2027-01-02`), or an `.ics` file (all-day events and RRULEs within 1 year before to 5 years after `now`). Blank lines and `#` comments (full-line or inline) are ignored in text files. Passing `--calendar` on the CLI overrides `AHORITA_CALENDAR` and `calendar` in config.

Sample `~/.config/ahorita/config.toml`:

```toml
# Output formatting
# type = "date"
# format = "human"
# show_timezone = false
# units = "long"

# Locale and timezone
# tz = "America/Mexico_City"
# lang = "es"

# Evaluation rules
# strict = false
# week_start = "monday"
# week_one = "iso"
# month_overflow = "clamp"
# count_inclusive = false

# Business days & holidays
# country = "MX"
# weekend = "saturday,sunday"
# calendar = "~/.config/ahorita/days-off.txt"

# Expression aliases (also persisted automatically when running `ahorita "name = expr"`)
# [aliases]
# standup = "next monday 9am"
# "oncall week" = "if today is friday, from today to next friday, else from last friday to this friday"
```

## Output types

`-t, --type` picks the output shape. Without it, the type follows the result.

| Type       | Example output              |
|------------|-----------------------------|
| `date`     | `2026-11-16`                |
| `datetime` | `2026-11-16T14:30:00-06:00` |
| `time`     | `14:30`                     |
| `range`    | `2d 4h` / start → end       |
| `relative` | `in 2 days` / `3 weeks ago` |

The default display is ISO. `-f, --format` takes a pattern (`dd-MM-yyyy`, `d/M/yy`, `HH:mm`) or a preset (`iso`, `rfc3339`, `unix`, `human`, `short`, `json`, `yaml`). A trailing `, format <preset|pattern>` stage in the expression overrides `-f` for that expression: `today, format dd-MM-yyyy`, `now | format human`, `today, format json`. It must be the last stage; everything after `format` is the pattern (quotes optional).

**Presets**

| Preset    | Date (EN / ES)                          | Date-time (EN / ES)                                     | Time (EN / ES)      |
|-----------|-----------------------------------------|---------------------------------------------------------|---------------------|
| `iso`     | `2026-11-14`                            | `2026-11-14T14:30:00-06:00`                             | `14:30`             |
| `rfc3339` | `2026-11-14T00:00:00-06:00`             | `2026-11-14T14:30:00-06:00`                             | — *(error)*         |
| `unix`    | `1794636000` *(00:00 that day)*         | `1794688200`                                            | — *(error)*         |
| `human`   | `Sat, Nov 14, 2026` / `sáb 14 nov 2026` | `Sat, Nov 14, 2026, 2:30 PM` / `sáb 14 nov 2026, 14:30` | `2:30 PM` / `14:30` |
| `short`   | `11-14-2026` / `14-11-2026`             | `11-14-2026 14:30` / `14-11-2026 14:30`                 | `14:30`             |

**Pattern tokens**

| Token                       | Meaning      | Example                                      |
|-----------------------------|--------------|----------------------------------------------|
| `yyyy` / `yy`               | Year         | `2026` / `26`                                |
| `MMMM` / `MMM` / `MM` / `M` | Month        | `June` / `Jun` / `06` / `6`                  |
| `dd` / `d`                  | Day of month | `02` / `2`                                   |
| `EEEE` / `EEE`              | Weekday      | `Tuesday` / `Tue` *(ES: `martes` / `mar`)*   |
| `HH` / `H`                  | Hour (0–23)  | `09` / `9`                                   |
| `hh` / `h`                  | Hour (1–12)  | `02` / `2`                                   |
| `mm` / `m`                  | Minute       | `05` / `5`                                   |
| `ss` / `s`                  | Second       | `07` / `7`                                   |
| `a`                         | AM / PM      | `PM` *(ES: `p. m.`)*                         |
| `XXX`                       | Zone offset  | `-06:00`, `Z`                                |
| `'text'`                    | Literal text | `'T'`, `'de'` (`''` for `'`)                 |

## Expression examples

Stages are separated by `,` or `|` and run left to right, each applied to the previous result: `today | end of day | to UTC`. In a shell, `|` and `*` need quotes; the comma doesn't.

Unit letters: `s`, `m` (minute), `h`, `d`, `w`, `M` (month), `y`. Words always work (`min`, `months`, `días`).

**Arithmetic**
```
today
now - 1d
today + 3 days           → stays a date (now + 3 days keeps the time)
2026-06-02 + 2d
2026-06-02 - 1h
date1 - date2            → a length that remembers both ends
2h * 3
2 * (1h + 30m)
-4 * 50m                 → -3h 20m (at the start of a later stage, - subtracts instead)
5 days + 1               → 6d (the number inherits days)
6 days / 2               → 3d
8h / 30m                 → 16 (how many times it fits)
1.5 days                 → 1d 12h
from monday to friday, in weeks, + 0.6, fixed 2  → 1.31 weeks
5 / 2, round             → 3 (also ceil, floor, abs)
2026-11-14 14:38, round to 15m  → 2026-11-14T14:45:00-06:00 (also floor, ceil)
1 / 8, fix 3             → 0.125
```

`today` plus or minus days, weeks, months, years or business days is a date. Clock units on `today` count from the current time (`today + 24h` is this time tomorrow).

Dates run from year 1 to year 9999; a result outside that range is an error. The difference between two date-times is whole calendar days first, then the hours that really passed, so 9:00 to 9:00 two days later is `2d` even across a daylight saving change (`in hours` gives the real `47 hours`).

A bare number added to or subtracted from a single-unit duration inherits that unit. Mixed durations require an explicit unit. A fraction of a day becomes hours: `1.5 days` is `1d 12h` and `1d / 2` is `12h`. Months and business days must stay whole (`1.5 years` is `1y 6M`, `1.5 months` is an error). A duration divided by a duration is a plain number; months only divide by months or years. `round`, `floor` and `ceil` `to <step>` move a time to a multiple of the step counted from midnight. `fix` / `fixed` controls displayed decimal places (0–15). Math functions accept numbers, either as pipeline stages or as calls such as `round(5 / 2)`.

**Relative / natural language**
```
yesterday                → today - 1d (a date)
2d ago                   → now - 2d (keeps the time)
two days ago             → number words up to twelve (an hour ago, in two weeks)
day after tomorrow
tomorrow noon            → also midnight, 00:00 of that day
quarter past 1pm         → 13:15 (also half past 1pm, 15 to 1pm; am or pm is required)
last week                → the previous Monday–Sunday (a span)
today - 1w, monday       → snap to that week's Monday
past monday
closest monday
end of day, today
EoD                      → end of day (also SoD, EoW, SoW, EoM, SoM, EoQ, SoQ, EoY, SoY)
end day                  → "of" is optional (start day, end minute, start month, end year)
end of week, this week
next month
in 3 months
in Q3
2nd week, H2
week 2
2026-W46                 → an ISO week, 2026-11-09 → 2026-11-15 (2026-W46-6 is its Saturday)
on aug 20th              → this year
on sept, past year
last friday of november  → position in a period: first, 2nd, …, last
last business day of month
next weekend             → also this, last
3 days after 2026-12-25  → 2026-12-28 (also before, from now)
last 7 days              → a rolling window that includes today (last week is the calendar week)
```

**Durations & ranges**
```
2h
90m                      → 1h 30m
P1DT2H                   → 1d 2h (ISO 8601 durations)
180s in hours            → 0.05 hours (direct conversion; also millis, halfs, quarters)
yesterday 2pm - now, in hours
during 2 days
during 6 weeks, starting …
<a> .. <b>
how many <unit> between <a> and <b>  → the distance: 4 days from the 16th to the 20th
days to 2027-01-01       → shorthand count from today/now
days to 2027
days since 2026-01-01    → 317 days
days in february         → 28 days
week number of 2026-12-25  → 52
day of year 2026-11-14   → 318
days from 2026-11-16 to 2026-11-20   → counts both ends: 5 days
```

`<unit> from A to B` counts both ends, exactly like `from A to B, in <unit>`: `days from tuesday to friday` is `4 days`. The other forms measure the distance and leave the start out: `days between tuesday and friday` is `3 days`, `friday - tuesday` is `3d`, `days to 2027` is `48 days`, and `days since 2026-01-01` is `317 days`. `inclusive` and `--count-inclusive` add the missing end to a distance; they never change `from … to`.

**Conditionals & aliases**
```
if today is friday, from today to next friday, else from last friday to this friday
oncall week = if today is friday, from today to next friday, else from last friday to this friday
```

**Recurrence & cron**
```
every monday
every monday 9am
every 2 days
every 2 weeks
every 90 minutes
every weekday
every day 2nd
every month 15th
every weekday 2nd
every day-year 2nd
every 2nd monday
every monday and wednesday
every last friday
every last day of month
every monday until 2026-12-07
every 2 weeks starting 2026-12-01
every year aug 20
…, next <n>
…, to cron
…, to ics
…, to grid
cron "0 9 * * 1,3"
cron "0 9 * * 5-7"       → 7 is Sunday, like 0
…, explain
cron "*/15 9-17 * * 1-5", explain  → Every 15 minutes, from 09:00 through 17:59, Monday through Friday
```
By default `every …` and `cron "…"` list the next 5 occurrences; `next N` takes 1–1000. A schedule that never runs (`cron "0 0 30 2 *"`) is an error. `until` includes its last day. Cron can't hold a start date, an end date, "last friday" or "last day of month", so `to cron` is an error for those; `to ics` keeps them. Export directly to a file with `ahorita -o standup.ics 'every monday 9am, to ics'`.

**Timezones**
```
<time> @ <place>         → read the time as that place's time
<date> in <place>
<date>, <tz>
…, to <timezone>         → convert
…, to UTC
now to Tokyo             → places (IANA city names, case- and accent-insensitive)
sat 12:30 pm pst, to cst  → bare zone after a clock; CST = your local zone when it uses CST
9am to 5pm              → a span without "from"
10pm to 6am, in hours    → 8 hours (an earlier end is the next day)
(9am to 5pm), in hours   → 8 hours (spans work inside parentheses)
9am to 5pm @ Tokyo       → a zone on the end applies to both ends
now to Los Angeles       → unquoted multi-word places
now to CDMX              → aliases (CDMX, NYC, DC, SF, LA, Tokio, Londres, …)
now to california        → states, countries & major cities (seattle, guadalajara, spain, japan, …)
now to los_angels        → fuzzy prefix, substring & typo matching (rejected under --strict)
(now - 1 business day) to los_angeles
now to JST               → fixed-offset abbreviations (EST, PST, CET, JST, …; ambiguous like CST error)
18:00 - 9:00             → time of day minus time of day is a duration (9h)
18:00 - 9:00, in minutes, *5, -30m * 5, + (8:00 pst, in cst)  → parentheses can hold a pipeline
now to +09:00            → offsets (+09:00, -06:00, +9, UTC+2, GMT-5)
```
Names containing a keyword (`"Port of Spain"`, `"Ciudad de México"`) still need quotes; places starting with articles (`Los Angeles`, `La Paz`, `El Salvador`, `Las Vegas`, `LA`) work unquoted.

**Business days**
```
<range>, to business days
<day>, next business day
next business day on or after <day>
<day> ± <n> business days
holidays MX 2026
```
By default, `MX` follows Federal Labour Law (LFT art. 74), including the October 1 presidential inauguration every 6 years starting in 2024; pass `--country none` (or another two-letter code) to change it. Election days are also legal rest days in Mexico (LFT art. 74, IX) with no fixed calendar rule — add those dates to a `--calendar` days-off file.

**Spanish**
```
hoy
ahora - 1d
ayer
mañana
hace 2 días
hace una semana
pasado mañana            → también antier, anteayer
mañana al mediodía
cuarto para la 1pm       → 12:45 (1 y cuarto pm, 1 y media pm)
este fin de semana       → sábado y domingo ("fin de semana" solo es el fin de la semana)
la semana pasada
próximo mes
en 3 meses
fin del día
último viernes de noviembre
3 días después de 2026-12-25
últimos 7 días
cada lunes y miércoles hasta 2026-11-23
días en febrero
si hoy es viernes, hoy, sino lunes
```

## Feature list

- Add / subtract dates and times
- Diff two dates into a range
- Multiply durations (days, hours)
- Unit conversion (e.g. `90m` → `1h 30m`, `180s in hours` → `0.05 hours`, `1y in halfs` → `2 halves`)
- Shorthand unit counts (`days to 2027-01-01`, `days since …`, `days from … to …`, `days in february`)
- Positions, offsets and rolling windows (`last friday of november`, `3 days after …`, `last 7 days`)
- Week number and day of year
- Rounding a time to a step (`round to 15m`)
- ISO 8601 durations and weeks (`P1DT2H`, `2026-W46`)
- Boundary acronyms (`EoD`, `SoD`, `EoM`, `SoM`, `EoY`) and `of`-less shorthands (`end day`, `end minute`)
- Conditional `if`/`else` expressions and persisted expression aliases (`name = expr`)
- JSON and YAML output (`--json`, `--yaml`, `-f json`, `-f yaml`)
- Timezone conversion
- Relative dates
- English and Spanish input
- Business days
- Holidays lookup
- Recurring events / calendars
- Cron expression generation
- Custom display formats

## Web GUI

The browser calculator lives in [`web/`](web/) (React + TypeScript + Vite) and delegates 100% of expression parsing, evaluation, and formatting to the Go engine compiled to WebAssembly in [`cmd/wasm/`](cmd/wasm/).

- **WASM bridge (`cmd/wasm/`):** exposes `globalThis.ahoritaRun(input, optionsJSON) -> resultJSON`, accepting `now`, `tz` (browser zone via `Intl.DateTimeFormat().resolvedOptions().timeZone` or user choice), `type`, `format`, `explain`, `aliases`, and all CLI config keys (`lang`, `strict`, `week_start`, `week_one`, `month_overflow`, `count_inclusive`, `country`, `weekend`, `days_off`).

```sh
./web/build-wasm.sh          # compiles web/public/ahorita.wasm and copies wasm_exec.js
cd web && npm install
npm run dev                  # builds WASM and starts Vite dev server
npm run build                # compiles WASM, runs tsc -b, builds static site to web/dist/
npm test                     # runs Vitest engine & UI tests + axe-core accessibility check
node web/verify-cases.mjs    # verifies CASES.md parity between CLI --json and ahorita.wasm
```

## Build

Written in Go (engine + CLI + WASM bridge) and React/TypeScript (Web GUI).

```sh
go build ./...
go test ./...
cd web && npm run build && npm test
```

## License

TBD
