package expr

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func evalDur(n Node) (Duration, error) {
	var d Duration
	var hasBiz, hasOther bool
	for _, part := range n.Args {
		p, err := evalDurPart(part)
		if err != nil {
			return Duration{}, err
		}
		if part.Op == "businessday" {
			hasBiz = true
		} else {
			hasOther = true
		}
		if hasBiz && hasOther {
			return Duration{}, &Error{Pos: part.Pos, Msg: "business days can't be combined with other units"}
		}
		var ok bool
		if d, ok = addDurations(d, p); !ok {
			return Duration{}, &Error{Pos: part.Pos, Msg: "duration out of range"}
		}
	}
	return d, nil
}

func evalDurPart(part Node) (Duration, error) {
	outOfRange := &Error{Pos: part.Pos, Msg: "duration out of range"}
	switch part.Op {
	case "millisecond", "second", "minute", "hour":
		f, err := strconv.ParseFloat(part.Text, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("invalid duration value %q", part.Text)}
		}
		unit, _ := fixedUnitNanos(part.Op)
		if math.Abs(f*unit) >= math.MaxInt64 {
			return Duration{}, outOfRange
		}
		return Duration{Nanos: time.Duration(math.Round(f * unit))}, nil
	case "day", "week", "month", "quarter", "half", "year", "businessday":
		count, err := strconv.Atoi(part.Text)
		if err != nil {
			name := printUnitSingular(part.Op)
			if strings.ContainsRune(part.Text, '.') {
				return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("fractional values aren't supported for %ss", name)}
			}
			return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("invalid %s count %q", name, part.Text)}
		}
		if count > math.MaxInt/12 || count < -math.MaxInt/12 {
			return Duration{}, outOfRange
		}
		switch part.Op {
		case "day":
			return Duration{Days: count}, nil
		case "week":
			return Duration{Days: 7 * count}, nil
		case "businessday":
			return Duration{BizDays: count}, nil
		}
		factor, _ := monthUnitFactor(part.Op)
		return Duration{Months: count * int(factor)}, nil
	default:
		return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("%s can't be used as a duration", printUnitSingular(part.Op))}
	}
}

func addDuration(t time.Time, d Duration, cfg Config) time.Time {
	if d.Months != 0 {
		if cfg.MonthOverflow {
			t = t.AddDate(0, d.Months, 0)
		} else {
			y, m, day := t.Date()
			h, mi, s := t.Clock()
			nsec := t.Nanosecond()
			loc := t.Location()
			totalMonths := y*12 + int(m-1) + d.Months
			ty := totalMonths / 12
			rem := totalMonths % 12
			if rem < 0 {
				ty--
				rem += 12
			}
			tm := time.Month(rem + 1)
			maxDay := daysInMonth(ty, tm)
			if day > maxDay {
				day = maxDay
			}
			t = time.Date(ty, tm, day, h, mi, s, nsec, loc)
		}
	}
	t = addDays(t, d.Days)
	if d.Nanos != 0 {
		t = t.Add(d.Nanos)
	}
	return t
}

func addDurationCtx(pos int, t time.Time, d Duration, ctx Context) (time.Time, error) {
	// Past these limits the date can't be in range, and time.Time would overflow.
	const maxMonths, maxDays = 12 * maxYear, 366 * maxYear
	if d.Months > maxMonths || d.Months < -maxMonths || d.Days > maxDays || d.Days < -maxDays ||
		d.BizDays > maxDays || d.BizDays < -maxDays {
		return time.Time{}, errDateRange(pos)
	}
	t = addDuration(t, d, ctx.Cfg)
	if d.BizDays != 0 {
		return addBusinessDays(pos, t, d.BizDays, ctx)
	}
	return t, nil
}

// addInts adds a and b and reports whether the sum fits.
func addInts(a, b int) (int, bool) {
	s := a + b
	return s, (s > a) == (b > 0)
}

// addDurations adds two durations and reports whether every part fits.
func addDurations(a, b Duration) (Duration, bool) {
	months, ok1 := addInts(a.Months, b.Months)
	days, ok2 := addInts(a.Days, b.Days)
	biz, ok3 := addInts(a.BizDays, b.BizDays)
	nanos, ok4 := addInts(int(a.Nanos), int(b.Nanos))
	return Duration{Months: months, Days: days, BizDays: biz, Nanos: time.Duration(nanos)}, ok1 && ok2 && ok3 && ok4
}

