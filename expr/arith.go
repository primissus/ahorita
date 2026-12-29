package expr

import (
	"fmt"
	"math"
	"strconv"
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
		name := printUnitSingular(part.Op)
		count, err := strconv.ParseFloat(part.Text, 64)
		if err != nil || math.IsNaN(count) || math.IsInf(count, 0) {
			return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("invalid %s count %q", name, part.Text)}
		}
		var d Duration
		ok := true
		switch part.Op {
		case "day":
			d.Days, d.Nanos, ok = splitDays(count)
		case "week":
			d.Days, d.Nanos, ok = splitDays(count * 7)
		case "businessday":
			d.BizDays, ok = wholeNumber(count)
		default:
			factor, _ := monthUnitFactor(part.Op)
			d.Months, ok = wholeNumber(count * factor)
		}
		switch {
		case math.Abs(count) >= math.MaxInt/12:
			return Duration{}, outOfRange
		case !ok:
			return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("fractional values aren't supported for %ss", name)}
		}
		return d, nil
	default:
		return Duration{}, &Error{Pos: part.Pos, Msg: fmt.Sprintf("%s can't be used as a duration", printUnitSingular(part.Op))}
	}
}

// wholeNumber converts f to an int when it is whole, allowing for float rounding (49 * (1.0 / 49)).
func wholeNumber(f float64) (int, bool) {
	r := math.Round(f)
	if math.Abs(r) >= math.MaxInt || math.Abs(f-r) > 1e-9 {
		return 0, false
	}
	return int(r), true
}

// splitDays turns a number of days into whole calendar days and a fixed remainder: 1.5 is 1d 12h.
func splitDays(f float64) (int, time.Duration, bool) {
	if whole, ok := wholeNumber(f); ok {
		return whole, 0, true
	}
	whole, rest := math.Modf(f)
	if math.Abs(whole) >= math.MaxInt {
		return 0, 0, false
	}
	return int(whole), time.Duration(math.Round(rest * float64(24*time.Hour))), true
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

func evalMul(pos int, lhs, rhs Value) (Value, error) {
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
	switch {
	case lhs.Kind == KDur && rhs.Kind == KNumber:
		return scaleDuration(pos, lhs, func(x float64) float64 { return x * rhs.N })
	case lhs.Kind == KNumber && rhs.Kind == KDur:
		return scaleDuration(pos, rhs, func(x float64) float64 { return x * lhs.N })
	default:
		return Value{}, &Error{
			Pos: pos,
			Msg: fmt.Sprintf("cannot multiply %s by %s", kindName(lhs.Kind), kindName(rhs.Kind)),
		}
	}
}

func evalDiv(pos int, lhs, rhs Value) (Value, error) {
	byZero := &Error{Pos: pos, Msg: "division by zero"}
	if rhs.Kind == KDur {
		lhs, err := asDuration(pos, lhs, true)
		if err != nil {
			return Value{}, err
		}
		if lhs.Kind != KDur {
			return Value{}, &Error{Pos: pos, Msg: fmt.Sprintf("cannot divide %s by a duration", kindName(lhs.Kind))}
		}
		if rhs.D == (Duration{}) {
			return Value{}, byZero
		}
		n, err := durationRatio(pos, lhs, rhs)
		return Value{Kind: KNumber, N: n}, err
	}
	if rhs.Kind != KNumber {
		return Value{}, &Error{Pos: pos, Msg: "divisor must be a number or a duration"}
	}
	if rhs.N == 0 {
		return Value{}, byZero
	}
	switch lhs.Kind {
	case KNumber:
		n, unit := rhs.N, lhs.Unit
		if rhs.Unit != "" && lhs.Unit != "" {
			var err error
			if n, err = convertNumberUnit(pos, rhs.N, rhs.Unit, lhs.Unit); err != nil {
				return Value{}, err
			}
		}
		if rhs.Unit != "" {
			unit = ""
		}
		return Value{Kind: KNumber, N: lhs.N / n, Unit: unit}, nil
	case KDur:
		return scaleDuration(pos, lhs, func(x float64) float64 { return x / rhs.N })
	default:
		return Value{}, &Error{Pos: pos, Msg: fmt.Sprintf("cannot divide %s", kindName(lhs.Kind))}
	}
}

// durationRatio is how many times b fits in a. Months and business days have no fixed length,
// so they only divide by themselves.
func durationRatio(pos int, a, b Value) (float64, error) {
	x, y := a.D, b.D
	switch {
	case x.BizDays != 0 || y.BizDays != 0:
		if hasNonBiz(x) || hasNonBiz(y) {
			return 0, &Error{Pos: pos, Msg: "a business day has no fixed length, so it only divides by business days"}
		}
		return float64(x.BizDays) / float64(y.BizDays), nil
	case x.Months != 0 || y.Months != 0:
		if x.Days != 0 || x.Nanos != 0 || y.Days != 0 || y.Nanos != 0 {
			return 0, &Error{Pos: pos, Msg: "a month has no fixed length, so it only divides by months or years"}
		}
		return float64(x.Months) / float64(y.Months), nil
	}
	const day = float64(24 * time.Hour)
	total := float64(x.Days)*day + float64(x.Nanos)
	if a.HasEnds && y.Days == 0 { // hours between two dates are the real ones
		total = math.Copysign(float64(a.End.Sub(a.T)), total)
	}
	return total / (float64(y.Days)*day + float64(y.Nanos)), nil
}

// scaleDuration applies a multiplication or division to every part of a duration.
func scaleDuration(pos int, v Value, scale func(float64) float64) (Value, error) {
	const tooBig = math.MaxInt64 / 2
	months, days, biz, nanos := scale(float64(v.D.Months)), scale(float64(v.D.Days)), scale(float64(v.D.BizDays)), scale(float64(v.D.Nanos))
	if max(math.Abs(months), math.Abs(days), math.Abs(biz), math.Abs(nanos)) >= tooBig {
		return Value{}, &Error{Pos: pos, Msg: "duration out of range"}
	}
	var d Duration
	var okMonths, okBiz bool
	d.Months, okMonths = wholeNumber(months)
	d.BizDays, okBiz = wholeNumber(biz)
	if !okMonths || !okBiz {
		return Value{}, &Error{Pos: pos, Msg: "months and business days can't be fractional"}
	}
	d.Days, d.Nanos, _ = splitDays(days)
	d.Nanos += time.Duration(math.Round(nanos))
	return Value{Kind: KDur, Unit: v.Unit, D: d}, nil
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
