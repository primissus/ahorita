package expr

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

const maxPhraseWords = 4

// Normalize assigns canonical keywords (Key) to words and quantities,
// merges multi-word phrases, sets Lang and Tie, and drops filler words.
func Normalize(toks []Token, lang Lang) []Token {
	return NormalizeWithAliases(toks, lang, nil)
}

// NormalizeWithAliases performs Normalize while matching longest folded word
// sequences against aliases and expanding boundary acronyms.
func NormalizeWithAliases(toks []Token, lang Lang, aliases map[string]string) []Token {
	var foldedAliases map[string]string
	maxAliasWords := 0
	if len(aliases) > 0 {
		foldedAliases = make(map[string]string, len(aliases))
		for k := range aliases {
			fields := strings.Fields(k)
			if len(fields) == 0 {
				continue
			}
			folded := fold(strings.Join(fields, " "))
			foldedAliases[folded] = folded
			if len(fields) > maxAliasWords {
				maxAliasWords = len(fields)
			}
		}
	}

	out := make([]Token, 0, len(toks))

	for i := 0; i < len(toks); {
		tok := toks[i]
		if clock, n := spokenClock(toks, i, out); n > 0 {
			out = append(out, clock)
			i += n
			continue
		}
		switch tok.Kind {
		case Word:
			if strings.Contains(tok.Text, "/") {
				tok.Key = ""
				out = append(out, tok)
				i++
				continue
			}
			if len(out) > 0 && out[len(out)-1].Key == "holidays" && isUpperASCII2(tok.Text) {
				tok.Key = ""
				tok.Lang = ""
				tok.Tie = false
				out = append(out, tok)
				i++
				continue
			}

			if len(foldedAliases) > 0 {
				maxA := 0
				for maxA < maxAliasWords && i+maxA < len(toks) {
					next := toks[i+maxA]
					if next.Kind != Word || strings.Contains(next.Text, "/") {
						break
					}
					maxA++
				}
				aliasMatched := false
				for n := maxA; n >= 1; n-- {
					phrase := joinWordsFolded(toks[i : i+n])
					if aliasKey, ok := foldedAliases[phrase]; ok {
						out = append(out, Token{
							Kind: Word,
							Text: joinWordsRaw(toks[i : i+n]),
							Pos:  tok.Pos,
							Key:  "alias",
							Unit: aliasKey,
						})
						i += n
						aliasMatched = true
						break
					}
				}
				if aliasMatched {
					continue
				}
			}

			if num, numLang, ok := numberWord(toks, i, out); ok {
				out = append(out, Token{Kind: Number, Text: num, Pos: tok.Pos, Lang: numLang})
				i++
				continue
			}

			if expanded, ok := expandBoundaryAcronym(tok); ok {
				out = append(out, expanded...)
				i++
				continue
			}

			maxN := 0
			for maxN < maxPhraseWords && i+maxN < len(toks) {
				next := toks[i+maxN]
				if next.Kind != Word || strings.Contains(next.Text, "/") {
					break
				}
				maxN++
			}

			matched := false
			for n := maxN; n >= 1; n-- {
				phrase := joinWordsFolded(toks[i : i+n])
				if n == 3 {
					if special, ok := resolveSpecialPhrase(phrase, toks, i, out); ok {
						out = append(out, special...)
						i += 3
						matched = true
						break
					}
				}
				if key, tokLang, tie, ok := lookupPhrase(phrase, toks, i, out, lang); ok {
					if key != "" {
						out = append(out, expandKey(Token{
							Kind: Word,
							Text: joinWordsRaw(toks[i : i+n]),
							Pos:  tok.Pos,
							Key:  key,
							Lang: tokLang,
							Tie:  tie,
						})...)
					}
					i += n
					matched = true
					break
				}
			}
			if !matched {
				tok.Key = ""
				out = append(out, tok)
				i++
			}

		case Quantity:
			tok.Key, tok.Lang = quantityKey(tok.Unit)
			out = append(out, tok)
			i++

		default:
			out = append(out, tok)
			i++
		}
	}

	return out
}