// addDays moves t by n calendar days. Zero days leaves t alone: AddDate would move
// the second 01:30 of a DST change back to the first.
func addDays(t time.Time, n int) time.Time {
	if n == 0 {
		return t
	}
	return t.AddDate(0, 0, n)
}

// calendarDiff is to - from: whole calendar days on from's local clock, then the real time left over.
func calendarDiff(from, to time.Time) Duration {
	days := daysBetween(from, to.In(from.Location()))
	// daysBetween ignores the time of day, so it can go one day too far.
	switch anchor := addDays(from, days); {
	case days > 0 && anchor.After(to):
		days--
	case days < 0 && anchor.Before(to):
		days++
	}
	return Duration{Days: days, Nanos: to.Sub(addDays(from, days))}
}

func negateDuration(d Duration) Duration {
	return Duration{
		Months:  -d.Months,
		Days:    -d.Days,
		BizDays: -d.BizDays,
		Nanos:   -d.Nanos,
	}
}

func hasNonBiz(d Duration) bool {
	return d.Months != 0 || d.Days != 0 || d.Nanos != 0
}

func addSubNumbers(pos int, lhs, rhs Value, sub bool) (Value, error) {
	unit := lhs.Unit
	rhsN := rhs.N
	switch {
	case lhs.Unit == rhs.Unit:
	case lhs.Unit == "":
		unit = rhs.Unit
	case rhs.Unit == "":
	default:
		converted, err := convertNumberUnit(pos, rhs.N, rhs.Unit, lhs.Unit)
		if err != nil {
			return Value{}, err
		}
		rhsN = converted
	}
	n := lhs.N + rhsN
	if sub {
		n = lhs.N - rhsN
	}
	return Value{Kind: KNumber, N: n, Unit: unit}, nil
}

// asDuration turns a number with a unit ("540 minutes") back into a duration
// when the other side of + or - needs one.
func asDuration(pos int, v Value, needed bool) (Value, error) {
	if !needed || v.Kind != KNumber || v.Unit == "" {
		return v, nil
	}
	return numberInUnit(pos, v.N, v.Unit)
}

func evalAdd(pos int, lhs, rhs Value, ctx Context) (Value, error) {
	if lhs.Kind == KNumber && rhs.Kind == KNumber {
		return addSubNumbers(pos, lhs, rhs, false)
	}
	lhs, err := asDuration(pos, lhs, rhs.Kind == KDur || rhs.Kind == KDate || rhs.Kind == KDateTime || rhs.Kind == KTime)
	if err != nil {
		return Value{}, err
	}
	// "<duration> + <moment>" is "<moment> + <duration>".
	if lhs.Kind == KDur && (rhs.Kind == KDate || rhs.Kind == KDateTime || rhs.Kind == KTime) {
		lhs, rhs = rhs, lhs
	}
	if lhs.Kind == KDur && rhs.Kind == KNumber {
		var err error
		rhs, err = numberInUnit(pos, rhs.N, lhs.Unit)
		if err != nil {
			return Value{}, err
		}
	}
	if rhs.Kind == KDur {
		unit := lhs.Unit
		result, err := shiftValueByDur(pos, lhs, rhs.D, ctx, false)
		if err == nil && lhs.Kind == KDur && unit == rhs.Unit {
			result.Unit = unit
		}
		return result, err
	}
	return Value{}, &Error{
		Pos: pos,
		Msg: fmt.Sprintf("cannot add %s to %s", kindName(rhs.Kind), kindName(lhs.Kind)),
	}
}

