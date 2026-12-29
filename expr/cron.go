package expr

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/teambition/rrule-go"
)

func (ev *evaluator) evalCron(n Node) (Value, error) {
	fields, _, err := parseFiveFieldCron(n.Pos, n.Text)
	if err != nil {
		return Value{}, err
	}
	return requireRun(n.Pos, Value{
		Kind: KRecurrence,
		T:    ev.ctx.Now.In(ev.loc),
		Days: false,
		Str:  "CRON " + fields,
	})
}

func parseFiveFieldCron(pos int, spec string) (string, cron.Schedule, error) {
	trimmed := strings.TrimSpace(spec)
	if strings.HasPrefix(trimmed, "@") {
		return "", nil, &Error{Pos: pos, Msg: fmt.Sprintf("non-standard cron descriptor %q is not supported; use 5 standard fields", trimmed)}
	}
	upper := strings.ToUpper(trimmed)
	if strings.HasPrefix(upper, "CRON_TZ=") || strings.HasPrefix(upper, "TZ=") {
		return "", nil, &Error{Pos: pos, Msg: "inline cron TZ prefix is not supported; use 5 standard fields and \"to <zone>\""}
	}
	fields := strings.Join(strings.Fields(trimmed), " ")
	std := strings.Fields(fields)
	if len(std) == 5 {
		std[4] = sundayAsZero(std[4])
	}
	sched, err := cron.ParseStandard(strings.Join(std, " "))
	if err != nil {
		return "", nil, &Error{Pos: pos, Msg: err.Error()}
	}
	return fields, sched, nil
}

func cronTake(v Value, count int) (Value, error) {
	if v.T.IsZero() {
		return Value{}, fmt.Errorf("cron recurrence has no start reference")
	}
	spec := strings.TrimPrefix(v.Str, "CRON ")
	_, sched, err := parseFiveFieldCron(0, spec)
	if err != nil {
		return Value{}, err
	}
	loc := v.T.Location()
	if loc == nil {
		loc = time.UTC
	}
	cur := v.T.In(loc)
	items := make([]Value, 0, count)
	for len(items) < count {
		next := sched.Next(cur)
		if next.IsZero() {
			break
		}
		items = append(items, Value{
			Kind: KDateTime,
			T:    next.In(loc),
			Lang: v.Lang,
		})
		cur = next
	}
	return Value{Kind: KList, Items: items, Lang: v.Lang}, nil
}

func cronOccurrencesUntil(pos int, spec string, after, end time.Time) ([]time.Time, error) {
	_, sched, err := parseFiveFieldCron(pos, spec)
	if err != nil {
		return nil, err
	}
	cur := after
	var out []time.Time
	for {
		next := sched.Next(cur)
		if next.IsZero() || !next.Before(end) {
			break
		}
		out = append(out, next)
		cur = next
	}
	return out, nil
}

func (ev *evaluator) evalExplain(n Node, in Value) (Value, error) {
	if in.Kind != KRecurrence {
		return Value{}, &Error{Pos: n.Pos, Msg: fmt.Sprintf("cannot explain %s (expected a recurrence or cron expression)", kindName(in.Kind))}
	}
	var cronSpec string
	if strings.HasPrefix(in.Str, "CRON ") {
		cronSpec = strings.TrimPrefix(in.Str, "CRON ")
	} else {
		var err error
		cronSpec, err = rruleToCron(n.Pos, in, ev.ctx.Cfg.Strict)
		if err != nil {
			return Value{}, err
		}
	}

	lang := ev.outLang()
	rawLines := strings.Split(cronSpec, "\n")
	explained := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields, _, err := parseFiveFieldCron(n.Pos, line)
		if err != nil {
			return Value{}, err
		}
		explained = append(explained, explainCronLine(fields, lang))
	}
	return Value{
		Kind: KText,
		Str:  strings.Join(explained, "\n"),
		Note: in.Note,
	}, nil
}

func (ev *evaluator) outLang() Lang {
	if ev.resLang == ES {
		return ES
	}
	return EN
}

