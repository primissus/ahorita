package expr

import "strings"

// splitFormatStage looks for a trailing top-level ", format <pattern>" stage
// (or "| format ...", "formato" in Spanish). It returns the input without that
// stage and the raw pattern (a preset name or a Java-style pattern, optionally
// quoted). Everything after "format" belongs to the pattern, so it must be last.
// Earlier text keeps its positions, so error offsets stay valid.
func splitFormatStage(input string) (rest, pattern string, found bool) {
	toks := Lex(input)
	depth := 0
	for i := 0; i+1 < len(toks); i++ {
		t := toks[i]
		if t.Kind != Op {
			continue
		}
		switch t.Text {
		case "(":
			depth++
		case ")":
			depth--
		case ",", "|":
			n := toks[i+1]
			if depth != 0 || n.Kind != Word || !(strings.EqualFold(n.Text, "format") || strings.EqualFold(n.Text, "formato")) {
				continue
			}
			pattern = strings.TrimSpace(input[n.Pos+len(n.Text):])
			if len(pattern) >= 2 && (pattern[0] == '"' || pattern[0] == '\'') && pattern[len(pattern)-1] == pattern[0] {
				pattern = pattern[1 : len(pattern)-1]
			}
			return input[:t.Pos], pattern, true
		}
	}
	return input, "", false
}
