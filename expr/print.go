package expr

import (
	"slices"
	"strconv"
	"strings"
)

// String prints the expression in canonical English, with stages joined by " | ".
func (e Expr) String() string {
	parts := make([]string, len(e.Stages))
	for i, s := range e.Stages {
		parts[i] = s.String()
	}
	return strings.Join(parts, " | ")
}

// String prints the node in canonical English.
func (n Node) String() string {
	switch n.Op {
	case "date", "isoweek", "datetime", "clock", "slash", "num", "year", "weekday":
		return n.Text
	case "key":
		switch n.Text {
		case "weekdaykw":
			return "weekday"
		case "dayyear":
			return "day-year"
		default:
			return n.Text
		}
	case "ord":
		return printOrdinal(n.Text)
	case "every":
		if len(n.Args) == 0 {
			return "every"
		}
		parts := make([]string, 1, 1+len(n.Args))
		parts[0] = "every"
		for i, arg := range n.Args {
			if i > 0 && arg.Op == "weekday" && n.Args[i-1].Op == "weekday" {
				parts = append(parts, "and")
			}
			parts = append(parts, arg.String())
			if arg.Op == "unit" && i > 0 && n.Args[i-1].Op == "key" && n.Args[i-1].Text == "last" {
				parts = append(parts, "of month")
			}
		}
		return strings.Join(parts, " ")
	case "input":
		return ""
	case "pipe":
		return "(" + Expr{Stages: n.Args}.String() + ")"
	case "round", "ceil", "floor", "abs":
		if len(n.Args) > 0 {
			return n.Op + "(" + n.Args[0].String() + ")"
		}
		return n.Op
	case "roundto":
		return n.Text + " to " + n.Args[0].String()
	case "fix":
		return "fix " + n.Text
	case "take":
		return "next " + n.Text
	case "explain":
		return "explain"
	case "cron":
		return "cron " + strconv.Quote(n.Text)
	case "unix":
		return "@" + n.Text
	case "now", "today", "yesterday", "tomorrow":
		return n.Op
	case "unit":
		return printUnitSingular(n.Text)
	case "dur":
		parts := make([]string, len(n.Args))
		for i, part := range n.Args {
			parts[i] = printDurPart(part)
		}
		return strings.Join(parts, " ")
	case "+", "-", "*", "/":
		if len(n.Args) < 2 {
			return n.Op
		}
		lhs := printGrouped(n.Args[0])
		rhs := printGrouped(n.Args[1])
		switch n.Op {
		case "*", "/":
			lhs = printGrouped(n.Args[0], "+", "-")
			rhs = printGrouped(n.Args[1], "+", "-")
			if n.Op == "/" {
				rhs = printGrouped(n.Args[1], "+", "-", "*", "/")
			}
		case "-":
			rhs = printGrouped(n.Args[1], "+", "-")
		}
		if n.Args[0].Op == "input" {
			return n.Op + " " + rhs
		}
		return lhs + " " + n.Op + " " + rhs
	case "neg":
		arg := printGrouped(n.Args[0], "+", "-", "*", "/")
		if n.Args[0].Op == "num" {
			return "- " + arg // "-6" would read back as a zone offset
		}
		return "-" + arg
	case "ago":
		if len(n.Args) == 0 {
			return "ago"
		}
		return n.Args[0].String() + " ago"
	case "in":
		if len(n.Args) == 0 {
			return "in"
		}
		return "in " + n.Args[0].String()
	case "rel":
		if len(n.Args) == 0 {
			return n.Text
		}
		return n.Text + " " + n.Args[0].String()
	case "orsame":
		if len(n.Args) == 0 {
			return "on or after"
		}
		phrase := "on or after"
		if n.Args[0].Text == "last" {
			phrase = "on or before"
		}
		out := n.Args[0].String() + " " + phrase
		if len(n.Args) >= 2 {
			out += " " + printGrouped(n.Args[1], "+", "-", "*", "/")
		}
		return out
	case "month":
		if len(n.Args) == 0 {
			return n.Text
		}
		parts := make([]string, 1, 1+len(n.Args))
		parts[0] = n.Text
		for _, arg := range n.Args {
			parts = append(parts, arg.String())
		}
		return strings.Join(parts, " ")
	case "period":
		if len(n.Args) == 0 {
			return n.Text
		}
		return n.Text + " " + n.Args[0].String()
	case "week":
		return "week " + n.Text
	case "bound":
		if len(n.Args) == 0 {
			return n.Text
		}
		return n.Text + " of " + printGrouped(n.Args[0], "+", "-", "*", "/")
	case "nth":
		which := n.Text
		if which != "last" {
			which = printOrdinal(which)
		}
		return which + " " + n.Args[0].String() + " of " + printGrouped(n.Args[1], "+", "-", "*", "/")
	case "weeknumber", "dayofyear":
		name := "week number"
		if n.Op == "dayofyear" {
			name = "day of year"
		}
		if len(n.Args) > 0 {
			name += " of " + printGrouped(n.Args[0], "+", "-", "*", "/")
		}
		return name
	case "window":
		return n.Text + " " + n.Args[0].String()
	case "offset":
		anchor := n.Args[1].String()
		if n.Args[1].Op != "offset" {
			anchor = printGrouped(n.Args[1], "+", "-", "*", "/")
		}
		return n.Args[0].String() + " " + n.Text + " " + anchor
	case "of":
		if len(n.Args) < 2 {
			return "of"
		}
		return n.Args[0].String() + " of " + printGrouped(n.Args[1], "+", "-", "*", "/")
	case "closest":
		switch len(n.Args) {
		case 0:
			return "closest"
		case 1:
			return "closest " + n.Args[0].String()
		default:
			return "closest " + n.Args[0].String() + " to " + printGrouped(n.Args[1], "+", "-", "*", "/")
		}
	case "during":
		if len(n.Args) == 0 {
			return "during"
		}
		return "during " + n.Args[0].String()
	case "holidays":
		parts := []string{"holidays"}
		if n.Text != "" {
			parts = append(parts, n.Text)
		}
		if len(n.Args) > 0 {
			parts = append(parts, n.Args[0].String())
		}
		return strings.Join(parts, " ")
	case "starting":
		if len(n.Args) == 0 {
			return "starting"
		}
		return "starting " + n.Args[0].String()
	case "until":
		return "until " + n.Args[0].String()
	case "span":
		if len(n.Args) < 2 {
			return ".."
		}
		return n.Args[0].String() + " .. " + n.Args[1].String()
	case "count":
		if n.Text == "in" {
			return "how many " + printPluralTarget(n.Args[0]) + " in " + printGrouped(n.Args[1], "+", "-", "*", "/")
		}
		if len(n.Args) < 3 {
			return "how many"
		}
		if n.Args[1].Op == "default_from" {
			return "how many " + printPluralTarget(n.Args[0]) + " to " + n.Args[2].String()
		}
		if n.Text == "since" {
			return "how many " + printPluralTarget(n.Args[0]) + " since " + n.Args[1].String()
		}
		if n.Text == "from" {
			return "how many " + printPluralTarget(n.Args[0]) + " from " + n.Args[1].String() + " to " + n.Args[2].String()
		}
		return "how many " + printPluralTarget(n.Args[0]) + " between " + n.Args[1].String() + " and " + n.Args[2].String()
	case "default_from":
		return "now"
	case "alias":
		return n.Text
	case "pred":
		switch n.Text {
		case "businessday":
			return "business day"
		case "weekdaykw":
			return "weekday"
		default:
			return strings.TrimPrefix(n.Text, "weekday:")
		}
	case "cond":
		if len(n.Args) < 2 {
			return n.Text
		}
		if n.Args[1].Op == "pred" {
			opStr := "is"
			if n.Text == "!=" {
				opStr = "is not"
			}
			return n.Args[0].String() + " " + opStr + " " + n.Args[1].String()
		}
		return n.Args[0].String() + " " + n.Text + " " + n.Args[1].String()
	case "if":
		if len(n.Args) < 3 {
			return "if"
		}
		return "if " + n.Args[0].String() + ", " + n.Args[1].String() + ", else " + n.Args[2].String()
	case "inclusive":
		if len(n.Args) == 0 {
			return "inclusive"
		}
		return n.Args[0].String() + " inclusive"
	case "to":
		if len(n.Args) == 0 {
			return "to"
		}
		if n.Args[0].Op == "unit" {
			return "to " + printPluralTarget(n.Args[0])
		}
		return "to " + n.Args[0].String()
	case "zone":
		return printZone(n.Text)
	case "interpret":
		switch len(n.Args) {
		case 0:
			return "@"
		case 1:
			return "@ " + n.Args[0].String()
		default:
			return printGrouped(n.Args[0], "+", "-", "*") + " @ " + n.Args[1].String()
		}
	case "inzone":
		switch len(n.Args) {
		case 0:
			return "in"
		case 1:
			return "in " + n.Args[0].String()
		default:
			return printGrouped(n.Args[0], "+", "-", "*") + " in " + n.Args[1].String()
		}
	case "at":
		if len(n.Args) < 2 {
			return ""
		}
		return printGrouped(n.Args[0], "+", "-", "*") + " " + n.Args[1].String()
	default:
		return n.Text
	}
}

