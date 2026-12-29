package expr

import (
	"strings"
	"testing"
	"time"
)

// formCase is one expression checked against the reference context (refCtx),
// with optional changes to it.
type formCase struct {
	in      string
	want    string // default output, zone name included when it is shown
	wantErr string // substring of the error
	tz      string
	now     string // 2006-01-02T15:04 in tz
	strict  bool
	lang    Lang
	cfg     func(*Config)
}

func runForms(t *testing.T, cases []formCase) {
	t.Helper()
	for _, tc := range cases {
		name := tc.in
		if tc.strict {
			name += " (strict)"
		}
		t.Run(name, func(t *testing.T) {
			ctx := refCtx(t)
			if tc.tz != "" {
				ctx.Loc = mustLoc(t, tc.tz)
				ctx.Now = ctx.Now.In(ctx.Loc)
			}
			if tc.now != "" {
				now, err := time.ParseInLocation("2006-01-02T15:04", tc.now, ctx.Loc)
				if err != nil {
					t.Fatal(err)
				}
				ctx.Now = now
			}
			if tc.lang != "" {
				ctx.Cfg.Lang = tc.lang
			}
			ctx.Cfg.Strict = tc.strict
			if tc.cfg != nil {
				tc.cfg(&ctx.Cfg)
			}

			res := Run(tc.in, ctx, Options{}, false)
			if tc.wantErr != "" {
				if res.Error == nil {
					t.Fatalf("Run(%q) = %q, want error containing %q", tc.in, res.Text, tc.wantErr)
				}
				if !strings.Contains(res.Error.Msg, tc.wantErr) {
					t.Fatalf("Run(%q) error = %q, want substring %q", tc.in, res.Error.Msg, tc.wantErr)
				}
				return
			}
			if res.Error != nil {
				t.Fatalf("Run(%q) error: %s", tc.in, res.Error.Msg)
			}
			if res.Text != tc.want {
				t.Fatalf("Run(%q) = %q, want %q", tc.in, res.Text, tc.want)
			}

			// The canonical text must read back as the same tree.
			first, err := Parse(tc.in, ctx.Cfg.Lang)
			if err != nil {
				t.Fatal(err)
			}
			again, err := Parse(first.String(), EN)
			if err != nil {
				t.Fatalf("Parse(%q), the canonical form of %q: %v", first.String(), tc.in, err)
			}
			if !nodesEqualIgnorePos(first.Stages, again.Stages) {
				t.Errorf("%q prints as %q, which reads back as %q", tc.in, first.String(), again.String())
			}
		})
	}
}

func TestDateRange(t *testing.T) {
	const outOfRange = "date is out of range"
	runForms(t, []formCase{
		{in: "now + 1000000000000y", wantErr: outOfRange},
		{in: "now + 1000000y", wantErr: outOfRange},
		{in: "now - 1000000y", wantErr: outOfRange},
		{in: "now + 9000000000000000 days", wantErr: outOfRange},
		{in: "now + 1000000000000 business days", wantErr: outOfRange},
		{in: "1000000y ago", wantErr: outOfRange},
		{in: "during 10000y", wantErr: outOfRange},
		{in: "9999-12-31 + 1d", wantErr: outOfRange},
		{in: "0001-01-01 - 1d", wantErr: outOfRange},
		{in: "@999999999999999999", wantErr: outOfRange},
		{in: "week 999999999999999999", wantErr: "starts after the period ends"},
		// 1,000,000 days is 2737 years, 10 months and 27 days.
		{in: "today + 1000000 days", want: "4764-10-11"},
		{in: "9999-12-31", want: "9999-12-31"},
		{in: "9999", want: "9999-01-01 → 9999-12-31"},
		{in: "9999-12-31, end of day", want: "9999-12-31T23:59:59-06:00"},
		// Durations on their own have no such limit, only the size of the numbers.
		{in: "1000000y", want: "1000000y"},
		{in: "9000000000000000000 days", wantErr: "duration out of range"},
		{in: "700000000000000000y + 700000000000000000y", wantErr: "duration out of range"},
		{in: "1000000000y * 1000000000000", wantErr: "duration out of range"},
	})
}

func TestScheduleNeverRuns(t *testing.T) {
	const never = "this schedule never runs"
	runForms(t, []formCase{
		{in: `cron "0 0 30 2 *"`, wantErr: never},
		{in: `cron "0 0 30 2 *", explain`, wantErr: never},
		{in: "every 1000000000000 days", wantErr: never},
		{in: "every 1000000000000 days, next 3", wantErr: never},
		{in: `cron "0 0 29 2 *", next 1`, want: "2028-02-29T00:00:00-06:00"},
	})
}