func (ev *evaluator) evalToCron(pos int, in Value) (Value, error) {
	if in.Kind != KRecurrence {
		return Value{}, &Error{Pos: pos, Msg: fmt.Sprintf("cannot convert %s to cron (expected a recurrence)", kindName(in.Kind))}
	}
	if strings.HasPrefix(in.Str, "CRON ") {
		return Value{
			Kind: KText,
			Str:  strings.TrimPrefix(in.Str, "CRON "),
			Note: in.Note,
		}, nil
	}
	cronText, err := rruleToCron(pos, in, ev.ctx.Cfg.Strict)
	if err != nil {
		return Value{}, err
	}
	return Value{
		Kind: KText,
		Str:  cronText,
		Note: in.Note,
	}, nil
}

func rruleToCron(pos int, in Value, strict bool) (string, error) {
	rule, _, err := parseRecurrenceRRule(in)
	if err != nil {
		return "", &Error{Pos: pos, Msg: fmt.Sprintf("invalid recurrence: %v", err)}
	}
	opt := rule.Options
	orig := rule.OrigOptions
	switch {
	case !orig.Until.IsZero():
		return "", &Error{Pos: pos, Msg: "cron can't express an end date"}
	case in.StartsLater:
		return "", &Error{Pos: pos, Msg: "cron can't express a start date"}
	case len(orig.Bymonthday) > 0 && orig.Bymonthday[0] < 0:
		return "", &Error{Pos: pos, Msg: "cron can't express the last day of the month"}
	}

	interval := orig.Interval
	if interval == 0 {
		interval = 1
	}

	min := 0
	hr := 0
	if len(orig.Byminute) > 0 {
		min = orig.Byminute[0]
	}
	if len(orig.Byhour) > 0 {
		hr = orig.Byhour[0]
	}

	switch opt.Freq {
	case rrule.WEEKLY:
		if interval > 1 {
			return "", &Error{Pos: pos, Msg: fmt.Sprintf("cron has no week interval (cannot express every %d weeks)", interval)}
		}
		var dowField string
		if len(orig.Byweekday) > 0 {
			dowField = formatCronWeekdays(orig.Byweekday)
		} else {
			dowField = strconv.Itoa(int(rule.GetDTStart().Weekday()))
		}
		return fmt.Sprintf("%d %d * * %s", min, hr, dowField), nil

	case rrule.DAILY:
		if interval > 1 {
			return "", &Error{Pos: pos, Msg: fmt.Sprintf("cron restarts its day-of-month count every month (cannot express every %d days)", interval)}
		}
		return fmt.Sprintf("%d %d * * *", min, hr), nil

	case rrule.MONTHLY:
		if interval > 1 {
			return "", &Error{Pos: pos, Msg: fmt.Sprintf("cron cannot express every %d months", interval)}
		}
		if len(orig.Byweekday) > 0 {
			return "", &Error{Pos: pos, Msg: "cron can't combine day-of-month and day-of-week (cannot express Nth weekday of month)"}
		}
		var doms []int
		if len(orig.Bymonthday) > 0 {
			doms = orig.Bymonthday
		} else {
			doms = []int{rule.GetDTStart().Day()}
		}
		return fmt.Sprintf("%d %d %s * *", min, hr, joinIntsComma(doms)), nil

	case rrule.YEARLY:
		if interval > 1 {
			return "", &Error{Pos: pos, Msg: fmt.Sprintf("cron has no year field (cannot express every %d years)", interval)}
		}
		if len(orig.Byweekday) > 0 {
			return "", &Error{Pos: pos, Msg: "cron can't express Nth weekday rules"}
		}
		if len(orig.Byyearday) == 1 {
			yd := orig.Byyearday[0]
			if yd < 1 || yd > 59 {
				return "", &Error{Pos: pos, Msg: "year-day above 59 differs in leap years and cannot be expressed in cron"}
			}
			if yd <= 31 {
				return fmt.Sprintf("%d %d %d 1 *", min, hr, yd), nil
			}
			return fmt.Sprintf("%d %d %d 2 *", min, hr, yd-31), nil
		}
		if len(orig.Bymonth) == 1 && len(orig.Bymonthday) == 1 {
			return fmt.Sprintf("%d %d %d %d *", min, hr, orig.Bymonthday[0], orig.Bymonth[0]), nil
		}
		dt := rule.GetDTStart()
		return fmt.Sprintf("%d %d %d %d *", min, hr, dt.Day(), int(dt.Month())), nil

	case rrule.HOURLY:
		if len(orig.Byhour) > 0 || len(orig.Byminute) > 0 {
			return "", &Error{Pos: pos, Msg: "cron cannot combine an hourly interval with a fixed clock time"}
		}
		if 24%interval != 0 {
			return "", &Error{Pos: pos, Msg: fmt.Sprintf("hour interval %d does not divide a 24-hour day", interval)}
		}
		if interval == 1 {
			return "0 * * * *", nil
		}
		return fmt.Sprintf("0 */%d * * *", interval), nil

	case rrule.MINUTELY:
		if len(orig.Byhour) > 0 || len(orig.Byminute) > 0 {
			return "", &Error{Pos: pos, Msg: "cron cannot combine a minute interval with a fixed clock time"}
		}
		if interval == 1 {
			return "* * * * *", nil
		}
		if 60%interval == 0 {
			return fmt.Sprintf("*/%d * * * *", interval), nil
		}
		if 1440%interval == 0 {
			if strict {
				return "", &Error{Pos: pos, Msg: fmt.Sprintf("every %d minutes needs multiple cron lines, which is disallowed under --strict", interval)}
			}
			return multiLineMinuteCron(interval), nil
		}
		return "", &Error{Pos: pos, Msg: fmt.Sprintf("minute interval %d does not divide a 60-minute hour or 24-hour day", interval)}

	default:
		return "", &Error{Pos: pos, Msg: fmt.Sprintf("recurrence frequency %v cannot be expressed in cron", opt.Freq)}
	}
}

