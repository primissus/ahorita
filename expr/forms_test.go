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