func TestCalendarDifference(t *testing.T) {
	const ny = "America/New_York"
	runForms(t, []formCase{
		// 2026-03-08 has 23 hours in New York.
		{in: "2026-03-09 9:00 - 2026-03-07 9:00", tz: ny, want: "2d"},
		{in: "2026-03-09 10:30 - 2026-03-07 9:00", tz: ny, want: "2d 1h 30m"},
		{in: "2026-03-09 9:00 - 2026-03-07 9:00, in hours", tz: ny, want: "47 hours"},
		{in: "2026-03-07 9:00 - 2026-03-09 9:00", tz: ny, want: "-2d"},
		{in: "2026-03-07 9:00 - 2026-03-09 10:30", tz: ny, want: "-2d 1h 30m"},
		{in: "2026-03-07 9:00 - 2026-03-09 9:00, in hours", tz: ny, want: "-47 hours"},
		// 13:00-05:00 to 12:00-04:00 is 22 real hours, less than a calendar day.
		{in: "2026-03-08 12:00 - 2026-03-07 13:00", tz: ny, want: "22h"},
		// 2026-11-01 has 25 hours: 13:00-04:00 to 12:30-05:00 is 24h 30m, still less than a calendar day.
		{in: "2026-11-01 12:30 - 2026-10-31 13:00", tz: ny, want: "24h 30m"},
		// The walk uses the clock of the value being subtracted: Tokyo has no DST.
		{in: "2026-03-09 9:00 - (2026-03-07 23:00 @ Tokyo)", tz: ny, want: "1d 23h"},
		{in: "now - yesterday 2pm", want: "1d 30m"},
		{in: "now - now", want: "0s"},
	})

	// -t range measures from now the same way.
	ctx := refCtx(t)
	ctx.Loc = mustLoc(t, ny)
	ctx.Now = time.Date(2026, 3, 7, 9, 0, 0, 0, ctx.Loc)
	if res := Run("2026-03-09 9:00", ctx, Options{Type: "range"}, false); res.Text != "2d" {
		t.Errorf("-t range = %q (%v), want 2d", res.Text, res.Error)
	}
}

func TestGeorgiaIsAmbiguous(t *testing.T) {
	const both = "Asia/Tbilisi or America/New_York"
	runForms(t, []formCase{
		{in: "now to georgia", wantErr: both},
		{in: "now to Georgia", strict: true, wantErr: both},
		{in: "2pm @ georgia", wantErr: both},
		// South Georgia is UTC-2.
		{in: "now to south georgia", want: "2026-11-14T18:30:00-02:00 Atlantic/South_Georgia"},
		{in: "now to tbilisi", want: "2026-11-15T00:30:00+04:00 Asia/Tbilisi"},
	})
}

func TestCronSunday(t *testing.T) {
	const sundays = "2026-11-15T09:00:00-06:00\n2026-11-22T09:00:00-06:00"
	runForms(t, []formCase{
		{in: `cron "0 9 * * 7", next 2`, want: sundays},
		{in: `cron "0 9 * * 7/2", next 2`, want: sundays},
		{in: `cron "0 9 * * 1,7", next 3`, want: "2026-11-15T09:00:00-06:00\n2026-11-16T09:00:00-06:00\n2026-11-22T09:00:00-06:00"},
		{in: `cron "0 9 * * 5-7", next 4`, want: "2026-11-15T09:00:00-06:00\n2026-11-20T09:00:00-06:00\n2026-11-21T09:00:00-06:00\n2026-11-22T09:00:00-06:00"},
		{in: `cron "0 9 * * 5-7", to cron`, want: "0 9 * * 5-7"},
		// 20:00 in Mexico City is 02:00 UTC the next day: Friday to Sunday becomes Saturday to Monday.
		{in: `cron "0 20 * * 5-7", to UTC, to cron`, want: "0 2 * * 0,1,6"},
		{in: `cron "0 9 * * 8"`, wantErr: "above maximum"},
		{in: `cron "0 9 * * 7-5"`, wantErr: "beyond end of range"},
	})
}