var boundaryAcronyms = map[string][2]string{
	"eod":  {"end", "day"},
	"sod":  {"start", "day"},
	"bod":  {"start", "day"},
	"eow":  {"end", "week"},
	"sow":  {"start", "week"},
	"bow":  {"start", "week"},
	"eoww": {"end", "workweek"},
	"soww": {"start", "workweek"},
	"boww": {"start", "workweek"},
	"eom":  {"end", "month"},
	"som":  {"start", "month"},
	"bom":  {"start", "month"},
	"eoq":  {"end", "quarter"},
	"soq":  {"start", "quarter"},
	"boq":  {"start", "quarter"},
	"eoy":  {"end", "year"},
	"soy":  {"start", "year"},
	"boy":  {"start", "year"},
}

func isBoundaryAcronym(folded string) bool {
	_, ok := boundaryAcronyms[folded]
	return ok
}

func expandBoundaryAcronym(tok Token) ([]Token, bool) {
	spec, ok := boundaryAcronyms[fold(tok.Text)]
	if !ok {
		return nil, false
	}
	return []Token{
		{Kind: Word, Text: tok.Text, Pos: tok.Pos, Key: spec[0], Lang: EN},
		{Kind: Word, Text: tok.Text, Pos: tok.Pos, Key: "of", Lang: EN},
		{Kind: Word, Text: tok.Text, Pos: tok.Pos, Key: spec[1], Lang: EN},
	}, true
}

// InputLang returns the Lang of the first token that has one, or "".
func InputLang(toks []Token) Lang {
	for _, tok := range toks {
		if tok.Lang != "" {
			return tok.Lang
		}
	}
	return ""
}

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		switch r {
		case 'á':
			return 'a'
		case 'é':
			return 'e'
		case 'í':
			return 'i'
		case 'ó':
			return 'o'
		case 'ú', 'ü':
			return 'u'
		case 'ñ':
			return 'n'
		default:
			return r
		}
	}, s)
}

// expandKey replaces the words that stand for other tokens: "noon" is the clock 12:00, and
// "day after tomorrow" is "(1d after tomorrow)".
func expandKey(tok Token) []Token {
	part := func(kind TokenKind, text, key string) Token {
		return Token{Kind: kind, Text: text, Pos: tok.Pos, Key: key, Lang: tok.Lang}
	}
	beside := func(dir, day string) []Token {
		one := part(Quantity, "1d", "day")
		one.Num, one.Unit = "1", "d"
		return []Token{part(Op, "(", ""), one, part(Word, tok.Text, dir), part(Word, tok.Text, day), part(Op, ")", "")}
	}
	switch tok.Key {
	case "noon":
		return []Token{part(Clock, "12:00", "")}
	case "midnight":
		return []Token{part(Clock, "00:00", "")}
	case "dayaftertomorrow":
		return beside("after", "tomorrow")
	case "daybeforeyesterday":
		return beside("before", "yesterday")
	default:
		return []Token{tok}
	}
}

var numberWordsEN = map[string]string{
	"a": "1", "an": "1", "one": "1", "two": "2", "three": "3", "four": "4", "five": "5", "six": "6",
	"seven": "7", "eight": "8", "nine": "9", "ten": "10", "eleven": "11", "twelve": "12",
}

var numberWordsES = map[string]string{
	"un": "1", "una": "1", "dos": "2", "tres": "3", "cuatro": "4", "cinco": "5", "seis": "6",
	"siete": "7", "ocho": "8", "nueve": "9", "diez": "10", "once": "11", "doce": "12",
}

// numberWord reads "two" in "two weeks" or "una" in "una semana". Number words only count before a unit.
func numberWord(toks []Token, i int, out []Token) (string, Lang, bool) {
	word := fold(toks[i].Text)
	if num, ok := numberWordsES[word]; ok && startsUnit(toks[i+1:], vocabES) {
		return num, ES, true
	}
	num, ok := numberWordsEN[word]
	if !ok || !startsUnit(toks[i+1:], vocabEN) {
		return "", "", false
	}
	// "a" is also the Spanish "to", which follows a value: "2h a min".
	if word == "a" && len(out) > 0 {
		prev := out[len(out)-1]
		opens := prev.Kind == Op && prev.Text != ")"
		switch prev.Key {
		case "in", "from", "to", "before", "after", "during", "between", "and", "starting", "is", "isnot", "then", "else", "if", "ago":
			opens = prev.Key != "ago" || prev.Lang == ES
		}
		if !opens {
			return "", "", false
		}
	}
	return num, EN, true
}

