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

func TestDurationRatio(t *testing.T) {
	const month, biz = "a month has no fixed length", "a business day has no fixed length"
	runForms(t, []formCase{
		{in: "8h / 30m", want: "16"},
		{in: "1d / 2h", want: "12"},
		{in: "1 week / 1 day", want: "7"},
		{in: "-8h / 30m", want: "-16"},
		{in: "8h / 2 / 30m", want: "8"},
		{in: "1y / 1M", want: "12"},
		{in: "10 business days / 2 business days", want: "5"},
		{in: "(540m in minutes) / 30m", want: "18"},
		{in: "(8h in hours) / (30m in minutes)", want: "16"},
		{in: "(2026-12-24 - 2026-11-14) / 1w, fix 2", want: "5.71"},
		// The two days around the change have 47 hours, but are still two days.
		{in: "(2026-03-09 9:00 - 2026-03-07 9:00) / 1h", tz: "America/New_York", want: "47"},
		{in: "(2026-03-07 9:00 - 2026-03-09 9:00) / 1h", tz: "America/New_York", want: "-47"},
		{in: "(2026-03-09 9:00 - 2026-03-07 9:00) / 1d", tz: "America/New_York", want: "2"},
		{in: "1y / 1d", wantErr: month},
		{in: "1d / 1M", wantErr: month},
		{in: "1M 1d / 1M", wantErr: month},
		{in: "1M / 2h", wantErr: month},
		{in: "10 business days / 2d", wantErr: biz},
		{in: "2d / 1 business day", wantErr: biz},
		{in: "8h / 0m", wantErr: "division by zero"},
		{in: "10 / 2h", wantErr: "cannot divide a number by a duration"},
		{in: "today / 2h", wantErr: "cannot divide a date by a duration"},
		{in: "2h / today", wantErr: "divisor must be a number or a duration"},
	})
}

func TestFractionalDays(t *testing.T) {
	const noFraction = "fractional values aren't supported"
	runForms(t, []formCase{
		{in: "1.5 days", want: "1d 12h"},
		{in: "-1.5 days", want: "-1d 12h"},
		{in: "1d / 2", want: "12h"},
		{in: "1d / 3", want: "8h"},
		{in: "5d / 2", want: "2d 12h"},
		{in: "1d * 1.5", want: "1d 12h"},
		{in: "1.5 weeks", want: "10d 12h"},
		{in: "5 days + 0.5", want: "5d 12h"},
		{in: "1.5 days in hours", want: "36 hours"},
		{in: "2026-11-14 + 1.5 days", want: "2026-11-15T12:00:00-06:00"},
		// One calendar day across the DST change, then 12 real hours.
		{in: "2026-03-07 18:00 + 1.5 days", tz: "America/New_York", want: "2026-03-09T06:00:00-04:00"},
		// 49 * (1.0 / 49) isn't exactly 1 in floating point.
		{in: "49d / 49", want: "1d"},
		{in: "49M / 49", want: "1M"},
		{in: "1.5 years", want: "1y 6M"},
		{in: "6M / 2", want: "3M"},
		{in: "1.5 months", wantErr: noFraction},
		{in: "0.5 quarters", wantErr: noFraction},
		{in: "1.5 business days", wantErr: noFraction},
		{in: "3M / 2", wantErr: "can't be fractional"},
		{in: "3 business days / 2", wantErr: "can't be fractional"},
	})
}