func TestUnaryMinus(t *testing.T) {
	runForms(t, []formCase{
		{in: "-50m", want: "-50m"},
		{in: "-4 * 50m", want: "-3h 20m"},
		{in: "4 * -50m", want: "-3h 20m"},
		{in: "-50m * 4", want: "-3h 20m"},
		{in: "-(1h + 30m)", want: "-1h 30m"},
		{in: "-1h 30m", want: "-1h 30m"},
		{in: "2 * -4", want: "-8"},
		{in: "(-4) * 2", want: "-8"},
		{in: "-(-4)", want: "4"},
		{in: "-2 days + 2026-11-20", want: "2026-11-18"},
		{in: "1h + -30m", want: "30m"},
		{in: "if 2 > -5, 1d, else 2d", want: "1d"},
		{in: "-(2026-12-24 - 2026-11-14), in days", want: "-40 days"},
		// A later stage keeps applying to the previous result.
		{in: "now, -50m * 4", want: "2026-11-14T11:10:00-06:00"},
		{in: "now, +50m", want: "2026-11-14T15:20:00-06:00"},
		{in: "10, -4 * 2", want: "2"},
		// A signed number on its own is still a zone offset.
		{in: "now, -06:00", want: "2026-11-14T14:30:00-06:00"},
		{in: "now, -5", want: "2026-11-14T14:30:00-05:00"},
		{in: "-today", wantErr: "cannot negate a date"},
		{in: "-", wantErr: "unexpected end of input"},
	})
}

func TestSpanInParentheses(t *testing.T) {
	runForms(t, []formCase{
		{in: "(9am to 5pm), in hours", want: "8 hours"},
		{in: "(9am to 5pm in hours) * 5", want: "40 hours"},
		{in: "(monday to friday), in days", want: "5 days"},
		{in: "(now to tokyo)", want: "2026-11-15T05:30:00+09:00 Asia/Tokyo"},
		{in: "(3 days to hours)", want: "72 hours"},
		{in: "(9am to 5pm", wantErr: "expected \")\""},
	})
}

func TestOvernightRange(t *testing.T) {
	const reversed = "end of range is before start"
	runForms(t, []formCase{
		{in: "10pm to 6am, in hours", want: "8 hours"},
		{in: "22:00 to 6:00, in hours", want: "8 hours"},
		{in: "22:00 to 6:00, in hours", strict: true, want: "8 hours"},
		{in: "10pm to 6am", want: "2026-11-14T22:00:00-06:00 → 2026-11-15T06:00:00-06:00"},
		{in: "from 10pm to 6am, in hours", want: "8 hours"},
		{in: "10pm .. 6am, in hours", want: "8 hours"},
		{in: "hours between 10pm and 6am", want: "8 hours"},
		{in: "hours from 10pm to 6am", want: "8 hours"},
		{in: "10pm to 6am pst, in hours", want: "8 hours"},
		{in: "de 10pm a 6am, en horas", want: "8 hours"},
		{in: "10pm to 10pm, in hours", want: "0 hours"},
		// The night of 2026-03-07 to 2026-03-08 skips an hour in New York.
		{in: "10pm to 6am, in hours", tz: "America/New_York", now: "2026-03-07T12:00", want: "7 hours"},
		{in: "22:00 - 6:00", want: "16h"},
		{in: "2026-11-15 10pm to 2026-11-14 6am", wantErr: reversed},
		{in: "friday 10pm to friday 6am", wantErr: reversed},
		{in: "10pm to 2026-11-14 6am", wantErr: reversed},
		{in: "friday to monday", wantErr: reversed},
	})
}