// startsUnit reports whether toks starts with a unit word of one language: "days", "business days".
func startsUnit(toks []Token, vocab map[string]string) bool {
	for n := 1; n <= 2 && n <= len(toks) && toks[n-1].Kind == Word; n++ {
		if isUnitKey(vocab[joinWordsFolded(toks[:n])]) {
			return true
		}
	}
	return false
}

const keySpokenClock = "spokenclock" // an Illegal token: a spoken clock without am or pm

// spokenClock reads "quarter to 1pm", "15 to 1pm", "half past 1pm", "cuarto para la 1pm" and
// "1 y media pm" as a clock. It returns how many tokens it used, or 0.
func spokenClock(toks []Token, i int, out []Token) (Token, int) {
	word := func(k int) string {
		if k < len(toks) && toks[k].Kind == Word {
			return fold(toks[k].Text)
		}
		return ""
	}
	small := func(k, most int) int { // a whole number from 1 to most, or 0
		if k >= len(toks) || toks[k].Kind != Number || !isDayDigits(toks[k].Text) {
			return 0
		}
		if n, _ := strconv.Atoi(toks[k].Text); n <= most {
			return n
		}
		return 0
	}
	result := func(hour, ampm string, minutes, end int, lang Lang, tie bool) (Token, int) {
		clock := Token{Kind: Clock, Pos: toks[i].Pos, Lang: lang, Tie: tie}
		text, err := formatClock24(hour, ampm, toks[i].Pos)
		if ampm == "" || err != nil {
			clock.Kind, clock.Text, clock.Key = Illegal, joinWordsRaw(toks[i:end]), keySpokenClock
			return clock, end - i
		}
		h, _ := strconv.Atoi(text[:2])
		total := (h*60 + minutes + 24*60) % (24 * 60)
		clock.Text = fmt.Sprintf("%02d:%02d", total/60, total%60)
		return clock, end - i
	}

	// "1 y cuarto pm", "1 y media de la tarde"
	if fraction := word(i + 2); small(i, 12) > 0 && word(i+1) == "y" && (fraction == "cuarto" || fraction == "media") {
		minutes := 15
		if fraction == "media" {
			minutes = 30
		}
		ampm, size := ampmAt(toks, i+3)
		return result(toks[i].Text, ampm, minutes, i+3+size, ES, false)
	}

	at := i
	if next := word(i + 1); word(i) == "a" && next == "quarter" || word(i) == "un" && next == "cuarto" {
		at++
	}
	minutes := small(at, 59)
	named := minutes == 0
	half := word(at) == "half"
	switch {
	case half:
		minutes = 30
	case word(at) == "quarter" || word(at) == "cuarto":
		minutes = 15
	case named:
		return Token{}, 0
	}

	at++
	lang, past := EN, false
	switch article := word(at + 1); {
	case word(at) == "past":
		past = true
	case word(at) == "to" && !half:
	case (word(at) == "a" || word(at) == "para") && (article == "la" || article == "las") && !half:
		lang = ES
	default:
		return Token{}, 0
	}
	// "from 10 to 1pm" and "nov 15 a las 5pm" aren't spoken clocks.
	if !named && len(out) > 0 {
		switch prev := out[len(out)-1].Key; {
		case prev == "from" || prev == "between" || prev == "of" || isMonthKey(prev):
			return Token{}, 0
		}
	}
	tie := !named && minutes <= 12 && word(at) != "past" && word(at) != "para" // "10 to 1pm" can be a range
	at++
	if lang == ES {
		at++
	}
	if at >= len(toks) {
		return Token{}, 0
	}

	hour, ampm, end := "", "", at+1
	switch t := toks[at]; {
	case t.Kind == Quantity:
		if ampm, _ = quantityKey(t.Unit); ampm != "am" && ampm != "pm" {
			return Token{}, 0
		}
		hour = t.Num
	case small(at, 24) > 0:
		var size int
		ampm, size = ampmAt(toks, at+1)
		hour, end = t.Text, end+size
	case t.Kind != Clock:
		return Token{}, 0
	}
	if !past {
		minutes = -minutes
	}
	return result(hour, ampm, minutes, end, lang, tie)
}