func TestRoundToStep(t *testing.T) {
	const ny = "America/New_York"
	runForms(t, []formCase{
		{in: "2026-11-14 14:38, round to 15m", want: "2026-11-14T14:45:00-06:00"},
		{in: "2026-11-14 14:37, round to 15m", want: "2026-11-14T14:30:00-06:00"},
		{in: "2026-11-14 14:37:30, round to 15m", want: "2026-11-14T14:45:00-06:00"},
		{in: "2026-11-14 14:38, floor to 15m", want: "2026-11-14T14:30:00-06:00"},
		{in: "2026-11-14 14:38, ceil to 1h", want: "2026-11-14T15:00:00-06:00"},
		{in: "2026-11-14 14:30, ceil to 30m", want: "2026-11-14T14:30:00-06:00"},
		{in: "2026-11-14 23:55, round to 15m", want: "2026-11-15T00:00:00-06:00"},
		{in: "now, floor to 1 day", want: "2026-11-14T00:00:00-06:00"},
		{in: "14:38, round to 15m", want: "14:45"},
		{in: "23:55, round to 15m", want: "00:00"},
		{in: "2026-11-14 14:38, redondear a 15m", want: "2026-11-14T14:45:00-06:00"},
		// 02:00 doesn't exist on 2026-03-08 in New York: the clock goes from 01:59 to 03:00.
		{in: "2026-03-08 01:58, round to 15m", tz: ny, want: "2026-03-08T03:00:00-04:00"},
		{in: "2026-03-08 03:10, floor to 2h", tz: ny, want: "2026-03-08T03:00:00-04:00"},
		{in: "2026-03-08 14:20, floor to 6h", tz: ny, want: "2026-03-08T12:00:00-04:00"},
		{in: "2026-03-08 14:20, floor to 1 day", tz: ny, want: "2026-03-08T00:00:00-05:00"},
		// The second 01:38 of 2026-11-01 stays in the second hour.
		{in: "(2026-11-01 06:38 @ UTC, to America/New_York), round to 15m", tz: ny, want: "2026-11-01T01:45:00-05:00"},
		{in: "5 / 2, round", want: "3"},
		{in: "5.6h in hours, round to hours", want: "6 hours"},
		{in: "today, round to 15m", wantErr: "only a time can be rounded to a step"},
		{in: "now, round to 0m", wantErr: "the step must be between zero and one day"},
		{in: "now, round to 2 days", wantErr: "the step must be between zero and one day"},
		{in: "now, round to 1 month", wantErr: "the step must be between zero and one day"},
	})
}

func TestISOInput(t *testing.T) {
	const invalid = "invalid ISO week"
	runForms(t, []formCase{
		{in: "P1DT2H", want: "1d 2h"},
		{in: "P1Y2M10DT2H30M", want: "1y 2M 10d 2h 30m"},
		{in: "PT15M", want: "15m"},
		{in: "P1M", want: "1M"},
		{in: "P2W", want: "14d"},
		{in: "now + PT90M", want: "2026-11-14T16:00:00-06:00"},
		{in: "now, -P1D", want: "2026-11-13T14:30:00-06:00"},
		// "PT" is still Pacific Time.
		{in: "now to PT", want: "2026-11-14T12:30:00-08:00 America/Los_Angeles"},
		{in: "P1", wantErr: "unknown timezone"},
		{in: "P1DT", wantErr: "unknown timezone"},

		{in: "2026-W46", want: "2026-11-09 → 2026-11-15"},
		{in: "2026-W46", cfg: func(c *Config) { c.WeekStart = time.Sunday }, want: "2026-11-09 → 2026-11-15"},
		{in: "2026-W46-6", want: "2026-11-14"},
		{in: "2026-W46-6 9am", want: "2026-11-14T09:00:00-06:00"},
		{in: "2026-W01", want: "2025-12-29 → 2026-01-04"},
		{in: "2026-W53", want: "2026-12-28 → 2027-01-03"},
		{in: "2020-W53-5", want: "2021-01-01"},
		{in: "2027-W53", wantErr: invalid},
		{in: "2026-W00", wantErr: invalid},
		{in: "2026-W46-8", wantErr: invalid},
		{in: "0000-W01", wantErr: invalid},
	})
}

