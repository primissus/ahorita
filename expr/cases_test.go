package expr

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func refCtx(t *testing.T) Context {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		t.Fatalf("load reference location: %v", err)
	}
	now := time.Date(2026, time.November, 14, 14, 30, 0, 0, loc)
	return Context{
		Now: now,
		Loc: loc,
		Cfg: DefaultConfig(),
	}
}

func TestCases(t *testing.T) {
	ctx := refCtx(t)

	cases := []struct {
		id         string
		input      string
		opts       Options
		noHolidays bool
		now        string // wall clock in tz; "" = the reference now
		tz         string // "" = the reference zone
		lang       Lang
		strict     bool
		want       string
		wantErr    string
		skip       string
	}{
		{id: "1", input: "today", want: "2026-11-14"},
		{id: "2", input: "now - 1d", want: "2026-11-13T14:30:00-06:00"},
		{id: "3", input: "2026-06-02 + 2d", want: "2026-06-04"},
		{id: "4", input: "2026-06-02 - 1h", want: "2026-06-01T23:00:00-06:00"},
		{id: "5", input: "yesterday", want: "2026-11-13"},
		{id: "6", input: "2d ago", want: "2026-11-12T14:30:00-06:00"},
		{id: "7", input: "last week", want: "2026-11-02 → 2026-11-08"},
		{id: "8", input: "today - 1w", want: "2026-11-07"},
		{id: "9", input: "closest monday", want: "2026-11-16"},
		{id: "10", input: "today - 1w, monday", want: "2026-11-02"},
		{id: "11", input: "past monday", want: "2026-11-09"},
		{id: "12", input: "end of day, today", want: "2026-11-14T23:59:59-06:00"},
		{id: "13", input: "end of week, this week", want: "2026-11-15T23:59:59-06:00"},
		{id: "14", input: "next month", want: "2026-12-01 → 2026-12-31"},
		{id: "15", input: "in 3 months", want: "2027-02-14T14:30:00-06:00"},
		{id: "16", input: "in Q3", want: "2026-07-01 → 2026-09-30"},
		{id: "17", input: "2nd week, h2", want: "2026-07-06 → 2026-07-12"},
		{id: "17b", input: "week 2", want: "2026-01-05 → 2026-01-11"},
		{id: "18", input: "on aug 20th", want: "2026-08-20"},
		{id: "19", input: "on sept, past year", want: "2025-09-01 → 2025-09-30"},
		{id: "20", input: "2h", want: "2h"},
		{id: "20b", input: "90m", want: "1h 30m"},
		{id: "21", input: "during 2 days", want: "2026-11-14 → 2026-11-15"},
		{id: "22", input: "during 6 weeks, starting next monday", want: "2026-11-16 → 2026-12-27"},
		{id: "23", input: "every monday", want: "2026-11-16\n2026-11-23\n2026-11-30\n2026-12-07\n2026-12-14"},
		{id: "24", input: "every day 2nd", want: "2026-12-02\n2027-01-02\n2027-02-02\n2027-03-02\n2027-04-02"},
		{id: "25", input: "every monday, to cron", want: "0 0 * * 1"},
		{id: "26", input: "2026-12-24 - 2026-11-14", want: "40d"},
		{id: "26b", input: "2026-11-14 - 2026-12-24", want: "-40d"},
		{id: "27", input: "how many days between 2026-11-16 and 2026-11-20", want: "4 days"},
		{id: "27a", input: "how many days between 2026-11-16 and 2026-11-20 inclusive", want: "5 days"},
		{id: "27b", input: "how many mondays between today and 2026-12-31", want: "7"},
		{id: "28", input: "2026-11-14 14:30 in Tokyo", want: "2026-11-14T14:30:00+09:00 Asia/Tokyo"},
		{id: "28b", input: "now in Tokyo", want: "2026-11-15T05:30:00+09:00 Asia/Tokyo"},
		{id: "28c", input: "2pm @ Tokyo", want: "2026-11-14T14:00:00+09:00 Asia/Tokyo"},
		{id: "29", input: "2026-11-14 14:30, America/New_York", want: "2026-11-14T14:30:00-05:00 America/New_York"},
		{id: "30", input: "now to Asia/Tokyo", want: "2026-11-15T05:30:00+09:00 Asia/Tokyo"},
		{id: "31", input: "now to UTC", want: "2026-11-14T20:30:00Z"},
		{id: "32", input: "2026-11-20 - 2026-11-16, to business days", want: "4 business days"},
		{id: "32_no_holidays", input: "2026-11-20 - 2026-11-16, to business days", noHolidays: true, want: "4 business days"},
		{id: "32a", input: "2026-11-20 - 2026-11-16, to business days inclusive", want: "4 business days"},
		{id: "32a_no_holidays", input: "2026-11-20 - 2026-11-16, to business days inclusive", noHolidays: true, want: "5 business days"},
		{id: "33", input: "2026-11-14, next business day", want: "2026-11-17"},
		{id: "33_no_holidays", input: "2026-11-14, next business day", noHolidays: true, want: "2026-11-16"},
		{id: "33b", input: "2026-11-17, next business day", want: "2026-11-18"},
		{id: "33b_no_holidays", input: "2026-11-17, next business day", noHolidays: true, want: "2026-11-18"},
		{id: "34", input: "2026-11-13 + 3 business days", want: "2026-11-19"},
		{id: "34_no_holidays", input: "2026-11-13 + 3 business days", noHolidays: true, want: "2026-11-18"},
		{id: "34b", input: "2026-11-18 - 2 business days", want: "2026-11-13"},
		{id: "34b_no_holidays", input: "2026-11-18 - 2 business days", noHolidays: true, want: "2026-11-16"},
		{id: "34c", input: "2026-11-14 + 1 business day", want: "2026-11-17"},
		{id: "34c_no_holidays", input: "2026-11-14 + 1 business day", noHolidays: true, want: "2026-11-16"},
		{id: "35", input: "now + 2days", want: "2026-11-16T14:30:00-06:00"},
		{id: "36", input: "now", opts: Options{Type: "date"}, want: "2026-11-14"},
		{id: "37", input: "now", opts: Options{Type: "datetime"}, want: "2026-11-14T14:30:00-06:00"},
		{id: "38", input: "now", opts: Options{Type: "time"}, want: "14:30"},
		{id: "39", input: "now", opts: Options{Type: "range"}, want: "0s"},
		{id: "40", input: "now", opts: Options{Type: "relative"}, want: "now"},
		{id: "40b", input: "today + 2d", opts: Options{Type: "relative"}, want: "in 2 days"},
		{id: "41", input: "2026-06-02", opts: Options{Pattern: "dd-MM-yyyy"}, want: "02-06-2026"},
		{id: "42", input: "2026-06-02", opts: Options{Pattern: "d/M/yy"}, want: "2/6/26"},
		{id: "43", input: "(now - 1 business day) to los_angeles", want: "2026-11-13T12:30:00-08:00 America/Los_Angeles"},
		{id: "43_human", input: "(now - 1 business day) to los_angeles", opts: Options{Pattern: "human"}, want: "Fri, Nov 13, 2026, 12:30 PM"},
		{id: "44", input: "now to Los Angeles", want: "2026-11-14T12:30:00-08:00 America/Los_Angeles"},
		{id: "45", input: "now to LA", want: "2026-11-14T12:30:00-08:00 America/Los_Angeles"},
		{id: "46", input: "now to california", want: "2026-11-14T12:30:00-08:00 America/Los_Angeles"},
		{id: "47", input: "now to los_angels", want: "2026-11-14T12:30:00-08:00 America/Los_Angeles"},
		{id: "48", input: "2 * (1h + 30m)", want: "3h"},
		{id: "49", input: "today + 3 days", want: "2026-11-17"},
		{id: "50", input: "days to 2027-01-01", want: "48 days"},
		{id: "51", input: "days to 2027", want: "48 days"},
		{id: "52", input: "how many days to 2027", want: "48 days"},
		{id: "53", input: "days from 2026-11-16 to 2026-11-20", want: "5 days"},
		{id: "54", input: "EoD", want: "2026-11-14T23:59:59-06:00"},
		{id: "55", input: "SoD", want: "2026-11-14"},
		{id: "56", input: "EoM", want: "2026-11-30T23:59:59-06:00"},
		{id: "57", input: "SoM", want: "2026-11-01"},
		{id: "58", input: "EoY", want: "2026-12-31T23:59:59-06:00"},
		{id: "59", input: "end day", want: "2026-11-14T23:59:59-06:00"},
		{id: "60", input: "start day", want: "2026-11-14"},
		{id: "61", input: "star of day", want: "2026-11-14"},
		{id: "62", input: "end minute", want: "2026-11-14T14:30:59-06:00"},
		{id: "63", input: "yesterday 2pm - now, in hours", want: "-24.5 hours"},
		{id: "64", input: "yesterday 2pm - now, in minutes", want: "-1470 minutes"},
		{id: "65", input: "yesterday 2pm - now, in seconds", want: "-88200 seconds"},
		{id: "66", input: "yesterday 2pm - now, in millis", want: "-88200000 milliseconds"},
		{id: "67", input: "yesterday 2pm - now, in milliseconds", want: "-88200000 milliseconds"},
		{id: "68", input: "yesterday 2pm - now, in days", want: "-1.02 days"},
		{id: "69", input: "yesterday 2pm - now, in weeks", want: "-0.15 weeks"},
		{id: "70", input: "180s in hours", want: "0.05 hours"},
		{id: "71", input: "1500ms in seconds", want: "1.5 seconds"},
		{id: "72", input: "1y in halfs", want: "2 halves"},
		{id: "73", input: "1y in quarters", want: "4 quarters"},
		{id: "74", input: "oncall week = from last friday to this friday", now: "2026-11-11T14:30", want: "2026-11-06 → 2026-11-13"},
		{id: "75", input: "oncall week = if today is friday, from today to next friday, else from last friday to this friday", want: "2026-11-13 → 2026-11-13"},
		{id: "76", input: "14:00 in pst, in cst, -50m * 4", want: "2026-11-14T12:40:00-06:00"},
		{id: "77", input: "18:00 - 9:00, in minutes, *5, -30m * 5, + (8:00 pst, in cst)", want: "2026-11-16T04:30:00-06:00"},
		{id: "78", input: "18:00 - 9:00", want: "9h"},
		{id: "79", input: "8:00 pst, in cst", want: "2026-11-14T10:00:00-06:00"},
		{id: "80", input: "2026-07-15 8:00 in los_angeles, in cst", want: "2026-07-15T09:00:00-06:00"},
		{id: "81", input: "today + 1 business day", want: "2026-11-17"},
		{id: "82", input: "(today + 3d) - today", want: "3d"},
		{id: "83", input: "if today + 1d == tomorrow, 1d, else 2d", want: "1d"},
		{id: "84", input: "today + 24h", want: "2026-11-15T14:30:00-06:00"},
		{id: "85", input: "days from tuesday to friday", want: "4 days"},
		{id: "86", input: "from tuesday to friday, in days", want: "4 days"},
		{id: "87", input: "hours from 9am to 5pm", want: "8 hours"},
		{id: "88", input: "days between 2026-11-16 and 2026-11-20", want: "4 days"},
		{id: "89", input: "now + 1000000000000y", wantErr: "date is out of range"},
		{id: "90", input: "now + 1000000y", wantErr: "date is out of range"},
		{id: "91", input: "today + 1000000 days", want: "4764-10-11"},
		{id: "92", input: "cron \"0 0 30 2 *\"", wantErr: "this schedule never runs"},
		{id: "93", input: "every 1000000000000 days", wantErr: "this schedule never runs"},
		{id: "94", input: "2026-03-09 9:00 - 2026-03-07 9:00", tz: "America/New_York", want: "2d"},
		{id: "95", input: "2026-03-09 10:30 - 2026-03-07 9:00", tz: "America/New_York", want: "2d 1h 30m"},
		{id: "96", input: "2026-03-09 9:00 - 2026-03-07 9:00, in hours", tz: "America/New_York", want: "47 hours"},
		{id: "97", input: "2026-03-07 9:00 - 2026-03-09 10:30", tz: "America/New_York", want: "-2d 1h 30m"},
		{id: "98", input: "now to georgia", wantErr: "Asia/Tbilisi or America/New_York"},
		{id: "99", input: "now to south georgia", want: "2026-11-14T18:30:00-02:00 Atlantic/South_Georgia"},
		{id: "100", input: "cron \"0 9 * * 5-7\", next 3", want: "2026-11-15T09:00:00-06:00\n2026-11-20T09:00:00-06:00\n2026-11-21T09:00:00-06:00"},
		{id: "101", input: "cron \"*/15 9-17 * * 1-5\", explain", want: "Every 15 minutes, from 09:00 through 17:59, Monday through Friday"},
		{id: "102", input: "cron \"*/15 9-17 * * 1-5\", explica", want: "Cada 15 minutos, de las 09:00 a las 17:59, de lunes a viernes"},
		{id: "103", input: "-50m", want: "-50m"},
		{id: "104", input: "-4 * 50m", want: "-3h 20m"},
		{id: "105", input: "4 * -50m", want: "-3h 20m"},
		{id: "106", input: "-50m * 4", want: "-3h 20m"},
		{id: "107", input: "now, -50m * 4", want: "2026-11-14T11:10:00-06:00"},
		{id: "108", input: "(9am to 5pm), in hours", want: "8 hours"},
		{id: "109", input: "(now to tokyo)", want: "2026-11-15T05:30:00+09:00 Asia/Tokyo"},
		{id: "110", input: "10pm to 6am, in hours", want: "8 hours"},
		{id: "111", input: "22:00 to 6:00, in hours", want: "8 hours"},
		{id: "112", input: "2026-11-15 10pm to 2026-11-14 6am", wantErr: "end of range is before start"},
		{id: "113", input: "22:00 - 6:00", want: "16h"},
		{id: "114", input: "last friday of november", want: "2026-11-27"},
		{id: "115", input: "first monday of december", want: "2026-12-07"},
		{id: "116", input: "2nd tuesday of january 2027", want: "2027-01-12"},
		{id: "117", input: "last day of month", want: "2026-11-30"},
		{id: "118", input: "first day of next month", want: "2026-12-01"},
		{id: "119", input: "last business day of month", want: "2026-11-30"},
		{id: "120", input: "first business day of december", want: "2026-12-01"},
		{id: "121", input: "5th monday of december", wantErr: "there is no 5th monday in that period"},
		{id: "122", input: "último viernes de noviembre", want: "2026-11-27"},
		{id: "123", input: "3 days after 2026-12-25", want: "2026-12-28"},
		{id: "124", input: "2 weeks before 2026-12-25", want: "2026-12-11"},
		{id: "125", input: "2 days from now", want: "2026-11-16T14:30:00-06:00"},
		{id: "126", input: "3 días después de 2026-12-25", want: "2026-12-28"},
		{id: "127", input: "days since 2026-01-01", want: "317 days"},
		{id: "128", input: "last 7 days", want: "2026-11-08 → 2026-11-14"},
		{id: "129", input: "past 7 days", want: "2026-11-08 → 2026-11-14"},
		{id: "130", input: "next 2 weeks", want: "2026-11-14 → 2026-11-27"},
		{id: "131", input: "últimos 7 días", want: "2026-11-08 → 2026-11-14"},
		{id: "132", input: "every monday and wednesday, next 3", want: "2026-11-16\n2026-11-18\n2026-11-23"},
		{id: "133", input: "every monday, wednesday and friday, next 4", want: "2026-11-16\n2026-11-18\n2026-11-20\n2026-11-23"},
		{id: "134", input: "every monday and wednesday 9am, to cron", want: "0 9 * * 1,3"},
		{id: "135", input: "every last friday, next 3", want: "2026-11-27\n2026-12-25\n2027-01-29"},
		{id: "136", input: "every last day of month, next 4", want: "2026-11-30\n2026-12-31\n2027-01-31\n2027-02-28"},
		{id: "137", input: "every last day of month, to cron", wantErr: "cron can't express the last day of the month"},
		{id: "138", input: "every monday until 2026-12-07", want: "2026-11-16\n2026-11-23\n2026-11-30\n2026-12-07"},
		{id: "139", input: "every 2 weeks starting 2026-12-01, next 2", want: "2026-12-01\n2026-12-15"},
		{id: "140", input: "cada lunes empezando 2026-12-01 hasta 2026-12-14", want: "2026-12-07\n2026-12-14"},
		{id: "141", input: "8h / 30m", want: "16"},
		{id: "142", input: "1y / 1M", want: "12"},
		{id: "143", input: "1M / 2h", wantErr: "a month has no fixed length"},
		{id: "144", input: "1.5 days", want: "1d 12h"},
		{id: "145", input: "1d / 2", want: "12h"},
		{id: "146", input: "1.5 years", want: "1y 6M"},
		{id: "147", input: "1.5 months", wantErr: "fractional values aren't supported for months"},
		{id: "148", input: "2026-11-14 14:38, round to 15m", want: "2026-11-14T14:45:00-06:00"},
		{id: "149", input: "2026-11-14 14:38, floor to 15m", want: "2026-11-14T14:30:00-06:00"},
		{id: "150", input: "2026-11-14 14:38, ceil to 1h", want: "2026-11-14T15:00:00-06:00"},
		{id: "151", input: "P1DT2H", want: "1d 2h"},
		{id: "152", input: "2026-W46", want: "2026-11-09 → 2026-11-15"},
		{id: "153", input: "2026-W46-6", want: "2026-11-14"},
		{id: "154", input: "tomorrow noon", want: "2026-11-15T12:00:00-06:00"},
		{id: "155", input: "tomorrow midnight", want: "2026-11-15T00:00:00-06:00"},
		{id: "156", input: "mañana al mediodía", want: "2026-11-15T12:00:00-06:00"},
		{id: "157", input: "this weekend", want: "2026-11-14 → 2026-11-15"},
		{id: "158", input: "next weekend", want: "2026-11-21 → 2026-11-22"},
		{id: "159", input: "last weekend", want: "2026-11-07 → 2026-11-08"},
		{id: "160", input: "este fin de semana", want: "2026-11-14 → 2026-11-15"},
		{id: "161", input: "fin de semana", strict: true, wantErr: "ambiguous word"},
		{id: "162", input: "an hour ago", want: "2026-11-14T13:30:00-06:00"},
		{id: "163", input: "two days ago", want: "2026-11-12T14:30:00-06:00"},
		{id: "164", input: "in two weeks", want: "2026-11-28T14:30:00-06:00"},
		{id: "165", input: "hace una semana", want: "2026-11-07T14:30:00-06:00"},
		{id: "166", input: "en dos días", want: "2026-11-16T14:30:00-06:00"},
		{id: "167", input: "pasado mañana", want: "2026-11-16"},
		{id: "168", input: "antier", want: "2026-11-12"},
		{id: "169", input: "anteayer", want: "2026-11-12"},
		{id: "170", input: "15 to 1pm", want: "12:45"},
		{id: "171", input: "quarter to 1pm", want: "12:45"},
		{id: "172", input: "15 a la 1pm", want: "12:45"},
		{id: "173", input: "cuarto para la 1pm", want: "12:45"},
		{id: "174", input: "quarter past 1pm", want: "13:15"},
		{id: "175", input: "1 y cuarto pm", want: "13:15"},
		{id: "176", input: "half past 1pm", want: "13:30"},
		{id: "177", input: "1 y media pm", want: "13:30"},
		{id: "178", input: "quarter to 1", wantErr: "needs a whole hour with am or pm"},
		{id: "179", input: "10 to 1pm", strict: true, wantErr: "ambiguous word"},
		{id: "180", input: "15:00 a 5pm", want: "2026-11-14T15:00:00-06:00 → 2026-11-14T17:00:00-06:00"},
		{id: "181", input: "week number of 2026-12-25", want: "52"},
		{id: "182", input: "day of year 2026-11-14", want: "318"},
		{id: "183", input: "days in february", want: "28 days"},
	}

	for _, tc := range cases {
		t.Run(tc.id+"_"+tc.input, func(t *testing.T) {
			if tc.skip != "" {
				t.Skip(tc.skip)
			}
			c := ctx
			if tc.noHolidays {
				c.Cfg.Country = ""
			}
			if tc.lang != "" {
				c.Cfg.Lang = tc.lang
			}
			c.Cfg.Strict = tc.strict
			if tc.tz != "" {
				c.Loc = mustLoc(t, tc.tz)
			}
			if tc.now != "" {
				now, err := time.ParseInLocation("2006-01-02T15:04", tc.now, c.Loc)
				if err != nil {
					t.Fatalf("case %s: bad now %q: %v", tc.id, tc.now, err)
				}
				c.Now = now
			}
			got, err := Eval(tc.input, c)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("case %s (%q) = %q, want error containing %q", tc.id, tc.input, got, tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("case %s (%q) error = %q, want substring %q", tc.id, tc.input, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("case %s (%q) unexpected error: %v", tc.id, tc.input, err)
			}
			out, err := Format(got, c, tc.opts)
			if err != nil {
				t.Fatalf("case %s (%q) Format error: %v", tc.id, tc.input, err)
			}
			if out != tc.want {
				t.Fatalf("case %s (%q) = %q, want %q", tc.id, tc.input, out, tc.want)
			}
		})
	}
}