func multiLineMinuteCron(interval int) string {
	var minsOrder []int
	hoursByMin := make(map[int][]int)
	for total := 0; total < 1440; total += interval {
		m := total % 60
		h := total / 60
		if _, seen := hoursByMin[m]; !seen {
			minsOrder = append(minsOrder, m)
		}
		hoursByMin[m] = append(hoursByMin[m], h)
	}
	lines := make([]string, len(minsOrder))
	for i, m := range minsOrder {
		lines[i] = fmt.Sprintf("%d %s * * *", m, joinIntsComma(hoursByMin[m]))
	}
	return strings.Join(lines, "\n")
}

func formatCronWeekdays(wdays []rrule.Weekday) string {
	nums := make([]int, 0, len(wdays))
	seen := make(map[int]bool, len(wdays))
	for _, wd := range wdays {
		// rrule.Weekday.Day() has MO=0..SU=6; cron uses SU=0, MO=1..SA=6.
		c := (wd.Day() + 1) % 7
		if !seen[c] {
			seen[c] = true
			nums = append(nums, c)
		}
	}
	sort.Ints(nums)
	if len(nums) == 5 && nums[0] == 1 && nums[1] == 2 && nums[2] == 3 && nums[3] == 4 && nums[4] == 5 {
		return "1-5"
	}
	return joinIntsComma(nums)
}

func joinIntsComma(vals []int) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ",")
}

// cronPart is one comma-separated item of a cron field: every step-th value from lo to hi.
type cronPart struct {
	lo, hi, step int
	star         bool // written as * or */step
}

// parseCronField splits a cron field into parts; name reads one number or name.
func parseCronField(field string, lowest, highest int, name func(string) (int, bool)) ([]cronPart, bool) {
	var parts []cronPart
	for _, item := range strings.Split(field, ",") {
		p := cronPart{lo: lowest, hi: highest, step: 1}
		span, step, hasStep := strings.Cut(item, "/")
		if hasStep {
			var ok bool
			if p.step, ok = parseExactInt(step, 1, math.MaxInt32); !ok {
				return nil, false
			}
		}
		if span == "*" || span == "?" {
			p.star = true
			parts = append(parts, p)
			continue
		}
		first, last, isRange := strings.Cut(span, "-")
		var ok bool
		if p.lo, ok = name(first); !ok {
			return nil, false
		}
		switch {
		case isRange:
			if p.hi, ok = name(last); !ok {
				return nil, false
			}
		case hasStep: // "5/10" runs from 5 to the end
			p.hi = max(p.lo, highest)
		default:
			p.hi = p.lo
		}
		if p.lo < lowest || p.lo > p.hi {
			return nil, false
		}
		parts = append(parts, p)
	}
	return parts, true
}