func TestTimeWords(t *testing.T) {
	runForms(t, []formCase{
		{in: "noon", want: "12:00"},
		{in: "midnight", want: "00:00"},
		{in: "tomorrow at noon", want: "2026-11-15T12:00:00-06:00"},
		{in: "tomorrow midnight", want: "2026-11-15T00:00:00-06:00"},
		{in: "every monday noon, next 1", want: "2026-11-16T12:00:00-06:00"},
		{in: "9am to noon, in hours", want: "3 hours"},
		{in: "6pm to midnight, in hours", want: "6 hours"},
		{in: "mediodía", want: "12:00"},
		{in: "medianoche", want: "00:00"},
		{in: "mañana al mediodía", want: "2026-11-15T12:00:00-06:00"},
		{in: "mañana a medianoche", want: "2026-11-15T00:00:00-06:00"},
		// After a clock, "al" is the "to" of a range.
		{in: "de 9am al mediodía, en horas", want: "3 hours"},
		{in: "de 9am a medianoche, en horas", want: "15 hours"},

		{in: "an hour ago", want: "2026-11-14T13:30:00-06:00"},
		{in: "two days ago", want: "2026-11-12T14:30:00-06:00"},
		{in: "in two weeks", want: "2026-11-28T14:30:00-06:00"},
		{in: "a week from now", want: "2026-11-21T14:30:00-06:00"},
		{in: "one second ago", want: "2026-11-14T14:29:59-06:00"},
		{in: "two business days from today", want: "2026-11-18"},
		{in: "last three days", want: "2026-11-12 → 2026-11-14"},
		{in: "hace una semana", want: "2026-11-07T14:30:00-06:00"},
		{in: "en dos días", want: "2026-11-16T14:30:00-06:00"},
		{in: "dentro de una hora", want: "2026-11-14T15:30:00-06:00"},
		{in: "dos días hábiles después de hoy", want: "2026-11-18"},
		// After a value, "a" is the Spanish "to".
		{in: "2h a min", want: "120 minutes"},
		{in: "2h a minutos", want: "120 minutes"},
		{in: "two", wantErr: "unknown timezone or word"},

		{in: "day after tomorrow", want: "2026-11-16"},
		{in: "the day before yesterday", want: "2026-11-12"},
		{in: "pasado mañana", want: "2026-11-16"},
		{in: "antier", want: "2026-11-12"},
		{in: "anteayer", want: "2026-11-12"},
		{in: "antes de ayer", want: "2026-11-12"},
		{in: "pasado mañana 9am", want: "2026-11-16T09:00:00-06:00"},
		{in: "hoy - antier", want: "2d"},
		{in: "friday of antier", want: "2026-11-13"},
		{in: "closest monday to pasado mañana", want: "2026-11-16"},
		{in: "next business day on or after pasado mañana", want: "2026-11-17"},
		{in: "de hoy a pasado mañana", want: "2026-11-14 → 2026-11-16"},
		{in: "1 day after tomorrow", want: "2026-11-16"},
		{in: "2 days after tomorrow", want: "2026-11-17"},
		{in: "lunes pasado", want: "2026-11-09"},
	})
}

func TestWeekendWord(t *testing.T) {
	const thisOne, nextOne, lastOne = "2026-11-14 → 2026-11-15", "2026-11-21 → 2026-11-22", "2026-11-07 → 2026-11-08"
	friSat := func(c *Config) { c.Weekend = []time.Weekday{time.Friday, time.Saturday} }
	runForms(t, []formCase{
		// The reference day is a Saturday.
		{in: "this weekend", want: thisOne},
		{in: "next weekend", want: nextOne},
		{in: "last weekend", want: lastOne},
		{in: "este fin de semana", want: thisOne},
		{in: "este fin de semana", strict: true, want: thisOne},
		{in: "el próximo fin de semana", want: nextOne},
		{in: "fin de semana que viene", want: nextOne},
		{in: "fin de semana pasado", want: lastOne},
		{in: "this weekend", now: "2026-11-15T10:00", want: thisOne},
		{in: "this weekend", now: "2026-11-11T10:00", want: thisOne},
		{in: "next weekend", now: "2026-11-11T10:00", want: nextOne},
		{in: "last weekend", now: "2026-11-11T10:00", want: lastOne},
		{in: "this weekend", cfg: friSat, want: "2026-11-13 → 2026-11-14"},
		{in: "this weekend", cfg: func(c *Config) { c.Weekend = nil }, wantErr: "no weekend days are configured"},
		{in: "end of this weekend", want: "2026-11-15T23:59:59-06:00"},
		// On its own it still means "end of week", which strict mode rejects.
		{in: "fin de semana", want: "2026-11-15T23:59:59-06:00"},
		{in: "fin de semana", strict: true, wantErr: "ambiguous word"},
		{in: "fin de la semana pasada", want: "2026-11-08T23:59:59-06:00"},
	})
}

