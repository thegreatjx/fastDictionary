package ocr

import (
	"sort"
	"strings"
	"sync"
)

var (
	spellMu   sync.RWMutex
	spellList []string
)

func SetSpellData(raw string) {
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for _, w := range lines {
		w = strings.TrimSpace(w)
		if w != "" {
			out = append(out, w)
		}
	}
	if !sort.StringsAreSorted(out) {
		sort.Strings(out)
	}
	spellMu.Lock()
	spellList = out
	spellMu.Unlock()
}

func SpellWordList() []string {
	spellMu.RLock()
	list := spellList
	spellMu.RUnlock()
	return list
}

func HasSpellWord(word string) bool {
	if word == "" {
		return false
	}
	list := SpellWordList()
	i := sort.SearchStrings(list, word)
	return i < len(list) && list[i] == word
}

func collapseDoubles(w string) string {
	var b strings.Builder
	b.Grow(len(w))
	var prev rune
	for i, r := range w {
		if i > 0 && r == prev {
			continue
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

func FixDoubledLetter(word string) string {
	lower := strings.ToLower(word)
	for _, r := range lower {
		if r < 'a' || r > 'z' {
			return word
		}
	}
	if len(lower) < 3 {
		return word
	}
	collapsed := collapseDoubles(lower)
	if collapsed == lower {
		return word
	}
	if HasSpellWord(lower) {
		return word
	}
	if !HasSpellWord(collapsed) {
		return word
	}
	return matchCase(word, collapsed)
}

func matchCase(original, fixed string) string {
	switch {
	case original == strings.ToUpper(original):
		return strings.ToUpper(fixed)
	case original != "" && original[0] >= 'A' && original[0] <= 'Z':
		return strings.ToUpper(fixed[:1]) + fixed[1:]
	default:
		return fixed
	}
}

func FixDoubledLetters(line string) string {
	if line == "" {
		return line
	}
	fields := strings.Split(line, " ")
	changed := false
	for i, f := range fields {
		if f == "" {
			continue
		}
		core, tail := SplitTrailingPunct(f)
		if core == "" {
			continue
		}
		if fixed := FixDoubledLetter(core); fixed != core {
			fields[i] = fixed + tail
			changed = true
		}
	}
	if !changed {
		return line
	}
	return strings.Join(fields, " ")
}

func SplitTrailingPunct(s string) (core, tail string) {
	i := len(s)
	for i > 0 {
		c := s[i-1]
		if c == '.' || c == ',' || c == ';' || c == ':' || c == '!' || c == '?' ||
			c == ')' || c == ']' || c == '"' || c == '\'' || c == '%' {
			i--
			continue
		}
		break
	}
	return s[:i], s[i:]
}

func FixDoubledLettersAll(text string) string {
	if !strings.Contains(text, "\n") {
		return FixDoubledLetters(text)
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = FixDoubledLetters(l)
	}
	return strings.Join(lines, "\n")
}