// cronValues lists the values the parts select, in order and without repeats.
func cronValues(parts []cronPart) []int {
	seen := make(map[int]bool)
	var out []int
	for _, p := range parts {
		for v := p.lo; v <= p.hi; v += p.step {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Ints(out)
	return out
}

func cronNumber(highest int) func(string) (int, bool) {
	return func(s string) (int, bool) { return parseExactInt(s, 0, highest) }
}

func parseCronDow(field string) ([]cronPart, bool) {
	return parseCronField(field, 0, 6, func(s string) (int, bool) {
		if s == "7" {
			return 7, true
		}
		return parseCronWeekdayToken(s)
	})
}

// sundayAsZero rewrites a day-of-week field that uses 7 for Sunday, which robfig/cron rejects.
func sundayAsZero(field string) string {
	parts, ok := parseCronDow(field)
	if !ok {
		return field
	}
	for _, p := range parts {
		if p.hi == 7 {
			return joinIntsComma(cronWeekdays(parts))
		}
	}
	return field
}

// cronWeekdays lists the weekdays the parts select, with Sunday as 0.
func cronWeekdays(parts []cronPart) []int {
	days := cronValues(parts)
	for i, d := range days {
		days[i] = d % 7
	}
	return cronValues(exactParts(days))
}

func exactParts(vals []int) []cronPart {
	parts := make([]cronPart, len(vals))
	for i, v := range vals {
		parts[i] = cronPart{lo: v, hi: v, step: 1}
	}
	return parts
}

// explainCronLine describes a valid 5-field cron line in words.
func explainCronLine(spec string, lang Lang) string {
	f := strings.Fields(spec)
	if len(f) != 5 {
		return spec
	}
	min, ok1 := parseCronField(f[0], 0, 59, cronNumber(59))
	hour, ok2 := parseCronField(f[1], 0, 23, cronNumber(23))
	dom, ok3 := parseCronField(f[2], 1, 31, cronNumber(31))
	mon, ok4 := parseCronField(f[3], 1, 12, parseCronMonth)
	dow, ok5 := parseCronDow(f[4])
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return spec
	}
	w := cronWords{lang}
	when, atTimes := w.time(min, hour)
	days := w.days(dom, mon, dow)
	startsWithRange := w.isDayRange(dow) && strings.HasPrefix(days, w.weekdays(dow))
	switch {
	case days == "" && atTimes:
		return when + w.tr(" every day", " todos los días")
	case days == "":
		return when
	case atTimes && !startsWithRange:
		return when + " " + days
	default:
		return when + ", " + days
	}
}

// cronWords builds the English or Spanish phrases of a cron explanation.
type cronWords struct{ lang Lang }

func (w cronWords) tr(en, es string) string {
	if w.lang == ES {
		return es
	}
	return en
}

// every is "Every hour" or "Every 2 hours".
func (w cronWords) every(n int, en, es string) string {
	if n == 1 {
		return w.tr("Every ", "Cada ") + w.tr(en, es)
	}
	return fmt.Sprintf("%s%d %ss", w.tr("Every ", "Cada "), n, w.tr(en, es))
}

func (w cronWords) list(vals []int) string {
	items := make([]string, len(vals))
	for i, v := range vals {
		items[i] = strconv.Itoa(v)
	}
	return joinNaturalList(items, w.lang)
}

func isEvery(parts []cronPart) bool {
	return len(parts) == 1 && parts[0].star && parts[0].step == 1
}

// isStepped reports whether parts is a single range or step rather than separate values.
func isStepped(parts []cronPart) bool {
	return len(parts) == 1 && (parts[0].star || parts[0].hi > parts[0].lo)
}

// time describes the minute and hour fields. atTimes is true for a plain list of clock times.
func (w cronWords) time(min, hour []cronPart) (phrase string, atTimes bool) {
	mins, hours := cronValues(min), cronValues(hour)
	onTheHour := len(mins) == 1 && mins[0] == 0
	if !isStepped(min) && !isStepped(hour) && (onTheHour || len(mins)*len(hours) <= 6) {
		var times []string
		for _, h := range hours {
			for _, m := range mins {
				times = append(times, fmt.Sprintf("%02d:%02d", h, m))
			}
		}
		return w.tr("At ", "A las ") + joinNaturalList(times, w.lang), true
	}

	if onTheHour {
		p := hour[0]
		phrase = w.every(p.step, "hour", "hora")
		if !p.star {
			phrase += fmt.Sprintf(w.tr(" from %02d:00 through %02d:00", " de las %02d:00 a las %02d:00"), p.lo, p.hi)
		}
		return phrase, false
	}

	ofEveryHour := w.tr(" of every hour", " de cada hora")
	if isStepped(min) {
		p := min[0]
		phrase = w.every(p.step, "minute", "minuto")
		if p.star {
			ofEveryHour = ""
		} else {
			phrase += fmt.Sprintf(w.tr(" from minute %d through %d", " del minuto %d al %d"), p.lo, p.hi)
		}
	} else if len(mins) == 1 {
		phrase = w.tr("At minute ", "En el minuto ") + w.list(mins)
	} else {
		phrase = w.tr("At minutes ", "En los minutos ") + w.list(mins)
	}

	if isEvery(hour) {
		return phrase + ofEveryHour, false
	}
	if !isStepped(hour) {
		if len(hours) == 1 {
			return phrase + fmt.Sprintf(w.tr(", from %02d:00 through %02d:59", ", de las %02d:00 a las %02d:59"), hours[0], hours[0]), false
		}
		return phrase + w.tr(", during hours ", ", durante las horas ") + w.list(hours), false
	}
	p := hour[0]
	if p.step == 1 {
		if isStepped(min) {
			phrase += ","
		} else {
			phrase += ofEveryHour
		}
		return phrase + fmt.Sprintf(w.tr(" from %02d:00 through %02d:59", " de las %02d:00 a las %02d:59"), p.lo, p.hi), false
	}
	if w.lang == ES {
		return phrase + fmt.Sprintf(", una de cada %d horas de las %02d:00 a las %02d:59", p.step, p.lo, p.hi), false
	}
	return phrase + fmt.Sprintf(", every %s hour from %02d:00 through %02d:59", printOrdinal(strconv.Itoa(p.step)), p.lo, p.hi), false
}

func (w cronWords) isDayRange(dow []cronPart) bool {
	return len(dow) == 1 && !dow[0].star && dow[0].step == 1 && dow[0].hi > dow[0].lo
}

// days describes the day-of-month, month and day-of-week fields; "" means every day.
func (w cronWords) days(dom, mon, dow []cronPart) string {
	months := ""
	if !isEvery(mon) {
		names := make([]string, 0, 12)
		for _, m := range cronValues(mon) {
			names = append(names, w.tr(cronMonthNamesEN[m-1], cronMonthNamesES[m-1]))
		}
		months = joinNaturalList(names, w.lang)
	}
	inMonths := ""
	if months != "" {
		inMonths = w.tr(" in ", " de ") + months
	}

	// cron runs when either day field matches, so listing all seven weekdays means every day.
	allWeek := !dow[0].star && len(cronWeekdays(dow)) == 7

	var phrases []string
	if !isEvery(dom) && !allWeek {
		phrases = append(phrases, w.monthDays(dom, mon, months))
	}
	if !isEvery(dow) && !allWeek {
		phrases = append(phrases, w.weekdays(dow)+inMonths)
	}
	switch {
	case len(phrases) > 0:
		return strings.Join(phrases, w.tr(" or ", " o "))
	case months != "":
		return w.tr("every day in ", "todos los días de ") + months
	default:
		return ""
	}
}

func (w cronWords) monthDays(dom, mon []cronPart, months string) string {
	days := cronValues(dom)
	if len(days) == 1 && len(cronValues(mon)) == 1 {
		if w.lang == ES {
			return fmt.Sprintf("el %d de %s", days[0], months)
		}
		return fmt.Sprintf("on %s %d", months, days[0])
	}
	of := w.tr(" of every month", " de cada mes")
	if months != "" {
		of = w.tr(" of ", " de ") + months
	}
	p := dom[0]
	switch {
	case len(days) == 1:
		return w.tr("on day ", "el día ") + w.list(days) + of
	case isStepped(dom) && p.step == 1:
		return fmt.Sprintf(w.tr("on days %d through %d", "del día %d al %d"), p.lo, p.hi) + of
	case isStepped(dom) && p.star:
		return fmt.Sprintf(w.tr("every %d days from day 1", "cada %d días desde el día 1"), p.step) + of
	default:
		return w.tr("on days ", "los días ") + w.list(days) + of
	}
}

func (w cronWords) weekdays(dow []cronPart) string {
	if w.isDayRange(dow) {
		from, to := dow[0].lo%7, dow[0].hi%7
		if w.lang == ES {
			return "de " + weekdaySingularES(from) + " a " + weekdaySingularES(to)
		}
		return cronWeekdayNamesEN[from] + " through " + cronWeekdayNamesEN[to]
	}
	days := cronWeekdays(dow)
	names := make([]string, len(days))
	for i, d := range days {
		names[i] = w.tr(cronWeekdayNamesEN[d], cronWeekdayNamesES[d])
	}
	return w.tr("on ", "los ") + joinNaturalList(names, w.lang)
}

// weekdaySingularES undoes the plural of sábados and domingos; the other names don't change.
func weekdaySingularES(wd int) string {
	name := cronWeekdayNamesES[wd]
	if wd == 0 || wd == 6 {
		return strings.TrimSuffix(name, "s")
	}
	return name
}

var (
	cronWeekdayNamesEN = [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	cronWeekdayNamesES = [7]string{"domingos", "lunes", "martes", "miércoles", "jueves", "viernes", "sábados"}
	cronMonthNamesEN   = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	cronMonthNamesES   = [12]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
)

func parseExactInt(s string, min, max int) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < min || v > max {
		return 0, false
	}
	return v, true
}

func parseCronWeekdayToken(tok string) (int, bool) {
	if v, ok := parseExactInt(tok, 0, 7); ok {
		if v == 7 {
			v = 0
		}
		return v, true
	}
	switch strings.ToUpper(tok) {
	case "SUN":
		return 0, true
	case "MON":
		return 1, true
	case "TUE":
		return 2, true
	case "WED":
		return 3, true
	case "THU":
		return 4, true
	case "FRI":
		return 5, true
	case "SAT":
		return 6, true
	default:
		return 0, false
	}
}

func parseCronMonth(tok string) (int, bool) {
	if v, ok := parseExactInt(tok, 1, 12); ok {
		return v, true
	}
	switch strings.ToUpper(tok) {
	case "JAN":
		return 1, true
	case "FEB":
		return 2, true
	case "MAR":
		return 3, true
	case "APR":
		return 4, true
	case "MAY":
		return 5, true
	case "JUN":
		return 6, true
	case "JUL":
		return 7, true
	case "AUG":
		return 8, true
	case "SEP":
		return 9, true
	case "OCT":
		return 10, true
	case "NOV":
		return 11, true
	case "DEC":
		return 12, true
	default:
		return 0, false
	}
}

func joinNaturalList(items []string, lang Lang) string {
	conj := " and "
	if lang == ES {
		conj = " y "
	}
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + conj + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + conj + items[len(items)-1]
	}
}