// ampmAt reads "pm" or "de la tarde" at toks[k] and returns how many tokens it takes.
func ampmAt(toks []Token, k int) (string, int) {
	for n := 1; n <= 3 && k+n <= len(toks) && toks[k+n-1].Kind == Word; n++ {
		phrase := joinWordsFolded(toks[k : k+n])
		for _, key := range []string{vocabEN[phrase], vocabES[phrase]} {
			if key == "am" || key == "pm" {
				return key, n
			}
		}
	}
	return "", 0
}

// besideRel reports whether "fin de semana" at toks[i] has a relative word next to it:
// "este fin de semana", "fin de semana pasado".
func besideRel(toks []Token, i int, out []Token) bool {
	if len(out) > 0 && isRelKey(out[len(out)-1].Key) {
		return true
	}
	rest := toks[min(i+3, len(toks)):]
	if len(rest) == 0 || rest[0].Kind != Word {
		return false
	}
	switch fold(rest[0].Text) {
	case "pasado", "proximo", "siguiente", "entrante", "anterior":
		return true
	case "que":
		return len(rest) > 1 && fold(rest[1].Text) == "viene"
	default:
		return false
	}
}

func resolveSpecialPhrase(phrase string, toks []Token, i int, out []Token) ([]Token, bool) {
	switch phrase {
	case "fin de semana":
		if besideRel(toks, i, out) {
			return []Token{{Kind: Word, Text: joinWordsRaw(toks[i : i+3]), Pos: toks[i].Pos, Key: "weekend", Lang: ES}}, true
		}
		return []Token{
			{Kind: Word, Text: toks[i].Text, Pos: toks[i].Pos, Key: "end", Lang: ES, Tie: true},
			{Kind: Word, Text: toks[i+1].Text, Pos: toks[i+1].Pos, Key: "of", Lang: ES},
			{Kind: Word, Text: toks[i+2].Text, Pos: toks[i+2].Pos, Key: "week", Lang: ES},
		}, true
	case "en la manana", "por la manana":
		res := make([]Token, 3)
		for k := 0; k < 3; k++ {
			t := toks[i+k]
			t.Key = ""
			t.Lang = ""
			t.Tie = false
			res[k] = t
		}
		return res, true
	default:
		return nil, false
	}
}

func lookupPhrase(phrase string, toks []Token, i int, out []Token, lang Lang) (string, Lang, bool, bool) {
	switch phrase {
	case "ago":
		key, tokLang, tie := resolveAgo(toks, i, out, lang)
		return key, tokLang, tie, true
	case "second", "segundo", "segunda":
		key, tokLang := resolveSecond(phrase, out)
		return key, tokLang, false, true
	case "de":
		return resolveDe(toks, i), ES, false, true
	case "a la", "a las":
		if i+2 < len(toks) && (toks[i+2].Kind == Clock || toks[i+2].Kind == Number || toks[i+2].Kind == Quantity) {
			return "", ES, false, true
		}
		return "", "", false, false
	}

	enKey, inEN := vocabEN[phrase]
	esKey, inES := vocabES[phrase]
	if len(out) > 0 && splitsPhrase(out[len(out)-1], phrase, enKey+esKey) {
		return "", "", false, false
	}
	switch {
	case inEN && inES:
		if enKey == esKey {
			return enKey, "", false, true
		}
		if lang == ES {
			return esKey, ES, true, true
		}
		return enKey, EN, true, true
	case inEN:
		return enKey, EN, false, true
	case inES:
		if esKey == "" && !hasSpanishFollower(toks, i+1) {
			return "", "", false, false
		}
		return esKey, ES, false, true
	default:
		return "", "", false, false
	}
}

// splitsPhrase reports whether the token before a phrase claims part of it, so the phrase must be
// read word by word.
func splitsPhrase(prev Token, phrase, key string) bool {
	switch key {
	case "dayaftertomorrow", "daybeforeyesterday", "dayofyear", "weeknumber":
		// "1 day after tomorrow", "last day of year", "100th day of year"
		switch prev.Key {
		case "last", "ordinal", "1st", "2nd", "3rd", "4th", "5th":
			return true
		}
		return prev.Kind == Number
	case "noon", "midnight":
		// "de 9am al mediodía" is a range, "mañana al mediodía" is a time.
		isClock := prev.Kind == Clock || prev.Key == "am" || prev.Key == "pm"
		return isClock && strings.HasPrefix(phrase, "a")
	default:
		return false
	}
}