func TestPositionInPeriod(t *testing.T) {
	const none = "in that period"
	runForms(t, []formCase{
		{in: "last friday of november", want: "2026-11-27"},
		{in: "last friday of november", strict: true, want: "2026-11-27"},
		{in: "first monday of december", want: "2026-12-07"},
		{in: "2nd tuesday of january 2027", want: "2027-01-12"},
		{in: "second tuesday of january 2027", want: "2027-01-12"},
		{in: "5th monday of november", want: "2026-11-30"},
		{in: "5th monday of december", wantErr: "there is no 5th monday " + none},
		{in: "last day of month", want: "2026-11-30"},
		{in: "last day of february 2028", want: "2028-02-29"},
		{in: "last day of last month", want: "2026-10-31"},
		{in: "first day of next month", want: "2026-12-01"},
		{in: "100th day of 2026", want: "2026-04-10"},
		{in: "366th day of 2026", wantErr: "there is no 366th day " + none},
		// 2026-11-16 is a holiday in Mexico; 2026-05-31 is a Sunday.
		{in: "last business day of month", want: "2026-11-30"},
		{in: "last business day of may", want: "2026-05-29"},
		{in: "10th business day of month", want: "2026-11-13"},
		{in: "11th business day of month", want: "2026-11-17"},
		{in: "first business day of december", want: "2026-12-01"},
		{in: "first monday of q1 2027", want: "2027-01-04"},
		{in: "last friday of november 5pm", want: "2026-11-27T17:00:00-06:00"},
		{in: "2027-02-10, last day of month", want: "2027-02-28"},
		{in: "last day of month, december", want: "2026-12-31"},
		{in: "last day of month, december", strict: true, wantErr: "stages are out of order"},
		{in: "primer lunes de diciembre", want: "2026-12-07"},
		{in: "último viernes de noviembre", want: "2026-11-27"},
		{in: "segundo martes de enero de 2027", want: "2027-01-12"},
		{in: "último día del mes", want: "2026-11-30"},
		{in: "primer día del próximo mes", want: "2026-12-01"},
		{in: "último día hábil del mes", want: "2026-11-30"},
		{in: "first monday", wantErr: "expected \"of\""},
		{in: "last friday of today", wantErr: "expected a period"},
		{in: "last day of hour", wantErr: "expected a period"},
		{in: "last friday", want: "2026-11-13"},
	})
}

func TestOffsetFromDate(t *testing.T) {
	runForms(t, []formCase{
		{in: "3 days after 2026-12-25", want: "2026-12-28"},
		{in: "2 weeks before 2026-12-25", want: "2026-12-11"},
		{in: "2 days from now", want: "2026-11-16T14:30:00-06:00"},
		{in: "2 days from today", want: "2026-11-16"},
		{in: "2 hours before 2pm", want: "12:00"},
		{in: "3 days after 2026-12-25 9am", want: "2026-12-28T09:00:00-06:00"},
		{in: "(3 days after 2026-12-25) 9am", want: "2026-12-28T09:00:00-06:00"},
		{in: "3 business days after 2026-12-25", want: "2026-12-30"},
		{in: "2 days before the last friday of november", want: "2026-11-25"},
		// A period counts from its nearer edge: last week is 2 to 8 November.
		{in: "3 days after last week", want: "2026-11-11"},
		{in: "3 days before last week", want: "2026-10-30"},
		{in: "3 days after 2 weeks from now", want: "2026-12-01T14:30:00-06:00"},
		{in: "3 days after 2026-12-25 + 1d", want: "2026-12-29"},
		{in: "1h + (3 days after 2026-12-25)", want: "2026-12-28T01:00:00-06:00"},
		{in: "3 días después del 25 de diciembre", want: "2026-12-28"},
		{in: "2 semanas antes de 2026-12-25", want: "2026-12-11"},
		{in: "2 días desde ahora", want: "2026-11-16T14:30:00-06:00"},
		{in: "3 days after (1h * 2)", wantErr: "expected a date or time, got a duration"},
		// Comparisons keep their meaning.
		{in: "if today + 3 days before 2026-12-25, 1, else 2", want: "1"},
		{in: "if 2h before 3h, 1, else 2", want: "1"},
		{in: "if 3 days after today is tuesday, 1, else 2", want: "1"},

		{in: "days since 2026-01-01", want: "317 days"},
		{in: "days since 2026-01-01 inclusive", want: "318 days"},
		{in: "days since 2026-01-01 to weeks", want: "45.29 weeks"},
		{in: "how many days since 2026-01-01", want: "317 days"},
		{in: "días desde 2026-01-01", want: "317 days"},
		{in: "hours since 9am", want: "5.5 hours"},
		{in: "mondays since 2026-11-01", want: "2"},
		{in: "days since tomorrow", wantErr: "end of range is before start"},
	})
}