func evalSub(pos int, lhs, rhs Value, ctx Context) (Value, error) {
	if lhs.Kind == KNumber && rhs.Kind == KNumber {
		return addSubNumbers(pos, lhs, rhs, true)
	}
	lhs, err := asDuration(pos, lhs, rhs.Kind == KDur)
	if err != nil {
		return Value{}, err
	}
	if lhs.Kind == KDur && rhs.Kind == KNumber {
		var err error
		rhs, err = numberInUnit(pos, rhs.N, lhs.Unit)
		if err != nil {
			return Value{}, err
		}
	}
	if rhs.Kind == KDur {
		unit := lhs.Unit
		result, err := shiftValueByDur(pos, lhs, negateDuration(rhs.D), ctx, true)
		if err == nil && lhs.Kind == KDur && unit == rhs.Unit {
			result.Unit = unit
		}
		return result, err
	}
	if (lhs.Kind == KDate || lhs.Kind == KDateTime) && (rhs.Kind == KDate || rhs.Kind == KDateTime) {
		if lhs.Kind == KDate && rhs.Kind == KDate {
			days := daysBetween(rhs.T, lhs.T)
			t, end := rhs.T, lhs.T
			if days < 0 {
				t, end = lhs.T, rhs.T
			}
			return Value{
				Kind:    KDur,
				T:       t,
				End:     end,
				D:       Duration{Days: days},
				Days:    true,
				HasEnds: true,
			}, nil
		}
		t, end := rhs.T, lhs.T
		if t.After(end) {
			t, end = end, t
		}
		return Value{
			Kind:    KDur,
			T:       t,
			End:     end,
			D:       calendarDiff(rhs.T, lhs.T),
			Days:    false,
			HasEnds: true,
		}, nil
	}
	if lhs.Kind == KTime && rhs.Kind == KTime {
		return Value{Kind: KDur, D: Duration{Nanos: lhs.T.Sub(rhs.T)}}, nil
	}
	return Value{}, &Error{
		Pos: pos,
		Msg: fmt.Sprintf("cannot subtract %s from %s", kindName(rhs.Kind), kindName(lhs.Kind)),
	}
}

// withClockOf puts now's time of day on date.
func withClockOf(date, now time.Time) time.Time {
	y, m, d := date.Date()
	if ny, nm, nd := now.Date(); ny == y && nm == m && nd == d {
		return now
	}
	h, mi, s := now.Clock()
	return time.Date(y, m, d, h, mi, s, now.Nanosecond(), date.Location())
}

func shiftValueByDur(pos int, lhs Value, d Duration, ctx Context, isSub bool) (Value, error) {
	switch lhs.Kind {
	case KDate:
		base := lhs.T
		if lhs.TodayNow && d.Nanos != 0 {
			base = withClockOf(lhs.T, ctxNow(ctx))
		}
		t, err := addDurationCtx(pos, base, d, ctx)
		if err != nil {
			return Value{}, err
		}
		if d.Nanos == 0 {
			return Value{Kind: KDate, T: t, Local: lhs.Local, TodayNow: lhs.TodayNow}, nil
		}
		return Value{Kind: KDateTime, T: t, Local: lhs.Local && !lhs.TodayNow}, nil
	case KDateTime:
		t, err := addDurationCtx(pos, lhs.T, d, ctx)
		if err != nil {
			return Value{}, err
		}
		return Value{Kind: KDateTime, T: t, Local: lhs.Local}, nil
	case KTime:
		if d.Months != 0 || d.Days != 0 || d.BizDays != 0 {
			if isSub {
				return Value{}, &Error{Pos: pos, Msg: "cannot subtract calendar units from a time of day"}
			}
			return Value{}, &Error{Pos: pos, Msg: "cannot add calendar units to a time of day"}
		}
		return addTimeNanos(lhs, d.Nanos), nil
	case KSpan:
		t, err := addDurationCtx(pos, lhs.T, d, ctx)
		if err != nil {
			return Value{}, err
		}
		end, err := addDurationCtx(pos, lhs.End, d, ctx)
		if err != nil {
			return Value{}, err
		}
		return Value{
			Kind:  KSpan,
			T:     t,
			End:   end,
			Days:  lhs.Days && d.Nanos == 0,
			D:     lhs.D,
			Local: lhs.Local,
		}, nil
	case KDur:
		if (lhs.D.BizDays != 0 && hasNonBiz(d)) || (d.BizDays != 0 && hasNonBiz(lhs.D)) {
			return Value{}, &Error{Pos: pos, Msg: "business days can't be combined with other units"}
		}
		sum, ok := addDurations(lhs.D, d)
		if !ok {
			return Value{}, &Error{Pos: pos, Msg: "duration out of range"}
		}
		return Value{Kind: KDur, D: sum}, nil
	default:
		if isSub {
			return Value{}, &Error{Pos: pos, Msg: fmt.Sprintf("cannot subtract a duration from %s", kindName(lhs.Kind))}
		}
		return Value{}, &Error{Pos: pos, Msg: fmt.Sprintf("cannot add a duration to %s", kindName(lhs.Kind))}
	}
}

func evalMul(pos int, lhs, rhs Value) (Value, error) { return scaleValue(pos, lhs, rhs, false) }