// printGrouped prints an operand, in parentheses when it is one of ops or binds looser than any operator.
func printGrouped(n Node, ops ...string) string {
	s := n.String()
	switch n.Op {
	case "offset", "span", "if":
		return "(" + s + ")"
	}
	if slices.Contains(ops, n.Op) {
		return "(" + s + ")"
	}
	return s
}

func printDurPart(part Node) string {
	switch part.Op {
	case "millisecond":
		return part.Text + "ms"
	case "second":
		return part.Text + "s"
	case "minute":
		return part.Text + "m"
	case "hour":
		return part.Text + "h"
	case "day":
		return part.Text + "d"
	case "week":
		return part.Text + "w"
	case "month":
		return part.Text + "M"
	case "quarter":
		return part.Text + "q"
	case "year":
		return part.Text + "y"
	case "businessday":
		if part.Text == "1" {
			return "1 business day"
		}
		return part.Text + " business days"
	case "half":
		if part.Text == "1" {
			return "1 half"
		}
		return part.Text + " halves"
	case "workweek":
		return part.Text + " work week"
	default:
		return part.Text + " " + part.Op
	}
}

func printUnitSingular(unit string) string {
	switch unit {
	case "workweek":
		return "work week"
	case "businessday":
		return "business day"
	default:
		return unit
	}
}

func printPluralTarget(arg Node) string {
	if arg.Op == "weekday" {
		return arg.Text + "s"
	}
	if arg.Op != "unit" {
		return arg.String()
	}
	switch arg.Text {
	case "half":
		return "halves"
	case "businessday":
		return "business days"
	case "workweek":
		return "work week"
	default:
		return arg.Text + "s"
	}
}

func printZone(text string) string {
	if strings.ContainsRune(text, ' ') {
		return `"` + text + `"`
	}
	return text
}

func printOrdinal(s string) string {
	n, err := strconv.Atoi(s)
	if err != nil {
		return s
	}
	if mod100 := n % 100; mod100 >= 11 && mod100 <= 13 {
		return s + "th"
	}
	switch n % 10 {
	case 1:
		return s + "st"
	case 2:
		return s + "nd"
	case 3:
		return s + "rd"
	default:
		return s + "th"
	}
}