func hasSpanishFollower(toks []Token, start int) bool {
	if start >= len(toks) {
		return false
	}
	if toks[start].Kind == Number || toks[start].Kind == Quantity {
		return true
	}
	for n := 1; n <= maxPhraseWords && start+n <= len(toks); n++ {
		next := toks[start+n-1]
		if next.Kind != Word || strings.Contains(next.Text, "/") {
			break
		}
		phrase := joinWordsFolded(toks[start : start+n])
		if _, ok := vocabES[phrase]; ok {
			return true
		}
		if n == 3 {
			if _, ok := resolveSpecialPhrase(phrase, toks, start, nil); ok {
				return true
			}
		}
	}
	return false
}

func resolveAgo(toks []Token, i int, out []Token, lang Lang) (string, Lang, bool) {
	if len(out) > 0 {
		prev := out[len(out)-1]
		if (prev.Kind == Quantity && prev.Key != "ordinal" && prev.Key != "am" && prev.Key != "pm") ||
			(prev.Kind == Word && isUnitKey(prev.Key)) {
			return "ago", EN, false
		}
		if prev.Kind == Number {
			return "august", ES, false
		}
	}
	if i+1 < len(toks) && toks[i+1].Kind == Number {
		return "august", ES, false
	}
	if lang == ES {
		return "august", ES, true
	}
	return "ago", EN, true
}

func resolveSecond(phrase string, out []Token) (string, Lang) {
	tokLang := ES
	if phrase == "second" {
		tokLang = EN
	}
	if len(out) > 0 && out[len(out)-1].Kind == Number {
		return "second", tokLang
	}
	return "2nd", tokLang
}

func resolveDe(toks []Token, i int) string {
	if i == 0 || (toks[i-1].Kind == Op && (toks[i-1].Text == "," || toks[i-1].Text == "|")) {
		return "from"
	}
	return "of"
}

func joinWordsFolded(toks []Token) string {
	if len(toks) == 1 {
		return fold(toks[0].Text)
	}
	parts := make([]string, len(toks))
	for i, t := range toks {
		parts[i] = fold(t.Text)
	}
	return strings.Join(parts, " ")
}

func joinWordsRaw(toks []Token) string {
	if len(toks) == 1 {
		return toks[0].Text
	}
	parts := make([]string, len(toks))
	for i, t := range toks {
		parts[i] = t.Text
	}
	return strings.Join(parts, " ")
}

func quantityKey(unit string) (string, Lang) {
	switch unit {
	case "m":
		return "minute", ""
	case "M":
		return "month", ""
	}

	folded := fold(unit)
	switch folded {
	case "ms":
		return "millisecond", ""
	case "s":
		return "second", ""
	case "h":
		return "hour", ""
	case "d":
		return "day", ""
	case "w":
		return "week", ""
	case "q":
		return "quarter", ""
	case "y":
		return "year", ""
	case "am":
		return "am", ""
	case "pm":
		return "pm", ""
	case "st", "nd", "rd", "th":
		return "ordinal", EN
	case "o", "a", "º", "ª", "er", "ro", "do", "da", "to", "ta":
		return "ordinal", ES
	}

	enKey, inEN := vocabEN[folded]
	esKey, inES := vocabES[folded]
	if inEN && !isDurationUnitKey(enKey) {
		inEN = false
	}
	if inES && !isDurationUnitKey(esKey) {
		inES = false
	}
	switch {
	case inEN && inES:
		if enKey == esKey {
			return enKey, ""
		}
		return enKey, EN
	case inEN:
		return enKey, EN
	case inES:
		return esKey, ES
	default:
		return "", ""
	}
}

func isUpperASCII2(s string) bool {
	return len(s) == 2 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z'
}

func isUnitKey(key string) bool {
	if isDurationUnitKey(key) {
		return true
	}
	switch key {
	case "workweek", "businessday":
		return true
	default:
		return false
	}
}

func isDurationUnitKey(key string) bool {
	switch key {
	case "millisecond", "second", "minute", "hour", "day", "week", "month", "quarter", "half", "year":
		return true
	default:
		return false
	}
}