func scaleValue(pos int, lhs, rhs Value, division bool) (Value, error) {
	if lhs.Kind == KNumber && rhs.Kind == KNumber {
		unit := ""
		switch {
		case lhs.Unit != "" && rhs.Unit == "":
			unit = lhs.Unit
		case lhs.Unit == "" && rhs.Unit != "":
			unit = rhs.Unit
		}
		return Value{Kind: KNumber, N: lhs.N * rhs.N, Unit: unit}, nil
	}
	var unit string
	var dur Duration
	var factor float64
	switch {
	case lhs.Kind == KDur && rhs.Kind == KNumber:
		dur = lhs.D
		unit = lhs.Unit
		factor = rhs.N
	case lhs.Kind == KNumber && rhs.Kind == KDur:
		dur = rhs.D
		unit = rhs.Unit
		factor = lhs.N
	default:
		return Value{}, &Error{
			Pos: pos,
			Msg: fmt.Sprintf("cannot multiply %s by %s", kindName(lhs.Kind), kindName(rhs.Kind)),
		}
	}

	if (!division && (dur.Months != 0 || dur.Days != 0 || dur.BizDays != 0) && factor != math.Trunc(factor)) || float64(dur.Months)*factor != math.Trunc(float64(dur.Months)*factor) || float64(dur.Days)*factor != math.Trunc(float64(dur.Days)*factor) || float64(dur.BizDays)*factor != math.Trunc(float64(dur.BizDays)*factor) {
		return Value{}, &Error{
			Pos: pos,
			Msg: "cannot multiply months or days by a fractional number",
		}
	}
	prod := float64(dur.Nanos) * factor
	largest := max(math.Abs(prod), math.Abs(float64(dur.Months)*factor), math.Abs(float64(dur.Days)*factor), math.Abs(float64(dur.BizDays)*factor))
	if largest >= math.MaxInt64 {
		return Value{}, &Error{Pos: pos, Msg: "duration out of range"}
	}
	return Value{
		Kind: KDur,
		Unit: unit,
		D: Duration{
			Months:  int(float64(dur.Months) * factor),
			Days:    int(float64(dur.Days) * factor),
			BizDays: int(float64(dur.BizDays) * factor),
			Nanos:   time.Duration(math.Round(prod)),
		},
	}, nil
}

func addTimeNanos(v Value, delta time.Duration) Value {
	const day = 24 * time.Hour
	h, mi, s := v.T.Clock()
	cur := time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s)*time.Second + time.Duration(v.T.Nanosecond())
	total := ((cur+delta)%day + day) % day
	nh := int(total / time.Hour)
	nmi := int((total % time.Hour) / time.Minute)
	ns := int((total % time.Minute) / time.Second)
	nnsec := int(total % time.Second)
	y, m, d := v.T.Date()
	return Value{
		Kind:  KTime,
		T:     time.Date(y, m, d, nh, nmi, ns, nnsec, v.T.Location()),
		Local: v.Local,
	}
}

func daysFromCivil(y int, m time.Month, d int) int {
	yy := y
	if m <= 2 {
		yy--
	}
	era := yy / 400
	if yy < 0 && yy%400 != 0 {
		era--
	}
	yoe := yy - era*400
	mm := int(m)
	var doy int
	if mm > 2 {
		doy = (153*(mm-3)+2)/5 + d - 1
	} else {
		doy = (153*(mm+9)+2)/5 + d - 1
	}
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func daysBetween(from, to time.Time) int {
	fy, fm, fd := from.Date()
	ty, tm, td := to.Date()
	return daysFromCivil(ty, tm, td) - daysFromCivil(fy, fm, fd)
}

func kindName(k Kind) string {
	switch k {
	case KDate:
		return "a date"
	case KDateTime:
		return "a date-time"
	case KTime:
		return "a time"
	case KDur:
		return "a duration"
	case KSpan:
		return "a span"
	case KNumber:
		return "a number"
	case KRecurrence:
		return "a recurrence"
	case KList:
		return "a list"
	case KText:
		return "text"
	default:
		return "a value"
	}
}

func numberInUnit(pos int, n float64, unit string) (Value, error) {
	if unit == "" {
		return Value{}, &Error{Pos: pos, Msg: "cannot infer a unit from a mixed duration"}
	}
	d, err := evalDur(Node{Args: []Node{{Op: unit, Text: strconv.FormatFloat(n, 'f', -1, 64), Pos: pos}}})
	if err != nil {
		return Value{}, err
	}
	return Value{Kind: KDur, D: d, Unit: unit}, nil
}
