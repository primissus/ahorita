package expr

import (
	"fmt"
	"testing"
	"time"
)

// propCtx sits next to a DST change so day and hour arithmetic differ.
func propCtx(t *testing.T) Context {
	t.Helper()
	ny := mustLoc(t, "America/New_York")
	return Context{Now: time.Date(2026, 3, 7, 12, 0, 0, 0, ny), Loc: ny, Cfg: DefaultConfig()}
}

func mustEval(t *testing.T, input string, ctx Context) Value {
	t.Helper()
	v, err := Eval(input, ctx)
	if err != nil {
		t.Fatalf("Eval(%q): %v", input, err)
	}
	return v
}

// New York changes offset on 2026-03-08 (02:00 -> 03:00) and 2026-11-01 (02:00 -> 01:00).
var propPoints = []string{
	"2026-01-31",
	"2026-03-07",
	"2026-03-08",
	"2026-11-01",
	"2028-02-29",
	"2026-03-07 09:00",
	"2026-03-08 01:30",
	"2026-03-08 03:30",
	"2026-03-09 10:30",
	"2026-10-31 23:15",
	"2026-11-01 00:30",
	"2026-11-02 08:00",
	"(2026-03-08 09:00 @ Tokyo)",
	"(2026-11-01 05:30 @ UTC)",
	"now",
}

// The second 01:30 of 2026-11-01 in New York.
const propSecond0130 = "(2026-11-01 06:30 @ UTC, to America/New_York)"

func TestPropertyAddDifference(t *testing.T) {
	ctx := propCtx(t)
	points := append([]string{propSecond0130}, propPoints...)
	for _, a := range points {
		for _, b := range points {
			input := fmt.Sprintf("%s + (%s - %s)", a, b, a)
			got, want := mustEval(t, input, ctx), mustEval(t, b, ctx)
			if !got.T.Equal(want.T) {
				t.Errorf("%s = %s, want %s", input, got, want)
			}
		}
	}

	// Exception: "today" plus clock units counts from now, not from midnight, so a
	// difference with a clock part doesn't lead back to b.
	if got := mustEval(t, "today + (now - today)", ctx).String(); got != "2026-03-08T00:00:00-05:00" {
		t.Errorf("today + (now - today) = %s, want now + 12h, 2026-03-08T00:00:00-05:00", got)
	}
}

func TestPropertyAddThenSubtract(t *testing.T) {
	ctx := propCtx(t)
	for _, a := range propPoints {
		for _, d := range []string{"1d", "1w", "31d", "400d", "45s", "90m", "24h", "1000h"} {
			input := fmt.Sprintf("(%s + %s) - %s", a, d, d)
			got, want := mustEval(t, input, ctx), mustEval(t, a, ctx)
			if !got.T.Equal(want.T) {
				t.Errorf("%s = %s, want %s", input, got, want)
			}
		}
	}

	exceptions := []struct{ name, input, want string }{
		// Feb has no 31st: the first step clamps, and the way back starts from the 28th.
		{"month clamping", "2026-01-31 + 1M - 1M", "2026-01-28"},
		// 02:30 doesn't exist on 2026-03-08; it reads as 01:30 (known-issues.md).
		{"landing in a DST gap", "2026-03-07 02:30 + 1d - 1d", "2026-03-07T01:30:00-05:00"},
		// 01:30 happens twice on 2026-11-01; coming back by calendar days lands on the first.
		{"leaving the repeated hour", propSecond0130 + " + 1d - 1d", "2026-11-01T01:30:00-04:00"},
	}
	for _, tc := range exceptions {
		if got := mustEval(t, tc.input, ctx).String(); got != tc.want {
			t.Errorf("%s: %s = %s, want %s", tc.name, tc.input, got, tc.want)
		}
	}
}

func TestPropertyDurationAddition(t *testing.T) {
	ctx := propCtx(t)
	durs := []string{"45s", "1h 30m", "36h", "2d", "3w 2h", "1M", "1y 2d"}
	for _, a := range durs {
		for _, b := range durs {
			ab, ba := mustEval(t, a+" + "+b, ctx), mustEval(t, b+" + "+a, ctx)
			if ab.D != ba.D {
				t.Errorf("%s + %s = %s, but the other way round it is %s", a, b, ab, ba)
			}
			for _, c := range durs {
				left := mustEval(t, fmt.Sprintf("(%s + %s) + %s", a, b, c), ctx)
				right := mustEval(t, fmt.Sprintf("%s + (%s + %s)", a, b, c), ctx)
				if left.D != right.D {
					t.Errorf("(%s + %s) + %s = %s, but %s + (%s + %s) = %s", a, b, c, left, a, b, c, right)
				}
			}
		}
	}
}

func TestPropertyComparisonTransitivity(t *testing.T) {
	ctx := propCtx(t)
	families := map[string][]string{
		"points":         append([]string{propSecond0130}, propPoints...),
		"fixed and days": {"0s", "23h", "24h", "1d", "25h", "36h", "1w", "168h"},
		"months":         {"1M", "1q", "3M", "11M", "1y", "13M"},
	}
	for name, vals := range families {
		for _, op := range []string{"<", "<=", "=="} {
			holds := make(map[[2]int]bool)
			for i, a := range vals {
				for j, b := range vals {
					v := mustEval(t, fmt.Sprintf("if %s %s %s, 1h, else 2h", a, op, b), ctx)
					holds[[2]int{i, j}] = v.D.Nanos == time.Hour
				}
			}
			for i := range vals {
				for j := range vals {
					for k := range vals {
						if holds[[2]int{i, j}] && holds[[2]int{j, k}] && !holds[[2]int{i, k}] {
							t.Errorf("%s: %s %s %s %s %s, but not %s %s %s", name, vals[i], op, vals[j], op, vals[k], vals[i], op, vals[k])
						}
					}
				}
			}
			for i := range vals {
				for j := range vals {
					if op == "<" && holds[[2]int{i, j}] && holds[[2]int{j, i}] {
						t.Errorf("%s: %s < %s both ways", name, vals[i], vals[j])
					}
				}
			}
		}
	}
}