func TestRollingWindow(t *testing.T) {
	runForms(t, []formCase{
		{in: "last 7 days", want: "2026-11-08 → 2026-11-14"},
		{in: "past 7 days", want: "2026-11-08 → 2026-11-14"},
		{in: "last 7 days, in days", want: "7 days"},
		{in: "next 2 weeks", want: "2026-11-14 → 2026-11-27"},
		{in: "next 2w", want: "2026-11-14 → 2026-11-27"},
		{in: "last 3 months", want: "2026-08-15 → 2026-11-14"},
		{in: "last 1 day", want: "2026-11-14 → 2026-11-14"},
		// Saturday isn't a business day and Monday the 16th is a holiday.
		{in: "last 5 business days", want: "2026-11-09 → 2026-11-14"},
		{in: "next 5 business days", want: "2026-11-14 → 2026-11-23"},
		{in: "last 5 business days", now: "2026-11-13T10:00", want: "2026-11-09 → 2026-11-13"},
		{in: "next 5 business days", now: "2026-11-13T10:00", want: "2026-11-13 → 2026-11-20"},
		{in: "last 24 hours", want: "2026-11-13T14:30:00-06:00 → 2026-11-14T14:30:00-06:00"},
		{in: "today, last 2 hours", want: "2026-11-14T12:30:00-06:00 → 2026-11-14T14:30:00-06:00"},
		{in: "2026-12-25, last 7 days", want: "2026-12-19 → 2026-12-25"},
		{in: "last 7 days of december", want: "2026-12-25 → 2026-12-31"},
		{in: "december, next 7 days", want: "2026-12-01 → 2026-12-07"},
		{in: "últimos 7 días", want: "2026-11-08 → 2026-11-14"},
		{in: "en los últimos 7 días", want: "2026-11-08 → 2026-11-14"},
		{in: "próximas 2 semanas", want: "2026-11-14 → 2026-11-27"},
		{in: "last 0 days", wantErr: "more than zero"},
		{in: "2h, last 7 days", wantErr: "cannot take last of a duration"},
		// "next 3" without a unit still takes occurrences, and "last week" is still the calendar week.
		{in: "every monday, next 2", want: "2026-11-16\n2026-11-23"},
		{in: "last week", want: "2026-11-02 → 2026-11-08"},
	})
}

func TestRecurrenceLists(t *testing.T) {
	runForms(t, []formCase{
		{in: "every monday and wednesday, next 3", want: "2026-11-16\n2026-11-18\n2026-11-23"},
		{in: "every monday, wednesday and friday, next 4", want: "2026-11-16\n2026-11-18\n2026-11-20\n2026-11-23"},
		{in: "every monday, wednesday, and friday 9am, next 1", want: "2026-11-16T09:00:00-06:00"},
		{in: "every monday and wednesday 9am, to cron", want: "0 9 * * 1,3"},
		{in: "every monday and wednesday 9am, explain", want: "At 09:00 on Monday and Wednesday"},
		{in: "cada lunes y miércoles, next 2", want: "2026-11-16\n2026-11-18"},
		{in: "cada lunes, miércoles y viernes, next 3", want: "2026-11-16\n2026-11-18\n2026-11-20"},
		// Without "and" the comma is still the pipe.
		{in: "every monday, friday", wantErr: "cannot get a date from a recurrence"},

		{in: "every last friday, next 3", want: "2026-11-27\n2026-12-25\n2027-01-29"},
		{in: "every last friday of month 5pm, next 1", want: "2026-11-27T17:00:00-06:00"},
		{in: "every last day of month, next 4", want: "2026-11-30\n2026-12-31\n2027-01-31\n2027-02-28"},
		{in: "cada último viernes, next 2", want: "2026-11-27\n2026-12-25"},
		{in: "cada último día del mes, next 2", want: "2026-11-30\n2026-12-31"},
		{in: "every last friday, to cron", wantErr: "cannot express Nth weekday of month"},
		{in: "every last day of month, to cron", wantErr: "cron can't express the last day of the month"},
		{in: "every last day", wantErr: "invalid every schedule"},
	})
}