func TestSpokenClock(t *testing.T) {
	const needsHour = "needs a whole hour with am or pm"
	runForms(t, []formCase{
		{in: "15 to 1pm", want: "12:45"},
		{in: "15 to 1 pm", want: "12:45"},
		{in: "quarter to 1pm", want: "12:45"},
		{in: "a quarter to 1pm", want: "12:45"},
		{in: "15 a la 1pm", want: "12:45"},
		{in: "cuarto para la 1pm", want: "12:45"},
		{in: "10 para las 3pm", want: "14:50"},
		{in: "quarter past 1pm", want: "13:15"},
		{in: "10 past 1pm", want: "13:10"},
		{in: "1 y cuarto pm", want: "13:15"},
		{in: "half past 1pm", want: "13:30"},
		{in: "1 y media pm", want: "13:30"},
		{in: "a la 1 y media de la tarde", want: "13:30"},
		{in: "quarter to 12am", want: "23:45"},
		{in: "tomorrow quarter past 9am", want: "2026-11-15T09:15:00-06:00"},
		{in: "mañana a las 9 y media am", want: "2026-11-15T09:30:00-06:00"},
		{in: "every monday half past 9am, next 1", want: "2026-11-16T09:30:00-06:00"},
		{in: "9am to quarter past 5pm, in minutes", want: "495 minutes"},
		{in: "quarter to 1", wantErr: needsHour},
		{in: "15 to 1", wantErr: needsHour},
		{in: "half past 13", wantErr: needsHour},
		{in: "quarter to 1:30pm", wantErr: needsHour},
		{in: "cuarto para la 1", wantErr: needsHour},
		{in: "1 y media", wantErr: needsHour},
		// "10 to 1pm" could also be a range that starts at 10.
		{in: "10 to 1pm", want: "12:50"},
		{in: "10 to 1pm", strict: true, wantErr: "ambiguous word"},
		{in: "15 to 1pm", strict: true, want: "12:45"},
		{in: "quarter to 1pm", strict: true, want: "12:45"},
		// Not spoken clocks.
		{in: "15:00 a 5pm", want: "2026-11-14T15:00:00-06:00 → 2026-11-14T17:00:00-06:00"},
		{in: "nov 15 a las 5pm", want: "2026-11-15T17:00:00-06:00"},
		{in: "from 10 to 1pm", wantErr: "expected a date or time, got a number"},
		{in: "last quarter", want: "2026-07-01 → 2026-09-30"},
		{in: "cuarto lunes de noviembre", want: "2026-11-23"},
	})
}

func TestDateFacts(t *testing.T) {
	runForms(t, []formCase{
		{in: "week number of 2026-12-25", want: "52"},
		{in: "week number 2026-12-25", want: "52"},
		{in: "week number", want: "46"},
		{in: "2026-12-25, week number", want: "52"},
		// ISO: 2027-01-01 is in week 53 of 2026, and 2024-12-30 in week 1 of 2025.
		{in: "week number of 2027-01-01", want: "53"},
		{in: "week number of 2024-12-30", want: "1"},
		{in: "week number of 2026-01-07", cfg: func(c *Config) { c.WeekOne = "days" }, want: "1"},
		{in: "week number of 2026-01-08", cfg: func(c *Config) { c.WeekOne = "days" }, want: "2"},
		// The first full week of 2026 starts on Monday 2026-01-05.
		{in: "week number of 2026-01-05", cfg: func(c *Config) { c.WeekOne = "full" }, want: "1"},
		{in: "if week number == 46, 1, else 2", want: "1"},
		{in: "número de semana de 2026-12-25", want: "52"},
		{in: "semana del año de 2026-12-25", want: "52"},

		{in: "day of year 2026-11-14", want: "318"},
		{in: "day of the year", want: "318"},
		{in: "day of year of 2028-12-31", want: "366"},
		{in: "día del año 2026-11-14", want: "318"},
		{in: "last day of year", want: "2026-12-31"},
		{in: "100th day of year", want: "2026-04-10"},
		{in: "primer día del año", want: "2026-01-01"},

		{in: "days in february", want: "28 days"},
		{in: "days in february 2028", want: "29 days"},
		{in: "días en febrero", want: "28 days"},
		{in: "days in 2026", want: "365 days"},
		{in: "days in month", want: "30 days"},
		{in: "december, days in month", want: "31 days"},
		// 23 weekdays minus Christmas.
		{in: "business days in december", want: "22 business days"},
		{in: "how many mondays in december", want: "4"},
		{in: "hours in 2 days", want: "48 hours"},
		{in: "hours in today", want: "24 hours"},
		{in: "hours in 2026-03-08", tz: "America/New_York", want: "23 hours"},
		{in: "days in now", wantErr: "expected a period, got a date-time"},
		{in: "monday in tokyo", want: "2026-11-09"},
	})
}