func zoneHasDST(loc *time.Location, year int) bool {
	if loc == nil {
		return false
	}
	base := time.Date(year, time.January, 1, 12, 0, 0, 0, loc)
	_, baseOff := base.Zone()
	if base.IsDST() {
		return true
	}
	for m := time.February; m <= time.December; m++ {
		t := time.Date(year, m, 1, 12, 0, 0, 0, loc)
		_, off := t.Zone()
		if t.IsDST() || off != baseOff {
			return true
		}
	}
	return false
}

func buildCronZoneNote(srcLoc, dstLoc *time.Location, year int, dayDelta int, origWDs, newWDs []time.Weekday) string {
	var parts []string
	if dayDelta != 0 && len(origWDs) > 0 && len(origWDs) == len(newWDs) {
		switch {
		case len(origWDs) == 1:
			parts = append(parts, fmt.Sprintf("weekday shifts from %s to %s in %s", origWDs[0], newWDs[0], dstLoc.String()))
		case len(origWDs) == 5 && origWDs[0] == time.Monday && origWDs[4] == time.Friday:
			parts = append(parts, fmt.Sprintf("weekdays shift from Monday..Friday to %s..%s in %s", newWDs[0], newWDs[4], dstLoc.String()))
		default:
			parts = append(parts, fmt.Sprintf("weekdays shift by %+d day in %s", dayDelta, dstLoc.String()))
		}
	}
	srcDST := zoneHasDST(srcLoc, year)
	dstDST := zoneHasDST(dstLoc, year)
	if srcDST != dstDST {
		if srcDST {
			parts = append(parts, fmt.Sprintf("%s observes DST while %s does not", srcLoc.String(), dstLoc.String()))
		} else {
			parts = append(parts, fmt.Sprintf("%s does not observe DST while %s does", srcLoc.String(), dstLoc.String()))
		}
	}
	return strings.Join(parts, "; ")
}