func TestRecurrenceBounds(t *testing.T) {
	runForms(t, []formCase{
		// The last day counts, with or without a time of day.
		{in: "every monday until 2026-12-07", want: "2026-11-16\n2026-11-23\n2026-11-30\n2026-12-07"},
		{in: "every monday 9am, until 2026-11-23", want: "2026-11-16T09:00:00-06:00\n2026-11-23T09:00:00-06:00"},
		{in: "every monday 9am until 2026-11-23 8am", want: "2026-11-16T09:00:00-06:00"},
		{in: "every friday until november 2026", want: "2026-11-20\n2026-11-27"},
		{in: "cada lunes hasta 2026-11-23", want: "2026-11-16\n2026-11-23"},
		{in: "(every monday until 2026-12-07), next 1", want: "2026-11-16"},
		{in: "every 2 weeks starting 2026-12-01, next 2", want: "2026-12-01\n2026-12-15"},
		// 2026-11-02 plus two weeks is 2026-11-16.
		{in: "every 2 weeks starting 2026-11-02, next 2", want: "2026-11-16\n2026-11-30"},
		{in: "every 3 days starting 2026-11-01, next 2", want: "2026-11-16\n2026-11-19"},
		{in: "every 2 days starting 2026-12-01 9am, next 2", want: "2026-12-01T09:00:00-06:00\n2026-12-03T09:00:00-06:00"},
		{in: "every monday starting 2026-12-01 until 2026-12-14", want: "2026-12-07\n2026-12-14"},
		{in: "cada 2 semanas a partir del 2026-12-01, next 1", want: "2026-12-01"},
		{in: "cada lunes empezando 2026-12-01 hasta 2026-12-14", want: "2026-12-07\n2026-12-14"},
		// A start long ago must not walk through every past minute.
		{in: "every minute starting 2000-01-01, next 1", want: "2026-11-14T14:31:00-06:00"},
		{in: "every 7 minutes starting 2026-11-14 14:00, next 2", want: "2026-11-14T14:35:00-06:00\n2026-11-14T14:42:00-06:00"},

		{in: "every monday until 2026-12-07, to cron", wantErr: "cron can't express an end date"},
		{in: "every monday starting 2026-12-01, to cron", wantErr: "cron can't express a start date"},
		{in: "every monday starting 2026-12-01, to UTC, to cron", wantErr: "cron can't express a start date"},
		{in: "every monday starting 2026-01-01, to cron", want: "0 0 * * 1"},
		{in: "every monday until yesterday", wantErr: "this schedule never runs"},
		{in: "every monday starting 2026-12-01 until 2026-12-06", wantErr: "this schedule never runs"},
		{in: "every monday until 5pm", wantErr: "\"until\" needs a date, got a time"},
		{in: `cron "0 9 * * 1", until 2026-12-31`, wantErr: "needs an \"every …\" schedule"},
		{in: "now, until 2026-12-31", wantErr: "needs an \"every …\" schedule"},
		{in: "every monday to UTC, next 1", want: "2026-11-16T06:00:00Z"},
		{in: "during 6 weeks starting monday", want: "2026-11-09 → 2026-12-20"},
	})
}

func TestRecurrenceICS(t *testing.T) {
	ctx := refCtx(t)
	tests := []struct{ in, start, rule string }{
		{"every monday and wednesday, to ics", "DTSTART;VALUE=DATE:20261116", "RRULE:FREQ=WEEKLY;BYDAY=MO,WE"},
		{"every last friday, to ics", "DTSTART;VALUE=DATE:20261127", "RRULE:FREQ=MONTHLY;BYDAY=-1FR"},
		{"every last day of month, to ics", "DTSTART;VALUE=DATE:20261130", "RRULE:FREQ=MONTHLY;BYMONTHDAY=-1"},
		{"every monday starting 2026-12-01, to ics", "DTSTART;VALUE=DATE:20261207", "RRULE:FREQ=WEEKLY;BYDAY=MO"},
		// RFC 5545: UNTIL has the type of DTSTART, and is in UTC when DTSTART has a zone.
		{"every monday until 2026-12-07, to ics", "DTSTART;VALUE=DATE:20261116", "RRULE:FREQ=WEEKLY;BYDAY=MO;UNTIL=20261207"},
		{"every monday 9am until 2026-12-07, to ics", "DTSTART;TZID=America/Mexico_City:20261116T090000",
			"RRULE:FREQ=WEEKLY;UNTIL=20261208T055959Z;BYDAY=MO;BYHOUR=9;BYMINUTE=0;BYSECOND=0"},
	}
	for _, tc := range tests {
		v, err := Eval(tc.in, ctx)
		if err != nil {
			t.Errorf("Eval(%q): %v", tc.in, err)
			continue
		}
		for _, line := range []string{tc.start, tc.rule} {
			if !strings.Contains(v.Str, "\r\n"+line+"\r\n") {
				t.Errorf("Eval(%q) has no line %q:\n%s", tc.in, line, v.Str)
			}
		}
	}

	// The exported end date reads back as a days-off calendar.
	v, err := Eval("every monday until 2026-12-07, to ics", ctx)
	if err != nil {
		t.Fatal(err)
	}
	days, err := DaysFromICS(v.Str, ctx.Now, ctx.Now.AddDate(1, 0, 0))
	if err != nil || len(days) != 4 {
		t.Errorf("DaysFromICS = %d days (%v), want 4", len(days), err)
	}
}