func joinNotes(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + "; " + b
	}
}

func convertCronToZone(pos int, v Value, targetLoc *time.Location) (Value, error) {
	spec := strings.TrimPrefix(v.Str, "CRON ")
	fields, _, err := parseFiveFieldCron(pos, spec)
	if err != nil {
		return Value{}, err
	}
	srcLoc := v.T.Location()
	if srcLoc == nil {
		srcLoc = time.UTC
	}
	if v.T.IsZero() {
		return Value{}, &Error{Pos: pos, Msg: "cron recurrence has no reference time for timezone conversion"}
	}

	parts := strings.Fields(fields)
	mField, hField, domField, monField, dowField := parts[0], parts[1], parts[2], parts[3], parts[4]
	if domField != "*" || monField != "*" {
		return Value{}, &Error{Pos: pos, Msg: "cannot shift cron expression with fixed day-of-month or month across timezones"}
	}

	mn, okM := parseExactInt(mField, 0, 59)
	hr, okH := parseExactInt(hField, 0, 23)
	if !okM || !okH {
		note := joinNotes(v.Note, buildCronZoneNote(srcLoc, targetLoc, v.T.Year(), 0, nil, nil))
		return Value{
			Kind: KRecurrence,
			T:    v.T.In(targetLoc),
			Days: false,
			Str:  "CRON " + fields,
			Note: note,
			Lang: v.Lang,
		}, nil
	}

	refNow := v.T.In(srcLoc)
	anchor := time.Date(refNow.Year(), refNow.Month(), refNow.Day(), hr, mn, 0, 0, srcLoc)
	converted := anchor.In(targetLoc)
	dayDelta := daysFromCivil(converted.Date()) - daysFromCivil(anchor.Date())

	var origWDs, newWDs []time.Weekday
	newDow := dowField
	if dowField != "*" {
		dowParts, ok := parseCronDow(dowField)
		if !ok {
			return Value{}, &Error{Pos: pos, Msg: fmt.Sprintf("cannot shift cron day-of-week %q across timezones", dowField)}
		}
		wints := cronWeekdays(dowParts)
		shifted := make([]int, len(wints))
		origWDs = make([]time.Weekday, len(wints))
		newWDs = make([]time.Weekday, len(wints))
		for i, wd := range wints {
			origWDs[i] = time.Weekday(wd)
			nw := (wd + dayDelta + 7) % 7
			newWDs[i] = time.Weekday(nw)
			shifted[i] = nw
		}
		if dayDelta != 0 {
			sort.Ints(shifted)
			newDow = joinIntsComma(shifted)
		}
	}

	newFields := fmt.Sprintf("%d %d * * %s", converted.Minute(), converted.Hour(), newDow)
	note := joinNotes(v.Note, buildCronZoneNote(srcLoc, targetLoc, refNow.Year(), dayDelta, origWDs, newWDs))
	return Value{
		Kind: KRecurrence,
		T:    v.T.In(targetLoc),
		Days: false,
		Str:  "CRON " + newFields,
		Note: note,
		Lang: v.Lang,
	}, nil
}
